package service

import (
	"context"
	"sort"
	"time"

	"github.com/ahevko/polsl-aei-io-katowice/backend/internal/domain"
	"github.com/ahevko/polsl-aei-io-katowice/backend/internal/repository"
)

// CategoryCost - koszt przypadający na kategorię.
type CategoryCost struct {
	CategoryID   string
	CategoryName string
	Monthly      domain.Money
}

// SubscriptionCost - koszt jednej subskrypcji w walucie bazowej.
type SubscriptionCost struct {
	SubscriptionID string
	Name           string
	Monthly        domain.Money
}

// Occurrence - pojedynczy termin płatności (kalendarz, nadchodzące płatności).
type Occurrence struct {
	Date         time.Time
	Subscription *domain.Subscription
	Converted    domain.Money
}

// CostSummary - wynik UC "Analizuj wydatki (statystyki i wykresy)".
type CostSummary struct {
	BaseCurrency        domain.Currency
	MonthlyTotal        domain.Money
	YearlyTotal         domain.Money
	ActiveSubscriptions int
	PausedSubscriptions int
	ByCategory          []CategoryCost
	TopSubscriptions    []SubscriptionCost // 5 najdroższych
	Budget              domain.Money       // 0 = brak budżetu
	Upcoming            []Occurrence       // najbliższe 30 dni
	Next30Days          domain.Money
}

// AnalyticsService - UC z diagramu "Analiza wydatków" (WF-03).
type AnalyticsService struct {
	subs       repository.SubscriptionRepository
	users      repository.UserRepository
	categories repository.CategoryRepository
	converter  *CurrencyConverter
	clock      Clock
}

func NewAnalyticsService(subs repository.SubscriptionRepository, users repository.UserRepository, categories repository.CategoryRepository,
	converter *CurrencyConverter, clock Clock) *AnalyticsService {
	return &AnalyticsService{subs: subs, users: users, categories: categories, converter: converter, clock: clock}
}

func (s *AnalyticsService) categoryNames(ctx context.Context, lang string) (map[string]string, error) {
	cats, err := s.categories.List(ctx)
	if err != nil {
		return nil, err
	}
	names := map[string]string{}
	for _, c := range cats {
		names[c.ID] = c.NameIn(lang)
	}
	return names, nil
}

// Summary - UC "Wylicz koszty miesięczne i roczne" + "Grupuj wydatki
// według kategorii" + "Przelicz kwoty na walutę użytkownika". Subskrypcja
// w kilku kategoriach dzieli koszt po równo, żeby suma po kategoriach
// równała się sumie całkowitej.
func (s *AnalyticsService) Summary(ctx context.Context, userID string) (*CostSummary, error) {
	u, err := s.users.GetByID(ctx, userID)
	if err != nil {
		return nil, err
	}
	subs, err := s.subs.ListByUser(ctx, userID)
	if err != nil {
		return nil, err
	}
	names, err := s.categoryNames(ctx, u.Language)
	if err != nil {
		return nil, err
	}
	base := u.BaseCurrency
	res := &CostSummary{
		BaseCurrency: base,
		MonthlyTotal: domain.Money{Currency: base},
		YearlyTotal:  domain.Money{Currency: base},
		Budget:       domain.Money{Minor: u.BudgetMinor, Currency: base},
		Next30Days:   domain.Money{Currency: base},
	}
	perCat := map[string]int64{}
	for _, sub := range subs {
		if !sub.IsActive() {
			res.PausedSubscriptions++
			continue
		}
		res.ActiveSubscriptions++
		monthly, err := sub.MonthlyCost()
		if err != nil {
			return nil, err
		}
		yearly, err := sub.YearlyCost()
		if err != nil {
			return nil, err
		}
		if monthly, err = s.converter.Convert(ctx, monthly, base); err != nil {
			return nil, err
		}
		if yearly, err = s.converter.Convert(ctx, yearly, base); err != nil {
			return nil, err
		}
		res.MonthlyTotal.Minor += monthly.Minor
		res.YearlyTotal.Minor += yearly.Minor
		res.TopSubscriptions = append(res.TopSubscriptions, SubscriptionCost{SubscriptionID: sub.ID, Name: sub.Name, Monthly: monthly})
		splitByCategory(perCat, sub.CategoryIDs, monthly.Minor)
	}
	res.ByCategory = categoryCosts(perCat, names, base)
	sort.SliceStable(res.TopSubscriptions, func(i, j int) bool {
		return res.TopSubscriptions[i].Monthly.Minor > res.TopSubscriptions[j].Monthly.Minor
	})
	if len(res.TopSubscriptions) > 5 {
		res.TopSubscriptions = res.TopSubscriptions[:5]
	}
	today := domain.DateOnly(s.clock.Now())
	if res.Upcoming, err = s.occurrences(ctx, subs, base, today, today.AddDate(0, 0, 30)); err != nil {
		return nil, err
	}
	for _, o := range res.Upcoming {
		res.Next30Days.Minor += o.Converted.Minor
	}
	return res, nil
}

// Upcoming - terminy płatności aktywnych subskrypcji w przedziale [from, to]
// (kalendarz płatności). Przedział może mieć najwyżej 3 miesiące.
func (s *AnalyticsService) Upcoming(ctx context.Context, userID string, from, to time.Time) ([]Occurrence, domain.Currency, error) {
	from, to = domain.DateOnly(from), domain.DateOnly(to)
	if to.Before(from) || to.After(from.AddDate(0, 3, 0)) {
		return nil, "", domain.NewValidationError("to", "range_invalid", "przedział może mieć najwyżej 3 miesiące", map[string]any{"months": 3})
	}
	u, err := s.users.GetByID(ctx, userID)
	if err != nil {
		return nil, "", err
	}
	subs, err := s.subs.ListByUser(ctx, userID)
	if err != nil {
		return nil, "", err
	}
	today := domain.DateOnly(s.clock.Now())
	if from.Before(today) {
		from = today // przeszłość pokazuje historia płatności
	}
	out, err := s.occurrences(ctx, subs, u.BaseCurrency, from, to)
	return out, u.BaseCurrency, err
}

func (s *AnalyticsService) occurrences(ctx context.Context, subs []*domain.Subscription, base domain.Currency, from, to time.Time) ([]Occurrence, error) {
	var out []Occurrence
	for _, sub := range subs {
		if !sub.IsActive() {
			continue
		}
		st, err := domain.StrategyFor(sub.Cycle)
		if err != nil {
			return nil, err
		}
		conv, err := s.converter.Convert(ctx, sub.Price, base)
		if err != nil {
			return nil, err
		}
		for d := sub.NextPaymentDate; !d.After(to); d = st.Next(d) {
			if !d.Before(from) {
				out = append(out, Occurrence{Date: d, Subscription: sub, Converted: conv})
			}
		}
	}
	sort.SliceStable(out, func(i, j int) bool {
		if !out[i].Date.Equal(out[j].Date) {
			return out[i].Date.Before(out[j].Date)
		}
		return out[i].Subscription.Name < out[j].Subscription.Name
	})
	return out, nil
}

// splitByCategory dzieli kwotę po równo między kategorie (reszta z dzielenia
// trafia do pierwszej, żeby suma się zgadzała).
func splitByCategory(perCat map[string]int64, cats []string, minor int64) {
	if len(cats) == 0 {
		cats = []string{domain.CategoryOther}
	}
	n := int64(len(cats))
	for i, c := range cats {
		part := minor / n
		if i == 0 {
			part += minor % n
		}
		perCat[c] += part
	}
}

func categoryCosts(perCat map[string]int64, names map[string]string, base domain.Currency) []CategoryCost {
	out := make([]CategoryCost, 0, len(perCat))
	for id, minor := range perCat {
		name := names[id]
		if name == "" {
			name = id
		}
		out = append(out, CategoryCost{CategoryID: id, CategoryName: name, Monthly: domain.Money{Minor: minor, Currency: base}})
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Monthly.Minor != out[j].Monthly.Minor {
			return out[i].Monthly.Minor > out[j].Monthly.Minor
		}
		return out[i].CategoryID < out[j].CategoryID
	})
	return out
}
