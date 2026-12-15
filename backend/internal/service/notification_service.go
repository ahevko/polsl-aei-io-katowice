package service

import (
	"context"
	"errors"
	"time"

	"github.com/ahevko/polsl-aei-io-katowice/backend/internal/domain"
	"github.com/ahevko/polsl-aei-io-katowice/backend/internal/notify"
	"github.com/ahevko/polsl-aei-io-katowice/backend/internal/repository"
)

// NotificationService - UC z diagramu "Powiadomienia i rozliczanie cykli
// płatności": Wyślij przypomnienie o płatności (uogólnienie: e-mail / push)
// oraz skrzynka powiadomień użytkownika w aplikacji.
type NotificationService struct {
	subs          repository.SubscriptionRepository
	users         repository.UserRepository
	notifications repository.NotificationRepository
	notifier      notify.Notifier
	events        *EventLog
	clock         Clock
}

func NewNotificationService(subs repository.SubscriptionRepository, users repository.UserRepository,
	notifications repository.NotificationRepository, notifier notify.Notifier, events *EventLog, clock Clock) *NotificationService {
	return &NotificationService{subs: subs, users: users, notifications: notifications, notifier: notifier, events: events, clock: clock}
}

// SendReminders wysyła przypomnienia dla płatności przypadających za N dni,
// gdzie N i kanały (e-mail, push) bierzemy z ustawień użytkownika.
// Wstrzymane subskrypcje są pomijane; duplikaty blokuje klucz powiadomienia.
func (s *NotificationService) SendReminders(ctx context.Context, today time.Time) (int, error) {
	today = domain.DateOnly(today)
	subs, err := s.subs.ListActive(ctx)
	if err != nil {
		return 0, err
	}
	sent := 0
	users := map[string]*domain.User{}
	for _, sub := range subs {
		// przypomnienie dostaje właściciel i każdy zaakceptowany uczestnik
		// (z kwotą swojego udziału)
		recipients := []string{sub.UserID}
		for _, m := range sub.Members {
			if m.Status == domain.MemberAccepted {
				recipients = append(recipients, m.UserID)
			}
		}
		for _, uid := range recipients {
			u, ok := users[uid]
			if !ok {
				if u, err = s.users.GetByID(ctx, uid); err != nil {
					continue
				}
				users[uid] = u
			}
			n, err := s.remind(ctx, u, sub, today)
			sent += n
			if err != nil {
				return sent, err
			}
		}
	}
	return sent, nil
}

// remind wysyła użytkownikowi przypomnienia o jednej subskrypcji w dniach
// i kanałach z jego ustawień.
func (s *NotificationService) remind(ctx context.Context, u *domain.User, sub *domain.Subscription, today time.Time) (int, error) {
	if !u.NotifyEnabled || u.Blocked {
		return 0, nil
	}
	days := u.ReminderDays
	if len(days) == 0 {
		days = domain.DefaultReminderDays
	}
	sent := 0
	for _, d := range days {
		if !sub.NextPaymentDate.Equal(today.AddDate(0, 0, d)) {
			continue
		}
		title, body := notify.Reminder(u.Language, sub.Name, d, sub.NextPaymentDate, sub.PriceFor(u.ID, false))
		for _, ch := range []domain.Channel{domain.ChannelEmail, domain.ChannelPush} {
			if (ch == domain.ChannelEmail && !u.NotifyEmail) || (ch == domain.ChannelPush && !u.NotifyPush) {
				continue
			}
			ok, err := s.deliver(ctx, u, sub, d, ch, title, body)
			if err != nil {
				return sent, err
			}
			if ok {
				sent++
			}
		}
	}
	return sent, nil
}

// deliver wysyła jedno przypomnienie danym kanałem (UC "Wyślij przypomnienie
// e-mail" / "Wyślij powiadomienie push") i zapisuje je w rejestrze.
func (s *NotificationService) deliver(ctx context.Context, u *domain.User, sub *domain.Subscription, days int, ch domain.Channel, title, body string) (bool, error) {
	key := domain.NotificationKey(sub.ID, u.ID, sub.NextPaymentDate, days, ch)
	if done, err := s.notifications.ExistsKey(ctx, key); err != nil || done {
		return false, err
	}
	now := s.clock.Now()
	n := &domain.Notification{ID: domain.NewID(), UserID: u.ID, SubscriptionID: sub.ID, Kind: domain.KindReminder, Channel: ch,
		DaysBefore: days, Title: title, Body: body, SentAt: now, DedupeKey: key}
	pd := sub.NextPaymentDate
	n.PaymentDate = &pd
	if ch == domain.ChannelEmail {
		if err := s.notifier.Send(ctx, notify.Message{To: u.Email, Subject: title, Body: body}); err != nil {
			s.events.Warn(ctx, EventEmailFailed, notify.MaskEmail(u.Email), "nie wysłano przypomnienia: %v", err)
			return false, nil // spróbujemy przy następnym przebiegu Workera
		}
		n.ReadAt = &now // e-mail nie trafia do skrzynki w aplikacji jako nieprzeczytany
	}
	if err := s.notifications.Add(ctx, n); err != nil {
		if errors.Is(err, domain.ErrConflict) {
			return false, nil
		}
		return false, err
	}
	return true, nil
}

// Notify wysyła użytkownikowi powiadomienie w aplikacji i opcjonalnie e-mail
// (np. odpowiedź administratora na zgłoszenie).
func (s *NotificationService) Notify(ctx context.Context, u *domain.User, kind domain.NotificationKind, title, body string, email bool) error {
	return s.NotifyAbout(ctx, u, "", kind, title, body, email)
}

// NotifyAbout - jak Notify, ale powiadomienie wskazuje subskrypcję (np.
// zaproszenie do współdzielenia otwiera jej szczegóły).
func (s *NotificationService) NotifyAbout(ctx context.Context, u *domain.User, subscriptionID string, kind domain.NotificationKind, title, body string, email bool) error {
	if u.Blocked {
		return nil
	}
	now := s.clock.Now()
	n := &domain.Notification{ID: domain.NewID(), UserID: u.ID, SubscriptionID: subscriptionID, Kind: kind, Channel: domain.ChannelPush,
		Title: title, Body: body, SentAt: now}
	if err := s.notifications.Add(ctx, n); err != nil {
		return err
	}
	if email && u.NotifyEmail {
		if err := s.notifier.Send(ctx, notify.Message{To: u.Email, Subject: title, Body: body}); err != nil {
			s.events.Warn(ctx, EventEmailFailed, notify.MaskEmail(u.Email), "nie wysłano e-maila: %v", err)
		}
	}
	return nil
}

// Inbox - powiadomienia użytkownika (najnowsze na początku) i liczba
// nieprzeczytanych powiadomień push.
func (s *NotificationService) Inbox(ctx context.Context, userID string, q repository.NotificationQuery) ([]*domain.Notification, int, error) {
	if q.Limit <= 0 || q.Limit > 200 {
		q.Limit = 100
	}
	list, err := s.notifications.ListByUser(ctx, userID, q)
	if err != nil {
		return nil, 0, err
	}
	unread, err := s.notifications.CountUnread(ctx, userID)
	return list, unread, err
}

// UnreadCount - licznik przy ikonie dzwonka.
func (s *NotificationService) UnreadCount(ctx context.Context, userID string) (int, error) {
	return s.notifications.CountUnread(ctx, userID)
}

// MarkRead oznacza powiadomienie jako przeczytane.
func (s *NotificationService) MarkRead(ctx context.Context, userID, id string) error {
	return s.notifications.MarkRead(ctx, userID, id, s.clock.Now())
}

// MarkAllRead oznacza wszystkie powiadomienia jako przeczytane.
func (s *NotificationService) MarkAllRead(ctx context.Context, userID string) error {
	return s.notifications.MarkAllRead(ctx, userID, s.clock.Now())
}
