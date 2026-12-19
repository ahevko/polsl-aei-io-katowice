package service

import (
	"context"
	"errors"
	"fmt"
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
	// CategoryIDs - kategorie osoby zapisującej (właściciel i uczestnicy
	// mają własne kategorie tej samej subskrypcji).
	CategoryIDs []string
	Notes       string
	URL         string
	// TypeName - typ subskrypcji (np. Premium) z listy użytkownika; nowa
	// nazwa tworzy typ automatycznie, "" = bez typu.
	TypeName string
	// RecordPastPayments - gdy data płatności jest z przeszłości, minione
	// terminy trafiają do historii płatności.
	RecordPastPayments bool
	// Sharing - podział kosztów (tylko właściciel; nil = bez zmian).
	Sharing *SharingInput
}

// SaveResult - wynik zapisu subskrypcji.
type SaveResult struct {
	Subscription *domain.Subscription
	Backfilled   int // liczba dopisanych płatności z przeszłości
	Reaccept     int // ilu uczestników musi ponownie zaakceptować subskrypcję
}

// PaymentPreview - podgląd skutków podania daty z przeszłości.
type PaymentPreview struct {
	PastDates       []time.Time
	Total           domain.Money
	NextPaymentDate time.Time
}

// SubscriptionService - UC z diagramu "Zarządzanie subskrypcjami" (WF-01,
// WF-04) oraz współdzielenie subskrypcji (WF-07).
type SubscriptionService struct {
	subs       repository.SubscriptionRepository
	categories repository.CategoryRepository
	payments   repository.PaymentRepository
	users      repository.UserRepository
	types      *PlanTypeService
	currencies *CurrencyService
	notifier   *NotificationService
	clock      Clock
}

func NewSubscriptionService(subs repository.SubscriptionRepository, categories repository.CategoryRepository,
	payments repository.PaymentRepository, users repository.UserRepository, types *PlanTypeService, currencies *CurrencyService,
	notifier *NotificationService, clock Clock) *SubscriptionService {
	return &SubscriptionService{subs: subs, categories: categories, payments: payments, users: users, types: types,
		currencies: currencies, notifier: notifier, clock: clock}
}

// List - UC "Przeglądaj listę subskrypcji": własne i współdzielone (także
// zaproszenia czekające na odpowiedź).
func (s *SubscriptionService) List(ctx context.Context, userID string) ([]*domain.Subscription, error) {
	return s.subs.ListByUser(ctx, userID)
}

// Get zwraca subskrypcję, jeśli użytkownik jest jej właścicielem albo
// uczestnikiem (WF-05: cudzych danych nie widać - brak dostępu = 404).
func (s *SubscriptionService) Get(ctx context.Context, userID, id string) (*domain.Subscription, error) {
	sub, err := s.subs.GetByID(ctx, id)
	if err != nil {
		return nil, err
	}
	if sub.RoleOf(userID) == domain.RoleNone {
		return nil, domain.ErrNotFound // nie ujawniamy istnienia cudzych danych
	}
	return sub, nil
}

// editable - subskrypcja, którą użytkownik może zmieniać (właściciel albo
// uczestnik z uprawnieniem do edycji).
func (s *SubscriptionService) editable(ctx context.Context, userID, id string) (*domain.Subscription, error) {
	sub, err := s.Get(ctx, userID, id)
	if err != nil {
		return nil, err
	}
	if !sub.CanEdit(userID) {
		return nil, domain.ErrForbidden
	}
	return sub, nil
}

// Create - UC "Dodaj subskrypcję" (include: Przypisz kategorię,
// Wylicz datę następnej płatności).
func (s *SubscriptionService) Create(ctx context.Context, userID string, in SubscriptionInput) (*SaveResult, error) {
	price, cycle, err := s.parse(ctx, userID, in, "")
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
	var change domain.ShareChange
	if in.Sharing != nil {
		if change, err = s.applySharing(ctx, sub, in.Sharing, now); err != nil {
			return nil, err
		}
	}
	if sub.TypeID, err = s.types.Resolve(ctx, userID, in.TypeName); err != nil {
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
	s.notifySharing(ctx, userID, sub, change, nil)
	return s.reload(ctx, res)
}

// Update - UC "Edytuj subskrypcję". Wg MPU v2 "Przypisz kategorię" jest
// tu rozszerzeniem (extend), więc jeśli nie podano kategorii - zostają stare.
// Zmiana kosztów (cena, waluta, cykl, podział) wymaga ponownej akceptacji
// przez uczestników.
func (s *SubscriptionService) Update(ctx context.Context, userID, id string, in SubscriptionInput) (*SaveResult, error) {
	sub, err := s.editable(ctx, userID, id)
	if err != nil {
		return nil, err
	}
	before := *sub
	price, cycle, err := s.parse(ctx, userID, in, sub.Price.Currency)
	if err != nil {
		return nil, err
	}
	sub.Name, sub.Price, sub.Cycle = in.Name, price, cycle
	sub.NextPaymentDate = domain.DateOnly(in.NextPaymentDate)
	if len(in.CategoryIDs) > 0 {
		s.setCategories(sub, userID, in.CategoryIDs)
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
	var change domain.ShareChange
	if in.Sharing != nil && sub.UserID == userID {
		if change, err = s.applySharing(ctx, sub, in.Sharing, now); err != nil {
			return nil, err
		}
	}
	if sub.TypeID, err = s.types.Resolve(ctx, sub.UserID, in.TypeName); err != nil {
		return nil, err
	}
	var reaccept []string
	switch {
	case domain.CostChanged(&before, sub): // nowa cena lub cykl - dotyczy wszystkich
		reaccept = sub.RequestReacceptance(nil, userID, change.Invited, now)
	case len(change.ShareChanged) > 0: // zmiana podziału - tylko osób ze zmienionym udziałem
		reaccept = sub.RequestReacceptance(change.ShareChanged, userID, nil, now)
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
	res := &SaveResult{Subscription: sub, Reaccept: len(reaccept)}
	if in.RecordPastPayments {
		if res.Backfilled, err = s.backfill(ctx, sub, past); err != nil {
			return nil, err
		}
	}
	s.notifySharing(ctx, userID, sub, change, reaccept)
	return s.reload(ctx, res)
}

// reload wczytuje zapisaną subskrypcję ponownie (nazwa typu i adresy
// uczestników pochodzą z innych tabel).
func (s *SubscriptionService) reload(ctx context.Context, res *SaveResult) (*SaveResult, error) {
	sub, err := s.subs.GetByID(ctx, res.Subscription.ID)
	if err != nil {
		return nil, err
	}
	res.Subscription = sub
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
		for _, p := range domain.PaymentsFor(sub, d, domain.SourceBackfill, now) {
			if err := s.payments.Add(ctx, p); err != nil {
				return n, err
			}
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

// Delete - UC "Usuń subskrypcję": usuwa również jej historię płatności -
// także u uczestników subskrypcji współdzielonej (dostają powiadomienie).
// Usunąć może tylko właściciel.
func (s *SubscriptionService) Delete(ctx context.Context, userID, id string) error {
	sub, err := s.Get(ctx, userID, id)
	if err != nil {
		return err
	}
	if sub.UserID != userID {
		return domain.ErrForbidden
	}
	if err := s.payments.DeleteBySubscription(ctx, id); err != nil {
		return err
	}
	if err := s.subs.Delete(ctx, id); err != nil {
		return err
	}
	s.notifyDeleted(ctx, userID, sub)
	return nil
}

// Pause - UC "Wstrzymaj subskrypcję".
func (s *SubscriptionService) Pause(ctx context.Context, userID, id string) (*domain.Subscription, error) {
	sub, err := s.editable(ctx, userID, id)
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
	sub, err := s.editable(ctx, userID, id)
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

// setCategories zapisuje kategorie osoby zapisującej: właściciel ma
// kategorie subskrypcji, uczestnik - własne.
func (s *SubscriptionService) setCategories(sub *domain.Subscription, userID string, cats []string) {
	cats = append([]string(nil), cats...)
	if m := sub.Member(userID); m != nil && sub.UserID != userID {
		m.CategoryIDs = cats
		return
	}
	sub.CategoryIDs = cats
}

// parse waliduje pola wspólne dla dodawania i edycji (UC "Przypisz kategorię").
// Przy edycji dotychczasowa waluta jest dozwolona, nawet jeśli administrator
// ją wyłączył.
func (s *SubscriptionService) parse(ctx context.Context, userID string, in SubscriptionInput, current domain.Currency) (domain.Money, domain.BillingCycle, error) {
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
	if err := s.checkCategories(ctx, userID, in.CategoryIDs); err != nil {
		return domain.Money{}, "", err
	}
	return price, cycle, nil
}

// checkCategories - kategorie muszą istnieć i być widoczne dla użytkownika
// (systemowe albo jego własne).
func (s *SubscriptionService) checkCategories(ctx context.Context, userID string, ids []string) error {
	if len(ids) > 10 {
		return domain.NewValidationError("categoryIds", "too_many", "maksymalnie 10 kategorii", map[string]any{"max": 10})
	}
	if len(ids) == 0 {
		return nil
	}
	ok, err := s.categories.ExistAll(ctx, userID, ids)
	if err != nil {
		return err
	}
	if !ok {
		return domain.NewValidationError("categoryIds", "category_unknown", "nieznana kategoria", nil)
	}
	return nil
}

// --- kategorie -------------------------------------------------------------------

// CategoryInput - dane kategorii (słownik administratora albo kategoria
// własna użytkownika).
type CategoryInput struct {
	Name         string
	Translations map[string]string
	Color        string
	Position     *int
}

// CategoryUsage - kategoria z liczbą subskrypcji (panel administratora).
type CategoryUsage struct {
	domain.Category
	Subscriptions int
}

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

// List zwraca kategorie dostępne dla użytkownika: systemowe i jego własne.
func (s *CategoryService) List(ctx context.Context, userID string) ([]domain.Category, error) {
	return s.categories.List(ctx, userID)
}

// ListWithUsage - kategorie systemowe z liczbą przypisanych subskrypcji.
func (s *CategoryService) ListWithUsage(ctx context.Context) ([]CategoryUsage, error) {
	cats, err := s.categories.List(ctx, "")
	if err != nil {
		return nil, err
	}
	out := make([]CategoryUsage, 0, len(cats))
	for _, c := range cats {
		n, err := s.subs.CountByCategory(ctx, c.ID)
		if err != nil {
			return nil, err
		}
		out = append(out, CategoryUsage{Category: c, Subscriptions: n})
	}
	return out, nil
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

// Create - administrator dodaje kategorię (identyfikator powstaje z nazwy).
func (s *CategoryService) Create(ctx context.Context, actor string, in CategoryInput) (*domain.Category, error) {
	base := domain.SlugFromName(in.Name)
	if len(base) < 2 {
		base = "kategoria"
	}
	c := domain.Category{ID: base, Name: in.Name, Translations: in.Translations, Color: in.Color, Position: 50}
	if in.Position != nil {
		c.Position = *in.Position
	}
	if err := c.Validate(); err != nil {
		return nil, err
	}
	for i := 2; ; i++ {
		err := s.categories.Add(ctx, c)
		if err == nil {
			break
		}
		if !errors.Is(err, domain.ErrConflict) || i > 20 {
			return nil, err
		}
		c.ID = fmt.Sprintf("%s-%d", base, i)
	}
	s.events.Info(ctx, EventAdminAction, actor, "dodano kategorię %q (%s)", c.Name, c.ID)
	return &c, nil
}

// Update - zmiana nazwy, tłumaczeń, koloru lub kolejności kategorii.
func (s *CategoryService) Update(ctx context.Context, actor, id string, in CategoryInput) (*domain.Category, error) {
	c, err := s.system(ctx, id)
	if err != nil {
		return nil, err
	}
	c.Name, c.Translations, c.Color = in.Name, in.Translations, in.Color
	if in.Position != nil {
		c.Position = *in.Position
	}
	if err := c.Validate(); err != nil {
		return nil, err
	}
	if err := s.categories.Update(ctx, c); err != nil {
		return nil, err
	}
	s.events.Info(ctx, EventAdminAction, actor, "zmieniono kategorię %s", c.ID)
	return &c, nil
}

// Delete usuwa kategorię; jej subskrypcje trafiają do kategorii "Inne".
func (s *CategoryService) Delete(ctx context.Context, actor, id string) (int, error) {
	c, err := s.system(ctx, id)
	if err != nil {
		return 0, err
	}
	if c.IsProtected() {
		return 0, domain.NewValidationError("id", "category_protected", "kategorii \"Inne\" nie można usunąć", nil)
	}
	moved, err := s.subs.ReassignCategory(ctx, id, domain.CategoryOther)
	if err != nil {
		return 0, err
	}
	if err := s.categories.Delete(ctx, id); err != nil {
		return moved, err
	}
	s.events.Info(ctx, EventAdminAction, actor, "usunięto kategorię %s (przeniesiono %d subskrypcji do \"Inne\")", id, moved)
	return moved, nil
}

// system - kategoria systemowa (administrator nie zmienia kategorii
// własnych użytkowników).
func (s *CategoryService) system(ctx context.Context, id string) (domain.Category, error) {
	c, err := s.categories.Get(ctx, id)
	if err == nil && c.IsCustom() {
		err = domain.ErrNotFound
	}
	return c, err
}
