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
	// Add i Update zapisują też uczestników (Members) i kategorie każdego
	// z nich - subskrypcja jest jednym agregatem.
	Add(ctx context.Context, s *domain.Subscription) error
	GetByID(ctx context.Context, id string) (*domain.Subscription, error)
	// ListByUser - subskrypcje użytkownika: własne oraz te, do których go
	// zaproszono (w każdym statusie zaproszenia).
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

// CategoryRepository - dostęp do kategorii: systemowych (słownik
// administratora) i własnych kategorii użytkowników.
type CategoryRepository interface {
	// List - kategorie systemowe oraz własne kategorie użytkownika ownerID
	// ("" = tylko systemowe).
	List(ctx context.Context, ownerID string) ([]domain.Category, error)
	Get(ctx context.Context, id string) (domain.Category, error)
	Add(ctx context.Context, c domain.Category) error
	Update(ctx context.Context, c domain.Category) error
	Delete(ctx context.Context, id string) error
	// ExistAll - czy wszystkie kategorie istnieją i są widoczne dla ownerID.
	ExistAll(ctx context.Context, ownerID string, ids []string) (bool, error)
	CountByOwner(ctx context.Context, ownerID string) (int, error)
}

// PlanTypeRepository - typy subskrypcji (np. Premium) definiowane przez
// użytkowników.
type PlanTypeRepository interface {
	ListByUser(ctx context.Context, userID string) ([]*domain.PlanType, error)
	Get(ctx context.Context, id string) (*domain.PlanType, error)
	Add(ctx context.Context, t *domain.PlanType) error
	Update(ctx context.Context, t *domain.PlanType) error
	Delete(ctx context.Context, id string) error
	// CountUsage - liczba subskrypcji z danym typem.
	CountUsage(ctx context.Context, id string) (int, error)
}

// CatalogRepository - katalog popularnych usług z planami i cenami.
type CatalogRepository interface {
	// List - usługi z planami; activeOnly = tylko widoczne dla użytkowników.
	List(ctx context.Context, activeOnly bool) ([]*domain.CatalogEntry, error)
	Get(ctx context.Context, id string) (*domain.CatalogEntry, error)
	// Save dodaje albo nadpisuje usługę razem z planami i cenami.
	Save(ctx context.Context, e *domain.CatalogEntry) error
	Delete(ctx context.Context, id string) error
	Count(ctx context.Context) (int, error)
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

// TicketRepository - zgłoszenia do administratora.
type TicketRepository interface {
	Add(ctx context.Context, t *domain.SupportTicket) error
	GetByID(ctx context.Context, id string) (*domain.SupportTicket, error)
	ListByUser(ctx context.Context, userID string) ([]*domain.SupportTicket, error)
	List(ctx context.Context, status domain.TicketStatus) ([]*domain.SupportTicket, error)
	Update(ctx context.Context, t *domain.SupportTicket) error
	CountByStatus(ctx context.Context, status domain.TicketStatus) (int, error)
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
	PlanTypes     PlanTypeRepository
	Catalog       CatalogRepository
	Payments      PaymentRepository
	Notifications NotificationRepository
	Currencies    CurrencyRepository
	Sessions      SessionRepository
	Tickets       TicketRepository
	Events        EventRepository
	Close         func() error
}
