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
	"github.com/ahevko/polsl-aei-io-katowice/backend/internal/repository/memory"
	"github.com/ahevko/polsl-aei-io-katowice/backend/internal/security"
	"github.com/ahevko/polsl-aei-io-katowice/backend/internal/service"
)

// Testy integracyjne: pełny przepływ przez wszystkie warstwy
// (HTTP -> middleware -> handler -> serwis -> repozytorium in-memory).

type env struct {
	t      *testing.T
	srv    *httptest.Server
	outbox *notify.EmailSimulator
}

func newEnv(t *testing.T) *env {
	t.Helper()
	ctx := context.Background()
	repos := memory.New()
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
	worker := service.NewBillingWorker(repos, notifs, curr, sessions, events, clock, logger)
	if err := curr.EnsureDefaults(ctx); err != nil {
		t.Fatal(err)
	}
	if err := cats.EnsureDefaults(ctx); err != nil {
		t.Fatal(err)
	}
	static := t.TempDir()
	_ = os.MkdirAll(filepath.Join(static, "assets"), 0o755)
	_ = os.WriteFile(filepath.Join(static, "index.html"), []byte("<!doctype html><title>SubMonitor</title>"), 0o644)
	_ = os.WriteFile(filepath.Join(static, "assets", "app-abc.js"), []byte("console.log(1)"), 0o644)

	h := NewRouter(Dependencies{
		Auth: auth, Subscriptions: service.NewSubscriptionService(repos.Subscriptions, repos.Categories, repos.Payments, curr, clock),
		Search: service.NewSubscriptionSearchService(repos.Subscriptions, conv), Categories: cats, Currencies: curr,
		Analytics:     service.NewAnalyticsService(repos.Subscriptions, repos.Users, repos.Categories, conv, clock),
		Reports:       service.NewReportService(repos.Subscriptions, repos.Payments, repos.Users, repos.Categories, conv, clock),
		History:       service.NewPaymentHistoryService(repos.Payments, repos.Subscriptions, repos.Users, curr, conv, clock),
		Notifications: notifs, Worker: worker, Events: events, EmailOutbox: outbox, Logger: logger,
	}, Options{StaticDir: static, Version: "test"})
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

func TestSPARouting(t *testing.T) {
	e := newEnv(t)
	for _, p := range []string{"/", "/panel", "/panel/subscriptions/abc", "/login"} {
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
