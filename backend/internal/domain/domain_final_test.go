package domain

import (
	"errors"
	"testing"
	"time"
)

// TestCatchUp - data z przeszłości: miniony terminy trafiają do historii,
// a następna płatność to pierwszy termin od dziś (Etap 5).
func TestCatchUp(t *testing.T) {
	s := newSub(t, 49, Monthly)
	s.NextPaymentDate = d("2025-11-17")
	past, err := s.CatchUp(d("2026-11-17"))
	if err != nil {
		t.Fatal(err)
	}
	if len(past) != 12 || !past[0].Equal(d("2025-11-17")) || !past[11].Equal(d("2026-10-17")) {
		t.Fatalf("miniony terminy: %v", past)
	}
	if !s.NextPaymentDate.Equal(d("2026-11-17")) {
		t.Fatalf("następna płatność: %v", s.NextPaymentDate)
	}
	if again, _ := s.CatchUp(d("2026-11-17")); len(again) != 0 {
		t.Fatal("drugie wywołanie nie zwraca nic")
	}
}

func TestDateRange(t *testing.T) {
	s := newSub(t, 10, Weekly)
	today := d("2026-11-17")
	s.NextPaymentDate = d("2016-11-16")
	var ve *ValidationError
	if err := s.ValidateDateRange(today); !errors.As(err, &ve) || ve.Reason != "date_too_old" {
		t.Fatalf("za stara data: %v", err)
	}
	s.NextPaymentDate = d("2032-01-01")
	if err := s.ValidateDateRange(today); !errors.As(err, &ve) || ve.Reason != "date_too_far" {
		t.Fatalf("za odległa data: %v", err)
	}
}

func TestSubscriptionDetails(t *testing.T) {
	s := newSub(t, 10, Monthly)
	if err := s.SetDetails(" plan rodzinny ", "netflix.com/account"); err != nil {
		t.Fatal(err)
	}
	if s.URL != "https://netflix.com/account" || s.Notes != "plan rodzinny" {
		t.Fatalf("%q %q", s.URL, s.Notes)
	}
	for _, bad := range []string{"javascript:alert(1)", "ftp://x.pl", "localhost"} {
		if err := s.SetDetails("", bad); !errors.Is(err, ErrValidation) {
			t.Errorf("%q powinien być odrzucony", bad)
		}
	}
}

func TestPaymentEdit(t *testing.T) {
	s := newSub(t, 49, Monthly)
	p := NewPaymentAt(s, d("2026-11-01"), s.Price, SourceImport, time.Now())
	if err := p.Edit(52.5, d("2026-11-02"), d("2026-11-17")); err != nil || p.Amount.Minor != 5250 {
		t.Fatalf("edycja: %v %+v", err, p)
	}
	if err := p.Edit(10, d("2026-12-01"), d("2026-11-17")); !errors.Is(err, ErrValidation) {
		t.Fatal("data z przyszłości")
	}
	if err := p.Edit(0, d("2026-11-01"), d("2026-11-17")); !errors.Is(err, ErrValidation) {
		t.Fatal("kwota zero")
	}
}

func TestCategory(t *testing.T) {
	if got := SlugFromName("  Gry wideo & Żółw  "); got != "gry-wideo-zolw" {
		t.Fatalf("slug: %q", got)
	}
	c := Category{ID: "gry", Name: "Gry", Translations: map[string]string{"en": " Games ", "xx": "?", "pl": "dup"}, Color: "#123456"}
	if err := c.Validate(); err != nil {
		t.Fatal(err)
	}
	if len(c.Translations) != 1 || c.NameIn("en") != "Games" || c.NameIn("de") != "Gry" {
		t.Fatalf("tłumaczenia: %v", c.Translations)
	}
	c.Color = "red"
	if err := c.Validate(); !errors.Is(err, ErrValidation) {
		t.Fatal("kolor")
	}
	if !(Category{ID: CategoryOther}).IsProtected() {
		t.Fatal("kategoria Inne chroniona")
	}
}

func TestCurrencyRate(t *testing.T) {
	now := time.Now()
	r, err := NewCurrencyRate("gbp", 5.1, now)
	if err != nil || r.Code != "GBP" || !r.Active || r.Source != RateSourceManual {
		t.Fatalf("%+v %v", r, err)
	}
	if err := r.SetRate(-1, RateSourceManual, now); !errors.Is(err, ErrValidation) {
		t.Fatal("ujemny kurs")
	}
	pln := DefaultCurrencyRates(now)[0]
	if err := pln.SetActive(false); !errors.Is(err, ErrValidation) {
		t.Fatal("PLN nie można wyłączyć")
	}
	_ = pln.SetRate(7, RateSourceAPI, now)
	if pln.RatePLN != 1 {
		t.Fatal("kurs PLN zawsze 1")
	}
}

func TestTicket(t *testing.T) {
	now := time.Now()
	if _, err := NewSupportTicket("u", TicketBug, "ab", "za krótki", now); !errors.Is(err, ErrValidation) {
		t.Fatal("walidacja tematu")
	}
	tk, err := NewSupportTicket("u", TicketQuestion, "Jak dodać walutę?", "Chcę dodać subskrypcję w GBP.", now)
	if err != nil {
		t.Fatal(err)
	}
	replied, _ := tk.Answer(TicketResolved, "Dodaliśmy GBP do słownika walut.", now)
	again, _ := tk.Answer(TicketResolved, "Dodaliśmy GBP do słownika walut.", now)
	if !replied || again || tk.Status != TicketResolved {
		t.Fatal("odpowiedź na zgłoszenie")
	}
	if _, err := ParseTicketStatus("closed"); err == nil {
		t.Fatal("nieznany status")
	}
}
