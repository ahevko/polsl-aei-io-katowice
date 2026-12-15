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
// Amount to kwota przypadająca na użytkownika (udział w subskrypcji
// współdzielonej), Categories - jego kategorie.
type Occurrence struct {
	Date         time.Time
	Subscription *domain.Subscription
	Amount       domain.Money
	Converted    domain.Money
	Categories   []string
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
	// Subskrypcje współdzielone: miesięczny koszt udziałów jeszcze
	// nieprzyjętych lub odrzuconych w subskrypcjach użytkownika (przełącznik
	// "pokrywam resztę") i liczba zaproszeń czekających na jego odpowiedź.
	OpenShares         domain.Money
	PendingInvitations int
	CoverOpen          bool
}

// AnalyticsOptions - sposób liczenia kosztów subskrypcji współdzielonych.
type AnalyticsOptions struct {
	// CoverOpen - właściciel liczy jako swoje udziały, których uczestnicy
	// jeszcze nie zaakceptowali albo odrzucili.
	CoverOpen bool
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

func (s *AnalyticsService) categoryNames(ctx context.Context, userID, lang string) (map[string]string, error) {
	cats, err := s.categories.List(ctx, userID)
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
// równała się sumie całkowitej. Subskrypcja współdzielona liczy się
// w wysokości udziału użytkownika.
func (s *AnalyticsService) Summary(ctx context.Context, userID string, opt AnalyticsOptions) (*CostSummary, error) {
	u, err := s.users.GetByID(ctx, userID)
	if err != nil {
		return nil, err
	}
	subs, err := s.subs.ListByUser(ctx, userID)
	if err != nil {
		return nil, err
	}
	names, err := s.categoryNames(ctx, userID, u.Language)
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
		OpenShares:   domain.Money{Currency: base},
		CoverOpen:    opt.CoverOpen,
	}
	perCat := map[string]int64{}
	var counted []*domain.Subscription
	for _, sub := range subs {
		if m := sub.Member(userID); m != nil && sub.UserID != userID && m.Status == domain.MemberPending {
			res.PendingInvitations++
		}
		if !sub.CountsFor(userID) {
			continue
		}
		counted = append(counted, sub)
		if !sub.IsActive() {
			res.PausedSubscriptions++
			continue
		}
		res.ActiveSubscriptions++
		if sub.UserID == userID && sub.OpenShareBP() > 0 {
			full, err := sub.MonthlyCost()
			if err != nil {
				return nil, err
			}
			open, err := s.converter.Convert(ctx, full.MulRatio(int64(sub.OpenShareBP()), domain.FullShare), base)
			if err != nil {
				return nil, err
			}
			res.OpenShares.Minor += open.Minor
		}
		monthly, err := sub.MonthlyCostFor(userID, opt.CoverOpen)
		if err != nil {
			return nil, err
		}
		yearly, err := sub.YearlyCostFor(userID, opt.CoverOpen)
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
		splitByCategory(perCat, sub.CategoriesFor(userID), monthly.Minor)
	}
	res.ByCategory = categoryCosts(perCat, names, base)
	sort.SliceStable(res.TopSubscriptions, func(i, j int) bool {
		return res.TopSubscriptions[i].Monthly.Minor > res.TopSubscriptions[j].Monthly.Minor
	})
	if len(res.TopSubscriptions) > 5 {
		res.TopSubscriptions = res.TopSubscriptions[:5]
	}
	today := domain.DateOnly(s.clock.Now())
	if res.Upcoming, err = s.occurrences(ctx, userID, opt, counted, base, today, today.AddDate(0, 0, 30)); err != nil {
		return nil, err
	}
	for _, o := range res.Upcoming {
		res.Next30Days.Minor += o.Converted.Minor
	}
	return res, nil
}

// Upcoming - terminy płatności aktywnych subskrypcji w przedziale [from, to]
// (kalendarz płatności). Przedział może mieć najwyżej 3 miesiące.
func (s *AnalyticsService) Upcoming(ctx context.Context, userID string, opt AnalyticsOptions, from, to time.Time) ([]Occurrence, domain.Currency, error) {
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
	out, err := s.occurrences(ctx, userID, opt, subs, u.BaseCurrency, from, to)
	return out, u.BaseCurrency, err
}

func (s *AnalyticsService) occurrences(ctx context.Context, userID string, opt AnalyticsOptions, subs []*domain.Subscription,
	base domain.Currency, from, to time.Time) ([]Occurrence, error) {
	var out []Occurrence
	for _, sub := range subs {
		if !sub.IsActive() || !sub.CountsFor(userID) {
			continue
		}
		st, err := domain.StrategyFor(sub.Cycle)
		if err != nil {
			return nil, err
		}
		amount := sub.PriceFor(userID, opt.CoverOpen)
		conv, err := s.converter.Convert(ctx, amount, base)
		if err != nil {
			return nil, err
		}
		for d := sub.NextPaymentDate; !d.After(to); d = st.Next(d) {
			if !d.Before(from) {
				out = append(out, Occurrence{Date: d, Subscription: sub, Amount: amount, Converted: conv, Categories: sub.CategoriesFor(userID)})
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
