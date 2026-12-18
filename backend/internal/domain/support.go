package domain

import (
	"strings"
	"time"
	"unicode/utf8"
)

// TicketStatus - status zgłoszenia do administratora.
type TicketStatus string

const (
	TicketOpen       TicketStatus = "OPEN"
	TicketInProgress TicketStatus = "IN_PROGRESS"
	TicketResolved   TicketStatus = "RESOLVED"
)

// TicketCategory - rodzaj zgłoszenia.
type TicketCategory string

const (
	TicketBug      TicketCategory = "BUG"
	TicketQuestion TicketCategory = "QUESTION"
	TicketOther    TicketCategory = "OTHER"
)

// Limity zgłoszeń.
const (
	MaxTicketSubject = 120
	MaxTicketMessage = 4000
)

// SupportTicket - zgłoszenie błędu / pytanie użytkownika (WSS: administrator
// zapewnia pomoc techniczną i obsługę błędów zgłaszanych przez użytkowników).
type SupportTicket struct {
	ID         string         `json:"id"`
	UserID     string         `json:"userId"`
	Category   TicketCategory `json:"category"`
	Subject    string         `json:"subject"`
	Message    string         `json:"message"`
	Status     TicketStatus   `json:"status"`
	AdminReply string         `json:"adminReply"`
	RepliedAt  *time.Time     `json:"repliedAt,omitempty"`
	CreatedAt  time.Time      `json:"createdAt"`
	UpdatedAt  time.Time      `json:"updatedAt"`
}

// NewSupportTicket tworzy zgłoszenie po walidacji pól.
func NewSupportTicket(userID string, cat TicketCategory, subject, message string, now time.Time) (*SupportTicket, error) {
	subject, message = strings.TrimSpace(subject), strings.TrimSpace(message)
	switch cat {
	case TicketBug, TicketQuestion, TicketOther:
	default:
		return nil, invalid("category", "ticket_category_invalid", "nieznany rodzaj zgłoszenia")
	}
	if n := utf8.RuneCountInString(subject); n < 3 || n > MaxTicketSubject {
		return nil, invalidP("subject", "length_range", "temat: 3-120 znaków", map[string]any{"min": 3, "max": MaxTicketSubject})
	}
	if n := utf8.RuneCountInString(message); n < 10 || n > MaxTicketMessage {
		return nil, invalidP("message", "length_range", "opis: 10-4000 znaków", map[string]any{"min": 10, "max": MaxTicketMessage})
	}
	return &SupportTicket{ID: NewID(), UserID: userID, Category: cat, Subject: subject, Message: message,
		Status: TicketOpen, CreatedAt: now, UpdatedAt: now}, nil
}

// ParseTicketStatus sprawdza status zgłoszenia.
func ParseTicketStatus(s string) (TicketStatus, error) {
	switch st := TicketStatus(strings.ToUpper(strings.TrimSpace(s))); st {
	case TicketOpen, TicketInProgress, TicketResolved:
		return st, nil
	}
	return "", invalid("status", "ticket_status_invalid", "nieznany status zgłoszenia")
}

// Answer - administrator zmienia status i (opcjonalnie) odpowiada.
func (t *SupportTicket) Answer(status TicketStatus, reply string, now time.Time) (replied bool, err error) {
	reply = strings.TrimSpace(reply)
	if utf8.RuneCountInString(reply) > MaxTicketMessage {
		return false, invalidP("reply", "too_long", "odpowiedź jest za długa", map[string]any{"max": MaxTicketMessage})
	}
	if reply != "" && reply != t.AdminReply {
		t.AdminReply = reply
		t.RepliedAt = &now
		replied = true
	}
	t.Status = status
	t.UpdatedAt = now
	return replied, nil
}
