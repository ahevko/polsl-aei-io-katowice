package domain

import (
	"time"
)

// Payment - wpis w historii płatności, tworzony przez Workera (WF-06).
type Payment struct {
	ID               string    `json:"id"`
	UserID           string    `json:"userId"`
	SubscriptionID   string    `json:"subscriptionId"`
	SubscriptionName string    `json:"subscriptionName"`
	Date             time.Time `json:"date"`
	Amount           Money     `json:"amount"`
	CreatedAt        time.Time `json:"createdAt"`
}

// Edit - UC "Edycja płatności" (extend do "Przeglądaj historię płatności"):
// użytkownik może poprawić kwotę i datę wpisu, np. gdy faktycznie zapłacił
// inną kwotę. Waluta zostaje taka jak w subskrypcji.
func (p *Payment) Edit(amount float64, date time.Time) error {
	m, err := NewMoney(amount, p.Amount.Currency)
	if err != nil {
		return err
	}
	if m.Minor <= 0 {
		return invalid("amount", "kwota musi być większa od zera")
	}
	if date.IsZero() {
		return invalid("date", "data jest wymagana")
	}
	p.Amount = m
	p.Date = DateOnly(date)
	return nil
}

// NewPayment rejestruje płatność za subskrypcję w dniu jej terminu.
func NewPayment(s *Subscription, now time.Time) *Payment {
	return &Payment{
		ID:               NewID(),
		UserID:           s.UserID,
		SubscriptionID:   s.ID,
		SubscriptionName: s.Name,
		Date:             s.NextPaymentDate,
		Amount:           s.Price,
		CreatedAt:        now,
	}
}
