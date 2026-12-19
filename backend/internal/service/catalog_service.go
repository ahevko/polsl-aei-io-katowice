package service

import (
	"context"
	"errors"
	"sort"
	"time"

	"github.com/ahevko/polsl-aei-io-katowice/backend/internal/domain"
	"github.com/ahevko/polsl-aei-io-katowice/backend/internal/pricing"
	"github.com/ahevko/polsl-aei-io-katowice/backend/internal/repository"
)

// ReferenceSource - bufor cen referencyjnych (pricing.Cached).
type ReferenceSource interface {
	Get(ctx context.Context, refresh bool) (*pricing.Snapshot, error)
}

// CatalogService - UC "Wybierz subskrypcję z katalogu" (użytkownik) oraz
// "Zarządzaj katalogiem usług" (administrator, rozszerzenie słowników
// systemowych). Ceny katalogu ustala administrator; ceny z Pricing API
// pokazujemy obok jako referencję.
type CatalogService struct {
	repo       repository.CatalogRepository
	categories repository.CategoryRepository
	ref        ReferenceSource
	events     *EventLog
	clock      Clock
}

func NewCatalogService(repo repository.CatalogRepository, categories repository.CategoryRepository, ref ReferenceSource,
	events *EventLog, clock Clock) *CatalogService {
	return &CatalogService{repo: repo, categories: categories, ref: ref, events: events, clock: clock}
}

// EnsureSeed zasila pusty katalog popularnymi usługami (start systemu).
func (s *CatalogService) EnsureSeed(ctx context.Context) error {
	n, err := s.repo.Count(ctx)
	if err != nil || n > 0 {
		return err
	}
	now := s.clock.Now()
	for _, e := range catalogSeed {
		entry := &domain.CatalogEntry{ID: e.id, Name: e.name, Website: e.website, CategoryID: e.category, Active: true, UpdatedAt: now}
		for _, p := range e.plans {
			plan := domain.CatalogPlan{ID: p.id, Name: p.name, Cycle: p.cycle, ExternalRef: e.id + "/" + p.id}
			for cur, minor := range map[domain.Currency]int64{domain.PLN: p.pln, domain.EUR: p.eur, domain.USD: p.usd} {
				if minor > 0 {
					_ = plan.SetPrice(cur, minor, now)
				}
			}
			entry.Plans = append(entry.Plans, plan)
		}
		if err := entry.Validate(); err != nil {
			return err
		}
		if err := s.repo.Save(ctx, entry); err != nil {
			return err
		}
	}
	return nil
}

// List - aktywne usługi dla formularza subskrypcji.
func (s *CatalogService) List(ctx context.Context) ([]*domain.CatalogEntry, error) {
	return s.repo.List(ctx, true)
}

// ListAll - cały katalog (panel administratora).
func (s *CatalogService) ListAll(ctx context.Context) ([]*domain.CatalogEntry, error) {
	return s.repo.List(ctx, false)
}

// CatalogInput - dane usługi z panelu administratora.
type CatalogInput struct {
	ID         string // "" = nowa usługa (identyfikator z nazwy)
	Name       string
	Website    string
	CategoryID string
	Color      string
	Active     bool
	Plans      []CatalogPlanInput
}

// CatalogPlanInput - plan z cenami w walutach (0 = brak ceny).
type CatalogPlanInput struct {
	ID          string
	Name        string
	Cycle       string
	ExternalRef string
	Prices      map[domain.Currency]float64
}

// Save dodaje lub zmienia usługę w katalogu.
func (s *CatalogService) Save(ctx context.Context, actor string, in CatalogInput) (*domain.CatalogEntry, error) {
	now := s.clock.Now()
	isNew := in.ID == ""
	e := &domain.CatalogEntry{ID: in.ID, Name: in.Name, Website: in.Website, CategoryID: in.CategoryID, Color: in.Color,
		Active: in.Active, UpdatedAt: now}
	var old *domain.CatalogEntry
	if isNew {
		e.ID = domain.SlugFromName(in.Name)
		if _, err := s.repo.Get(ctx, e.ID); err == nil {
			return nil, domain.NewConflict("catalog_exists", "usługa o tej nazwie już jest w katalogu")
		}
	} else {
		var err error
		if old, err = s.repo.Get(ctx, in.ID); err != nil {
			return nil, err
		}
	}
	if e.CategoryID != "" {
		c, err := s.categories.Get(ctx, e.CategoryID)
		if err != nil || c.IsCustom() {
			return nil, domain.NewValidationError("categoryId", "category_unknown", "nieznana kategoria", nil)
		}
	}
	for i, p := range in.Plans {
		cycle, err := domain.ParseBillingCycle(p.Cycle)
		if err != nil {
			return nil, domain.NewValidationError("plans."+itoa(i)+".cycle", "cycle_invalid", "niepoprawny cykl", nil)
		}
		plan := domain.CatalogPlan{ID: p.ID, Name: p.Name, Cycle: cycle, ExternalRef: p.ExternalRef}
		for cur, amount := range p.Prices {
			m, err := domain.NewMoney(amount, cur)
			if err != nil {
				return nil, err
			}
			// data ceny zmienia się tylko, gdy zmieniła się kwota
			at := now
			if old != nil {
				if prev := findPlan(old, p.ID); prev != nil {
					if pm, ok := prev.Price(cur); ok && pm.Minor == m.Minor {
						at = priceDate(prev, cur)
					}
				}
			}
			if err := plan.SetPrice(cur, m.Minor, at); err != nil {
				return nil, err
			}
		}
		e.Plans = append(e.Plans, plan)
	}
	if err := e.Validate(); err != nil {
		return nil, err
	}
	if err := s.repo.Save(ctx, e); err != nil {
		return nil, err
	}
	s.events.Info(ctx, EventAdminAction, actor, "zapisano usługę %q w katalogu", e.Name)
	return e, nil
}

// Delete usuwa usługę z katalogu (subskrypcje użytkowników zostają).
func (s *CatalogService) Delete(ctx context.Context, actor, id string) error {
	if err := s.repo.Delete(ctx, id); err != nil {
		return err
	}
	s.events.Info(ctx, EventAdminAction, actor, "usunięto usługę %s z katalogu", id)
	return nil
}

// RefPrice - cena referencyjna planu w jednej walucie.
type RefPrice struct {
	Amount     domain.Money
	VerifiedAt time.Time
	Origin     string
	SourceURL  string
}

// PriceComparison - cena katalogowa obok referencyjnej.
type PriceComparison struct {
	EntryID, PlanID string
	Currency        domain.Currency
	Catalog         *domain.Money
	Reference       *RefPrice
}

// NewService - usługa z Pricing API, której nie ma jeszcze w katalogu.
type NewService struct {
	ID, Name string
	Plans    int
}

// ReferenceView - porównanie katalogu z cenami referencyjnymi.
type ReferenceView struct {
	FetchedAt   time.Time
	Prices      []PriceComparison
	NewServices []NewService
}

// Reference - UC "Porównaj ceny z danymi referencyjnymi".
func (s *CatalogService) Reference(ctx context.Context, refresh bool) (*ReferenceView, error) {
	snap, err := s.snapshot(ctx, refresh)
	if err != nil {
		return nil, err
	}
	entries, err := s.repo.List(ctx, false)
	if err != nil {
		return nil, err
	}
	view := &ReferenceView{FetchedAt: snap.FetchedAt}
	known := map[string]bool{}
	for _, e := range entries {
		known[e.ID] = true
		for _, p := range e.Plans {
			svc, ref := snap.Plan(p.ExternalRef)
			if svc != nil {
				known[svc.ID] = true
			}
			for _, cur := range []domain.Currency{domain.PLN, domain.EUR, domain.USD} {
				pc := PriceComparison{EntryID: e.ID, PlanID: p.ID, Currency: cur}
				if m, ok := p.Price(cur); ok {
					pc.Catalog = &m
				}
				if ref != nil {
					for _, rp := range ref.Prices {
						if rp.Amount.Currency == cur {
							pc.Reference = &RefPrice{Amount: rp.Amount, VerifiedAt: rp.VerifiedAt, Origin: rp.Origin, SourceURL: rp.SourceURL}
						}
					}
				}
				if pc.Catalog != nil || pc.Reference != nil {
					view.Prices = append(view.Prices, pc)
				}
			}
		}
	}
	for _, svc := range snap.Services {
		if !known[svc.ID] {
			view.NewServices = append(view.NewServices, NewService{ID: svc.ID, Name: svc.Name, Plans: len(svc.Plans)})
		}
	}
	sort.Slice(view.NewServices, func(i, j int) bool { return view.NewServices[i].Name < view.NewServices[j].Name })
	return view, nil
}

// AcceptReference - administrator przyjmuje cenę referencyjną jako cenę
// katalogową (dla jednej waluty planu albo dla wszystkich, gdy cur = "").
func (s *CatalogService) AcceptReference(ctx context.Context, actor, entryID, planID string, cur domain.Currency) (*domain.CatalogEntry, error) {
	snap, err := s.snapshot(ctx, false)
	if err != nil {
		return nil, err
	}
	e, err := s.repo.Get(ctx, entryID)
	if err != nil {
		return nil, err
	}
	plan := findPlan(e, planID)
	if plan == nil {
		return nil, domain.ErrNotFound
	}
	_, ref := snap.Plan(plan.ExternalRef)
	if ref == nil {
		return nil, domain.NewValidationError("planId", "reference_missing", "brak ceny referencyjnej dla tego planu", nil)
	}
	now, changed := s.clock.Now(), 0
	for _, rp := range ref.Prices {
		if cur != "" && rp.Amount.Currency != cur {
			continue
		}
		if err := plan.SetPrice(rp.Amount.Currency, rp.Amount.Minor, now); err != nil {
			return nil, err
		}
		changed++
	}
	if changed == 0 {
		return nil, domain.NewValidationError("currency", "reference_missing", "brak ceny referencyjnej w tej walucie", nil)
	}
	e.UpdatedAt = now
	if err := s.repo.Save(ctx, e); err != nil {
		return nil, err
	}
	s.events.Info(ctx, EventAdminAction, actor, "przyjęto ceny referencyjne: %s/%s %s", entryID, planID, cur)
	return e, nil
}

// ImportReference dodaje do katalogu usługę z Pricing API (jako ukrytą -
// administrator sprawdza ją i dopiero potem włącza).
func (s *CatalogService) ImportReference(ctx context.Context, actor, serviceID string) (*domain.CatalogEntry, error) {
	snap, err := s.snapshot(ctx, false)
	if err != nil {
		return nil, err
	}
	for _, svc := range snap.Services {
		if svc.ID != serviceID {
			continue
		}
		if _, err := s.repo.Get(ctx, domain.SlugFromName(svc.ID)); err == nil {
			return nil, domain.NewConflict("catalog_exists", "ta usługa już jest w katalogu")
		}
		now := s.clock.Now()
		e := &domain.CatalogEntry{ID: domain.SlugFromName(svc.ID), Name: svc.Name, Website: svc.Website, UpdatedAt: now}
		if c, err := s.categories.Get(ctx, svc.Category); err == nil && !c.IsCustom() {
			e.CategoryID = c.ID
		}
		for _, p := range svc.Plans {
			plan := domain.CatalogPlan{ID: domain.SlugFromName(p.ID), Name: p.Name, Cycle: p.Cycle, ExternalRef: svc.ID + "/" + p.ID}
			for _, rp := range p.Prices {
				_ = plan.SetPrice(rp.Amount.Currency, rp.Amount.Minor, now)
			}
			e.Plans = append(e.Plans, plan)
		}
		if err := e.Validate(); err != nil {
			return nil, err
		}
		if err := s.repo.Save(ctx, e); err != nil {
			return nil, err
		}
		s.events.Info(ctx, EventAdminAction, actor, "dodano do katalogu usługę %q z danych referencyjnych", e.Name)
		return e, nil
	}
	return nil, domain.ErrNotFound
}

func (s *CatalogService) snapshot(ctx context.Context, refresh bool) (*pricing.Snapshot, error) {
	if s.ref == nil {
		return nil, pricing.ErrNotConfigured
	}
	snap, err := s.ref.Get(ctx, refresh)
	if errors.Is(err, pricing.ErrNotConfigured) {
		return nil, err
	}
	if err != nil {
		s.events.Warn(ctx, EventAdminAction, "", "nie udało się pobrać cen referencyjnych: %v", err)
		return nil, ErrReferenceUnavailable
	}
	return snap, nil
}

// ErrReferenceUnavailable - Pricing API nie odpowiada.
var ErrReferenceUnavailable = errors.New("źródło cen referencyjnych jest niedostępne")

func findPlan(e *domain.CatalogEntry, id string) *domain.CatalogPlan {
	for i := range e.Plans {
		if e.Plans[i].ID == id {
			return &e.Plans[i]
		}
	}
	return nil
}

func priceDate(p *domain.CatalogPlan, cur domain.Currency) time.Time {
	for _, pr := range p.Prices {
		if pr.Amount.Currency == cur {
			return pr.UpdatedAt
		}
	}
	return time.Time{}
}

func itoa(i int) string {
	if i < 10 {
		return string(rune('0' + i))
	}
	return itoa(i/10) + string(rune('0'+i%10))
}
