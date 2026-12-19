package currency

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"time"

	"github.com/ahevko/polsl-aei-io-katowice/backend/internal/domain"
)

// NBPClient - klient publicznego API Narodowego Banku Polskiego
// (https://api.nbp.pl). Tabela A zawiera średnie kursy walut obcych w PLN,
// publikowane w dni robocze. API nie wymaga klucza.
type NBPClient struct {
	BaseURL string
	HTTP    *http.Client
}

// NewNBPClient tworzy klienta z rozsądnym limitem czasu odpowiedzi.
func NewNBPClient() *NBPClient {
	return &NBPClient{BaseURL: "https://api.nbp.pl", HTTP: &http.Client{Timeout: 10 * time.Second}}
}

func (c *NBPClient) Name() string { return "NBP" }

type nbpTable struct {
	No            string `json:"no"`
	EffectiveDate string `json:"effectiveDate"`
	Rates         []struct {
		Code string  `json:"code"`
		Mid  float64 `json:"mid"`
	} `json:"rates"`
}

// Fetch pobiera aktualną tabelę A kursów średnich.
func (c *NBPClient) Fetch(ctx context.Context) (Quotes, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.BaseURL+"/api/exchangerates/tables/A?format=json", nil)
	if err != nil {
		return Quotes{}, err
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("User-Agent", "SubMonitor/1.0")
	res, err := c.HTTP.Do(req)
	if err != nil {
		return Quotes{}, fmt.Errorf("API NBP niedostępne: %w", err)
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return Quotes{}, fmt.Errorf("API NBP zwróciło status %d", res.StatusCode)
	}
	var tables []nbpTable
	if err := json.NewDecoder(io.LimitReader(res.Body, 1<<20)).Decode(&tables); err != nil {
		return Quotes{}, fmt.Errorf("niepoprawna odpowiedź API NBP: %w", err)
	}
	if len(tables) == 0 || len(tables[0].Rates) == 0 {
		return Quotes{}, fmt.Errorf("API NBP zwróciło pustą tabelę")
	}
	t := tables[0]
	q := Quotes{Rates: map[domain.Currency]float64{}, Source: "NBP " + t.No}
	q.Effective, _ = time.Parse("2006-01-02", t.EffectiveDate)
	for _, r := range t.Rates {
		if c := domain.Currency(r.Code); c.IsValid() && r.Mid > 0 {
			q.Rates[c] = r.Mid
		}
	}
	return q, nil
}
