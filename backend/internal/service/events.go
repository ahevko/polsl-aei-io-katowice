// Package service - warstwa logiki biznesowej. Serwisy realizują przypadki
// użycia, korzystając z modelu domenowego i kontraktów repozytoriów.
package service

import (
	"context"
	"fmt"
	"log"

	"github.com/ahevko/polsl-aei-io-katowice/backend/internal/domain"
	"github.com/ahevko/polsl-aei-io-katowice/backend/internal/repository"
)

// Rodzaje wpisów w dzienniku systemowym.
const (
	EventLoginFailed   = "auth.login_failed"
	EventLoginBlocked  = "auth.rate_limited"
	EventRegistered    = "auth.registered"
	EventAccountDelete = "account.deleted"
	EventPasswordReset = "account.password_reset"
	EventWorkerRun     = "worker.run"
	EventWorkerError   = "worker.error"
	EventRatesUpdated  = "rates.updated"
	EventRatesFailed   = "rates.failed"
	EventAdminAction   = "admin.action"
	EventServerError   = "server.error"
	EventTicketCreated = "support.ticket"
	EventEmailFailed   = "email.failed"
)

// EventLog - dziennik diagnostyczny (logi dla administratora). Zapis do
// bazy nie może przerwać obsługi żądania, więc błędy trafiają tylko do logu.
type EventLog struct {
	repo   repository.EventRepository
	clock  Clock
	logger *log.Logger
}

func NewEventLog(repo repository.EventRepository, clock Clock, logger *log.Logger) *EventLog {
	return &EventLog{repo: repo, clock: clock, logger: logger}
}

func (l *EventLog) add(ctx context.Context, level domain.EventLevel, kind, actor, format string, args ...any) {
	if l == nil {
		return
	}
	msg := fmt.Sprintf(format, args...)
	e := &domain.SystemEvent{ID: domain.NewID(), At: l.clock.Now(), Level: level, Kind: kind, Message: msg, Actor: actor}
	if err := l.repo.Add(context.WithoutCancel(ctx), e); err != nil && l.logger != nil {
		l.logger.Printf("[dziennik] nie zapisano zdarzenia %s: %v", kind, err)
	}
	if level != domain.LevelInfo && l.logger != nil {
		l.logger.Printf("[%s] %s: %s", level, kind, msg)
	}
}

func (l *EventLog) Info(ctx context.Context, kind, actor, format string, args ...any) {
	l.add(ctx, domain.LevelInfo, kind, actor, format, args...)
}

func (l *EventLog) Warn(ctx context.Context, kind, actor, format string, args ...any) {
	l.add(ctx, domain.LevelWarn, kind, actor, format, args...)
}

func (l *EventLog) Error(ctx context.Context, kind, actor, format string, args ...any) {
	l.add(ctx, domain.LevelError, kind, actor, format, args...)
}

// List - podgląd dziennika (panel administratora).
func (l *EventLog) List(ctx context.Context, level domain.EventLevel, limit int) ([]*domain.SystemEvent, error) {
	if limit <= 0 || limit > 500 {
		limit = 200
	}
	return l.repo.List(ctx, level, limit)
}
