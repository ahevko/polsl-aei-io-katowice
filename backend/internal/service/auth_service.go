package service

import (
	"context"
	"errors"

	"github.com/ahevko/polsl-aei-io-katowice/backend/internal/domain"
	"github.com/ahevko/polsl-aei-io-katowice/backend/internal/notify"
	"github.com/ahevko/polsl-aei-io-katowice/backend/internal/repository"
	"github.com/ahevko/polsl-aei-io-katowice/backend/internal/security"
)

// LoginResult - wynik poprawnego logowania.
type LoginResult struct {
	Token   string
	Session *domain.Session
	User    *domain.User
}

// AuthService - UC: Zarejestruj konto (include: Waliduj dane konta),
// Zaloguj się, Wyloguj się (WF-05).
type AuthService struct {
	users    repository.UserRepository
	hasher   security.PasswordHasher
	sessions *SessionService
	events   *EventLog
	clock    Clock
}

// NewAuthService - wstrzykiwanie zależności przez konstruktor.
func NewAuthService(users repository.UserRepository, hasher security.PasswordHasher, sessions *SessionService, events *EventLog, clock Clock) *AuthService {
	return &AuthService{users: users, hasher: hasher, sessions: sessions, events: events, clock: clock}
}

// Register tworzy konto zwykłego użytkownika; zajęty e-mail jest odrzucany.
func (s *AuthService) Register(ctx context.Context, email, password, language string, info ClientInfo) (*domain.User, error) {
	email = domain.NormalizeEmail(email)
	if err := domain.ValidateEmail(email); err != nil { // UC "Waliduj dane konta"
		return nil, err
	}
	if err := domain.ValidatePassword(password, email); err != nil {
		return nil, err
	}
	if _, err := s.users.GetByEmail(ctx, email); err == nil {
		return nil, domain.NewConflict("email_taken", "konto z tym adresem e-mail już istnieje")
	}
	hash, err := s.hasher.Hash(password)
	if err != nil {
		return nil, err
	}
	u, err := domain.NewUser(email, hash, language, s.clock.Now())
	if err != nil {
		return nil, err
	}
	if err := s.users.Add(ctx, u); err != nil {
		if errors.Is(err, domain.ErrConflict) {
			return nil, domain.NewConflict("email_taken", "konto z tym adresem e-mail już istnieje")
		}
		return nil, err
	}
	s.events.Info(ctx, EventRegistered, notify.MaskEmail(email), "nowe konto użytkownika")
	return u, nil
}

// Login weryfikuje dane i zakłada sesję.
func (s *AuthService) Login(ctx context.Context, email, password string, remember bool, info ClientInfo) (*LoginResult, error) {
	email = domain.NormalizeEmail(email)
	u, err := s.users.GetByEmail(ctx, email)
	if err != nil && !errors.Is(err, domain.ErrNotFound) {
		return nil, err
	}
	if u == nil || !s.hasher.Verify(password, u.PasswordHash) {
		s.events.Warn(ctx, EventLoginFailed, notify.MaskEmail(email), "nieudane logowanie z IP %s", info.IP)
		return nil, domain.ErrUnauthorized
	}
	if u.Blocked {
		return nil, domain.ErrAccountLocked
	}
	u.RecordLogin(s.clock.Now())
	if err := s.users.Update(ctx, u); err != nil {
		return nil, err
	}
	token, sess, err := s.sessions.Create(ctx, u.ID, remember, info)
	if err != nil {
		return nil, err
	}
	return &LoginResult{Token: token, Session: sess, User: u}, nil
}

// Logout unieważnia sesję.
func (s *AuthService) Logout(ctx context.Context, token string) error {
	return s.sessions.Revoke(ctx, token)
}

// Authenticate zwraca zalogowanego użytkownika i jego sesję na podstawie tokenu.
func (s *AuthService) Authenticate(ctx context.Context, token string) (*domain.User, *domain.Session, error) {
	sess, err := s.sessions.Resolve(ctx, token)
	if err != nil {
		return nil, nil, err
	}
	u, err := s.users.GetByID(ctx, sess.UserID)
	if errors.Is(err, domain.ErrNotFound) {
		return nil, nil, domain.ErrUnauthorized
	}
	if err != nil {
		return nil, nil, err
	}
	if u.Blocked {
		_ = s.sessions.RevokeAll(ctx, u.ID, "")
		return nil, nil, domain.ErrAccountLocked
	}
	return u, sess, nil
}

// EnsureAdmin tworzy konto administratora przy starcie serwera (dane
// z konfiguracji). Jeśli konto istnieje, nic nie zmienia.
func (s *AuthService) EnsureAdmin(ctx context.Context, email, password string) (bool, error) {
	email = domain.NormalizeEmail(email)
	if _, err := s.users.GetByEmail(ctx, email); err == nil {
		return false, nil
	} else if !errors.Is(err, domain.ErrNotFound) {
		return false, err
	}
	if err := domain.ValidatePassword(password, email); err != nil {
		return false, err
	}
	hash, err := s.hasher.Hash(password)
	if err != nil {
		return false, err
	}
	u, err := domain.NewAdmin(email, hash, s.clock.Now())
	if err != nil {
		return false, err
	}
	return true, s.users.Add(ctx, u)
}
