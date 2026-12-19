package service

import (
	"bytes"
	"context"
	"errors"
	"io"
	"log"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/ahevko/polsl-aei-io-katowice/backend/internal/currency"
	"github.com/ahevko/polsl-aei-io-katowice/backend/internal/domain"
	"github.com/ahevko/polsl-aei-io-katowice/backend/internal/notify"
	"github.com/ahevko/polsl-aei-io-katowice/backend/internal/repository"
	"github.com/ahevko/polsl-aei-io-katowice/backend/internal/repository/sqldb"
	"github.com/ahevko/polsl-aei-io-katowice/backend/internal/security"
)

// testClock - zegar sterowany z testu.
type testClock struct{ t time.Time }

func (c *testClock) Now() time.Time { return c.t }

func day(s string) time.Time {
	t, _ := time.Parse("2006-01-02", s)
	return t
}

// fixture - komplet serwisów na bazie SQLite w katalogu tymczasowym.
type fixture struct {
	t        *testing.T
	ctx      context.Context
	clock    *testClock
	repos    repository.Repositories
	email    *notify.EmailSimulator
	cache    *currency.CachedRateProvider
	events   *EventLog
	sessions *SessionService
	auth     *AuthService
	account  *AccountService
	subs     *SubscriptionService
	cats     *CategoryService
	curr     *CurrencyService
	search   *SubscriptionSearchService
	analyt   *AnalyticsService
	report   *ReportService
	history  *PaymentHistoryService
	notifs   *NotificationService
	types    *PlanTypeService
	catalog  *CatalogService
	worker   *BillingWorker
	support  *SupportService
	admin    *AdminService
}

func newFixture(t *testing.T) *fixture {
	t.Helper()
	f := &fixture{t: t, ctx: context.Background(), clock: &testClock{t: time.Date(2026, 11, 17, 9, 0, 0, 0, time.UTC)}}
	logger := log.New(io.Discard, "", 0)
	db, err := sqldb.Open(f.ctx, sqldb.SQLite, filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	f.repos = db.Repositories()
	f.email = notify.NewEmailSimulator(logger, 100)
	f.events = NewEventLog(f.repos.Events, f.clock, logger)
	f.cache = currency.NewCachedRateProvider(currency.NewDictionaryProvider(f.repos.Currencies), time.Hour)
	f.curr = NewCurrencyService(f.repos.Currencies, f.cache, currency.NewExchangeAPISimulator(), f.events, f.clock)
	conv := NewCurrencyConverter(f.cache)
	hasher := &security.PBKDF2Hasher{Iterations: 1000, SaltLen: 16, KeyLen: 32}
	f.sessions = NewSessionService(f.repos.Sessions, f.clock)
	f.auth = NewAuthService(f.repos.Users, hasher, f.sessions, f.events, f.clock)
	f.account = NewAccountService(f.repos, hasher, f.sessions, security.NewResetCodeStore(ResetCodeTTL), f.email, f.curr, f.events, f.clock)
	f.cats = NewCategoryService(f.repos.Categories, f.repos.Subscriptions, f.events)
	f.notifs = NewNotificationService(f.repos.Subscriptions, f.repos.Users, f.repos.Notifications, f.email, f.events, f.clock)
	f.types = NewPlanTypeService(f.repos.PlanTypes, f.clock)
	f.subs = NewSubscriptionService(f.repos.Subscriptions, f.repos.Categories, f.repos.Payments, f.repos.Users, f.types, f.curr, f.notifs, f.clock)
	f.catalog = NewCatalogService(f.repos.Catalog, f.repos.Categories, nil, f.events, f.clock)
	f.search = NewSubscriptionSearchService(f.repos.Subscriptions, conv)
	f.analyt = NewAnalyticsService(f.repos.Subscriptions, f.repos.Users, f.repos.Categories, conv, f.clock)
	f.report = NewReportService(f.repos.Subscriptions, f.repos.Payments, f.repos.Users, f.repos.Categories, conv, f.clock)
	f.history = NewPaymentHistoryService(f.repos.Payments, f.repos.Subscriptions, f.repos.Users, f.curr, conv, f.clock)
	f.worker = NewBillingWorker(f.repos, f.notifs, f.curr, f.sessions, f.events, f.clock, logger)
	f.support = NewSupportService(f.repos.Tickets, f.repos.Users, f.notifs, f.events, f.clock)
	f.admin = NewAdminService(f.repos, f.sessions, f.worker, f.curr, f.events, f.clock, SystemInfo{Database: "sqlite"})
	f.must(f.curr.EnsureDefaults(f.ctx))
	f.must(f.cats.EnsureDefaults(f.ctx))
	return f
}

func (f *fixture) must(err error) {
	f.t.Helper()
	if err != nil {
		f.t.Fatal(err)
	}
}

func (f *fixture) user(email string) *domain.User {
	f.t.Helper()
	u, err := f.auth.Register(f.ctx, email, "tajne-haslo-1", "pl", ClientInfo{IP: "1.1.1.1"})
	f.must(err)
	return u
}

func (f *fixture) add(userID, name string, amount float64, cur, cycle, next string, cats ...string) *domain.Subscription {
	f.t.Helper()
	if len(cats) == 0 {
		cats = []string{"streaming"}
	}
	res, err := f.subs.Create(f.ctx, userID, SubscriptionInput{Name: name, Amount: amount, Currency: cur, Cycle: cycle,
		NextPaymentDate: day(next), CategoryIDs: cats})
	f.must(err)
	return res.Subscription
}

func reason(err error) string {
	var ve *domain.ValidationError
	if errors.As(err, &ve) {
		return ve.Reason
	}
	var ce *domain.ConflictError
	if errors.As(err, &ce) {
		return ce.Reason
	}
	return ""
}

// --- konto i logowanie -----------------------------------------------------------

func TestRegisterAndLogin(t *testing.T) {
	f := newFixture(t)
	u := f.user("Ala@Example.com")
	if u.Email != "ala@example.com" || u.Role != domain.RoleUser {
		t.Fatalf("konto: %+v", u)
	}
	if _, err := f.auth.Register(f.ctx, "ala@example.com", "inne-haslo-2", "pl", ClientInfo{IP: "2.2.2.2"}); reason(err) != "email_taken" {
		t.Fatalf("zajęty e-mail: %v", err)
	}
	if _, err := f.auth.Register(f.ctx, "ola@example.com", "krotkie", "pl", ClientInfo{}); reason(err) != "password_short" {
		t.Fatalf("polityka haseł: %v", err)
	}
	res, err := f.auth.Login(f.ctx, "ALA@example.com", "tajne-haslo-1", true, ClientInfo{UserAgent: "Firefox", IP: "1.1.1.1"})
	f.must(err)
	if res.Token == "" || res.Session.ExpiresAt.Sub(f.clock.t) != SessionTTLRemember || res.User.LastLoginAt == nil {
		t.Fatalf("logowanie: %+v", res)
	}
	got, sess, err := f.auth.Authenticate(f.ctx, res.Token)
	if err != nil || got.ID != u.ID || sess.ID != res.Session.ID {
		t.Fatalf("uwierzytelnienie: %v", err)
	}
	if _, err := f.auth.Login(f.ctx, "ala@example.com", "zle-haslo-1", false, ClientInfo{}); !errors.Is(err, domain.ErrUnauthorized) {
		t.Fatalf("złe hasło: %v", err)
	}
	f.must(f.auth.Logout(f.ctx, res.Token))
	if _, _, err := f.auth.Authenticate(f.ctx, res.Token); !errors.Is(err, domain.ErrUnauthorized) {
		t.Fatal("po wylogowaniu token nieważny")
	}
	// sesja wygasa po 12 h, gdy nie zaznaczono "Nie wylogowuj mnie"
	short, _ := f.auth.Login(f.ctx, "ala@example.com", "tajne-haslo-1", false, ClientInfo{})
	f.clock.t = f.clock.t.Add(13 * time.Hour)
	if _, _, err := f.auth.Authenticate(f.ctx, short.Token); !errors.Is(err, domain.ErrUnauthorized) {
		t.Fatal("sesja powinna wygasnąć")
	}
}

func TestBlockedAndAdmin(t *testing.T) {
	f := newFixture(t)
	u := f.user("ala@example.com")
	res, _ := f.auth.Login(f.ctx, "ala@example.com", "tajne-haslo-1", false, ClientInfo{})
	created, err := f.auth.EnsureAdmin(f.ctx, "admin@example.com", "Silne-haslo-2026")
	if err != nil || !created {
		t.Fatalf("admin: %v", err)
	}
	if again, _ := f.auth.EnsureAdmin(f.ctx, "admin@example.com", "inne-haslo-1"); again {
		t.Fatal("drugi raz nie tworzy konta")
	}
	if _, err := f.admin.SetBlocked(f.ctx, "admin", u.ID, true); err != nil {
		t.Fatal(err)
	}
	if _, _, err := f.auth.Authenticate(f.ctx, res.Token); !errors.Is(err, domain.ErrUnauthorized) {
		t.Fatalf("zablokowany użytkownik zostaje wylogowany: %v", err)
	}
	if _, err := f.auth.Login(f.ctx, "ala@example.com", "tajne-haslo-1", false, ClientInfo{}); !errors.Is(err, domain.ErrAccountLocked) {
		t.Fatalf("logowanie zablokowanego: %v", err)
	}
	admin, _ := f.repos.Users.GetByEmail(f.ctx, "admin@example.com")
	if _, err := f.admin.SetBlocked(f.ctx, "admin", admin.ID, true); !errors.Is(err, domain.ErrInvalidState) {
		t.Fatal("administratora nie można zablokować")
	}
	if err := f.account.DeleteAccount(f.ctx, admin.ID, "Silne-haslo-2026"); !errors.Is(err, domain.ErrForbidden) {
		t.Fatal("konta administratora nie usuwa się z poziomu ustawień użytkownika")
	}
	st, err := f.admin.Stats(f.ctx)
	if err != nil || st.Users != 1 || st.Admins != 1 || !st.DatabaseOK {
		t.Fatalf("statystyki: %+v %v", st, err)
	}
	views, total, _ := f.admin.Users(f.ctx, repository.UserQuery{Search: "ala"})
	if total != 1 || !views[0].User.Blocked {
		t.Fatalf("lista kont: %+v", views)
	}
}

func TestAccountSettingsAndPassword(t *testing.T) {
	f := newFixture(t)
	u := f.user("ala@example.com")
	eur, en, budget := "EUR", "en", int64(25000)
	got, err := f.account.UpdateSettings(f.ctx, u.ID, AccountSettings{BaseCurrency: &eur, Language: &en, BudgetMinor: &budget})
	if err != nil || got.BaseCurrency != domain.EUR || got.Language != "en" || got.BudgetMinor != 25000 {
		t.Fatalf("ustawienia: %+v %v", got, err)
	}
	gbp := "GBP"
	if _, err := f.account.UpdateSettings(f.ctx, u.ID, AccountSettings{BaseCurrency: &gbp}); reason(err) != "currency_unavailable" {
		t.Fatalf("waluta spoza słownika: %v", err)
	}

	a, _ := f.auth.Login(f.ctx, "ala@example.com", "tajne-haslo-1", false, ClientInfo{})
	b, _ := f.auth.Login(f.ctx, "ala@example.com", "tajne-haslo-1", false, ClientInfo{})
	if err := f.account.ChangePassword(f.ctx, u.ID, a.Session.ID, "zle", "nowe-haslo-2"); reason(err) != "password_incorrect" {
		t.Fatalf("złe obecne hasło: %v", err)
	}
	f.must(f.account.ChangePassword(f.ctx, u.ID, a.Session.ID, "tajne-haslo-1", "nowe-haslo-2"))
	if _, _, err := f.auth.Authenticate(f.ctx, b.Token); err == nil {
		t.Fatal("inne sesje wylogowane po zmianie hasła")
	}
	if _, _, err := f.auth.Authenticate(f.ctx, a.Token); err != nil {
		t.Fatal("bieżąca sesja zostaje")
	}
	if out := f.email.Outbox(); len(out) != 1 || !strings.Contains(out[0].Subject, "password") {
		t.Fatalf("ostrzeżenie o zmianie hasła po angielsku: %+v", out)
	}
}

func TestPasswordReset(t *testing.T) {
	f := newFixture(t)
	u := f.user("ala@example.com")
	login, _ := f.auth.Login(f.ctx, "ala@example.com", "tajne-haslo-1", false, ClientInfo{})
	f.must(f.account.RequestPasswordReset(f.ctx, "nie-ma@example.com", "1.1.1.1"))
	if len(f.email.Outbox()) != 0 {
		t.Fatal("dla nieistniejącego konta nic nie wysyłamy")
	}
	f.must(f.account.RequestPasswordReset(f.ctx, "ala@example.com", "1.1.1.1"))
	msg := f.email.Outbox()[0]
	code := msg.Body[strings.Index(msg.Body, ": ")+2 : strings.Index(msg.Body, ": ")+8]
	if err := f.account.ResetPassword(f.ctx, "ala@example.com", "000000", "nowe-haslo-3"); reason(err) != "reset_code_invalid" {
		t.Fatalf("zły kod: %v", err)
	}
	f.must(f.account.ResetPassword(f.ctx, "ala@example.com", code, "nowe-haslo-3"))
	if _, _, err := f.auth.Authenticate(f.ctx, login.Token); err == nil {
		t.Fatal("reset hasła wylogowuje")
	}
	if _, err := f.auth.Login(f.ctx, u.Email, "nowe-haslo-3", false, ClientInfo{}); err != nil {
		t.Fatal(err)
	}
}

func TestDeleteAccountAndExport(t *testing.T) {
	f := newFixture(t)
	u := f.user("ala@example.com")
	f.add(u.ID, "Netflix", 49, "PLN", "MONTHLY", "2026-09-17")
	exp, err := f.account.Export(f.ctx, u.ID)
	if err != nil || len(exp.Subscriptions) != 1 || exp.User.Email != u.Email {
		t.Fatalf("eksport danych: %+v %v", exp, err)
	}
	if err := f.account.DeleteAccount(f.ctx, u.ID, "zle"); reason(err) != "password_incorrect" {
		t.Fatal("potwierdzenie hasłem")
	}
	f.must(f.account.DeleteAccount(f.ctx, u.ID, "tajne-haslo-1"))
	if n, _ := f.repos.Subscriptions.Count(f.ctx); n != 0 {
		t.Fatal("dane usunięte")
	}
}

// --- subskrypcje -----------------------------------------------------------------

// TestBackfillOnCreate - przykład z prośby zespołu: dziś 17.11.2026, podana
// data 17.11.2025 -> 12 płatności w historii, następna 17.11.2026.
func TestBackfillOnCreate(t *testing.T) {
	f := newFixture(t)
	u := f.user("ala@example.com")
	in := SubscriptionInput{Name: "Spotify", Amount: 23.99, Currency: "PLN", Cycle: "MONTHLY", NextPaymentDate: day("2025-11-17"),
		CategoryIDs: []string{"music"}, RecordPastPayments: true}
	prev, err := f.subs.Preview(f.ctx, in)
	if err != nil || len(prev.PastDates) != 12 || prev.Total.Minor != 12*2399 || !prev.NextPaymentDate.Equal(day("2026-11-17")) {
		t.Fatalf("podgląd: %+v %v", prev, err)
	}
	res, err := f.subs.Create(f.ctx, u.ID, in)
	f.must(err)
	if res.Backfilled != 12 || !res.Subscription.NextPaymentDate.Equal(day("2026-11-17")) {
		t.Fatalf("utworzenie: %+v", res)
	}
	ps, _ := f.repos.Payments.ListByUser(f.ctx, u.ID, repository.PaymentQuery{})
	if len(ps) != 12 || ps[0].Source != domain.SourceBackfill || !ps[11].Date.Equal(day("2025-11-17")) {
		t.Fatalf("historia: %d", len(ps))
	}
	// bez zaznaczenia opcji historia się nie zmienia
	in.Name, in.RecordPastPayments = "YouTube Premium", false
	res, _ = f.subs.Create(f.ctx, u.ID, in)
	if res.Backfilled != 0 {
		t.Fatal("bez uzupełniania historii")
	}
	// edycja: przesunięcie daty wstecz dopisuje tylko brakujące terminy
	sub := res.Subscription
	upd := SubscriptionInput{Name: sub.Name, Amount: 25, Currency: "PLN", Cycle: "MONTHLY", NextPaymentDate: day("2026-09-17"), RecordPastPayments: true}
	res, err = f.subs.Update(f.ctx, u.ID, sub.ID, upd)
	f.must(err)
	if res.Backfilled != 2 || res.Subscription.CategoryIDs[0] != "music" {
		t.Fatalf("edycja z datą wstecz: %+v", res)
	}
	res, _ = f.subs.Update(f.ctx, u.ID, sub.ID, upd)
	if res.Backfilled != 0 {
		t.Fatal("bez duplikatów")
	}
	if _, err := f.subs.Preview(f.ctx, SubscriptionInput{Amount: 1, Currency: "PLN", Cycle: "WEEKLY", NextPaymentDate: day("2010-01-01")}); reason(err) != "date_too_old" {
		t.Fatalf("data sprzed 10 lat: %v", err)
	}
}

func TestSubscriptionRules(t *testing.T) {
	f := newFixture(t)
	u := f.user("ala@example.com")
	other := f.user("ola@example.com")
	s := f.add(u.ID, "Netflix", 49, "PLN", "MONTHLY", "2026-12-01")
	if _, err := f.subs.Get(f.ctx, other.ID, s.ID); !errors.Is(err, domain.ErrNotFound) {
		t.Fatal("cudza subskrypcja niewidoczna")
	}
	f.must(f.subs.Delete(f.ctx, u.ID, s.ID))
	// waluta wyłączona przez administratora: nowa subskrypcja - nie, edycja istniejącej - tak
	usd := f.add(u.ID, "iCloud", 2.99, "USD", "MONTHLY", "2026-12-01", "cloud")
	off := false
	_, err := f.curr.Update(f.ctx, "admin", domain.USD, nil, &off)
	f.must(err)
	if _, err := f.subs.Create(f.ctx, u.ID, SubscriptionInput{Name: "X", Amount: 1, Currency: "USD", Cycle: "MONTHLY",
		NextPaymentDate: day("2026-12-01"), CategoryIDs: []string{"cloud"}}); reason(err) != "currency_unavailable" {
		t.Fatalf("nieaktywna waluta: %v", err)
	}
	if _, err := f.subs.Update(f.ctx, u.ID, usd.ID, SubscriptionInput{Name: "iCloud+", Amount: 3.99, Currency: "USD", Cycle: "MONTHLY",
		NextPaymentDate: day("2026-12-01")}); err != nil {
		t.Fatalf("edycja w dotychczasowej walucie: %v", err)
	}
	// wznowienie z datą z przeszłości nie dopisuje płatności za okres wstrzymania
	_, _ = f.subs.Pause(f.ctx, u.ID, usd.ID)
	r, err := f.subs.Resume(f.ctx, u.ID, usd.ID, day("2026-10-01"))
	f.must(err)
	if !r.NextPaymentDate.Equal(day("2026-12-01")) {
		t.Fatalf("wznowienie: %v", r.NextPaymentDate)
	}
	if n, _ := f.repos.Payments.Count(f.ctx); n != 0 {
		t.Fatal("brak płatności za okres wstrzymania")
	}
	if _, err := f.subs.Create(f.ctx, u.ID, SubscriptionInput{Name: "Y", Amount: 1, Currency: "PLN", Cycle: "MONTHLY",
		NextPaymentDate: day("2026-12-01"), CategoryIDs: []string{"nie-ma"}}); reason(err) != "category_unknown" {
		t.Fatalf("nieznana kategoria: %v", err)
	}
}

func TestSearch(t *testing.T) {
	f := newFixture(t)
	u := f.user("ala@example.com")
	f.add(u.ID, "Netflix", 49, "PLN", "MONTHLY", "2026-12-05")
	f.add(u.ID, "JetBrains", 289, "EUR", "YEARLY", "2027-03-01", "software")
	f.add(u.ID, "Duolingo", 5, "EUR", "WEEKLY", "2026-11-20", "education")
	p := f.add(u.ID, "Spotify", 23.99, "PLN", "MONTHLY", "2026-11-25", "music")
	_, _ = f.subs.Pause(f.ctx, u.ID, p.ID)
	names := func(fl SubscriptionFilter) string {
		list, err := f.search.Search(f.ctx, u.ID, fl)
		f.must(err)
		var out []string
		for _, s := range list {
			out = append(out, s.Name)
		}
		return strings.Join(out, ",")
	}
	if got := names(SubscriptionFilter{SortBy: SortByNextPayment}); got != "Duolingo,Spotify,Netflix,JetBrains" {
		t.Errorf("domyślnie po dacie: %s", got)
	}
	if got := names(SubscriptionFilter{SortBy: SortByCost, Desc: true}); got != "JetBrains,Duolingo,Netflix,Spotify" {
		t.Errorf("po koszcie miesięcznym w PLN: %s", got)
	}
	if got := names(SubscriptionFilter{Status: domain.StatusPaused}); got != "Spotify" {
		t.Errorf("status: %s", got)
	}
	if got := names(SubscriptionFilter{Cycle: domain.Yearly}); got != "JetBrains" {
		t.Errorf("cykl: %s", got)
	}
	if got := names(SubscriptionFilter{Query: "LIX", CategoryID: "streaming"}); got != "Netflix" {
		t.Errorf("tekst + kategoria: %s", got)
	}
	if _, err := ParseSubscriptionFilter("", "", "", "", "price", ""); reason(err) != "sort_invalid" {
		t.Error("nieznane sortowanie")
	}
}

// --- worker i powiadomienia --------------------------------------------------------

func TestWorkerAndReminders(t *testing.T) {
	f := newFixture(t)
	u := f.user("ala@example.com")
	s := f.add(u.ID, "Netflix", 49, "PLN", "MONTHLY", "2026-11-20")
	rep, err := f.worker.RunOnce(f.ctx, f.clock.t) // 17.11: przypomnienie 3 dni przed
	f.must(err)
	if rep.RemindersSent != 2 || rep.RatesUpdated != 2 {
		t.Fatalf("e-mail + push, kursy z symulatora API: %+v", rep)
	}
	if out := f.email.Outbox(); len(out) != 1 || out[0].Subject != "Netflix - płatność za 3 dni" {
		t.Fatalf("e-mail: %+v", out)
	}
	inbox, unread, _ := f.notifs.Inbox(f.ctx, u.ID, repository.NotificationQuery{})
	if len(inbox) != 2 || unread != 1 {
		t.Fatalf("skrzynka: %d, nieprzeczytane push: %d", len(inbox), unread)
	}
	if rep, _ = f.worker.RunOnce(f.ctx, f.clock.t); rep.RemindersSent != 0 {
		t.Fatal("bez duplikatów")
	}
	// tylko push, 1 dzień przed
	_, err = f.account.UpdateNotificationSettings(f.ctx, u.ID, true, []int{1}, false, true)
	f.must(err)
	f.clock.t = day("2026-11-19").Add(8 * time.Hour)
	rep, _ = f.worker.RunOnce(f.ctx, f.clock.t)
	if rep.RemindersSent != 1 || len(f.email.Outbox()) != 1 {
		t.Fatalf("tylko push: %+v", rep)
	}
	// termin płatności: wpis w historii i nowa data
	f.clock.t = day("2026-11-20").Add(8 * time.Hour)
	rep, _ = f.worker.RunOnce(f.ctx, f.clock.t)
	got, _ := f.repos.Subscriptions.GetByID(f.ctx, s.ID)
	if rep.PaymentsRecorded != 1 || !got.NextPaymentDate.Equal(day("2026-12-20")) {
		t.Fatalf("rozliczenie: %+v %v", rep, got.NextPaymentDate)
	}
	f.must(f.notifs.MarkAllRead(f.ctx, u.ID))
	if n, _ := f.notifs.UnreadCount(f.ctx, u.ID); n != 0 {
		t.Fatal("przeczytane")
	}
	if st := f.worker.Status(); st.LastRun.IsZero() || st.LastError != "" {
		t.Fatalf("status Workera: %+v", st)
	}
}

// --- historia: import / eksport ------------------------------------------------------

func TestExportCSV(t *testing.T) {
	f := newFixture(t)
	u := f.user("ala@example.com")
	in := SubscriptionInput{Name: "=HYPERLINK(\"x\")", Amount: 10.5, Currency: "EUR", Cycle: "MONTHLY", NextPaymentDate: day("2026-10-17"),
		CategoryIDs: []string{"other"}, RecordPastPayments: true}
	_, err := f.subs.Create(f.ctx, u.ID, in)
	f.must(err)
	var buf bytes.Buffer
	f.must(f.history.ExportCSV(f.ctx, u.ID, repository.PaymentQuery{}, &buf))
	out := buf.String()
	if !strings.HasPrefix(out, "\ufeffdata;subskrypcja;kwota;waluta") || !strings.Contains(out, "'=HYPERLINK") ||
		!strings.Contains(out, ";10,50;EUR;44,63;PLN;BACKFILL") {
		t.Fatalf("CSV:\n%s", out)
	}
}

func TestPaymentEditDelete(t *testing.T) {
	f := newFixture(t)
	u := f.user("ala@example.com")
	other := f.user("ola@example.com")
	_, err := f.subs.Create(f.ctx, u.ID, SubscriptionInput{Name: "Netflix", Amount: 49, Currency: "PLN", Cycle: "MONTHLY",
		NextPaymentDate: day("2026-10-17"), CategoryIDs: []string{"streaming"}, RecordPastPayments: true})
	f.must(err)
	entries, _, _ := f.history.History(f.ctx, u.ID, repository.PaymentQuery{})
	id := entries[0].Payment.ID
	if _, err := f.history.UpdatePayment(f.ctx, other.ID, id, 1, day("2026-10-17")); !errors.Is(err, domain.ErrNotFound) {
		t.Fatal("cudzy wpis")
	}
	e, err := f.history.UpdatePayment(f.ctx, u.ID, id, 55.5, day("2026-10-18"))
	if err != nil || e.Converted.Minor != 5550 {
		t.Fatalf("edycja: %+v %v", e, err)
	}
	f.must(f.history.DeletePayment(f.ctx, u.ID, id))
	if n, _ := f.repos.Payments.Count(f.ctx); n != 0 {
		t.Fatal("usunięcie wpisu")
	}
}

// --- analiza ---------------------------------------------------------------------

func TestSummaryAndUpcoming(t *testing.T) {
	f := newFixture(t)
	u := f.user("ala@example.com")
	f.add(u.ID, "Netflix", 49, "PLN", "MONTHLY", "2026-11-20")
	f.add(u.ID, "JetBrains", 120, "EUR", "YEARLY", "2027-03-01", "software", "education")
	budget := int64(10000)
	_, _ = f.account.UpdateSettings(f.ctx, u.ID, AccountSettings{BudgetMinor: &budget})
	s, err := f.analyt.Summary(f.ctx, u.ID, AnalyticsOptions{})
	f.must(err)
	// 49 + 120*4.25/12 = 49 + 42.50 = 91.50 zł miesięcznie
	if s.MonthlyTotal.Minor != 9150 || s.YearlyTotal.Minor != 49*12*100+51000 || s.Budget.Minor != 10000 {
		t.Fatalf("podsumowanie: %+v", s)
	}
	var sum int64
	for _, c := range s.ByCategory {
		sum += c.Monthly.Minor
	}
	if sum != s.MonthlyTotal.Minor || s.ByCategory[0].CategoryName != "Streaming" {
		t.Fatalf("kategorie sumują się do całości: %+v", s.ByCategory)
	}
	if len(s.Upcoming) != 1 || s.Next30Days.Minor != 4900 || s.TopSubscriptions[0].Name != "Netflix" {
		t.Fatalf("najbliższe 30 dni: %+v", s.Upcoming)
	}
	occ, base, err := f.analyt.Upcoming(f.ctx, u.ID, AnalyticsOptions{}, day("2026-11-01"), day("2027-01-31"))
	if err != nil || base != domain.PLN || len(occ) != 3 || !occ[0].Date.Equal(day("2026-11-20")) {
		t.Fatalf("kalendarz: %v %v", occ, err)
	}
	if _, _, err := f.analyt.Upcoming(f.ctx, u.ID, AnalyticsOptions{}, day("2026-11-01"), day("2027-06-01")); reason(err) != "range_invalid" {
		t.Fatal("za długi przedział kalendarza")
	}
}

func TestReport(t *testing.T) {
	f := newFixture(t)
	u := f.user("ala@example.com")
	_, err := f.subs.Create(f.ctx, u.ID, SubscriptionInput{Name: "Netflix", Amount: 49, Currency: "PLN", Cycle: "MONTHLY",
		NextPaymentDate: day("2026-09-17"), CategoryIDs: []string{"streaming"}, RecordPastPayments: true})
	f.must(err)
	rep, err := f.report.Report(f.ctx, u.ID, AnalyticsOptions{}, day("2026-09-01"), day("2027-01-01"))
	f.must(err)
	if len(rep.Months) != 5 || rep.Total.Minor != 5*4900 || !rep.Months[2].Projected || rep.Months[1].Projected {
		t.Fatalf("raport: %+v", rep)
	}
	if len(rep.BySubscription) != 1 || rep.BySubscription[0].Monthly.Minor != 5*4900 {
		t.Fatalf("według subskrypcji: %+v", rep.BySubscription)
	}
	if _, err := f.report.Report(f.ctx, u.ID, AnalyticsOptions{}, day("2026-01-01"), day("2028-06-01")); reason(err) != "range_too_long" {
		t.Fatal("limit 24 miesięcy")
	}
}

// --- administracja -------------------------------------------------------------------

func TestCategoriesAdmin(t *testing.T) {
	f := newFixture(t)
	u := f.user("ala@example.com")
	c, err := f.cats.Create(f.ctx, "admin", CategoryInput{Name: "Gry wideo", Translations: map[string]string{"en": "Video games"}, Color: "#336699"})
	f.must(err)
	c2, _ := f.cats.Create(f.ctx, "admin", CategoryInput{Name: "Gry wideo"})
	if c.ID != "gry-wideo" || c2.ID != "gry-wideo-2" {
		t.Fatalf("identyfikatory: %s %s", c.ID, c2.ID)
	}
	s := f.add(u.ID, "Game Pass", 59, "PLN", "MONTHLY", "2026-12-01", c.ID)
	usage, _ := f.cats.ListWithUsage(f.ctx)
	for _, x := range usage {
		if x.ID == c.ID && x.Subscriptions != 1 {
			t.Fatal("licznik użycia")
		}
	}
	moved, err := f.cats.Delete(f.ctx, "admin", c.ID)
	if err != nil || moved != 1 {
		t.Fatalf("usunięcie: %d %v", moved, err)
	}
	got, _ := f.repos.Subscriptions.GetByID(f.ctx, s.ID)
	if got.CategoryIDs[0] != domain.CategoryOther {
		t.Fatal("subskrypcja w kategorii Inne")
	}
	if _, err := f.cats.Delete(f.ctx, "admin", domain.CategoryOther); reason(err) != "category_protected" {
		t.Fatal("Inne chronione")
	}
}

func TestCurrenciesAdmin(t *testing.T) {
	f := newFixture(t)
	u := f.user("ala@example.com")
	_, err := f.curr.Add(f.ctx, "admin", "gbp", 5)
	f.must(err)
	if _, err := f.curr.Add(f.ctx, "admin", "GBP", 5); reason(err) != "currency_exists" {
		t.Fatal("duplikat waluty")
	}
	f.add(u.ID, "Times", 10, "GBP", "MONTHLY", "2026-12-01", "other")
	s, _ := f.analyt.Summary(f.ctx, u.ID, AnalyticsOptions{})
	if s.MonthlyTotal.Minor != 5000 {
		t.Fatalf("przeliczenie nowej waluty: %v", s.MonthlyTotal)
	}
	rate := 6.0
	_, err = f.curr.Update(f.ctx, "admin", "GBP", &rate, nil)
	f.must(err)
	if s, _ = f.analyt.Summary(f.ctx, u.ID, AnalyticsOptions{}); s.MonthlyTotal.Minor != 6000 {
		t.Fatal("zmiana kursu unieważnia cache")
	}
	res, err := f.curr.Refresh(f.ctx, "admin")
	if err != nil || len(res.Updated) != 3 {
		t.Fatalf("aktualizacja z API: %+v %v", res, err)
	}
	if s, _ = f.analyt.Summary(f.ctx, u.ID, AnalyticsOptions{}); s.MonthlyTotal.Minor != 4950 {
		t.Fatalf("kurs z API: %v", s.MonthlyTotal)
	}
	active, _ := f.curr.Active(f.ctx)
	if active[0].Code != domain.PLN || len(active) != 4 {
		t.Fatalf("aktywne waluty: %+v", active)
	}
}

func TestSupport(t *testing.T) {
	f := newFixture(t)
	u := f.user("ala@example.com")
	tk, err := f.support.Create(f.ctx, u, "bug", "Wykres się nie ładuje", "Po zmianie okresu wykres kołowy jest pusty.")
	f.must(err)
	list, _ := f.support.List(f.ctx, "OPEN")
	if len(list) != 1 || list[0].UserEmail != u.Email {
		t.Fatalf("lista zgłoszeń: %+v", list)
	}
	_, err = f.support.Answer(f.ctx, "admin", tk.ID, "RESOLVED", "Poprawione w wersji 1.0.1, dzięki!")
	f.must(err)
	inbox, unread, _ := f.notifs.Inbox(f.ctx, u.ID, repository.NotificationQuery{})
	if unread != 1 || inbox[0].Kind != domain.KindSupport || len(f.email.Outbox()) != 1 {
		t.Fatalf("powiadomienie o odpowiedzi: %+v", inbox)
	}
	mine, _ := f.support.Mine(f.ctx, u.ID)
	if mine[0].Status != domain.TicketResolved {
		t.Fatal("status")
	}
	if _, err := f.support.List(f.ctx, "zly"); reason(err) != "ticket_status_invalid" {
		t.Fatal("zły status")
	}
}
