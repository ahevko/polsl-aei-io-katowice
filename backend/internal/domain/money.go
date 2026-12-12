package domain

import (
	"fmt"
	"math"
	"strings"
	"time"
)

// Currency - kod waluty ISO 4217 (np. PLN). Lista dostępnych walut jest
// słownikiem systemowym zarządzanym przez administratora (CurrencyRate).
type Currency string

const (
	PLN Currency = "PLN"
	EUR Currency = "EUR"
	USD Currency = "USD"
)

// RateBase - waluta, względem której przechowujemy kursy (kurs PLN = 1).
const RateBase = PLN

// IsValid sprawdza format kodu (3 wielkie litery). O tym, czy waluta jest
// dostępna w systemie, decyduje słownik walut (warstwa logiki).
func (c Currency) IsValid() bool {
	if len(c) != 3 {
		return false
	}
	for _, r := range c {
		if r < 'A' || r > 'Z' {
			return false
		}
	}
	return true
}

// ParseCurrency zamienia tekst (np. "eur") na kod waluty.
func ParseCurrency(s string) (Currency, error) {
	c := Currency(strings.ToUpper(strings.TrimSpace(s)))
	if !c.IsValid() {
		return "", invalid("currency", "currency_format", "kod waluty musi mieć 3 litery, np. PLN")
	}
	return c, nil
}

// Money - obiekt wartości: kwota w jednostkach podstawowych (grosze / centy),
// dzięki czemu unikamy błędów zaokrągleń typu float.
type Money struct {
	Minor    int64    `json:"minor"`
	Currency Currency `json:"currency"`
}

// NewMoney tworzy kwotę z wartości dziesiętnej (np. 49.99).
func NewMoney(amount float64, c Currency) (Money, error) {
	if !c.IsValid() {
		return Money{}, invalid("currency", "currency_format", "niepoprawny kod waluty")
	}
	if amount < 0 || math.IsNaN(amount) || math.IsInf(amount, 0) {
		return Money{}, invalid("amount", "amount_negative", "kwota musi być liczbą nieujemną")
	}
	return Money{Minor: int64(math.Round(amount * 100)), Currency: c}, nil
}

// Amount zwraca kwotę jako liczbę dziesiętną.
func (m Money) Amount() float64 { return float64(m.Minor) / 100 }

// Add dodaje dwie kwoty w tej samej walucie.
func (m Money) Add(o Money) (Money, error) {
	if m.Currency != o.Currency {
		return Money{}, fmt.Errorf("%w: różne waluty %s i %s", ErrValidation, m.Currency, o.Currency)
	}
	return Money{Minor: m.Minor + o.Minor, Currency: m.Currency}, nil
}

// MulRatio mnoży kwotę przez ułamek num/den z zaokrągleniem do grosza.
func (m Money) MulRatio(num, den int64) Money {
	return Money{Minor: int64(math.Round(float64(m.Minor) * float64(num) / float64(den))), Currency: m.Currency}
}

func (m Money) String() string { return fmt.Sprintf("%.2f %s", m.Amount(), m.Currency) }

// --- słownik walut -------------------------------------------------------------

// Źródła kursu waluty.
const (
	RateSourceReference = "REFERENCE" // kurs referencyjny (startowy)
	RateSourceManual    = "MANUAL"    // ustawiony ręcznie przez administratora
	RateSourceAPI       = "API"       // pobrany z zewnętrznego API kursów walut
)

// MaxRate - zabezpieczenie przed literówką (np. 4250 zamiast 4,25).
const MaxRate = 100_000.0

// CurrencyRate - pozycja słownika walut (UC "Zarządzaj słownikiem walut"):
// kod, kurs względem PLN i informacja, czy waluta jest dostępna dla
// użytkowników przy dodawaniu nowych subskrypcji.
type CurrencyRate struct {
	Code      Currency  `json:"code"`
	RatePLN   float64   `json:"ratePln"` // ile PLN kosztuje 1 jednostka waluty
	Active    bool      `json:"active"`
	Source    string    `json:"source"`
	UpdatedAt time.Time `json:"updatedAt"`
}

// NewCurrencyRate tworzy nową walutę w słowniku.
func NewCurrencyRate(code string, rate float64, now time.Time) (*CurrencyRate, error) {
	c, err := ParseCurrency(code)
	if err != nil {
		return nil, err
	}
	r := &CurrencyRate{Code: c, Active: true}
	if err := r.SetRate(rate, RateSourceManual, now); err != nil {
		return nil, err
	}
	return r, nil
}

// SetRate - UC "Aktualizuj kursy walut". Kurs waluty bazowej jest stały.
func (r *CurrencyRate) SetRate(rate float64, source string, now time.Time) error {
	if r.Code == RateBase {
		rate = 1
	}
	if rate <= 0 || rate > MaxRate || math.IsNaN(rate) || math.IsInf(rate, 0) {
		return invalid("rate", "rate_range", "kurs musi być liczbą dodatnią")
	}
	r.RatePLN = rate
	r.Source = source
	r.UpdatedAt = now
	return nil
}

// SetActive włącza/wyłącza walutę. Waluty bazowej nie da się wyłączyć.
func (r *CurrencyRate) SetActive(active bool) error {
	if r.Code == RateBase && !active {
		return invalid("active", "base_currency_required", "waluty PLN nie można wyłączyć")
	}
	r.Active = active
	return nil
}

// DefaultCurrencyRates - słownik startowy zgodny z WSS (PLN, EUR, USD)
// z kursami referencyjnymi na wypadek braku dostępu do API.
func DefaultCurrencyRates(now time.Time) []CurrencyRate {
	return []CurrencyRate{
		{Code: PLN, RatePLN: 1, Active: true, Source: RateSourceReference, UpdatedAt: now},
		{Code: EUR, RatePLN: 4.25, Active: true, Source: RateSourceReference, UpdatedAt: now},
		{Code: USD, RatePLN: 3.70, Active: true, Source: RateSourceReference, UpdatedAt: now},
	}
}
