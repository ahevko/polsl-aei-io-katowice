package api

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"log"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/ahevko/polsl-aei-io-katowice/backend/internal/currency"
	"github.com/ahevko/polsl-aei-io-katowice/backend/internal/notify"
	"github.com/ahevko/polsl-aei-io-katowice/backend/internal/repository/sqldb"
	"github.com/ahevko/polsl-aei-io-katowice/backend/internal/security"
	"github.com/ahevko/polsl-aei-io-katowice/backend/internal/service"
)

// Testy integracyjne: pełny przepływ przez wszystkie warstwy
// (HTTP -> middleware -> handler -> serwis -> repozytorium SQLite w katalogu tymczasowym).

type env struct {
	t      *testing.T
	srv    *httptest.Server
	outbox *notify.EmailSimulator
}

func newEnv(t *testing.T) *env {
	t.Helper()
	ctx := context.Background()
	db, err := sqldb.Open(ctx, sqldb.SQLite, filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	repos := db.Repositories()
	clock := service.SystemClock{}
	logger := log.New(io.Discard, "", 0)
	events := service.NewEventLog(repos.Events, clock, logger)
	rates := currency.NewCachedRateProvider(currency.NewDictionaryProvider(repos.Currencies), time.Hour)
	curr := service.NewCurrencyService(repos.Currencies, rates, currency.NewExchangeAPISimulator(), events, clock)
	conv := service.NewCurrencyConverter(rates)
	outbox := notify.NewEmailSimulator(logger, 50)
	hasher := &security.PBKDF2Hasher{Iterations: 1000, SaltLen: 16, KeyLen: 32}
	sessions := service.NewSessionService(repos.Sessions, clock)
	auth := service.NewAuthService(repos.Users, hasher, sessions, events, clock)
	cats := service.NewCategoryService(repos.Categories, repos.Subscriptions, events)
	notifs := service.NewNotificationService(repos.Subscriptions, repos.Users, repos.Notifications, outbox, events, clock)
	types := service.NewPlanTypeService(repos.PlanTypes, clock)
	catalog := service.NewCatalogService(repos.Catalog, repos.Categories, nil, events, clock)
	worker := service.NewBillingWorker(repos, notifs, curr, sessions, events, clock, logger)
	support := service.NewSupportService(repos.Tickets, repos.Users, notifs, events, clock)
	if err := curr.EnsureDefaults(ctx); err != nil {
		t.Fatal(err)
	}
	if err := cats.EnsureDefaults(ctx); err != nil {
		t.Fatal(err)
	}
	if err := catalog.EnsureSeed(ctx); err != nil {
		t.Fatal(err)
	}
	if _, err := auth.EnsureAdmin(ctx, "root@example.com", "Silne-haslo-2026"); err != nil {
		t.Fatal(err)
	}
	static := t.TempDir()
	_ = os.MkdirAll(filepath.Join(static, "assets"), 0o755)
	_ = os.WriteFile(filepath.Join(static, "index.html"), []byte("<!doctype html><title>SubMonitor</title>"), 0o644)
	_ = os.WriteFile(filepath.Join(static, "assets", "app-abc.js"), []byte("console.log(1)"), 0o644)

	h := NewRouter(Dependencies{
		Auth: auth, Accounts: service.NewAccountService(repos, hasher, sessions, security.NewResetCodeStore(time.Minute), outbox, curr, events, clock),
		Sessions: sessions, Subscriptions: service.NewSubscriptionService(repos.Subscriptions, repos.Categories, repos.Payments, repos.Users,
			types, curr, notifs, clock), PlanTypes: types,
		Catalog: catalog,
		Search:  service.NewSubscriptionSearchService(repos.Subscriptions, conv), Categories: cats, Currencies: curr,
		Analytics:     service.NewAnalyticsService(repos.Subscriptions, repos.Users, repos.Categories, conv, clock),
		Reports:       service.NewReportService(repos.Subscriptions, repos.Payments, repos.Users, repos.Categories, conv, clock),
		History:       service.NewPaymentHistoryService(repos.Payments, repos.Subscriptions, repos.Users, curr, conv, clock),
		Notifications: notifs, Support: support, Events: events, EmailOutbox: outbox, Logger: logger,
		Admin: service.NewAdminService(repos, sessions, worker, curr, events, clock, service.SystemInfo{Database: "sqlite"}),
	}, Options{StaticDir: static})
	srv := httptest.NewServer(h)
	t.Cleanup(srv.Close)
	return &env{t: t, srv: srv, outbox: outbox}
}

// client - przeglądarka: własny słoik ciasteczek i nagłówek CSRF.
type client struct {
	e    *env
	http *http.Client
}

func (e *env) client() *client {
	jar, _ := cookiejar.New(nil)
	return &client{e: e, http: &http.Client{Jar: jar}}
}

func (c *client) do(method, path string, body any, out any) *http.Response {
	c.e.t.Helper()
	var rd io.Reader
	if body != nil {
		b, _ := json.Marshal(body)
		rd = bytes.NewReader(b)
	}
	req, _ := http.NewRequest(method, c.e.srv.URL+path, rd)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	res, err := c.http.Do(req)
	if err != nil {
		c.e.t.Fatal(err)
	}
	defer res.Body.Close()
	raw, _ := io.ReadAll(res.Body)
	if out != nil && len(raw) > 0 {
		if err := json.Unmarshal(raw, out); err != nil {
			c.e.t.Fatalf("%s %s: %v\n%s", method, path, err, raw)
		}
	}
	res.Body = io.NopCloser(bytes.NewReader(raw))
	return res
}

func (c *client) status(method, path string, body any, out any) int {
	c.e.t.Helper()
	return c.do(method, path, body, out).StatusCode
}

func (e *env) register(email string) *client {
	e.t.Helper()
	c := e.client()
	if st := c.status("POST", "/api/auth/register", map[string]string{"email": email, "password": "tajne-haslo-1", "language": "pl"}, nil); st != http.StatusCreated {
		e.t.Fatalf("rejestracja: %d", st)
	}
	return c
}

func readAll(r *http.Response) string {
	b, _ := io.ReadAll(r.Body)
	return string(b)
}

func TestSessionsAndPassword(t *testing.T) {
	e := newEnv(t)
	a := e.register("ala@example.com")
	b := e.client()
	b.status("POST", "/api/auth/login", map[string]any{"email": "ala@example.com", "password": "tajne-haslo-1"}, nil)
	var sessions []sessionDTO
	if a.status("GET", "/api/me/sessions", nil, &sessions) != 200 || len(sessions) != 2 {
		t.Fatalf("sesje: %+v", sessions)
	}
	var other string
	for _, s := range sessions {
		if !s.Current {
			other = s.ID
		}
		if s.IP != "127.0.0.x" {
			t.Errorf("zamaskowany IP: %q", s.IP)
		}
	}
	if a.status("DELETE", "/api/me/sessions/"+other, nil, nil) != 204 || b.status("GET", "/api/me", nil, nil) != 401 {
		t.Fatal("wylogowanie innego urządzenia")
	}
	if a.status("PUT", "/api/me/password", map[string]string{"currentPassword": "tajne-haslo-1", "newPassword": "nowe-haslo-22"}, nil) != 204 {
		t.Fatal("zmiana hasła")
	}
	if a.status("GET", "/api/me", nil, nil) != 200 {
		t.Fatal("bieżąca sesja działa po zmianie hasła")
	}
	// reset hasła: kod przychodzi e-mailem
	c := e.client()
	if c.status("POST", "/api/auth/password-reset/request", map[string]string{"email": "ala@example.com"}, nil) != 202 {
		t.Fatal("prośba o kod")
	}
	body := e.outbox.Outbox()[0].Body
	code := body[strings.Index(body, ": ")+2 : strings.Index(body, ": ")+8]
	if c.status("POST", "/api/auth/password-reset/confirm", map[string]string{"email": "ala@example.com", "code": code, "newPassword": "reset-haslo-3"}, nil) != 204 {
		t.Fatal("ustawienie hasła kodem")
	}
	if a.status("GET", "/api/me", nil, nil) != 401 {
		t.Fatal("reset hasła wylogowuje wszystkie urządzenia")
	}
	var u userDTO
	en := "en"
	if c.status("POST", "/api/auth/login", map[string]any{"email": "ala@example.com", "password": "reset-haslo-3"}, nil) != 200 ||
		c.status("PUT", "/api/me/settings", map[string]any{"language": en, "baseCurrency": "EUR", "budget": 150.5}, &u) != 200 ||
		u.Language != "en" || u.BaseCurrency != "EUR" || u.Budget != 150.5 {
		t.Fatalf("ustawienia: %+v", u)
	}
	var ns notificationSettingsDTO
	if c.status("PUT", "/api/me/notifications", notificationSettingsDTO{Enabled: true, DaysBefore: []int{7, 1}, Push: true}, &ns) != 200 || ns.Email || !ns.Push {
		t.Fatalf("powiadomienia: %+v", ns)
	}
}

func TestSPARouting(t *testing.T) {
	e := newEnv(t)
	for _, p := range []string{"/", "/panel", "/panel/subscriptions/abc", "/admin/users", "/login"} {
		res, err := http.Get(e.srv.URL + p)
		if err != nil {
			t.Fatal(err)
		}
		body := readAll(res)
		if res.StatusCode != 200 || !strings.Contains(body, "SubMonitor") || res.Header.Get("Cache-Control") != "no-cache" {
			t.Errorf("%s: %d %q", p, res.StatusCode, res.Header.Get("Cache-Control"))
		}
	}
	res, _ := http.Get(e.srv.URL + "/assets/app-abc.js")
	if res.StatusCode != 200 || !strings.Contains(res.Header.Get("Cache-Control"), "immutable") {
		t.Errorf("zasoby z hashem: %d %s", res.StatusCode, res.Header.Get("Cache-Control"))
	}
	if res, _ = http.Get(e.srv.URL + "/assets/stary-plik.js"); res.StatusCode != 404 {
		t.Errorf("brakujący skrypt nie jest podmieniany na HTML: %d", res.StatusCode)
	}
	if res, _ = http.Get(e.srv.URL + "/../../etc/passwd"); res.StatusCode != 200 || strings.Contains(readAll(res), "root:") {
		t.Error("path traversal")
	}
}
