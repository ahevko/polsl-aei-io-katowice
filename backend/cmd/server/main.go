// Punkt wejścia serwera - KORZEŃ KOMPOZYCJI (Composition Root):
// tu i tylko tu tworzone są konkretne implementacje i wstrzykiwane do
// kolejnych warstw (Dependency Injection przez konstruktory).
package main

import (
	"context"
	"errors"
	"log"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/ahevko/polsl-aei-io-katowice/backend/internal/api"
	"github.com/ahevko/polsl-aei-io-katowice/backend/internal/currency"
	"github.com/ahevko/polsl-aei-io-katowice/backend/internal/domain"
	"github.com/ahevko/polsl-aei-io-katowice/backend/internal/notify"
	"github.com/ahevko/polsl-aei-io-katowice/backend/internal/pricing"
	"github.com/ahevko/polsl-aei-io-katowice/backend/internal/security"
	"github.com/ahevko/polsl-aei-io-katowice/backend/internal/service"
)

// Version - wersja aplikacji (pokazywana w panelu administratora).
const Version = "0.1.0"

func main() {
	cfg := loadConfig()
	logger := log.New(os.Stdout, "", log.LstdFlags)
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if err := run(ctx, cfg, logger); err != nil {
		logger.Fatal(err)
	}
	logger.Println("Zatrzymano serwer.")
}

func run(ctx context.Context, cfg config, logger *log.Logger) error {
	// --- Warstwa dostępu do danych i integracji ---
	repos, ping, err := openStorage(ctx, cfg)
	if err != nil {
		return err
	}
	defer repos.Close()
	logger.Printf("Baza danych: %s", cfg.DB)

	clock := service.SystemClock{}
	events := service.NewEventLog(repos.Events, clock, logger)
	rates := currency.NewCachedRateProvider(currency.NewDictionaryProvider(repos.Currencies), 30*time.Minute)
	var fetcher currency.RateFetcher
	switch cfg.Rates {
	case "nbp":
		fetcher = currency.NewNBPClient()
	case "simulator":
		fetcher = currency.NewExchangeAPISimulator()
	}

	// e-mail: na razie symulator (wiadomości w logu i w skrzynce w pamięci)
	outbox := notify.NewEmailSimulator(logger, 200)
	var mailer notify.Notifier = outbox
	emailMode := "simulator"

	// --- Warstwa logiki biznesowej ---
	hasher := security.NewPBKDF2Hasher()
	currencies := service.NewCurrencyService(repos.Currencies, rates, fetcher, events, clock)
	converter := service.NewCurrencyConverter(rates)
	sessions := service.NewSessionService(repos.Sessions, clock)
	authSvc := service.NewAuthService(repos.Users, hasher, sessions, events, clock)
	accounts := service.NewAccountService(repos, hasher, sessions, security.NewResetCodeStore(service.ResetCodeTTL), mailer, currencies, events, clock)
	categories := service.NewCategoryService(repos.Categories, repos.Subscriptions, events)
	notifications := service.NewNotificationService(repos.Subscriptions, repos.Users, repos.Notifications, mailer, events, clock)
	planTypes := service.NewPlanTypeService(repos.PlanTypes, clock)
	subs := service.NewSubscriptionService(repos.Subscriptions, repos.Categories, repos.Payments, repos.Users, planTypes, currencies,
		notifications, clock)
	var refSource pricing.Source // ceny referencyjne katalogu (osobny projekt Pricing API)
	if c := pricing.NewClient(cfg.PricingURL, cfg.PricingKey); c != nil {
		refSource = c
	}
	catalog := service.NewCatalogService(repos.Catalog, repos.Categories, pricing.NewCached(refSource, time.Hour), events, clock)
	worker := service.NewBillingWorker(repos, notifications, currencies, sessions, events, clock, logger)
	support := service.NewSupportService(repos.Tickets, repos.Users, notifications, events, clock)
	admin := service.NewAdminService(repos, sessions, worker, currencies, events, clock, service.SystemInfo{
		Version: Version, Database: cfg.DB, EmailMode: emailMode, StartedAt: time.Now(), PingDB: ping, RatesSource: currencies.SourceName()})

	if err := currencies.EnsureDefaults(ctx); err != nil {
		return err
	}
	if err := categories.EnsureDefaults(ctx); err != nil {
		return err
	}
	if err := catalog.EnsureSeed(ctx); err != nil {
		return err
	}
	if cfg.AdminEmail != "" {
		created, err := authSvc.EnsureAdmin(ctx, cfg.AdminEmail, cfg.AdminPassword)
		if err != nil {
			return errors.New("nie udało się utworzyć konta administratora (ADMIN_EMAIL / ADMIN_PASSWORD): " + err.Error())
		}
		if created {
			logger.Printf("Utworzono konto administratora %s", notify.MaskEmail(cfg.AdminEmail))
		}
	}
	if cfg.SeedDemo {
		seedDemo(ctx, logger, authSvc, subs, categories)
	}

	// --- Warstwa prezentacji ---
	staticPath := cfg.StaticDir
	if _, err := os.Stat(staticPath); err != nil {
		logger.Printf("Brak zbudowanego frontendu w %q - serwuję tylko API", staticPath)
		staticPath = ""
	}
	handler := api.NewRouter(api.Dependencies{
		Auth: authSvc, Accounts: accounts, Sessions: sessions, Subscriptions: subs, PlanTypes: planTypes, Catalog: catalog,
		Search: service.NewSubscriptionSearchService(repos.Subscriptions, converter), Categories: categories,
		Currencies: currencies, Analytics: service.NewAnalyticsService(repos.Subscriptions, repos.Users, repos.Categories, converter, clock),
		Reports:       service.NewReportService(repos.Subscriptions, repos.Payments, repos.Users, repos.Categories, converter, clock),
		History:       service.NewPaymentHistoryService(repos.Payments, repos.Subscriptions, repos.Users, currencies, converter, clock),
		Notifications: notifications, Support: support, Admin: admin, Events: events, EmailOutbox: outbox, Logger: logger,
	}, api.Options{StaticDir: staticPath, CORSOrigin: cfg.DevCORS, SecureCookies: cfg.SecureCookies,
		TrustProxy: cfg.TrustProxy, Version: Version})

	worker.Start(ctx, cfg.WorkerInterval)

	srv := &http.Server{
		Addr: cfg.Addr, Handler: handler,
		ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 30 * time.Second, WriteTimeout: 60 * time.Second,
		IdleTimeout: 2 * time.Minute, MaxHeaderBytes: 64 << 10,
	}
	go func() {
		<-ctx.Done()
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = srv.Shutdown(shutdownCtx)
	}()
	shown := cfg.Addr
	if strings.HasPrefix(shown, ":") {
		shown = "localhost" + shown
	}
	logger.Printf("SubMonitor %s działa na http://%s (e-mail: %s, kursy walut: %s)", Version, shown, emailMode, cfg.Rates)
	if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	return nil
}

// seedDemo tworzy konto demonstracyjne z kilkoma subskrypcjami oraz dwa konta znajomych, z którymi demo
// współdzieli subskrypcje. Tworzone domyślnie
// (wyłączenie: -seed-demo=false).
func seedDemo(ctx context.Context, logger *log.Logger, auth *service.AuthService, subs *service.SubscriptionService,
	categories *service.CategoryService) {
	const password = "Subskrypcje2026"
	u, err := auth.Register(ctx, "demo@example.com", password, "pl", service.ClientInfo{IP: "seed"})
	if errors.Is(err, domain.ErrConflict) {
		return // konto już istnieje
	}
	if err != nil {
		logger.Printf("seed: %v", err)
		return
	}
	anna, err1 := auth.Register(ctx, "anna@example.com", password, "pl", service.ClientInfo{IP: "seed"})
	bartek, err2 := auth.Register(ctx, "bartek@example.com", password, "pl", service.ClientInfo{IP: "seed"})
	if err1 != nil || err2 != nil {
		logger.Printf("seed: %v %v", err1, err2)
		return
	}
	gym, err := categories.CreateOwn(ctx, u.ID, service.CategoryInput{Name: "Sport"})
	if err != nil {
		logger.Printf("seed: %v", err)
		return
	}
	today := domain.DateOnly(time.Now())
	samples := []service.SubscriptionInput{
		{Name: "Spotify Premium", Amount: 23.99, Currency: "PLN", Cycle: "MONTHLY", NextPaymentDate: today.AddDate(0, -8, 10), CategoryIDs: []string{"music"}, RecordPastPayments: true, TypeName: "Individual", URL: "spotify.com"},
		{Name: "JetBrains All Products", Amount: 289, Currency: "EUR", Cycle: "YEARLY", NextPaymentDate: today.AddDate(0, 4, 0), CategoryIDs: []string{"software", "education"}, TypeName: "All Products Pack"},
		{Name: "iCloud+ 200 GB", Amount: 2.99, Currency: "USD", Cycle: "MONTHLY", NextPaymentDate: today.AddDate(0, -3, 1), CategoryIDs: []string{"cloud"}, RecordPastPayments: true, TypeName: "200 GB"},
		{Name: "Duolingo Super", Amount: 5.5, Currency: "EUR", Cycle: "WEEKLY", NextPaymentDate: today.AddDate(0, 0, 5), CategoryIDs: []string{"education"}},
		{Name: "Xbox Game Pass", Amount: 59.99, Currency: "PLN", Cycle: "MONTHLY", NextPaymentDate: today.AddDate(0, -2, 18), CategoryIDs: []string{"gaming"}, RecordPastPayments: true, TypeName: "Standard"},
		{Name: "CityFit", Amount: 119, Currency: "PLN", Cycle: "MONTHLY", NextPaymentDate: today.AddDate(0, 0, 12), CategoryIDs: []string{gym.ID}, TypeName: "Open"},
	}
	for _, in := range samples {
		if _, err := subs.Create(ctx, u.ID, in); err != nil {
			logger.Printf("seed %s: %v", in.Name, err)
		}
	}
	// współdzielenie: demo dzieli Netflixa z Anną (zaakceptowała) i Bartkiem
	// (odrzucił), a Anna zaprasza demo do YouTube Premium (czeka na odpowiedź)
	netflix, err := subs.Create(ctx, u.ID, service.SubscriptionInput{Name: "Netflix", Amount: 67, Currency: "PLN", Cycle: "MONTHLY",
		NextPaymentDate: today.AddDate(0, -5, 3), CategoryIDs: []string{"streaming"}, RecordPastPayments: true, TypeName: "Premium", URL: "netflix.com",
		Sharing: &service.SharingInput{OwnerSharePercent: 40, Members: []service.MemberInput{
			{Email: anna.Email, SharePercent: 30, CanEdit: true}, {Email: bartek.Email, SharePercent: 30}}}})
	if err == nil {
		_, _ = subs.Respond(ctx, anna.ID, netflix.Subscription.ID, true, []string{"streaming"})
		_, _ = subs.Respond(ctx, bartek.ID, netflix.Subscription.ID, false, nil)
	}
	if _, err := subs.Create(ctx, anna.ID, service.SubscriptionInput{Name: "YouTube Premium", Amount: 47.99, Currency: "PLN", Cycle: "MONTHLY",
		NextPaymentDate: today.AddDate(0, 0, 9), CategoryIDs: []string{"streaming"}, TypeName: "Rodzinny", URL: "youtube.com/premium",
		Sharing: &service.SharingInput{OwnerSharePercent: 50, Members: []service.MemberInput{{Email: u.Email, SharePercent: 50}}}}); err != nil {
		logger.Printf("seed YouTube: %v", err)
	}
	logger.Println("Utworzono konta demo (hasło " + password + "): demo@example.com, anna@example.com, bartek@example.com")
}
