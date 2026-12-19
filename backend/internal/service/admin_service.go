package service

import (
	"context"
	"strings"
	"time"

	"github.com/ahevko/polsl-aei-io-katowice/backend/internal/domain"
	"github.com/ahevko/polsl-aei-io-katowice/backend/internal/notify"
	"github.com/ahevko/polsl-aei-io-katowice/backend/internal/repository"
)

// SystemInfo - stałe informacje o instancji (ustawiane w main).
type SystemInfo struct {
	Version     string
	Database    string // sqlite (w etapie 5 także postgres)
	EmailMode   string // na razie zawsze simulator
	StartedAt   time.Time
	PingDB      func(ctx context.Context) error
	RatesSource string
}

// AdminStats - pulpit administratora.
type AdminStats struct {
	Users, Admins, Subscriptions, Payments int
	OpenTickets, InProgressTickets         int
	DatabaseOK                             bool
	RatesUpdatedAt                         time.Time
	Worker                                 WorkerStatus
	Info                                   SystemInfo
}

// UserView - konto widziane przez administratora (bez danych finansowych:
// subskrypcje są prywatne, administrator widzi tylko ich liczbę).
type UserView struct {
	User          *domain.User
	Subscriptions int
	Tickets       int
}

// AdminService - UC "Przeglądaj konta użytkowników", moderacja kont
// (blokada) i informacje o stanie systemu.
type AdminService struct {
	repos    repository.Repositories
	sessions *SessionService
	worker   *BillingWorker
	rates    *CurrencyService
	events   *EventLog
	clock    Clock
	info     SystemInfo
}

func NewAdminService(repos repository.Repositories, sessions *SessionService, worker *BillingWorker, rates *CurrencyService,
	events *EventLog, clock Clock, info SystemInfo) *AdminService {
	return &AdminService{repos: repos, sessions: sessions, worker: worker, rates: rates, events: events, clock: clock, info: info}
}

// Stats zbiera liczby do pulpitu administratora.
func (s *AdminService) Stats(ctx context.Context) (*AdminStats, error) {
	r := s.repos
	st := &AdminStats{Info: s.info, Worker: s.worker.Status()}
	var err error
	if st.Users, err = r.Users.Count(ctx, domain.RoleUser); err != nil {
		return nil, err
	}
	if st.Admins, err = r.Users.Count(ctx, domain.RoleAdmin); err != nil {
		return nil, err
	}
	if st.Subscriptions, err = r.Subscriptions.Count(ctx); err != nil {
		return nil, err
	}
	if st.Payments, err = r.Payments.Count(ctx); err != nil {
		return nil, err
	}
	if st.OpenTickets, err = r.Tickets.CountByStatus(ctx, domain.TicketOpen); err != nil {
		return nil, err
	}
	if st.InProgressTickets, err = r.Tickets.CountByStatus(ctx, domain.TicketInProgress); err != nil {
		return nil, err
	}
	if st.RatesUpdatedAt, err = s.rates.LastUpdate(ctx); err != nil {
		return nil, err
	}
	st.DatabaseOK = s.info.PingDB == nil || s.info.PingDB(ctx) == nil
	return st, nil
}

// Users - lista kont z wyszukiwaniem po e-mailu.
func (s *AdminService) Users(ctx context.Context, q repository.UserQuery) ([]UserView, int, error) {
	q.Search = strings.TrimSpace(q.Search)
	if q.Limit <= 0 || q.Limit > 100 {
		q.Limit = 25
	}
	if q.Offset < 0 {
		q.Offset = 0
	}
	users, total, err := s.repos.Users.List(ctx, q)
	if err != nil {
		return nil, 0, err
	}
	out := make([]UserView, 0, len(users))
	for _, u := range users {
		v := UserView{User: u}
		if v.Subscriptions, err = s.repos.Subscriptions.CountByUser(ctx, u.ID); err != nil {
			return nil, 0, err
		}
		tickets, err := s.repos.Tickets.ListByUser(ctx, u.ID)
		if err != nil {
			return nil, 0, err
		}
		v.Tickets = len(tickets)
		out = append(out, v)
	}
	return out, total, nil
}

// SetBlocked blokuje / odblokowuje konto (moderacja). Zablokowany
// użytkownik zostaje od razu wylogowany ze wszystkich urządzeń.
func (s *AdminService) SetBlocked(ctx context.Context, actor, userID string, blocked bool) (*domain.User, error) {
	u, err := s.repos.Users.GetByID(ctx, userID)
	if err != nil {
		return nil, err
	}
	if blocked {
		if err := u.Block(); err != nil {
			return nil, err
		}
	} else {
		u.Unblock()
	}
	if err := s.repos.Users.Update(ctx, u); err != nil {
		return nil, err
	}
	if blocked {
		if err := s.sessions.RevokeAll(ctx, u.ID, ""); err != nil {
			return nil, err
		}
	}
	verb := "odblokowano"
	if blocked {
		verb = "zablokowano"
	}
	s.events.Info(ctx, EventAdminAction, actor, "%s konto %s", verb, notify.MaskEmail(u.Email))
	return u, nil
}

// RunWorker - ręczne rozliczenie na dziś (np. po awarii harmonogramu).
func (s *AdminService) RunWorker(ctx context.Context, actor string) (WorkerReport, error) {
	s.events.Info(ctx, EventAdminAction, actor, "ręczne uruchomienie Workera")
	return s.worker.RunOnce(ctx, s.clock.Now())
}

// --- zgłoszenia ------------------------------------------------------------------

// TicketView - zgłoszenie wraz z adresem autora (panel administratora).
type TicketView struct {
	Ticket    *domain.SupportTicket
	UserEmail string
}

// SupportService - zgłaszanie problemów przez użytkowników i ich obsługa
// przez administratora (WSS: pomoc techniczna, obsługa błędów).
type SupportService struct {
	tickets       repository.TicketRepository
	users         repository.UserRepository
	notifications *NotificationService
	events        *EventLog
	clock         Clock
}

func NewSupportService(tickets repository.TicketRepository, users repository.UserRepository, notifications *NotificationService,
	events *EventLog, clock Clock) *SupportService {
	return &SupportService{tickets: tickets, users: users, notifications: notifications, events: events, clock: clock}
}

// Create - użytkownik wysyła zgłoszenie.
func (s *SupportService) Create(ctx context.Context, u *domain.User, cat, subject, message string) (*domain.SupportTicket, error) {
	t, err := domain.NewSupportTicket(u.ID, domain.TicketCategory(strings.ToUpper(cat)), subject, message, s.clock.Now())
	if err != nil {
		return nil, err
	}
	if err := s.tickets.Add(ctx, t); err != nil {
		return nil, err
	}
	s.events.Info(ctx, EventTicketCreated, notify.MaskEmail(u.Email), "nowe zgłoszenie (%s): %s", t.Category, t.Subject)
	return t, nil
}

// Mine - zgłoszenia użytkownika.
func (s *SupportService) Mine(ctx context.Context, userID string) ([]*domain.SupportTicket, error) {
	return s.tickets.ListByUser(ctx, userID)
}

// List - zgłoszenia dla administratora (opcjonalnie wg statusu).
func (s *SupportService) List(ctx context.Context, status string) ([]TicketView, error) {
	var st domain.TicketStatus
	if status != "" {
		var err error
		if st, err = domain.ParseTicketStatus(status); err != nil {
			return nil, err
		}
	}
	list, err := s.tickets.List(ctx, st)
	if err != nil {
		return nil, err
	}
	emails := map[string]string{}
	out := make([]TicketView, 0, len(list))
	for _, t := range list {
		email, ok := emails[t.UserID]
		if !ok {
			if u, err := s.users.GetByID(ctx, t.UserID); err == nil {
				email = u.Email
			}
			emails[t.UserID] = email
		}
		out = append(out, TicketView{Ticket: t, UserEmail: email})
	}
	return out, nil
}

// Answer - administrator zmienia status i odpowiada; autor dostaje
// powiadomienie w aplikacji i e-mail.
func (s *SupportService) Answer(ctx context.Context, actor, id, status, reply string) (*domain.SupportTicket, error) {
	t, err := s.tickets.GetByID(ctx, id)
	if err != nil {
		return nil, err
	}
	st, err := domain.ParseTicketStatus(status)
	if err != nil {
		return nil, err
	}
	replied, err := t.Answer(st, reply, s.clock.Now())
	if err != nil {
		return nil, err
	}
	if err := s.tickets.Update(ctx, t); err != nil {
		return nil, err
	}
	if replied {
		if u, err := s.users.GetByID(ctx, t.UserID); err == nil {
			title, body := notify.SupportReply(u.Language, t.Subject, t.AdminReply)
			if err := s.notifications.Notify(ctx, u, domain.KindSupport, title, body, true); err != nil {
				return nil, err
			}
		}
	}
	s.events.Info(ctx, EventAdminAction, actor, "zgłoszenie %q -> %s", t.Subject, t.Status)
	return t, nil
}
