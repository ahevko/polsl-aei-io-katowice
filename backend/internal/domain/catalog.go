package domain

import (
	"regexp"
	"sort"
	"strings"
	"time"
	"unicode/utf8"
)

// Katalog usług: popularne, realnie istniejące subskrypcje (np. Netflix,
// Spotify) z planami i cenami. Użytkownik wybiera usługę i plan z katalogu,
// a formularz wypełnia się sam. Katalogiem zarządza administrator; ceny
// referencyjne z zewnętrznego API są tylko podpowiedzią - ostateczną cenę
// zatwierdza administrator.

var catalogIDPattern = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{1,39}$`)

// CatalogPrice - cena planu w jednej walucie.
type CatalogPrice struct {
	Amount    Money     `json:"amount"`
	UpdatedAt time.Time `json:"updatedAt"`
}

// CatalogPlan - plan usługi (np. Netflix Standard). Ceny są osobne dla
// każdej waluty, bo dostawcy ustalają je osobno dla każdego kraju (cena w EUR
// nie jest przeliczeniem ceny w PLN). ExternalRef wiąże plan z danymi źródła
// cen referencyjnych (np. "netflix/standard").
type CatalogPlan struct {
	ID          string         `json:"id"`
	Name        string         `json:"name"`
	Cycle       BillingCycle   `json:"cycle"`
	ExternalRef string         `json:"externalRef"`
	Prices      []CatalogPrice `json:"prices"`
	Position    int            `json:"position"`
}

// CatalogEntry - usługa w katalogu.
type CatalogEntry struct {
	ID         string        `json:"id"`
	Name       string        `json:"name"`
	Website    string        `json:"website"`
	CategoryID string        `json:"categoryId"` // proponowana kategoria systemowa
	Color      string        `json:"color"`
	Active     bool          `json:"active"`
	Plans      []CatalogPlan `json:"plans"`
	UpdatedAt  time.Time     `json:"updatedAt"`
}

// Price zwraca cenę planu w walucie (ok = false, jeśli jej nie ma).
func (p CatalogPlan) Price(c Currency) (Money, bool) {
	for _, pr := range p.Prices {
		if pr.Amount.Currency == c {
			return pr.Amount, true
		}
	}
	return Money{}, false
}

// SetPrice ustawia (albo usuwa, gdy minor = 0) cenę w walucie.
func (p *CatalogPlan) SetPrice(c Currency, minor int64, now time.Time) error {
	if !c.IsValid() {
		return invalid("currency", "currency_format", "niepoprawny kod waluty")
	}
	if minor < 0 || minor > MaxPriceMinor {
		return invalidP("amount", "amount_max", "niepoprawna cena", map[string]any{"max": MaxPriceMinor / 100})
	}
	out := p.Prices[:0]
	for _, pr := range p.Prices {
		if pr.Amount.Currency != c {
			out = append(out, pr)
		}
	}
	if minor > 0 {
		out = append(out, CatalogPrice{Amount: Money{Minor: minor, Currency: c}, UpdatedAt: now})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Amount.Currency < out[j].Amount.Currency })
	p.Prices = out
	return nil
}

// Validate sprawdza dane usługi i jej planów.
func (e *CatalogEntry) Validate() error {
	e.Name = strings.TrimSpace(e.Name)
	e.Website = strings.TrimSpace(e.Website)
	if !catalogIDPattern.MatchString(e.ID) {
		return invalid("id", "catalog_id_invalid", "identyfikator: 2-40 znaków, małe litery, cyfry i myślniki")
	}
	if e.Name == "" {
		return invalid("name", "required", "nazwa jest wymagana")
	}
	if utf8.RuneCountInString(e.Name) > MaxNameLen {
		return invalidP("name", "too_long", "nazwa jest za długa", map[string]any{"max": MaxNameLen})
	}
	if e.Website != "" {
		tmp := Subscription{}
		if err := tmp.SetDetails("", e.Website); err != nil {
			return invalid("website", "url_invalid", "podaj poprawny adres strony")
		}
		e.Website = tmp.URL
	}
	if e.Color != "" && !colorPattern.MatchString(e.Color) {
		return invalid("color", "color_invalid", "kolor w formacie #RRGGBB")
	}
	if len(e.Plans) == 0 {
		return invalid("plans", "plans_required", "dodaj co najmniej jeden plan")
	}
	ids := map[string]bool{}
	for i := range e.Plans {
		p := &e.Plans[i]
		field := "plans." + itoa(i)
		p.Name = strings.TrimSpace(p.Name)
		if p.ID == "" {
			p.ID = SlugFromName(p.Name)
		}
		if !catalogIDPattern.MatchString(p.ID) || ids[p.ID] {
			return invalid(field+".name", "plan_name_invalid", "nazwa planu musi być niepusta i unikalna")
		}
		ids[p.ID] = true
		if p.Name == "" || utf8.RuneCountInString(p.Name) > MaxPlanTypeNameLen {
			return invalidP(field+".name", "too_long", "nazwa planu: 1-30 znaków", map[string]any{"max": MaxPlanTypeNameLen})
		}
		if _, err := StrategyFor(p.Cycle); err != nil {
			return invalid(field+".cycle", "cycle_invalid", "niepoprawny cykl")
		}
		p.Position = i
	}
	return nil
}

func itoa(i int) string {
	const digits = "0123456789"
	if i < 10 {
		return digits[i : i+1]
	}
	return itoa(i/10) + digits[i%10:i%10+1]
}
