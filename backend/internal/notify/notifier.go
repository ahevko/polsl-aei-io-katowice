// Package notify - integracja z zewnętrznym systemem powiadomień e-mail
// (aktor "System powiadomień" z diagramów UC) oraz szablony wiadomości.
package notify

import (
	"context"
	"log"
	"strings"
	"sync"
	"time"
)

// Message - wiadomość wysyłana do użytkownika.
type Message struct {
	To      string    `json:"to"`
	Subject string    `json:"subject"`
	Body    string    `json:"body"`
	SentAt  time.Time `json:"sentAt"`
}

// Notifier - kontrakt kanału e-mail. Serwisy zależą od interfejsu, więc
// symulator można zastąpić prawdziwym serwerem SMTP bez zmian w logice.
type Notifier interface {
	Send(ctx context.Context, m Message) error
}

// MaskEmail ukrywa część adresu (np. do logów): jan.kowalski@gmail.com ->
// ja*********@g****.com.
func MaskEmail(email string) string {
	local, domain, ok := strings.Cut(email, "@")
	if !ok {
		return "***"
	}
	keep := func(s string, n int) string {
		r := []rune(s)
		if len(r) <= n {
			return string(r[:1]) + strings.Repeat("*", max(len(r)-1, 1))
		}
		return string(r[:n]) + strings.Repeat("*", len(r)-n)
	}
	host, tld := domain, ""
	if i := strings.LastIndex(domain, "."); i > 0 {
		host, tld = domain[:i], domain[i:]
	}
	return keep(local, 2) + "@" + keep(host, 1) + tld
}

// --- symulator -----------------------------------------------------------------

// EmailSimulator - SYMULATOR serwisu e-mail (WSS): zamiast wysyłać wiadomość,
// zapisuje ją do logu i do skrzynki nadawczej w pamięci, którą administrator
// może podejrzeć w panelu (np. podczas prezentacji).
type EmailSimulator struct {
	mu       sync.Mutex
	outbox   []Message
	capacity int
	logger   *log.Logger
}

// NewEmailSimulator tworzy symulator przechowujący ostatnie capacity wiadomości.
func NewEmailSimulator(logger *log.Logger, capacity int) *EmailSimulator {
	return &EmailSimulator{logger: logger, capacity: capacity}
}

func (e *EmailSimulator) Send(_ context.Context, m Message) error {
	if m.SentAt.IsZero() {
		m.SentAt = time.Now()
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	e.outbox = append(e.outbox, m)
	if len(e.outbox) > e.capacity {
		e.outbox = e.outbox[len(e.outbox)-e.capacity:]
	}
	e.logger.Printf("[e-mail/symulator] do=%s temat=%q", MaskEmail(m.To), m.Subject)
	return nil
}

// Outbox zwraca kopię wysłanych wiadomości (najnowsze na początku).
func (e *EmailSimulator) Outbox() []Message {
	e.mu.Lock()
	defer e.mu.Unlock()
	out := make([]Message, len(e.outbox))
	for i, m := range e.outbox {
		out[len(e.outbox)-1-i] = m
	}
	return out
}
