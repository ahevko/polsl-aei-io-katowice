package service

import (
	"context"
	"sort"
	"time"

	"github.com/ahevko/polsl-aei-io-katowice/backend/internal/domain"
	"github.com/ahevko/polsl-aei-io-katowice/backend/internal/repository"
)

// MaxReportMonths - najdłuższy okres raportu.
const MaxReportMonths = 24

// MonthTotal - suma wydatków w jednym miesiącu.
type MonthTotal struct {
	Month     time.Time // pierwszy dzień miesiąca
	Total     domain.Money
	Projected bool // miesiąc bieżący lub przyszły - część kwoty to prognoza
}

// PeriodReport - wynik UC "Zmień okres analizy" / "Generuj raport graficzny".
type PeriodReport struct {
	From, To       time.Time
	BaseCurrency   domain.Currency
	Months         []MonthTotal
	ByCategory     []CategoryCost     // suma w całym okresie
	BySubscription []SubscriptionCost // suma w całym okresie (malejąco)
	Total          domain.Money
}

// ReportService - raport wydatków za wybrany okres. Miesiące, które już
// minęły, liczymy z historii płatności, a bieżący i przyszłe - z historii
// plus prognozy z aktywnych subskrypcji (kolejne terminy płatności).
type ReportService struct {
	subs       repository.SubscriptionRepository
	payments   repository.PaymentRepository
	users      repository.UserRepository
	categories repository.CategoryRepository
	converter  *CurrencyConverter
	clock      Clock
}

func NewReportService(subs repository.SubscriptionRepository, payments repository.PaymentRepository, users repository.UserRepository,
	categories repository.CategoryRepository, converter *CurrencyConverter, clock Clock) *ReportService {
	return &ReportService{subs: subs, payments: payments, users: users, categories: categories, converter: converter, clock: clock}
}

func monthStart(t time.Time) time.Time {
	return time.Date(t.Year(), t.Month(), 1, 0, 0, 0, 0, time.UTC)
}

// Report liczy raport dla miesięcy od from do to (włącznie). Płatności
// subskrypcji współdzielonych liczą się w wysokości udziału użytkownika
// (z opt.CoverOpen właściciel dolicza nieprzyjęte udziały).
func (s *ReportService) Report(ctx context.Context, userID string, opt AnalyticsOptions, from, to time.Time) (*PeriodReport, error) {
	from, to = monthStart(from), monthStart(to)
	if to.Before(from) {
		return nil, domain.NewValidationError("to", "range_reversed", "koniec okresu jest przed początkiem", nil)
	}
	n := (to.Year()-from.Year())*12 + int(to.Month()-from.Month()) + 1
	if n > MaxReportMonths {
		return nil, domain.NewValidationError("to", "range_too_long", "okres może mieć maksymalnie 24 miesiące", map[string]any{"months": MaxReportMonths})
	}
	u, err := s.users.GetByID(ctx, userID)
	if err != nil {
		return nil, err
	}
	base := u.BaseCurrency
	end := to.AddDate(0, 1, 0) // pierwszy dzień po okresie
	today := domain.DateOnly(s.clock.Now())

	subs, err := s.subs.ListByUser(ctx, userID)
	if err != nil {
		return nil, err
	}
	subCats := map[string][]string{}
	for _, sub := range subs {
		subCats[sub.ID] = sub.CategoriesFor(userID)
	}
	perMonth := make([]int64, n)
	perCat := map[string]int64{}
	perSub := map[string]*SubscriptionCost{}
	add := func(date time.Time, m domain.Money, cats []string, subID, subName string) error {
		if date.Before(from) || !date.Before(end) {
			return nil
		}
		conv, err := s.converter.Convert(ctx, m, base)
		if err != nil {
			return err
		}
		idx := (date.Year()-from.Year())*12 + int(date.Month()-from.Month())
		perMonth[idx] += conv.Minor
		splitByCategory(perCat, cats, conv.Minor)
		sc := perSub[subID]
		if sc == nil {
			sc = &SubscriptionCost{SubscriptionID: subID, Name: subName, Monthly: domain.Money{Currency: base}}
			perSub[subID] = sc
		}
		sc.Monthly.Minor += conv.Minor
		return nil
	}

	// 1) to, co już zapłacone - historia płatności
	payments, err := s.payments.ListByUser(ctx, userID, repository.PaymentQuery{From: from, To: end.AddDate(0, 0, -1)})
	if err != nil {
		return nil, err
	}
	for _, p := range payments {
		amount := p.Amount
		if opt.CoverOpen && p.Covered.Minor > 0 {
			amount = p.Covered
		}
		if err := add(p.Date, amount, subCats[p.SubscriptionID], p.SubscriptionID, p.SubscriptionName); err != nil {
			return nil, err
		}
	}
	// 2) prognoza - kolejne terminy aktywnych subskrypcji (od dziś do końca okresu)
	for _, sub := range subs {
		if !sub.IsActive() || !sub.CountsFor(userID) {
			continue
		}
		st, err := domain.StrategyFor(sub.Cycle)
		if err != nil {
			return nil, err
		}
		for d := sub.NextPaymentDate; d.Before(end); d = st.Next(d) {
			if d.Before(today) {
				continue // zaległe terminy rozliczy Worker - nie liczymy ich podwójnie
			}
			if err := add(d, sub.PriceFor(userID, opt.CoverOpen), sub.CategoriesFor(userID), sub.ID, sub.Name); err != nil {
				return nil, err
			}
		}
	}

	names := map[string]string{}
	cats, err := s.categories.List(ctx, userID)
	if err != nil {
		return nil, err
	}
	for _, c := range cats {
		names[c.ID] = c.NameIn(u.Language)
	}
	rep := &PeriodReport{From: from, To: to, BaseCurrency: base, Total: domain.Money{Currency: base}}
	current := monthStart(today)
	for i := 0; i < n; i++ {
		m := from.AddDate(0, i, 0)
		rep.Months = append(rep.Months, MonthTotal{Month: m, Total: domain.Money{Minor: perMonth[i], Currency: base}, Projected: !m.Before(current)})
		rep.Total.Minor += perMonth[i]
	}
	rep.ByCategory = categoryCosts(perCat, names, base)
	for _, sc := range perSub {
		rep.BySubscription = append(rep.BySubscription, *sc)
	}
	sort.Slice(rep.BySubscription, func(i, j int) bool {
		if rep.BySubscription[i].Monthly.Minor != rep.BySubscription[j].Monthly.Minor {
			return rep.BySubscription[i].Monthly.Minor > rep.BySubscription[j].Monthly.Minor
		}
		return rep.BySubscription[i].Name < rep.BySubscription[j].Name
	})
	return rep, nil
}
