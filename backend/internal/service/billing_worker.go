package service

import (
	"context"
	"log"
	"sync"
	"time"

	"github.com/ahevko/polsl-aei-io-katowice/backend/internal/domain"
	"github.com/ahevko/polsl-aei-io-katowice/backend/internal/repository"
)

// Ustawienia prac porządkowych Workera.
const (
	ratesRefreshEvery = 20 * time.Hour      // kursy NBP publikowane są raz dziennie
	eventsRetention   = 90 * 24 * time.Hour // jak długo trzymamy dziennik systemowy
)

// WorkerReport - wynik jednego przebiegu Workera.
type WorkerReport struct {
	Day              time.Time
	PaymentsRecorded int
	RemindersSent    int
	SessionsRemoved  int
	RatesUpdated     int
	Duration         time.Duration
}

// WorkerStatus - stan Workera dla panelu administratora.
type WorkerStatus struct {
	LastRun    time.Time
	LastReport WorkerReport
	LastError  string
	Interval   time.Duration
}

// BillingWorker - proces w tle (aktor "Czas (harmonogram)"):
// UC "Rozlicz cykl płatności" (include: Zapisz płatność w historii,
// Wylicz datę następnej płatności), wyzwolenie przypomnień oraz prace
// porządkowe (aktualizacja kursów walut, wygasłe sesje, stary dziennik).
type BillingWorker struct {
	subs          repository.SubscriptionRepository
	payments      repository.PaymentRepository
	events        repository.EventRepository
	notifications *NotificationService
	currencies    *CurrencyService
	sessions      *SessionService
	log           *EventLog
	clock         Clock
	logger        *log.Logger

	run       sync.Mutex // jeden przebieg naraz (harmonogram + ręczne uruchomienie)
	mu        sync.Mutex
	status    WorkerStatus
	lastRates time.Time
}

func NewBillingWorker(repos repository.Repositories, notifications *NotificationService, currencies *CurrencyService,
	sessions *SessionService, events *EventLog, clock Clock, logger *log.Logger) *BillingWorker {
	return &BillingWorker{subs: repos.Subscriptions, payments: repos.Payments, events: repos.Events, notifications: notifications,
		currencies: currencies, sessions: sessions, log: events, clock: clock, logger: logger}
}

// RunOnce rozlicza wszystkie zaległe płatności do dnia day włącznie
// (również kilka cykli wstecz, jeśli Worker nie działał) i wysyła przypomnienia.
func (w *BillingWorker) RunOnce(ctx context.Context, day time.Time) (WorkerReport, error) {
	if !w.run.TryLock() {
		return WorkerReport{}, domain.NewConflict("worker_busy", "Worker właśnie pracuje")
	}
	defer w.run.Unlock()
	start := time.Now()
	rep, err := w.runOnce(ctx, domain.DateOnly(day))
	rep.Duration = time.Since(start)
	w.mu.Lock()
	w.status.LastRun, w.status.LastReport, w.status.LastError = w.clock.Now(), rep, ""
	if err != nil {
		w.status.LastError = err.Error()
	}
	w.mu.Unlock()
	if err != nil {
		w.log.Error(ctx, EventWorkerError, "worker", "błąd przebiegu: %v", err)
		return rep, err
	}
	w.log.Info(ctx, EventWorkerRun, "worker", "%s: płatności=%d, przypomnienia=%d, kursy=%d, sesje usunięte=%d",
		rep.Day.Format("2006-01-02"), rep.PaymentsRecorded, rep.RemindersSent, rep.RatesUpdated, rep.SessionsRemoved)
	return rep, nil
}

func (w *BillingWorker) runOnce(ctx context.Context, day time.Time) (WorkerReport, error) {
	rep := WorkerReport{Day: day}
	// 1) aktualne kursy walut (raz na dobę, jeśli skonfigurowano API)
	if w.currencies != nil && w.currencies.CanRefresh() && w.clock.Now().Sub(w.lastRates) > ratesRefreshEvery {
		if res, err := w.currencies.Refresh(ctx, "worker"); err == nil {
			rep.RatesUpdated = len(res.Updated)
			w.lastRates = w.clock.Now()
		}
	}
	// 2) rozliczenie cykli płatności
	due, err := w.subs.ListDue(ctx, day)
	if err != nil {
		return rep, err
	}
	for _, sub := range due {
		for sub.IsDue(day) {
			exists, err := w.payments.Exists(ctx, sub.ID, sub.NextPaymentDate)
			if err != nil {
				return rep, err
			}
			if !exists { // np. ten termin został już uzupełniony przy dodaniu subskrypcji
				// wpis dla właściciela i każdego zaakceptowanego uczestnika
				for _, p := range domain.NewPayment(sub, w.clock.Now()) {
					if err := w.payments.Add(ctx, p); err != nil {
						return rep, err
					}
				}
				rep.PaymentsRecorded++
			}
			if err := sub.AdvanceBillingDate(); err != nil {
				return rep, err
			}
		}
		if err := w.subs.Update(ctx, sub); err != nil {
			return rep, err
		}
	}
	// 3) przypomnienia (e-mail + push)
	if rep.RemindersSent, err = w.notifications.SendReminders(ctx, day); err != nil {
		return rep, err
	}
	// 4) porządki
	if w.sessions != nil {
		if rep.SessionsRemoved, err = w.sessions.Cleanup(ctx); err != nil {
			return rep, err
		}
	}
	if w.events != nil {
		if _, err := w.events.DeleteBefore(ctx, w.clock.Now().Add(-eventsRetention)); err != nil {
			return rep, err
		}
	}
	return rep, nil
}

// Status zwraca stan ostatniego przebiegu.
func (w *BillingWorker) Status() WorkerStatus {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.status
}

// Start uruchamia Workera cyklicznie (harmonogram) do czasu anulowania ctx.
func (w *BillingWorker) Start(ctx context.Context, interval time.Duration) {
	w.mu.Lock()
	w.status.Interval = interval
	w.mu.Unlock()
	go func() {
		run := func() {
			if _, err := w.RunOnce(ctx, w.clock.Now()); err != nil && w.logger != nil {
				w.logger.Printf("[worker] błąd: %v", err)
			}
		}
		run()
		t := time.NewTicker(interval)
		defer t.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-t.C:
				run()
			}
		}
	}()
}
