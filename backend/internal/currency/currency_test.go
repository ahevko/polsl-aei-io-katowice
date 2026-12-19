package currency

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/ahevko/polsl-aei-io-katowice/backend/internal/domain"
)

type countingProvider struct {
	calls int
	fail  bool
}

func (p *countingProvider) CurrentRates(context.Context) (RateTable, error) {
	p.calls++
	if p.fail {
		return RateTable{}, errors.New("awaria")
	}
	return RateTable{Rates: map[domain.Currency]float64{domain.PLN: 1, domain.EUR: 4.3}}, nil
}

func TestCachedRateProvider(t *testing.T) {
	inner := &countingProvider{}
	p := NewCachedRateProvider(inner, time.Minute)
	now := time.Now()
	p.now = func() time.Time { return now }
	for i := 0; i < 5; i++ {
		if _, err := p.CurrentRates(context.Background()); err != nil {
			t.Fatal(err)
		}
	}
	if inner.calls != 1 {
		t.Fatalf("cache powinien ograniczyć wywołania do 1, było %d", inner.calls)
	}
	now = now.Add(2 * time.Minute)
	inner.fail = true
	if tab, err := p.CurrentRates(context.Background()); err != nil || tab.Rates[domain.EUR] != 4.3 {
		t.Fatal("przy awarii źródła zwracamy ostatnie znane kursy")
	}
	p.Invalidate()
	if _, err := p.CurrentRates(context.Background()); err == nil {
		t.Fatal("po wyczyszczeniu cache i awarii źródła - błąd")
	}
}

func TestNBPClient(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/exchangerates/tables/A" {
			http.NotFound(w, r)
			return
		}
		if r.Header.Get("User-Agent") != "SubMonitor/1.0" {
			http.Error(w, "forbidden", http.StatusForbidden)
			return
		}
		_, _ = w.Write([]byte(`[{"table":"A","no":"241/A/NBP/2026","effectiveDate":"2026-12-11",
			"rates":[{"currency":"euro","code":"EUR","mid":4.2511},{"currency":"dolar","code":"USD","mid":3.6702},{"code":"xx","mid":1}]}]`))
	}))
	defer srv.Close()
	c := &NBPClient{BaseURL: srv.URL, HTTP: srv.Client()}
	q, err := c.Fetch(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if q.Rates[domain.EUR] != 4.2511 || q.Rates[domain.USD] != 3.6702 || len(q.Rates) != 2 || q.Source != "NBP 241/A/NBP/2026" {
		t.Fatalf("%+v", q)
	}

	bad := &NBPClient{BaseURL: srv.URL + "/nie-ma", HTTP: srv.Client()}
	if _, err := bad.Fetch(context.Background()); err == nil {
		t.Fatal("błąd HTTP powinien być zgłoszony")
	}
}
