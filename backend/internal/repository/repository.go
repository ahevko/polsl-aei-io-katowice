// Package repository definiuje kontrakty warstwy dostępu do danych
// (wzorzec REPOZYTORIUM). Warstwa logiki biznesowej zależy wyłącznie od tych
// interfejsów, a nie od konkretnej technologii składowania danych.
// Implementacje:
//   - sqldb  - relacyjna baza danych: PostgreSQL (domyślnie) albo SQLite,
//   - memory - dane w pamięci (testy jednostkowe, szybkie uruchomienie demo).
package repository

import (
	"context"
	"time"

	"github.com/ahevko/polsl-aei-io-katowice/backend/internal/domain"
)

// UserQuery - kryteria listy kont (panel administratora).
type UserQuery struct {
	Search string      // fragment adresu e-mail
	Role   domain.Role // "" = wszystkie
	Offset int
	Limit  int
}

// UserRepository - dostęp do kont użytkowników.
type UserRepository interface {
	Add(ctx context.Context, u *domain.User) error
	GetByID(ctx context.Context, id string) (*domain.User, error)
	GetByEmail(ctx context.Context, email string) (*domain.User, error)
	Update(ctx context.Context, u *domain.User) error
	Delete(ctx context.Context, id string) error
	// List zwraca stronę wyników i łączną liczbę kont spełniających kryteria.
	List(ctx context.Context, q UserQuery) ([]*domain.User, int, error)
	Count(ctx context.Context, role domain.Role) (int, error)
}

// SubscriptionRepository - dostęp do subskrypcji.
type SubscriptionRepository interface {
	Add(ctx context.Context, s *domain.Subscription) error
	GetByID(ctx context.Context, id string) (*domain.Subscription, error)
	ListByUser(ctx context.Context, userID string) ([]*domain.Subscription, error)
	ListActive(ctx context.Context) ([]*domain.Subscription, error)
	ListDue(ctx context.Context, day time.Time) ([]*domain.Subscription, error)
	Update(ctx context.Context, s *domain.Subscription) error
	Delete(ctx context.Context, id string) error
	DeleteByUser(ctx context.Context, userID string) error
	CountByUser(ctx context.Context, userID string) (int, error)
	Count(ctx context.Context) (int, error)
	CountByCategory(ctx context.Context, categoryID string) (int, error)
	// ReassignCategory przenosi subskrypcje z kategorii from do to
	// (usuwanie kategorii przez administratora).
	ReassignCategory(ctx context.Context, from, to string) (int, error)
}

// CategoryRepository - dostęp do słownika kategorii.
type CategoryRepository interface {
	List(ctx context.Context) ([]domain.Category, error)
	Get(ctx context.Context, id string) (domain.Category, error)
	Add(ctx context.Context, c domain.Category) error
	Update(ctx context.Context, c domain.Category) error
	Delete(ctx context.Context, id string) error
	ExistAll(ctx context.Context, ids []string) (bool, error)
}

// PaymentQuery - filtr historii płatności.
type PaymentQuery struct {
	From, To       time.Time // zero = bez ograniczenia; To włącznie
	SubscriptionID string
}

// PaymentRepository - dostęp do historii płatności.
type PaymentRepository interface {
	Add(ctx context.Context, p *domain.Payment) error
	ListByUser(ctx context.Context, userID string, q PaymentQuery) ([]*domain.Payment, error)
	GetByID(ctx context.Context, id string) (*domain.Payment, error)
	Update(ctx context.Context, p *domain.Payment) error
	Delete(ctx context.Context, id string) error
	// Exists - czy subskrypcja ma już wpis z daną datą (bez duplikatów
	// przy uzupełnianiu historii i imporcie CSV).
	Exists(ctx context.Context, subscriptionID string, date time.Time) (bool, error)
	DeleteBySubscription(ctx context.Context, subscriptionID string) error
	DeleteByUser(ctx context.Context, userID string) error
	Count(ctx context.Context) (int, error)
}

// NotificationQuery - filtr listy powiadomień użytkownika.
type NotificationQuery struct {
	Channel    domain.Channel // "" = wszystkie
	UnreadOnly bool
	Limit      int
}

// NotificationRepository - wysłane powiadomienia (e-mail i push).
type NotificationRepository interface {
	Add(ctx context.Context, n *domain.Notification) error
	ExistsKey(ctx context.Context, key string) (bool, error)
	ListByUser(ctx context.Context, userID string, q NotificationQuery) ([]*domain.Notification, error)
	CountUnread(ctx context.Context, userID string) (int, error)
	MarkRead(ctx context.Context, userID, id string, at time.Time) error
	MarkAllRead(ctx context.Context, userID string, at time.Time) error
	DeleteByUser(ctx context.Context, userID string) error
}

// CurrencyRepository - słownik walut wraz z kursami.
type CurrencyRepository interface {
	List(ctx context.Context) ([]domain.CurrencyRate, error)
	Get(ctx context.Context, code domain.Currency) (domain.CurrencyRate, error)
	Add(ctx context.Context, r domain.CurrencyRate) error
	Update(ctx context.Context, r domain.CurrencyRate) error
}

// SessionRepository - sesje logowania.
type SessionRepository interface {
	Add(ctx context.Context, s *domain.Session) error
	GetByTokenHash(ctx context.Context, hash string) (*domain.Session, error)
	ListByUser(ctx context.Context, userID string) ([]*domain.Session, error)
	Touch(ctx context.Context, id string, at time.Time) error
	Delete(ctx context.Context, id string) error
	// DeleteByUser usuwa sesje użytkownika z wyjątkiem exceptID ("" = wszystkie).
	DeleteByUser(ctx context.Context, userID, exceptID string) error
	DeleteExpired(ctx context.Context, now time.Time) (int, error)
}

// EventRepository - dziennik systemowy.
type EventRepository interface {
	Add(ctx context.Context, e *domain.SystemEvent) error
	List(ctx context.Context, level domain.EventLevel, limit int) ([]*domain.SystemEvent, error)
	DeleteBefore(ctx context.Context, t time.Time) (int, error)
}

// Repositories - komplet repozytoriów jednej implementacji (składany w
// korzeniu kompozycji i przekazywany do serwisów).
type Repositories struct {
	Users         UserRepository
	Subscriptions SubscriptionRepository
	Categories    CategoryRepository
	Payments      PaymentRepository
	Notifications NotificationRepository
	Currencies    CurrencyRepository
	Sessions      SessionRepository
	Events        EventRepository
	Close         func() error
}
