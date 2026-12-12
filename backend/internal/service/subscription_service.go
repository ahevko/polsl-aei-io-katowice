package service

import (
	"context"
	"errors"
	"time"

	"github.com/ahevko/polsl-aei-io-katowice/backend/internal/domain"
	"github.com/ahevko/polsl-aei-io-katowice/backend/internal/repository"
)

// SubscriptionInput - dane wejściowe formularza subskrypcji (dodawanie/edycja).
type SubscriptionInput struct {
	Name            string
	Amount          float64
	Currency        string
	Cycle           string
	NextPaymentDate time.Time
	CategoryIDs     []string
	Notes           string
	URL             string
	// RecordPastPayments - gdy data płatności jest z przeszłości, minione
	// terminy trafiają do historii płatności (Etap 5).
	RecordPastPayments bool
}

// SaveResult - wynik zapisu subskrypcji.
type SaveResult struct {
	Subscription *domain.Subscription
	Backfilled   int // liczba dopisanych płatności z przeszłości
}

// PaymentPreview - podgląd skutków podania daty z przeszłości.
type PaymentPreview struct {
	PastDates       []time.Time
	Total           domain.Money
	NextPaymentDate time.Time
}

// SubscriptionService - UC z diagramu "Zarządzanie subskrypcjami" (WF-01, WF-04).
type SubscriptionService struct {
	subs       repository.SubscriptionRepository
	categories repository.CategoryRepository
	payments   repository.PaymentRepository
	currencies *CurrencyService
	clock      Clock
}

func NewSubscriptionService(subs repository.SubscriptionRepository, categories repository.CategoryRepository,
	payments repository.PaymentRepository, currencies *CurrencyService, clock Clock) *SubscriptionService {
	return &SubscriptionService{subs: subs, categories: categories, payments: payments, currencies: currencies, clock: clock}
}

// List - UC "Przeglądaj listę subskrypcji".
func (s *SubscriptionService) List(ctx context.Context, userID string) ([]*domain.Subscription, error) {
	return s.subs.ListByUser(ctx, userID)
}

// Get zwraca subskrypcję, sprawdzając, czy należy do użytkownika
// (WF-05: użytkownik widzi wyłącznie własne dane).
func (s *SubscriptionService) Get(ctx context.Context, userID, id string) (*domain.Subscription, error) {
	sub, err := s.subs.GetByID(ctx, id)
	if err != nil {
		return nil, err
	}
	if sub.UserID != userID {
		return nil, domain.ErrNotFound // nie ujawniamy istnienia cudzych danych
	}
	return sub, nil
}

// Create - UC "Dodaj subskrypcję" (include: Przypisz kategorię,
// Wylicz datę następnej płatności).
func (s *SubscriptionService) Create(ctx context.Context, userID string, in SubscriptionInput) (*SaveResult, error) {
	price, cycle, err := s.parse(ctx, in, "")
	if err != nil {
		return nil, err
	}
	if len(in.CategoryIDs) == 0 {
		in.CategoryIDs = []string{domain.CategoryOther}
	}
	now := s.clock.Now()
	sub, err := domain.NewSubscription(userID, in.Name, price, cycle, in.NextPaymentDate, in.CategoryIDs, now)
	if err != nil {
		return nil, err
	}
	if err := sub.SetDetails(in.Notes, in.URL); err != nil {
		return nil, err
	}
	if err := sub.ValidateDateRange(now); err != nil {
		return nil, err
	}
	past, err := sub.CatchUp(now)
	if err != nil {
		return nil, err
	}
	if err := s.subs.Add(ctx, sub); err != nil {
		return nil, err
	}
	res := &SaveResult{Subscription: sub}
	if in.RecordPastPayments {
		if res.Backfilled, err = s.backfill(ctx, sub, past); err != nil {
			return nil, err
		}
	}
	return res, nil
}

// Update - UC "Edytuj subskrypcję". Wg MPU v2 "Przypisz kategorię" jest
// tu rozszerzeniem (extend), więc jeśli nie podano kategorii - zostają stare.
func (s *SubscriptionService) Update(ctx context.Context, userID, id string, in SubscriptionInput) (*SaveResult, error) {
	sub, err := s.Get(ctx, userID, id)
	if err != nil {
		return nil, err
	}
	price, cycle, err := s.parse(ctx, in, sub.Price.Currency)
	if err != nil {
		return nil, err
	}
	sub.Name, sub.Price, sub.Cycle = in.Name, price, cycle
	sub.NextPaymentDate = domain.DateOnly(in.NextPaymentDate)
	if len(in.CategoryIDs) > 0 {
		sub.CategoryIDs = append([]string(nil), in.CategoryIDs...)
	}
	if err := sub.Validate(); err != nil {
		return nil, err
	}
	if err := sub.SetDetails(in.Notes, in.URL); err != nil {
		return nil, err
	}
	now := s.clock.Now()
	if err := sub.ValidateDateRange(now); err != nil {
		return nil, err
	}
	var past []time.Time
	if sub.IsActive() { // wstrzymana subskrypcja nie nalicza płatności
		if past, err = sub.CatchUp(now); err != nil {
			return nil, err
		}
	}
	if err := s.subs.Update(ctx, sub); err != nil {
		return nil, err
	}
	res := &SaveResult{Subscription: sub}
	if in.RecordPastPayments {
		if res.Backfilled, err = s.backfill(ctx, sub, past); err != nil {
			return nil, err
		}
	}
	return res, nil
}

// backfill dopisuje do historii płatności minione terminy (bez duplikatów).
func (s *SubscriptionService) backfill(ctx context.Context, sub *domain.Subscription, dates []time.Time) (int, error) {
	n := 0
	now := s.clock.Now()
	for _, d := range dates {
		exists, err := s.payments.Exists(ctx, sub.ID, d)
		if err != nil {
			return n, err
		}
		if exists {
			continue
		}
		if err := s.payments.Add(ctx, domain.NewPaymentAt(sub, d, sub.Price, domain.SourceBackfill, now)); err != nil {
			return n, err
		}
		n++
	}
	return n, nil
}

// Preview - ile płatności z przeszłości zostanie dopisanych dla podanej daty
// i cyklu (formularz pokazuje to, zanim użytkownik zapisze zmiany).
func (s *SubscriptionService) Preview(ctx context.Context, in SubscriptionInput) (*PaymentPreview, error) {
	cur, err := domain.ParseCurrency(in.Currency)
	if err != nil {
		return nil, err
	}
	price, err := domain.NewMoney(in.Amount, cur)
	if err != nil {
		return nil, err
	}
	cycle, err := domain.ParseBillingCycle(in.Cycle)
	if err != nil {
		return nil, err
	}
	if in.NextPaymentDate.IsZero() {
		return nil, domain.NewValidationError("nextPaymentDate", "required", "data płatności jest wymagana", nil)
	}
	tmp := &domain.Subscription{Price: price, Cycle: cycle, NextPaymentDate: domain.DateOnly(in.NextPaymentDate), Status: domain.StatusActive}
	now := s.clock.Now()
	if err := tmp.ValidateDateRange(now); err != nil {
		return nil, err
	}
	past, err := tmp.CatchUp(now)
	if err != nil {
		return nil, err
	}
	return &PaymentPreview{PastDates: past, Total: domain.Money{Minor: price.Minor * int64(len(past)), Currency: cur},
		NextPaymentDate: tmp.NextPaymentDate}, nil
}

// Delete - UC "Usuń subskrypcję": usuwa również jej historię płatności.
func (s *SubscriptionService) Delete(ctx context.Context, userID, id string) error {
	if _, err := s.Get(ctx, userID, id); err != nil {
		return err
	}
	if err := s.payments.DeleteBySubscription(ctx, id); err != nil {
		return err
	}
	return s.subs.Delete(ctx, id)
}

// Pause - UC "Wstrzymaj subskrypcję".
func (s *SubscriptionService) Pause(ctx context.Context, userID, id string) (*domain.Subscription, error) {
	sub, err := s.Get(ctx, userID, id)
	if err != nil {
		return nil, err
	}
	if err := sub.Pause(); err != nil {
		return nil, err
	}
	return sub, s.subs.Update(ctx, sub)
}

// Resume - UC "Wznów subskrypcję" (include: Wylicz datę następnej płatności).
// Okres wstrzymania nie generuje wpisów w historii.
func (s *SubscriptionService) Resume(ctx context.Context, userID, id string, next time.Time) (*domain.Subscription, error) {
	sub, err := s.Get(ctx, userID, id)
	if err != nil {
		return nil, err
	}
	if err := sub.Resume(next); err != nil {
		return nil, err
	}
	if err := sub.ValidateDateRange(s.clock.Now()); err != nil {
		return nil, err
	}
	if err := sub.RollForwardTo(s.clock.Now()); err != nil {
		return nil, err
	}
	return sub, s.subs.Update(ctx, sub)
}

// parse waliduje pola wspólne dla dodawania i edycji (UC "Przypisz kategorię").
// Przy edycji dotychczasowa waluta jest dozwolona, nawet jeśli administrator
// ją wyłączył.
func (s *SubscriptionService) parse(ctx context.Context, in SubscriptionInput, current domain.Currency) (domain.Money, domain.BillingCycle, error) {
	cur, err := domain.ParseCurrency(in.Currency)
	if err != nil {
		return domain.Money{}, "", err
	}
	if err := s.currencies.RequireAvailable(ctx, cur, cur == current); err != nil {
		return domain.Money{}, "", err
	}
	price, err := domain.NewMoney(in.Amount, cur)
	if err != nil {
		return domain.Money{}, "", err
	}
	cycle, err := domain.ParseBillingCycle(in.Cycle)
	if err != nil {
		return domain.Money{}, "", err
	}
	if len(in.CategoryIDs) > 10 {
		return domain.Money{}, "", domain.NewValidationError("categoryIds", "too_many", "maksymalnie 10 kategorii", map[string]any{"max": 10})
	}
	if len(in.CategoryIDs) > 0 {
		ok, err := s.categories.ExistAll(ctx, in.CategoryIDs)
		if err != nil {
			return domain.Money{}, "", err
		}
		if !ok {
			return domain.Money{}, "", domain.NewValidationError("categoryIds", "category_unknown", "nieznana kategoria", nil)
		}
	}
	return price, cycle, nil
}

// --- kategorie -------------------------------------------------------------------

// CategoryService - słownik kategorii (WF-04) oraz UC "Zarządzaj
// kategoriami domyślnymi" (administrator).
type CategoryService struct {
	categories repository.CategoryRepository
	subs       repository.SubscriptionRepository
	events     *EventLog
}

func NewCategoryService(categories repository.CategoryRepository, subs repository.SubscriptionRepository, events *EventLog) *CategoryService {
	return &CategoryService{categories: categories, subs: subs, events: events}
}

// List zwraca dostępne kategorie.
func (s *CategoryService) List(ctx context.Context) ([]domain.Category, error) {
	return s.categories.List(ctx)
}

// EnsureDefaults zasila słownik kategoriami domyślnymi (start systemu) i
// uzupełnia tłumaczenia/kolory kategorii z bazy z poprzednich wersji.
func (s *CategoryService) EnsureDefaults(ctx context.Context) error {
	for _, def := range domain.DefaultCategories() {
		c, err := s.categories.Get(ctx, def.ID)
		switch {
		case errors.Is(err, domain.ErrNotFound):
			if err := s.categories.Add(ctx, def); err != nil {
				return err
			}
		case err != nil:
			return err
		case c.Color == "":
			c.Color, c.Position = def.Color, def.Position
			if len(c.Translations) == 0 {
				c.Translations = def.Translations
			}
			if err := s.categories.Update(ctx, c); err != nil {
				return err
			}
		}
	}
	return nil
}
