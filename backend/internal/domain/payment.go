package domain

import (
	"time"
)

// PaymentSource - skąd pochodzi wpis w historii płatności.
type PaymentSource string

const (
	SourceWorker   PaymentSource = "AUTO"     // rozliczony przez Workera w dniu płatności
	SourceBackfill PaymentSource = "BACKFILL" // uzupełniony przy dodaniu/edycji subskrypcji z datą z przeszłości
	SourceImport   PaymentSource = "IMPORT"   // zaimportowany z pliku CSV
)

// Payment - wpis w historii płatności (WF-06).
type Payment struct {
	ID               string        `json:"id"`
	UserID           string        `json:"userId"`
	SubscriptionID   string        `json:"subscriptionId"`
	SubscriptionName string        `json:"subscriptionName"`
	Date             time.Time     `json:"date"`
	Amount           Money         `json:"amount"`
	Source           PaymentSource `json:"source"`
	CreatedAt        time.Time     `json:"createdAt"`
}

// NewPayment rejestruje płatność za subskrypcję w dniu jej terminu (Worker).
func NewPayment(s *Subscription, now time.Time) *Payment {
	return NewPaymentAt(s, s.NextPaymentDate, s.Price, SourceWorker, now)
}

// NewPaymentAt tworzy wpis historii dla dowolnej daty (uzupełnianie, import).
func NewPaymentAt(s *Subscription, date time.Time, amount Money, source PaymentSource, now time.Time) *Payment {
	return &Payment{
		ID:               NewID(),
		UserID:           s.UserID,
		SubscriptionID:   s.ID,
		SubscriptionName: s.Name,
		Date:             DateOnly(date),
		Amount:           amount,
		Source:           source,
		CreatedAt:        now,
	}
}

// ValidatePaymentAmount sprawdza kwotę pojedynczej płatności.
func ValidatePaymentAmount(m Money) error {
	if m.Minor <= 0 {
		return invalid("amount", "amount_positive", "kwota musi być większa od zera")
	}
	if m.Minor > MaxPriceMinor {
		return invalidP("amount", "amount_max", "kwota jest za wysoka", map[string]any{"max": MaxPriceMinor / 100})
	}
	return nil
}

// Edit - UC "Edycja płatności" (extend do "Przeglądaj historię płatności"):
// użytkownik może poprawić kwotę i datę wpisu, np. gdy faktycznie zapłacił
// inną kwotę. Waluta zostaje taka jak w subskrypcji.
func (p *Payment) Edit(amount float64, date time.Time, today time.Time) error {
	m, err := NewMoney(amount, p.Amount.Currency)
	if err != nil {
		return err
	}
	if err := ValidatePaymentAmount(m); err != nil {
		return err
	}
	if date.IsZero() {
		return invalid("date", "required", "data jest wymagana")
	}
	if DateOnly(date).After(DateOnly(today)) {
		return invalid("date", "date_future", "płatność w historii nie może mieć daty z przyszłości")
	}
	p.Amount = m
	p.Date = DateOnly(date)
	return nil
}
