package service

import (
	"context"
	"sort"
	"strings"

	"github.com/ahevko/polsl-aei-io-katowice/backend/internal/domain"
	"github.com/ahevko/polsl-aei-io-katowice/backend/internal/repository"
)

// Pola sortowania listy subskrypcji.
const (
	SortByNextPayment = "next"
	SortByName        = "name"
	SortByCost        = "cost"
)

// SubscriptionFilter - kryteria UC "Filtruj i sortuj subskrypcje".
type SubscriptionFilter struct {
	Query      string // fragment nazwy (bez rozróżniania wielkości liter)
	CategoryID string
	Status     domain.SubscriptionStatus // "" = wszystkie
	Cycle      domain.BillingCycle       // "" = wszystkie
	SortBy     string
	Desc       bool
}

// ParseSubscriptionFilter waliduje parametry z zapytania HTTP.
func ParseSubscriptionFilter(query, category, status, cycle, sortBy, order string) (SubscriptionFilter, error) {
	f := SubscriptionFilter{Query: strings.TrimSpace(query), CategoryID: strings.TrimSpace(category), SortBy: SortByNextPayment}
	if len([]rune(f.Query)) > 100 {
		return f, domain.NewValidationError("q", "too_long", "zbyt długie zapytanie", map[string]any{"max": 100})
	}
	if cycle != "" {
		c, err := domain.ParseBillingCycle(cycle)
		if err != nil {
			return f, err
		}
		f.Cycle = c
	}
	switch strings.ToUpper(status) {
	case "":
	case string(domain.StatusActive), string(domain.StatusPaused):
		f.Status = domain.SubscriptionStatus(strings.ToUpper(status))
	default:
		return f, domain.NewValidationError("status", "status_invalid", "dozwolone: ACTIVE, PAUSED", nil)
	}
	switch sortBy {
	case "":
	case SortByNextPayment, SortByName, SortByCost:
		f.SortBy = sortBy
	default:
		return f, domain.NewValidationError("sort", "sort_invalid", "dozwolone: next, name, cost", nil)
	}
	switch order {
	case "", "asc":
	case "desc":
		f.Desc = true
	default:
		return f, domain.NewValidationError("order", "order_invalid", "dozwolone: asc, desc", nil)
	}
	return f, nil
}

// SubscriptionSearchService - filtrowanie i sortowanie listy subskrypcji.
// Sortowanie po koszcie porównuje koszt miesięczny przeliczony na PLN,
// żeby subskrypcje w różnych walutach dało się sensownie porównać.
type SubscriptionSearchService struct {
	subs      repository.SubscriptionRepository
	converter *CurrencyConverter
}

func NewSubscriptionSearchService(subs repository.SubscriptionRepository, converter *CurrencyConverter) *SubscriptionSearchService {
	return &SubscriptionSearchService{subs: subs, converter: converter}
}

// Search zwraca subskrypcje użytkownika spełniające filtr, w zadanej kolejności.
func (s *SubscriptionSearchService) Search(ctx context.Context, userID string, f SubscriptionFilter) ([]*domain.Subscription, error) {
	all, err := s.subs.ListByUser(ctx, userID)
	if err != nil {
		return nil, err
	}
	q := strings.ToLower(f.Query)
	out := make([]*domain.Subscription, 0, len(all))
	for _, sub := range all {
		if q != "" && !strings.Contains(strings.ToLower(sub.Name), q) {
			continue
		}
		if f.Status != "" && sub.Status != f.Status {
			continue
		}
		if f.CategoryID != "" && !hasCategory(sub.CategoriesFor(userID), f.CategoryID) {
			continue
		}
		if f.Cycle != "" && sub.Cycle != f.Cycle {
			continue
		}
		out = append(out, sub)
	}

	cost := map[string]int64{}
	if f.SortBy == SortByCost {
		for _, sub := range out {
			m, err := sub.MonthlyCostFor(userID, false)
			if err != nil {
				return nil, err
			}
			pln, err := s.converter.Convert(ctx, m, domain.PLN)
			if err != nil {
				return nil, err
			}
			cost[sub.ID] = pln.Minor
		}
	}
	less := func(a, b *domain.Subscription) bool {
		switch f.SortBy {
		case SortByName:
			return strings.ToLower(a.Name) < strings.ToLower(b.Name)
		case SortByCost:
			return cost[a.ID] < cost[b.ID]
		default:
			return a.NextPaymentDate.Before(b.NextPaymentDate)
		}
	}
	sort.SliceStable(out, func(i, j int) bool {
		if f.Desc {
			return less(out[j], out[i])
		}
		return less(out[i], out[j])
	})
	return out, nil
}

func hasCategory(cats []string, id string) bool {
	for _, c := range cats {
		if c == id {
			return true
		}
	}
	return false
}
