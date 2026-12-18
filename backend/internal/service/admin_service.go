package service

import (
	"context"
	"strings"

	"github.com/ahevko/polsl-aei-io-katowice/backend/internal/domain"
	"github.com/ahevko/polsl-aei-io-katowice/backend/internal/notify"
	"github.com/ahevko/polsl-aei-io-katowice/backend/internal/repository"
)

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
