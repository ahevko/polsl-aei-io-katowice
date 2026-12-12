package domain

import "time"

// Session - sesja zalogowanego użytkownika. W bazie przechowujemy tylko
// skrót (SHA-256) tokenu, więc wyciek bazy nie pozwala przejąć sesji.
type Session struct {
	ID         string    `json:"id"`
	TokenHash  string    `json:"-"`
	UserID     string    `json:"userId"`
	CreatedAt  time.Time `json:"createdAt"`
	ExpiresAt  time.Time `json:"expiresAt"`
	LastSeenAt time.Time `json:"lastSeenAt"`
	UserAgent  string    `json:"userAgent"`
	IP         string    `json:"ip"`
}

// Expired - czy sesja wygasła.
func (s *Session) Expired(now time.Time) bool { return !now.Before(s.ExpiresAt) }

// EventLevel - poziom wpisu w dzienniku systemowym.
type EventLevel string

const (
	LevelInfo  EventLevel = "INFO"
	LevelWarn  EventLevel = "WARN"
	LevelError EventLevel = "ERROR"
)

// SystemEvent - wpis dziennika diagnostycznego dostępnego dla administratora
// (WSS, słownik: "podgląd logów diagnostycznych").
type SystemEvent struct {
	ID      string     `json:"id"`
	At      time.Time  `json:"at"`
	Level   EventLevel `json:"level"`
	Kind    string     `json:"kind"`
	Message string     `json:"message"`
	Actor   string     `json:"actor"`
}
