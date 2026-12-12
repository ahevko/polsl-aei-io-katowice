package currency

import (
	"context"
	"errors"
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
