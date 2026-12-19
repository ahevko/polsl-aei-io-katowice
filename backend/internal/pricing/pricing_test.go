package pricing

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/ahevko/polsl-aei-io-katowice/backend/internal/domain"
)

const sample = `{"data":[{"id":"netflix","name":"Netflix","category":"streaming","website":"https://www.netflix.com",
 "plans":[{"id":"standard","name":"Standard","billing_period":"monthly","prices":[
  {"country":"PL","currency":"PLN","amount":"49.00","verified_at":"2026-12-01T10:00:00Z","source":"scraper","source_url":"https://help.netflix.com"},
  {"country":"GB","currency":"GBP","amount":"12.99","verified_at":"2026-12-01T10:00:00Z","source":"manual"},
  {"country":"US","currency":"USD","amount":"17.99","verified_at":"2026-12-01T10:00:00Z","source":"manual"}]},
  {"id":"odd","name":"Odd","billing_period":"quarterly","prices":[]}]}],"meta":{"generated_at":"2026-12-01T10:00:00Z"}}`

func TestClientAndCache(t *testing.T) {
	calls := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		if r.Header.Get("X-API-Key") != "klucz" || r.URL.Path != "/v1/catalog" {
			http.Error(w, `{"error":"unauthorized"}`, http.StatusUnauthorized)
			return
		}
		_, _ = w.Write([]byte(sample))
	}))
	defer srv.Close()

	if NewClient("", "x") != nil {
		t.Fatal("pusty adres = brak klienta")
	}
	snap, err := NewClient(srv.URL+"/", "klucz").Catalog(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	svc, plan := snap.Plan("netflix/standard")
	if svc == nil || plan == nil || len(svc.Plans) != 1 || len(plan.Prices) != 2 {
		t.Fatalf("plan: %+v", svc)
	}
	if p := plan.Prices[0]; p.Amount != (domain.Money{Minor: 4900, Currency: domain.PLN}) || p.Origin != "scraper" {
		t.Fatalf("cena: %+v", p)
	}
	if _, err := NewClient(srv.URL, "zly").Catalog(context.Background()); err == nil {
		t.Fatal("zły klucz")
	}

	c := NewCached(NewClient(srv.URL, "klucz"), time.Hour)
	for i := 0; i < 3; i++ {
		if _, err := c.Get(context.Background(), false); err != nil {
			t.Fatal(err)
		}
	}
	if calls != 3 { // klient, zły klucz i jedno pobranie przez bufor (dwa kolejne z bufora)
		t.Fatalf("wywołania API: %d", calls)
	}
	srv.Close()
	if _, err := c.Get(context.Background(), true); err != nil {
		t.Fatal("przy awarii API bufor zwraca ostatnie dane")
	}
	if _, err := NewCached(nil, time.Hour).Get(context.Background(), false); err != ErrNotConfigured {
		t.Fatal("brak źródła")
	}
}

func TestParseAmount(t *testing.T) {
	for in, want := range map[string]int64{"49.00": 4900, "5": 500, "0.99": 99, "12.5": 1250} {
		if got, ok := parseAmount(in); !ok || got != want {
			t.Errorf("%s -> %d %v", in, got, ok)
		}
	}
	for _, in := range []string{"", "1.234", "-1", "abc", "0"} {
		if _, ok := parseAmount(in); ok {
			t.Errorf("%q powinno być błędem", in)
		}
	}
}
