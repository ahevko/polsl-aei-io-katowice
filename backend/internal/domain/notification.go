package domain

import (
	"fmt"
	"time"
)

// NotificationKind - rodzaj powiadomienia.
type NotificationKind string

const (
	KindReminder NotificationKind = "REMINDER" // przypomnienie o płatności (WF-02)
	KindSupport  NotificationKind = "SUPPORT"  // odpowiedź na zgłoszenie
	KindSystem   NotificationKind = "SYSTEM"   // komunikat systemowy
	KindSharing  NotificationKind = "SHARING"  // zaproszenia i zmiany subskrypcji współdzielonych
)

// Channel - kanał powiadomienia (diagram "Powiadomienia": e-mail / push).
type Channel string

const (
	ChannelEmail Channel = "EMAIL"
	ChannelPush  Channel = "PUSH" // powiadomienie w aplikacji (ikona dzwonka)
)

// Notification - wysłane powiadomienie. Wpisy kanału PUSH użytkownik widzi
// w aplikacji, wpisy EMAIL są rejestrem wysłanych wiadomości. DedupeKey
// chroni przed wysłaniem tego samego przypomnienia dwa razy.
type Notification struct {
	ID             string           `json:"id"`
	UserID         string           `json:"userId"`
	SubscriptionID string           `json:"subscriptionId,omitempty"`
	Kind           NotificationKind `json:"kind"`
	Channel        Channel          `json:"channel"`
	PaymentDate    *time.Time       `json:"paymentDate,omitempty"`
	DaysBefore     int              `json:"daysBefore"`
	Title          string           `json:"title"`
	Body           string           `json:"body"`
	SentAt         time.Time        `json:"sentAt"`
	ReadAt         *time.Time       `json:"readAt,omitempty"`
	DedupeKey      string           `json:"-"`
}

// IsRead - czy użytkownik przeczytał powiadomienie.
func (n *Notification) IsRead() bool { return n.ReadAt != nil }

// NotificationKey buduje klucz unikalności przypomnienia (subskrypcja
// współdzielona ma kilku odbiorców, więc klucz zawiera też użytkownika).
func NotificationKey(subID, userID string, paymentDate time.Time, daysBefore int, ch Channel) string {
	return fmt.Sprintf("%s|%s|%s|%d|%s", subID, userID, paymentDate.Format("2006-01-02"), daysBefore, ch)
}
