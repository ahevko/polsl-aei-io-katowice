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
	// Subskrypcja współdzielona: każdy uczestnik ma własny wpis z kwotą
	// swojego udziału (Amount), a Total to cała płatność. Covered - kwota
	// właściciela razem z nieprzyjętymi udziałami (widok "pokrywam resztę").
	Total   Money  `json:"total"`
	ShareBP int    `json:"shareBp"`
	Covered Money  `json:"covered"`
	GroupID string `json:"groupId"`
}

// NewPayment rejestruje płatność za subskrypcję w dniu jej terminu (Worker):
// po jednym wpisie dla właściciela i każdego zaakceptowanego uczestnika.
func NewPayment(s *Subscription, now time.Time) []*Payment {
	return PaymentsFor(s, s.NextPaymentDate, SourceWorker, now)
}

// NewPaymentAt tworzy wpis historii jednego użytkownika (import z CSV).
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
		Total:            amount,
		ShareBP:          FullShare,
		Covered:          amount,
		GroupID:          NewID(),
	}
}

// PaymentsFor - wpisy historii dla jednego terminu płatności: właściciel
// i zaakceptowani uczestnicy dostają kwoty swoich udziałów (Wpis + udziały).
func PaymentsFor(s *Subscription, date time.Time, source PaymentSource, now time.Time) []*Payment {
	group := NewID()
	row := func(userID string, share int, amount, covered Money) *Payment {
		return &Payment{ID: NewID(), UserID: userID, SubscriptionID: s.ID, SubscriptionName: s.Name, Date: DateOnly(date),
			Amount: amount, Source: source, CreatedAt: now, Total: s.Price, ShareBP: share, Covered: covered, GroupID: group}
	}
	out := []*Payment{row(s.UserID, s.OwnerShareBP, s.PriceFor(s.UserID, false), s.PriceFor(s.UserID, true))}
	for _, m := range s.Members {
		if m.Status == MemberAccepted {
			amount := s.PriceFor(m.UserID, false)
			out = append(out, row(m.UserID, m.ShareBP, amount, amount))
		}
	}
	return out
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
	delta := m.Minor - p.Amount.Minor
	p.Amount = m
	p.Covered.Minor += delta
	if p.ShareBP == FullShare || p.ShareBP == 0 {
		p.Total, p.Covered = m, m
	}
	p.Date = DateOnly(date)
	return nil
}
