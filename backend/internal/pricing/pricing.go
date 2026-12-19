// Package pricing - integracja z zewnętrznym API cen subskrypcji (osobny
// projekt "Pricing API"). Ceny z API są dla administratora tylko
// referencją przy aktualizacji katalogu usług - ostateczną cenę zatwierdza on
// sam. Dane pobiera serwer, a nie przeglądarka: klucz API nie trafia do
// klienta, nie ma problemu z CORS, a odpowiedź jest buforowana dla wszystkich
// administratorów naraz.
package pricing

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/ahevko/polsl-aei-io-katowice/backend/internal/domain"
)

// ErrNotConfigured - nie podano adresu API (PRICING_API_URL).
var ErrNotConfigured = errors.New("źródło cen referencyjnych nie jest skonfigurowane")

// Price - cena planu w jednym kraju.
type Price struct {
	Country    string
	Amount     domain.Money
	VerifiedAt time.Time
	Origin     string // np. scraper / manual - jak źródło ustaliło cenę
	SourceURL  string
}

// Plan - plan usługi w danych referencyjnych.
type Plan struct {
	ID     string
	Name   string
	Cycle  domain.BillingCycle
	Prices []Price
}

// Service - usługa w danych referencyjnych.
type Service struct {
	ID       string
	Name     string
	Category string
	Website  string
	Plans    []Plan
}

// Snapshot - komplet danych z jednego pobrania.
type Snapshot struct {
	Services  []Service
	FetchedAt time.Time
}

// Plan zwraca plan o referencji "usługa/plan".
func (s *Snapshot) Plan(ref string) (*Service, *Plan) {
	svcID, planID, ok := strings.Cut(ref, "/")
	if !ok {
		return nil, nil
	}
	for i := range s.Services {
		if s.Services[i].ID != svcID {
			continue
		}
		for j := range s.Services[i].Plans {
			if s.Services[i].Plans[j].ID == planID {
				return &s.Services[i], &s.Services[i].Plans[j]
			}
		}
	}
	return nil, nil
}

// Source - źródło cen referencyjnych (port; adapter HTTP i bufor poniżej).
type Source interface {
	Catalog(ctx context.Context) (*Snapshot, error)
}

// Countries - kraje, z których bierzemy ceny w walutach aplikacji
// (dostawcy ustalają ceny osobno dla kraju, a nie przeliczają kursem).
var Countries = map[string]domain.Currency{"PL": domain.PLN, "DE": domain.EUR, "US": domain.USD}

// Client - adapter HTTP do Pricing API (GET /v1/catalog z kluczem w
// nagłówku X-API-Key).
type Client struct {
	baseURL string
	apiKey  string
	http    *http.Client
}

// NewClient tworzy klienta; pusty adres = brak źródła (zwraca nil).
func NewClient(baseURL, apiKey string) *Client {
	if baseURL == "" {
		return nil
	}
	return &Client{baseURL: strings.TrimRight(baseURL, "/"), apiKey: apiKey, http: &http.Client{Timeout: 15 * time.Second}}
}

// odpowiedź API (format w stylu komercyjnych API cen subskrypcji)
type apiResponse struct {
	Data []struct {
		ID       string `json:"id"`
		Name     string `json:"name"`
		Category string `json:"category"`
		Website  string `json:"website"`
		Plans    []struct {
			ID            string `json:"id"`
			Name          string `json:"name"`
			BillingPeriod string `json:"billing_period"`
			Prices        []struct {
				Country    string    `json:"country"`
				Currency   string    `json:"currency"`
				Amount     string    `json:"amount"`
				VerifiedAt time.Time `json:"verified_at"`
				Source     string    `json:"source"`
				SourceURL  string    `json:"source_url"`
			} `json:"prices"`
		} `json:"plans"`
	} `json:"data"`
	Meta struct {
		GeneratedAt time.Time `json:"generated_at"`
	} `json:"meta"`
}

var periods = map[string]domain.BillingCycle{"weekly": domain.Weekly, "monthly": domain.Monthly, "yearly": domain.Yearly}

// Catalog pobiera katalog cen dla krajów z mapy Countries.
func (c *Client) Catalog(ctx context.Context) (*Snapshot, error) {
	q := url.Values{"countries": {"PL,DE,US"}}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.baseURL+"/v1/catalog?"+q.Encode(), nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("X-API-Key", c.apiKey)
	req.Header.Set("Accept", "application/json")
	resp, err := c.http.Do(req)
	if err != nil {
		return nil, fmt.Errorf("pricing api: %w", err)
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
	if err != nil {
		return nil, err
	}
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("pricing api: HTTP %d", resp.StatusCode)
	}
	var r apiResponse
	if err := json.Unmarshal(body, &r); err != nil {
		return nil, fmt.Errorf("pricing api: niepoprawna odpowiedź: %w", err)
	}
	snap := &Snapshot{FetchedAt: time.Now()}
	for _, d := range r.Data {
		svc := Service{ID: d.ID, Name: d.Name, Category: d.Category, Website: d.Website}
		for _, p := range d.Plans {
			cycle, ok := periods[p.BillingPeriod]
			if !ok {
				continue
			}
			plan := Plan{ID: p.ID, Name: p.Name, Cycle: cycle}
			for _, pr := range p.Prices {
				cur, ok := Countries[pr.Country]
				if !ok || string(cur) != pr.Currency {
					continue
				}
				amount, ok := parseAmount(pr.Amount)
				if !ok {
					continue
				}
				plan.Prices = append(plan.Prices, Price{Country: pr.Country, Amount: domain.Money{Minor: amount, Currency: cur},
					VerifiedAt: pr.VerifiedAt, Origin: pr.Source, SourceURL: pr.SourceURL})
			}
			svc.Plans = append(svc.Plans, plan)
		}
		snap.Services = append(snap.Services, svc)
	}
	return snap, nil
}

// parseAmount - kwota z API jest tekstem z kropką ("49.00"), żeby uniknąć
// błędów liczb zmiennoprzecinkowych.
func parseAmount(s string) (int64, bool) {
	whole, frac, _ := strings.Cut(strings.TrimSpace(s), ".")
	if whole == "" || len(frac) > 2 {
		return 0, false
	}
	frac = (frac + "00")[:2]
	var v int64
	for _, r := range whole + frac {
		if r < '0' || r > '9' {
			return 0, false
		}
		v = v*10 + int64(r-'0')
	}
	return v, v > 0
}

// Cached - Pełnomocnik (Proxy) z buforem: ten sam interfejs co źródło,
// ale kolejne zapytania w ciągu ttl nie odpytują API.
type Cached struct {
	inner Source
	ttl   time.Duration
	mu    sync.Mutex
	snap  *Snapshot
}

func NewCached(inner Source, ttl time.Duration) *Cached { return &Cached{inner: inner, ttl: ttl} }

func (c *Cached) Catalog(ctx context.Context) (*Snapshot, error) {
	return c.Get(ctx, false)
}

// Get zwraca dane z bufora albo (gdy są stare lub refresh = true) pobiera
// je od nowa. Gdy API nie odpowiada, a mamy starsze dane - zwraca je.
func (c *Cached) Get(ctx context.Context, refresh bool) (*Snapshot, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.inner == nil {
		return nil, ErrNotConfigured
	}
	if !refresh && c.snap != nil && time.Since(c.snap.FetchedAt) < c.ttl {
		return c.snap, nil
	}
	snap, err := c.inner.Catalog(ctx)
	if err != nil {
		if c.snap != nil {
			return c.snap, nil
		}
		return nil, err
	}
	c.snap = snap
	return snap, nil
}
