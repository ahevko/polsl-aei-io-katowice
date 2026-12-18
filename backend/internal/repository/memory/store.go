// Package memory - implementacja repozytoriów w pamięci operacyjnej.
// Używana w testach jednostkowych serwisów oraz do szybkiego uruchomienia
// aplikacji bez bazy danych (flaga -db memory). Dane znikają po restarcie.
package memory

import (
	"sort"
	"sync"

	"github.com/ahevko/polsl-aei-io-katowice/backend/internal/domain"
	"github.com/ahevko/polsl-aei-io-katowice/backend/internal/repository"
)

// Store - współdzielony magazyn danych wszystkich repozytoriów in-memory.
// Dostęp chroniony muteksem (Worker działa równolegle z obsługą żądań HTTP).
type Store struct {
	mu            sync.RWMutex
	users         map[string]domain.User
	subscriptions map[string]domain.Subscription
	categories    map[string]domain.Category
	planTypes     map[string]domain.PlanType
	catalog       map[string]domain.CatalogEntry
	payments      map[string]domain.Payment
	notifications map[string]domain.Notification
	currencies    map[domain.Currency]domain.CurrencyRate
	sessions      map[string]domain.Session
	tickets       map[string]domain.SupportTicket
	events        []domain.SystemEvent
}

// NewStore tworzy pusty magazyn.
func NewStore() *Store {
	return &Store{
		users:         map[string]domain.User{},
		subscriptions: map[string]domain.Subscription{},
		categories:    map[string]domain.Category{},
		planTypes:     map[string]domain.PlanType{},
		catalog:       map[string]domain.CatalogEntry{},
		payments:      map[string]domain.Payment{},
		notifications: map[string]domain.Notification{},
		currencies:    map[domain.Currency]domain.CurrencyRate{},
		sessions:      map[string]domain.Session{},
		tickets:       map[string]domain.SupportTicket{},
	}
}

// New zwraca komplet repozytoriów działających na jednym magazynie.
func New() repository.Repositories {
	s := NewStore()
	return repository.Repositories{
		Users:         &UserRepository{s},
		Subscriptions: &SubscriptionRepository{s},
		Categories:    &CategoryRepository{s},
		PlanTypes:     &PlanTypeRepository{s},
		Catalog:       &CatalogRepository{s},
		Payments:      &PaymentRepository{s},
		Notifications: &NotificationRepository{s},
		Currencies:    &CurrencyRepository{s},
		Sessions:      &SessionRepository{s},
		Tickets:       &TicketRepository{s},
		Events:        &EventRepository{s},
		Close:         func() error { return nil },
	}
}

// --- kopie, żeby wywołujący nie modyfikował danych magazynu -------------------

func cloneUser(u domain.User) *domain.User {
	u.ReminderDays = append([]int(nil), u.ReminderDays...)
	if u.LastLoginAt != nil {
		t := *u.LastLoginAt
		u.LastLoginAt = &t
	}
	return &u
}

func cloneSub(s domain.Subscription) *domain.Subscription {
	s.CategoryIDs = append([]string(nil), s.CategoryIDs...)
	members := make([]domain.Member, len(s.Members))
	for i, m := range s.Members {
		m.CategoryIDs = append([]string(nil), m.CategoryIDs...)
		if m.RespondedAt != nil {
			t := *m.RespondedAt
			m.RespondedAt = &t
		}
		members[i] = m
	}
	s.Members = members
	return &s
}

// withRefs uzupełnia pola tylko do odczytu (nazwa typu, e-maile uczestników)
// tak, jak robi to złączenie tabel w bazie. Wymaga blokady magazynu.
func (st *Store) withRefs(s *domain.Subscription) *domain.Subscription {
	s.TypeName = ""
	if t, ok := st.planTypes[s.TypeID]; ok && s.TypeID != "" {
		s.TypeName = t.Name
	} else {
		s.TypeID = ""
	}
	for i := range s.Members {
		s.Members[i].Email = st.users[s.Members[i].UserID].Email
	}
	s.OwnerEmail = st.users[s.UserID].Email
	return s
}

func cloneCategory(c domain.Category) domain.Category {
	m := make(map[string]string, len(c.Translations))
	for k, v := range c.Translations {
		m[k] = v
	}
	c.Translations = m
	return c
}

func cloneNotification(n domain.Notification) *domain.Notification {
	if n.ReadAt != nil {
		t := *n.ReadAt
		n.ReadAt = &t
	}
	if n.PaymentDate != nil {
		t := *n.PaymentDate
		n.PaymentDate = &t
	}
	return &n
}

func sortedKeys[V any](m map[string]V) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}
