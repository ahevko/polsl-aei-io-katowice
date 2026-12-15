package domain

import (
	"net/url"
	"strings"
	"time"
	"unicode/utf8"
)

// SubscriptionStatus - status subskrypcji (słownik: "aktywna" / "wstrzymana").
type SubscriptionStatus string

const (
	StatusActive SubscriptionStatus = "ACTIVE"
	StatusPaused SubscriptionStatus = "PAUSED"
)

// Limity pól subskrypcji.
const (
	MaxPriceMinor  = 10_000_000 // 100 000,00 za jedną płatność
	MaxNameLen     = 100
	MaxNotesLen    = 500
	MaxURLLen      = 300
	MaxYearsBack   = 10 // jak daleko wstecz można uzupełnić historię
	MaxYearsAhead  = 5
	maxCatchUpLoop = 1000 // bezpiecznik pętli wyliczania terminów
)

// Subscription - główna encja systemu (WF-01).
type Subscription struct {
	ID              string             `json:"id"`
	UserID          string             `json:"userId"`
	Name            string             `json:"name"`
	Price           Money              `json:"price"`
	Cycle           BillingCycle       `json:"cycle"`
	NextPaymentDate time.Time          `json:"nextPaymentDate"`
	CategoryIDs     []string           `json:"categoryIds"`
	Status          SubscriptionStatus `json:"status"`
	Notes           string             `json:"notes"`
	URL             string             `json:"url"`
	CreatedAt       time.Time          `json:"createdAt"`
	// TypeID - typ (plan) subskrypcji z listy właściciela, np. Premium;
	// TypeName jest tylko do odczytu (nazwa typu).
	TypeID   string `json:"typeId,omitempty"`
	TypeName string `json:"typeName,omitempty"`
	// OwnerShareBP - udział właściciela w kosztach (pb, 10000 = 100%),
	// Members - pozostali uczestnicy subskrypcji współdzielonej.
	OwnerShareBP int      `json:"ownerShareBp"`
	Members      []Member `json:"members"`
	OwnerEmail   string   `json:"ownerEmail,omitempty"` // tylko do odczytu
}

// NewSubscription tworzy aktywną subskrypcję i waliduje jej dane.
func NewSubscription(userID, name string, price Money, cycle BillingCycle, next time.Time, categoryIDs []string, now time.Time) (*Subscription, error) {
	s := &Subscription{
		ID:              NewID(),
		UserID:          userID,
		Name:            strings.TrimSpace(name),
		Price:           price,
		Cycle:           cycle,
		NextPaymentDate: DateOnly(next),
		CategoryIDs:     append([]string(nil), categoryIDs...),
		Status:          StatusActive,
		CreatedAt:       now,
		OwnerShareBP:    FullShare,
	}
	if err := s.Validate(); err != nil {
		return nil, err
	}
	return s, nil
}

// SetDetails ustawia pola opcjonalne (notatka, adres strony usługi).
func (s *Subscription) SetDetails(notes, link string) error {
	notes, link = strings.TrimSpace(notes), strings.TrimSpace(link)
	if utf8.RuneCountInString(notes) > MaxNotesLen {
		return invalidP("notes", "too_long", "notatka jest za długa", map[string]any{"max": MaxNotesLen})
	}
	if link != "" {
		if len(link) > MaxURLLen {
			return invalidP("url", "too_long", "adres jest za długi", map[string]any{"max": MaxURLLen})
		}
		if !strings.Contains(link, "://") {
			link = "https://" + link
		}
		u, err := url.Parse(link)
		if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" || !strings.Contains(u.Host, ".") {
			return invalid("url", "url_invalid", "podaj poprawny adres strony, np. netflix.com")
		}
		link = u.String()
	}
	s.Notes, s.URL = notes, link
	return nil
}

// Validate sprawdza niezmienniki encji.
func (s *Subscription) Validate() error {
	if s.Name == "" {
		return invalid("name", "required", "nazwa jest wymagana")
	}
	if utf8.RuneCountInString(s.Name) > MaxNameLen {
		return invalidP("name", "too_long", "nazwa może mieć maksymalnie 100 znaków", map[string]any{"max": MaxNameLen})
	}
	if s.Price.Minor <= 0 {
		return invalid("amount", "amount_positive", "koszt musi być większy od zera")
	}
	if s.Price.Minor > MaxPriceMinor {
		return invalidP("amount", "amount_max", "koszt jest za wysoki (maksymalnie 100 000)", map[string]any{"max": MaxPriceMinor / 100})
	}
	if !s.Price.Currency.IsValid() {
		return invalid("currency", "currency_format", "niepoprawny kod waluty")
	}
	if _, err := StrategyFor(s.Cycle); err != nil {
		return err
	}
	if s.NextPaymentDate.IsZero() {
		return invalid("nextPaymentDate", "required", "data płatności jest wymagana")
	}
	if len(s.CategoryIDs) == 0 {
		return invalid("categoryIds", "category_required", "wybierz co najmniej jedną kategorię")
	}
	return nil
}

// ValidateDateRange - data płatności nie może być absurdalnie odległa
// (chroni m.in. przed wygenerowaniem tysięcy wpisów historii).
func (s *Subscription) ValidateDateRange(today time.Time) error {
	today = DateOnly(today)
	if s.NextPaymentDate.Before(today.AddDate(-MaxYearsBack, 0, 0)) {
		return invalidP("nextPaymentDate", "date_too_old", "data może sięgać maksymalnie 10 lat wstecz", map[string]any{"years": MaxYearsBack})
	}
	if s.NextPaymentDate.After(today.AddDate(MaxYearsAhead, 0, 0)) {
		return invalidP("nextPaymentDate", "date_too_far", "data może być maksymalnie 5 lat do przodu", map[string]any{"years": MaxYearsAhead})
	}
	return nil
}

// IsActive - czy subskrypcja generuje płatności i powiadomienia.
func (s *Subscription) IsActive() bool { return s.Status == StatusActive }

// Pause wstrzymuje aktywną subskrypcję (WF-01).
func (s *Subscription) Pause() error {
	if s.Status != StatusActive {
		return ErrInvalidState
	}
	s.Status = StatusPaused
	return nil
}

// Resume wznawia subskrypcję z nową datą następnej płatności (WF-01).
func (s *Subscription) Resume(next time.Time) error {
	if s.Status != StatusPaused {
		return ErrInvalidState
	}
	if next.IsZero() {
		return invalid("nextPaymentDate", "required", "podaj datę następnej płatności")
	}
	s.NextPaymentDate = DateOnly(next)
	s.Status = StatusActive
	return nil
}

// IsDue - czy w danym dniu przypada (lub minęła) płatność.
func (s *Subscription) IsDue(day time.Time) bool {
	return s.IsActive() && !s.NextPaymentDate.After(DateOnly(day))
}

// AdvanceBillingDate przesuwa datę następnej płatności o jeden cykl
// (UC "Wylicz datę następnej płatności").
func (s *Subscription) AdvanceBillingDate() error {
	st, err := StrategyFor(s.Cycle)
	if err != nil {
		return err
	}
	s.NextPaymentDate = st.Next(s.NextPaymentDate)
	return nil
}

// CatchUp przesuwa datę z przeszłości na najbliższy termin >= today
// i zwraca terminy, które już minęły (dni przed today). Używane przy
// dodawaniu / edycji / wznawianiu subskrypcji: przeszłe terminy można
// dopisać do historii płatności (Etap 5: uzupełnianie historii).
func (s *Subscription) CatchUp(today time.Time) ([]time.Time, error) {
	today = DateOnly(today)
	var past []time.Time
	for i := 0; s.NextPaymentDate.Before(today); i++ {
		if i >= maxCatchUpLoop {
			return nil, invalid("nextPaymentDate", "date_too_old", "za dużo zaległych terminów")
		}
		past = append(past, s.NextPaymentDate)
		if err := s.AdvanceBillingDate(); err != nil {
			return nil, err
		}
	}
	return past, nil
}

// RollForwardTo przesuwa datę na najbliższy termin >= day bez zwracania
// minionych terminów.
func (s *Subscription) RollForwardTo(day time.Time) error {
	_, err := s.CatchUp(day)
	return err
}

// MonthlyCost - koszt znormalizowany do jednego miesiąca.
func (s *Subscription) MonthlyCost() (Money, error) {
	st, err := StrategyFor(s.Cycle)
	if err != nil {
		return Money{}, err
	}
	return s.Price.MulRatio(st.PaymentsPerYear(), 12), nil
}

// YearlyCost - koszt w skali roku.
func (s *Subscription) YearlyCost() (Money, error) {
	st, err := StrategyFor(s.Cycle)
	if err != nil {
		return Money{}, err
	}
	return s.Price.MulRatio(st.PaymentsPerYear(), 1), nil
}

// HasCategory - czy subskrypcja jest przypisana do kategorii.
func (s *Subscription) HasCategory(id string) bool {
	for _, c := range s.CategoryIDs {
		if c == id {
			return true
		}
	}
	return false
}
