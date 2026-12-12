package service

import (
	"context"
	"errors"
	"io"
	"log"
	"testing"
	"time"

	"github.com/ahevko/polsl-aei-io-katowice/backend/internal/currency"
	"github.com/ahevko/polsl-aei-io-katowice/backend/internal/domain"
	"github.com/ahevko/polsl-aei-io-katowice/backend/internal/notify"
	"github.com/ahevko/polsl-aei-io-katowice/backend/internal/repository"
	"github.com/ahevko/polsl-aei-io-katowice/backend/internal/repository/memory"
	"github.com/ahevko/polsl-aei-io-katowice/backend/internal/security"
)

// testClock - zegar sterowany z testu.
type testClock struct{ t time.Time }

func (c *testClock) Now() time.Time { return c.t }

func day(s string) time.Time {
	t, _ := time.Parse("2006-01-02", s)
	return t
}

// fixture - komplet serwisów na repozytoriach in-memory.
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
	subs     *SubscriptionService
	cats     *CategoryService
	curr     *CurrencyService
	analyt   *AnalyticsService
}

func newFixture(t *testing.T) *fixture {
	t.Helper()
	f := &fixture{t: t, ctx: context.Background(), clock: &testClock{t: time.Date(2026, 11, 17, 9, 0, 0, 0, time.UTC)}}
	logger := log.New(io.Discard, "", 0)
	f.repos = memory.New()
	f.email = notify.NewEmailSimulator(logger, 100)
	f.events = NewEventLog(f.repos.Events, f.clock, logger)
	f.cache = currency.NewCachedRateProvider(currency.NewDictionaryProvider(f.repos.Currencies), time.Hour)
	f.curr = NewCurrencyService(f.repos.Currencies, f.cache, currency.NewExchangeAPISimulator(), f.events, f.clock)
	conv := NewCurrencyConverter(f.cache)
	hasher := &security.PBKDF2Hasher{Iterations: 1000, SaltLen: 16, KeyLen: 32}
	f.sessions = NewSessionService(f.repos.Sessions, f.clock)
	f.auth = NewAuthService(f.repos.Users, hasher, f.sessions, f.events, f.clock)
	f.cats = NewCategoryService(f.repos.Categories, f.repos.Subscriptions, f.events)
	f.subs = NewSubscriptionService(f.repos.Subscriptions, f.repos.Categories, f.repos.Payments, f.curr, f.clock)
	f.analyt = NewAnalyticsService(f.repos.Subscriptions, f.repos.Users, f.repos.Categories, conv, f.clock)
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

// --- subskrypcje -----------------------------------------------------------------

func TestSubscriptionRules(t *testing.T) {
	f := newFixture(t)
	u := f.user("ala@example.com")
	other := f.user("ola@example.com")
	s := f.add(u.ID, "Netflix", 49, "PLN", "MONTHLY", "2026-12-01")
	if _, err := f.subs.Get(f.ctx, other.ID, s.ID); !errors.Is(err, domain.ErrNotFound) {
		t.Fatal("cudza subskrypcja niewidoczna")
	}
	f.must(f.subs.Delete(f.ctx, u.ID, s.ID))
	usd := f.add(u.ID, "iCloud", 2.99, "USD", "MONTHLY", "2026-12-01", "cloud")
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

// --- worker i powiadomienia --------------------------------------------------------

// --- historia: import / eksport ------------------------------------------------------

// --- analiza ---------------------------------------------------------------------

func TestSummaryAndUpcoming(t *testing.T) {
	f := newFixture(t)
	u := f.user("ala@example.com")
	f.add(u.ID, "Netflix", 49, "PLN", "MONTHLY", "2026-11-20")
	f.add(u.ID, "JetBrains", 120, "EUR", "YEARLY", "2027-03-01", "software", "education")
	s, err := f.analyt.Summary(f.ctx, u.ID)
	f.must(err)
	// 49 + 120*4.25/12 = 49 + 42.50 = 91.50 zł miesięcznie
	if s.MonthlyTotal.Minor != 9150 || s.YearlyTotal.Minor != 49*12*100+51000 {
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
	occ, base, err := f.analyt.Upcoming(f.ctx, u.ID, day("2026-11-01"), day("2027-01-31"))
	if err != nil || base != domain.PLN || len(occ) != 3 || !occ[0].Date.Equal(day("2026-11-20")) {
		t.Fatalf("kalendarz: %v %v", occ, err)
	}
	if _, _, err := f.analyt.Upcoming(f.ctx, u.ID, day("2026-11-01"), day("2027-06-01")); reason(err) != "range_invalid" {
		t.Fatal("za długi przedział kalendarza")
	}
}

// --- administracja -------------------------------------------------------------------
