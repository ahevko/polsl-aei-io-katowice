package service

import (
	"context"
	"errors"
	"time"

	"github.com/ahevko/polsl-aei-io-katowice/backend/internal/domain"
	"github.com/ahevko/polsl-aei-io-katowice/backend/internal/notify"
	"github.com/ahevko/polsl-aei-io-katowice/backend/internal/repository"
	"github.com/ahevko/polsl-aei-io-katowice/backend/internal/security"
)

// ResetCodeTTL - ważność kodu do zmiany hasła.
const ResetCodeTTL = 15 * time.Minute

// AccountSettings - zmiany profilu (nil = bez zmian).
type AccountSettings struct {
	BaseCurrency *string
	Language     *string
	BudgetMinor  *int64
}

// AccountExport - komplet danych użytkownika (prawo dostępu do danych, RODO).
type AccountExport struct {
	ExportedAt    time.Time               `json:"exportedAt"`
	User          *domain.User            `json:"user"`
	Subscriptions []*domain.Subscription  `json:"subscriptions"`
	Payments      []*domain.Payment       `json:"payments"`
	Notifications []*domain.Notification  `json:"notifications"`
	Tickets       []*domain.SupportTicket `json:"supportTickets"`
}

// AccountService - UC z diagramu "Uwierzytelnianie i konto użytkownika":
// Ustaw walutę domyślną, Zmień hasło, Zresetuj hasło, Usuń konto (include:
// Potwierdź usunięcie konta) oraz "Skonfiguruj powiadomienia".
type AccountService struct {
	repos      repository.Repositories
	hasher     security.PasswordHasher
	sessions   *SessionService
	resetCodes *security.ResetCodeStore
	notifier   notify.Notifier
	currencies *CurrencyService
	events     *EventLog
	clock      Clock
}

func NewAccountService(repos repository.Repositories, hasher security.PasswordHasher, sessions *SessionService,
	resetCodes *security.ResetCodeStore, notifier notify.Notifier, currencies *CurrencyService, events *EventLog, clock Clock) *AccountService {
	return &AccountService{repos: repos, hasher: hasher, sessions: sessions, resetCodes: resetCodes, notifier: notifier,
		currencies: currencies, events: events, clock: clock}
}

// Get zwraca profil użytkownika.
func (s *AccountService) Get(ctx context.Context, userID string) (*domain.User, error) {
	return s.repos.Users.GetByID(ctx, userID)
}

// UpdateSettings - UC "Ustaw walutę domyślną" + język i miesięczny budżet.
func (s *AccountService) UpdateSettings(ctx context.Context, userID string, in AccountSettings) (*domain.User, error) {
	u, err := s.repos.Users.GetByID(ctx, userID)
	if err != nil {
		return nil, err
	}
	if in.BaseCurrency != nil {
		c, err := domain.ParseCurrency(*in.BaseCurrency)
		if err != nil {
			return nil, err
		}
		if c != u.BaseCurrency {
			if err := s.currencies.RequireAvailable(ctx, c, false); err != nil {
				return nil, err
			}
		}
		if err := u.ChangeBaseCurrency(c); err != nil {
			return nil, err
		}
	}
	if in.Language != nil {
		if err := u.SetLanguage(*in.Language); err != nil {
			return nil, err
		}
	}
	if in.BudgetMinor != nil {
		if err := u.SetBudget(*in.BudgetMinor); err != nil {
			return nil, err
		}
	}
	return u, s.repos.Users.Update(ctx, u)
}

// ChangePassword - UC "Zmień hasło" (include: Waliduj dane konta). Pozostałe
// sesje są wylogowywane, a na e-mail trafia ostrzeżenie.
func (s *AccountService) ChangePassword(ctx context.Context, userID, currentSessionID, current, newPassword string) error {
	u, err := s.repos.Users.GetByID(ctx, userID)
	if err != nil {
		return err
	}
	if !s.hasher.Verify(current, u.PasswordHash) {
		return domain.NewValidationError("currentPassword", "password_incorrect", "obecne hasło jest niepoprawne", nil)
	}
	if current == newPassword {
		return domain.NewValidationError("newPassword", "password_same", "nowe hasło musi różnić się od obecnego", nil)
	}
	if err := s.setPassword(ctx, u, newPassword, "newPassword"); err != nil {
		return err
	}
	if err := s.sessions.RevokeAll(ctx, userID, currentSessionID); err != nil {
		return err
	}
	subject, body := notify.PasswordChanged(u.Language)
	s.sendEmail(ctx, notify.Message{To: u.Email, Subject: subject, Body: body})
	return nil
}

// RequestPasswordReset - pierwszy krok UC "Zresetuj hasło" (extend do
// "Zaloguj się"): wysyła kod na e-mail. Dla nieistniejącego konta też
// kończy się sukcesem, żeby nie zdradzać, które adresy są zarejestrowane.
func (s *AccountService) RequestPasswordReset(ctx context.Context, email, ip string) error {
	email = domain.NormalizeEmail(email)
	if err := domain.ValidateEmail(email); err != nil {
		return err
	}
	u, err := s.repos.Users.GetByEmail(ctx, email)
	if errors.Is(err, domain.ErrNotFound) {
		return nil
	}
	if err != nil {
		return err
	}
	code, err := s.resetCodes.Issue(u.ID)
	if err != nil {
		return err
	}
	subject, body := notify.ResetCode(u.Language, code, int(ResetCodeTTL.Minutes()))
	return s.notifier.Send(ctx, notify.Message{To: u.Email, Subject: subject, Body: body})
}

// ResetPassword - drugi krok: kod z e-maila + nowe hasło. Wylogowuje
// wszystkie sesje użytkownika.
func (s *AccountService) ResetPassword(ctx context.Context, email, code, newPassword string) error {
	u, err := s.repos.Users.GetByEmail(ctx, domain.NormalizeEmail(email))
	if err != nil || !s.resetCodes.Verify(u.ID, code) {
		return domain.NewValidationError("code", "reset_code_invalid", "kod jest niepoprawny albo wygasł", nil)
	}
	if err := s.setPassword(ctx, u, newPassword, "newPassword"); err != nil {
		return err
	}
	if err := s.sessions.RevokeAll(ctx, u.ID, ""); err != nil {
		return err
	}
	s.events.Info(ctx, EventPasswordReset, notify.MaskEmail(u.Email), "hasło ustawione kodem z e-maila")
	return nil
}

func (s *AccountService) setPassword(ctx context.Context, u *domain.User, pw, field string) error {
	if err := domain.ValidatePassword(pw, u.Email); err != nil {
		var ve *domain.ValidationError
		if errors.As(err, &ve) {
			ve.Field = field
		}
		return err
	}
	hash, err := s.hasher.Hash(pw)
	if err != nil {
		return err
	}
	u.PasswordHash = hash
	return s.repos.Users.Update(ctx, u)
}

// DeleteAccount - UC "Usuń konto" z "Potwierdź usunięcie konta" (hasło).
// Usuwa wszystkie dane użytkownika i jego sesje.
func (s *AccountService) DeleteAccount(ctx context.Context, userID, password string) error {
	u, err := s.repos.Users.GetByID(ctx, userID)
	if err != nil {
		return err
	}
	if u.IsAdmin() {
		return domain.ErrForbidden
	}
	if !s.hasher.Verify(password, u.PasswordHash) {
		return domain.NewValidationError("password", "password_incorrect", "hasło jest niepoprawne - konto nie zostało usunięte", nil)
	}
	r := s.repos
	for _, step := range []func(context.Context, string) error{
		r.Notifications.DeleteByUser, r.Payments.DeleteByUser, r.Subscriptions.DeleteByUser,
	} {
		if err := step(ctx, userID); err != nil {
			return err
		}
	}
	if err := s.sessions.RevokeAll(ctx, userID, ""); err != nil {
		return err
	}
	if err := r.Users.Delete(ctx, userID); err != nil {
		return err
	}
	s.events.Info(ctx, EventAccountDelete, notify.MaskEmail(u.Email), "użytkownik usunął konto")
	return nil
}

// UpdateNotificationSettings - UC "Skonfiguruj powiadomienia".
func (s *AccountService) UpdateNotificationSettings(ctx context.Context, userID string, enabled bool, days []int, email, push bool) (*domain.User, error) {
	u, err := s.repos.Users.GetByID(ctx, userID)
	if err != nil {
		return nil, err
	}
	if err := u.UpdateNotificationSettings(enabled, days, email, push); err != nil {
		return nil, err
	}
	return u, s.repos.Users.Update(ctx, u)
}

// Export zbiera wszystkie dane użytkownika do pliku JSON.
func (s *AccountService) Export(ctx context.Context, userID string) (*AccountExport, error) {
	u, err := s.repos.Users.GetByID(ctx, userID)
	if err != nil {
		return nil, err
	}
	out := &AccountExport{ExportedAt: s.clock.Now(), User: u}
	if out.Subscriptions, err = s.repos.Subscriptions.ListByUser(ctx, userID); err != nil {
		return nil, err
	}
	if out.Payments, err = s.repos.Payments.ListByUser(ctx, userID, repository.PaymentQuery{}); err != nil {
		return nil, err
	}
	if out.Notifications, err = s.repos.Notifications.ListByUser(ctx, userID, repository.NotificationQuery{Limit: 10_000}); err != nil {
		return nil, err
	}
	if out.Tickets, err = s.repos.Tickets.ListByUser(ctx, userID); err != nil {
		return nil, err
	}
	return out, nil
}

func (s *AccountService) sendEmail(ctx context.Context, m notify.Message) {
	if err := s.notifier.Send(ctx, m); err != nil {
		s.events.Warn(ctx, EventEmailFailed, notify.MaskEmail(m.To), "nie wysłano e-maila: %v", err)
	}
}
