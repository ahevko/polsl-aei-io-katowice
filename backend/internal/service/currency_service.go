package service

import (
	"context"
	"errors"
	"math"
	"sort"
	"time"

	"github.com/ahevko/polsl-aei-io-katowice/backend/internal/currency"
	"github.com/ahevko/polsl-aei-io-katowice/backend/internal/domain"
	"github.com/ahevko/polsl-aei-io-katowice/backend/internal/repository"
)

// CurrencyConverter - UC "Przelicz kwoty na walutę użytkownika".
// Korzysta z dowolnego RateProvider (w praktyce: CachedRateProvider).
type CurrencyConverter struct {
	rates currency.RateProvider
}

func NewCurrencyConverter(rates currency.RateProvider) *CurrencyConverter {
	return &CurrencyConverter{rates: rates}
}

// Convert przelicza kwotę na walutę docelową (przez PLN jako walutę pośrednią).
func (c *CurrencyConverter) Convert(ctx context.Context, m domain.Money, to domain.Currency) (domain.Money, error) {
	if m.Currency == to {
		return m, nil
	}
	t, err := c.rates.CurrentRates(ctx)
	if err != nil {
		return domain.Money{}, err
	}
	from, err := t.PLNPer(m.Currency)
	if err != nil {
		return domain.Money{}, err
	}
	target, err := t.PLNPer(to)
	if err != nil {
		return domain.Money{}, err
	}
	return domain.Money{Minor: int64(math.Round(float64(m.Minor) * from / target)), Currency: to}, nil
}

// cacheInvalidator - pośrednik buforujący, który trzeba wyczyścić po zmianie kursów.
type cacheInvalidator interface{ Invalidate() }

// RatesUpdate - wynik aktualizacji kursów z zewnętrznego API.
type RatesUpdate struct {
	Source    string
	Effective time.Time
	Updated   []domain.Currency
	Missing   []domain.Currency // waluty ze słownika, których API nie podało
}

// CurrencyService - słownik walut (diagram "Administracja systemem":
// Zarządzaj słownikiem walut, extend: Aktualizuj kursy walut).
type CurrencyService struct {
	repo    repository.CurrencyRepository
	cache   cacheInvalidator
	fetcher currency.RateFetcher // nil = tylko kursy ręczne
	events  *EventLog
	clock   Clock
}

func NewCurrencyService(repo repository.CurrencyRepository, cache cacheInvalidator, fetcher currency.RateFetcher, events *EventLog, clock Clock) *CurrencyService {
	return &CurrencyService{repo: repo, cache: cache, fetcher: fetcher, events: events, clock: clock}
}

// EnsureDefaults zasila słownik walutami PLN, EUR, USD (pierwsze uruchomienie).
func (s *CurrencyService) EnsureDefaults(ctx context.Context) error {
	for _, c := range domain.DefaultCurrencyRates(s.clock.Now()) {
		if _, err := s.repo.Get(ctx, c.Code); errors.Is(err, domain.ErrNotFound) {
			if err := s.repo.Add(ctx, c); err != nil {
				return err
			}
		} else if err != nil {
			return err
		}
	}
	return nil
}

// List zwraca cały słownik (panel administratora).
func (s *CurrencyService) List(ctx context.Context) ([]domain.CurrencyRate, error) {
	return s.repo.List(ctx)
}

// Active zwraca waluty dostępne dla użytkowników.
func (s *CurrencyService) Active(ctx context.Context) ([]domain.CurrencyRate, error) {
	all, err := s.repo.List(ctx)
	if err != nil {
		return nil, err
	}
	out := all[:0]
	for _, c := range all {
		if c.Active {
			out = append(out, c)
		}
	}
	// PLN na początku, reszta alfabetycznie
	sort.SliceStable(out, func(i, j int) bool { return out[i].Code == domain.RateBase && out[j].Code != domain.RateBase })
	return out, nil
}

// RequireAvailable - waluta musi istnieć w słowniku; dla nowych danych
// (allowInactive=false) musi być też aktywna.
func (s *CurrencyService) RequireAvailable(ctx context.Context, code domain.Currency, allowInactive bool) error {
	c, err := s.repo.Get(ctx, code)
	if errors.Is(err, domain.ErrNotFound) || (err == nil && !c.Active && !allowInactive) {
		return domain.NewValidationError("currency", "currency_unavailable", "waluta jest niedostępna", map[string]any{"code": string(code)})
	}
	return err
}

// Add - administrator dodaje walutę z kursem.
func (s *CurrencyService) Add(ctx context.Context, actor, code string, rate float64) (*domain.CurrencyRate, error) {
	c, err := domain.NewCurrencyRate(code, rate, s.clock.Now())
	if err != nil {
		return nil, err
	}
	if err := s.repo.Add(ctx, *c); err != nil {
		if errors.Is(err, domain.ErrConflict) {
			return nil, domain.NewConflict("currency_exists", "waluta już jest w słowniku")
		}
		return nil, err
	}
	s.changed(ctx, actor, "dodano walutę %s (kurs %.4f)", c.Code, c.RatePLN)
	return c, nil
}

// Update - zmiana kursu (rate > 0) i/lub dostępności waluty.
func (s *CurrencyService) Update(ctx context.Context, actor string, code domain.Currency, rate *float64, active *bool) (*domain.CurrencyRate, error) {
	c, err := s.repo.Get(ctx, code)
	if err != nil {
		return nil, err
	}
	if rate != nil {
		if err := c.SetRate(*rate, domain.RateSourceManual, s.clock.Now()); err != nil {
			return nil, err
		}
	}
	if active != nil {
		if err := c.SetActive(*active); err != nil {
			return nil, err
		}
	}
	if err := s.repo.Update(ctx, c); err != nil {
		return nil, err
	}
	s.changed(ctx, actor, "zmieniono walutę %s: kurs %.4f, aktywna=%v", c.Code, c.RatePLN, c.Active)
	return &c, nil
}

// CanRefresh - czy skonfigurowano zewnętrzne API kursów.
func (s *CurrencyService) CanRefresh() bool { return s.fetcher != nil }

// SourceName - nazwa źródła kursów (panel administratora).
func (s *CurrencyService) SourceName() string {
	if s.fetcher == nil {
		return ""
	}
	return s.fetcher.Name()
}

// Refresh - UC "Aktualizuj kursy walut": pobiera kursy z zewnętrznego API
// i aktualizuje waluty ze słownika. Przy awarii API zostają dotychczasowe
// kursy (referencyjne lub ostatnio pobrane).
func (s *CurrencyService) Refresh(ctx context.Context, actor string) (*RatesUpdate, error) {
	if s.fetcher == nil {
		return nil, domain.NewValidationError("source", "rates_api_disabled", "zewnętrzne API kursów jest wyłączone", nil)
	}
	q, err := s.fetcher.Fetch(ctx)
	if err != nil {
		s.events.Warn(ctx, EventRatesFailed, actor, "nie udało się pobrać kursów (%s): %v", s.fetcher.Name(), err)
		return nil, domain.NewValidationError("source", "rates_api_failed", "nie udało się pobrać kursów z API", map[string]any{"source": s.fetcher.Name()})
	}
	all, err := s.repo.List(ctx)
	if err != nil {
		return nil, err
	}
	res := &RatesUpdate{Source: q.Source, Effective: q.Effective}
	now := s.clock.Now()
	for _, c := range all {
		if c.Code == domain.RateBase {
			continue
		}
		rate, ok := q.Rates[c.Code]
		if !ok {
			res.Missing = append(res.Missing, c.Code)
			continue
		}
		if err := c.SetRate(rate, domain.RateSourceAPI, now); err != nil {
			res.Missing = append(res.Missing, c.Code)
			continue
		}
		if err := s.repo.Update(ctx, c); err != nil {
			return nil, err
		}
		res.Updated = append(res.Updated, c.Code)
	}
	if s.cache != nil {
		s.cache.Invalidate()
	}
	s.events.Info(ctx, EventRatesUpdated, actor, "zaktualizowano kursy (%s): %d walut", q.Source, len(res.Updated))
	return res, nil
}

// LastUpdate - najnowsza data aktualizacji kursów (panel administratora).
func (s *CurrencyService) LastUpdate(ctx context.Context) (time.Time, error) {
	all, err := s.repo.List(ctx)
	if err != nil {
		return time.Time{}, err
	}
	var last time.Time
	for _, c := range all {
		if c.Code != domain.RateBase && c.UpdatedAt.After(last) {
			last = c.UpdatedAt
		}
	}
	return last, nil
}

func (s *CurrencyService) changed(ctx context.Context, actor, format string, args ...any) {
	if s.cache != nil {
		s.cache.Invalidate()
	}
	s.events.Info(ctx, EventAdminAction, actor, format, args...)
}
