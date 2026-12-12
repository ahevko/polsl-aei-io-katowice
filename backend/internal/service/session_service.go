package service

import (
	"context"
	"errors"
	"net"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/ahevko/polsl-aei-io-katowice/backend/internal/domain"
	"github.com/ahevko/polsl-aei-io-katowice/backend/internal/repository"
	"github.com/ahevko/polsl-aei-io-katowice/backend/internal/security"
)

// Czas życia sesji.
const (
	SessionTTL         = 12 * time.Hour      // zwykłe logowanie
	SessionTTLRemember = 30 * 24 * time.Hour // "Nie wylogowuj mnie"
	sessionTouchEvery  = 5 * time.Minute     // jak często zapisywać "ostatnia aktywność"
)

// ClientInfo - dane urządzenia, z którego nastąpiło logowanie.
type ClientInfo struct {
	UserAgent string
	IP        string
}

// SessionService - sesje zapisane w bazie (przetrwają restart serwera).
// Token trafia tylko do ciasteczka przeglądarki, w bazie jest jego skrót.
type SessionService struct {
	repo  repository.SessionRepository
	clock Clock
}

func NewSessionService(repo repository.SessionRepository, clock Clock) *SessionService {
	return &SessionService{repo: repo, clock: clock}
}

// Create zakłada sesję i zwraca token (do ciasteczka) oraz sesję.
func (s *SessionService) Create(ctx context.Context, userID string, remember bool, info ClientInfo) (string, *domain.Session, error) {
	token, err := security.NewToken()
	if err != nil {
		return "", nil, err
	}
	now := s.clock.Now()
	ttl := SessionTTL
	if remember {
		ttl = SessionTTLRemember
	}
	ua := info.UserAgent
	if utf8.RuneCountInString(ua) > 200 {
		ua = string([]rune(ua)[:200])
	}
	sess := &domain.Session{ID: domain.NewID(), TokenHash: security.HashToken(token), UserID: userID,
		CreatedAt: now, ExpiresAt: now.Add(ttl), LastSeenAt: now, UserAgent: ua, IP: MaskIP(info.IP)}
	if err := s.repo.Add(ctx, sess); err != nil {
		return "", nil, err
	}
	return token, sess, nil
}

// Resolve zwraca ważną sesję dla tokenu i odświeża czas ostatniej aktywności.
func (s *SessionService) Resolve(ctx context.Context, token string) (*domain.Session, error) {
	if token == "" {
		return nil, domain.ErrUnauthorized
	}
	sess, err := s.repo.GetByTokenHash(ctx, security.HashToken(token))
	if errors.Is(err, domain.ErrNotFound) {
		return nil, domain.ErrUnauthorized
	}
	if err != nil {
		return nil, err
	}
	now := s.clock.Now()
	if sess.Expired(now) {
		_ = s.repo.Delete(ctx, sess.ID)
		return nil, domain.ErrUnauthorized
	}
	if now.Sub(sess.LastSeenAt) > sessionTouchEvery {
		if err := s.repo.Touch(ctx, sess.ID, now); err == nil {
			sess.LastSeenAt = now
		}
	}
	return sess, nil
}

// Revoke kończy sesję o podanym tokenie (wylogowanie).
func (s *SessionService) Revoke(ctx context.Context, token string) error {
	sess, err := s.repo.GetByTokenHash(ctx, security.HashToken(token))
	if err != nil {
		return nil // brak sesji = już wylogowany
	}
	return s.repo.Delete(ctx, sess.ID)
}

// List - aktywne sesje użytkownika (Ustawienia -> Bezpieczeństwo).
func (s *SessionService) List(ctx context.Context, userID string) ([]*domain.Session, error) {
	all, err := s.repo.ListByUser(ctx, userID)
	if err != nil {
		return nil, err
	}
	now := s.clock.Now()
	out := all[:0]
	for _, sess := range all {
		if !sess.Expired(now) {
			out = append(out, sess)
		}
	}
	return out, nil
}

// RevokeByID - użytkownik wylogowuje wybrane urządzenie (tylko własne sesje).
func (s *SessionService) RevokeByID(ctx context.Context, userID, sessionID string) error {
	list, err := s.repo.ListByUser(ctx, userID)
	if err != nil {
		return err
	}
	for _, sess := range list {
		if sess.ID == sessionID {
			return s.repo.Delete(ctx, sessionID)
		}
	}
	return domain.ErrNotFound
}

// RevokeAll - wylogowanie ze wszystkich urządzeń poza exceptID.
func (s *SessionService) RevokeAll(ctx context.Context, userID, exceptID string) error {
	return s.repo.DeleteByUser(ctx, userID, exceptID)
}

// Cleanup usuwa wygasłe sesje (Worker).
func (s *SessionService) Cleanup(ctx context.Context) (int, error) {
	return s.repo.DeleteExpired(ctx, s.clock.Now())
}

// MaskIP ukrywa końcówkę adresu zapisywanego przy sesji (prywatność):
// 192.168.1.23 -> 192.168.1.x
func MaskIP(ip string) string {
	p := net.ParseIP(ip)
	if p == nil {
		return ""
	}
	if v4 := p.To4(); v4 != nil {
		parts := strings.Split(v4.String(), ".")
		return strings.Join(parts[:3], ".") + ".x"
	}
	return p.Mask(net.CIDRMask(48, 128)).String() + "…"
}
