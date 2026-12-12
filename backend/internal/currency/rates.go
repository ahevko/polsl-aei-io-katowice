// Package currency - kursy walut: słownik walut zapisany w bazie, pośrednik
// buforujący (cache) oraz klienci zewnętrznych źródeł kursów (API NBP
// i symulator API używany w testach i trybie offline).
package currency

import (
	"context"
	"fmt"
	"sync"
	"time"

	"github.com/ahevko/polsl-aei-io-katowice/backend/internal/domain"
	"github.com/ahevko/polsl-aei-io-katowice/backend/internal/repository"
)

// RateTable - tabela kursów: ile PLN kosztuje 1 jednostka danej waluty.
type RateTable struct {
	Rates     map[domain.Currency]float64 `json:"rates"`
	FetchedAt time.Time                   `json:"fetchedAt"`
}

// PLNPer zwraca kurs waluty względem PLN.
func (t RateTable) PLNPer(c domain.Currency) (float64, error) {
	r, ok := t.Rates[c]
	if !ok || r <= 0 {
		return 0, fmt.Errorf("brak kursu dla %s", c)
	}
	return r, nil
}

// RateProvider - kontrakt dostawcy kursów walut używanego do przeliczeń.
type RateProvider interface {
	CurrentRates(ctx context.Context) (RateTable, error)
}

// DictionaryProvider - kursy ze słownika walut w bazie danych (aktualizowane
// przez administratora albo automatycznie z API). Do przeliczeń używamy
// wszystkich walut, także wyłączonych - stare subskrypcje dalej działają.
type DictionaryProvider struct {
	repo repository.CurrencyRepository
}

func NewDictionaryProvider(repo repository.CurrencyRepository) *DictionaryProvider {
	return &DictionaryProvider{repo: repo}
}

func (p *DictionaryProvider) CurrentRates(ctx context.Context) (RateTable, error) {
	list, err := p.repo.List(ctx)
	if err != nil {
		return RateTable{}, err
	}
	t := RateTable{Rates: make(map[domain.Currency]float64, len(list)), FetchedAt: time.Now()}
	for _, c := range list {
		t.Rates[c.Code] = c.RatePLN
	}
	return t, nil
}

// CachedRateProvider - wzorzec PEŁNOMOCNIK (Proxy) / DEKORATOR:
// ten sam interfejs co RateProvider, ale wynik jest buforowany przez ttl,
// co ogranicza liczbę zapytań do bazy przy każdym przeliczeniu kwoty
// (WSS: buforowanie kursów walut).
type CachedRateProvider struct {
	inner   RateProvider
	ttl     time.Duration
	now     func() time.Time
	mu      sync.Mutex
	cached  *RateTable
	expires time.Time
}

// NewCachedRateProvider opakowuje dowolnego dostawcę kursów.
func NewCachedRateProvider(inner RateProvider, ttl time.Duration) *CachedRateProvider {
	return &CachedRateProvider{inner: inner, ttl: ttl, now: time.Now}
}

func (p *CachedRateProvider) CurrentRates(ctx context.Context) (RateTable, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.cached != nil && p.now().Before(p.expires) {
		return *p.cached, nil // trafienie w cache
	}
	t, err := p.inner.CurrentRates(ctx)
	if err != nil {
		if p.cached != nil { // degradacja: lepiej stare kursy niż brak
			return *p.cached, nil
		}
		return RateTable{}, err
	}
	p.cached = &t
	p.expires = p.now().Add(p.ttl)
	return t, nil
}

// Invalidate czyści bufor (po zmianie kursów przez administratora lub Workera).
func (p *CachedRateProvider) Invalidate() {
	p.mu.Lock()
	p.cached = nil
	p.mu.Unlock()
}

// --- zewnętrzne źródła kursów -----------------------------------------------------

// Quotes - kursy pobrane z zewnętrznego źródła (kod -> PLN za 1 jednostkę).
type Quotes struct {
	Rates     map[domain.Currency]float64
	Source    string
	Effective time.Time // dzień, którego dotyczy tabela kursów
}

// RateFetcher - zewnętrzne API kursów walut (UC "Aktualizuj kursy walut").
type RateFetcher interface {
	Name() string
	Fetch(ctx context.Context) (Quotes, error)
}

// ExchangeAPISimulator - SYMULATOR zewnętrznego API kursów walut
// (WSS: "ustalone kursy referencyjne dla celów symulacyjnych"). Przydaje się
// w testach i gdy serwer nie ma dostępu do Internetu.
type ExchangeAPISimulator struct {
	Reference map[domain.Currency]float64
}

// NewExchangeAPISimulator tworzy symulator z kursami referencyjnymi.
func NewExchangeAPISimulator() *ExchangeAPISimulator {
	return &ExchangeAPISimulator{Reference: map[domain.Currency]float64{
		domain.EUR: 4.25, domain.USD: 3.70, "GBP": 4.95, "CHF": 4.55, "CZK": 0.17, "JPY": 0.025, "NOK": 0.36, "SEK": 0.37, "DKK": 0.57,
	}}
}

func (s *ExchangeAPISimulator) Name() string { return "symulator" }

func (s *ExchangeAPISimulator) Fetch(ctx context.Context) (Quotes, error) {
	if err := ctx.Err(); err != nil {
		return Quotes{}, err
	}
	rates := make(map[domain.Currency]float64, len(s.Reference))
	for k, v := range s.Reference {
		rates[k] = v
	}
	return Quotes{Rates: rates, Source: "symulator API", Effective: time.Now().UTC()}, nil
}
