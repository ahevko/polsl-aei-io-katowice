package api

import (
	"errors"
	"io/fs"
	"log"
	"net/http"
	"os"
	"path"
	"strings"

	"github.com/ahevko/polsl-aei-io-katowice/backend/internal/domain"
	"github.com/ahevko/polsl-aei-io-katowice/backend/internal/notify"
	"github.com/ahevko/polsl-aei-io-katowice/backend/internal/service"
)

// Dependencies - serwisy warstwy logiki wstrzykiwane do warstwy prezentacji.
type Dependencies struct {
	Auth          *service.AuthService
	Accounts      *service.AccountService
	Sessions      *service.SessionService
	Subscriptions *service.SubscriptionService
	Search        *service.SubscriptionSearchService
	Categories    *service.CategoryService
	PlanTypes     *service.PlanTypeService
	Catalog       *service.CatalogService
	Currencies    *service.CurrencyService
	Analytics     *service.AnalyticsService
	Reports       *service.ReportService
	History       *service.PaymentHistoryService
	Notifications *service.NotificationService
	Support       *service.SupportService
	Admin         *service.AdminService
	Events        *service.EventLog
	EmailOutbox   *notify.EmailSimulator // nil przy prawdziwym SMTP
	Logger        *log.Logger
}

// Options - konfiguracja routera.
type Options struct {
	StaticDir     string // zbudowany frontend (frontend/dist); "" = brak
	CORSOrigin    string // tylko dla `npm run dev` (Vite na innym porcie)
	SecureCookies bool   // ciasteczka tylko przez HTTPS
	TrustProxy    bool   // serwer za reverse proxy (X-Forwarded-For/Proto)
	Version       string
}

// NewRouter - FASADA warstwy prezentacji: rejestruje wszystkie trasy REST API
// i zwraca jeden http.Handler opakowany łańcuchem middleware.
func NewRouter(d Dependencies, opt Options) http.Handler {
	cookieSecure, trustProxy = opt.SecureCookies, opt.TrustProxy
	errorLogger = func(err error) {
		d.Logger.Printf("błąd wewnętrzny: %v", err)
	}
	mw := NewAuthMiddleware(d.Auth)
	authed, user, admin := mw.RequireAuth, mw.RequireUser, mw.RequireAdmin

	auth := &AuthHandler{auth: d.Auth, accounts: d.Accounts, sessions: d.Sessions}
	subs := &SubscriptionHandler{subs: d.Subscriptions, search: d.Search}
	dict := &DictionaryHandler{categories: d.Categories, currencies: d.Currencies}
	mine := &PersonalDictionaryHandler{categories: d.Categories, types: d.PlanTypes}
	cat := &CatalogHandler{catalog: d.Catalog}
	an := &AnalyticsHandler{analytics: d.Analytics, reports: d.Reports}
	pay := &PaymentHandler{history: d.History}
	notif := &NotificationHandler{notifications: d.Notifications}
	sup := &SupportHandler{support: d.Support}
	adm := &AdminHandler{admin: d.Admin, categories: d.Categories, currencies: d.Currencies, support: d.Support,
		events: d.Events, outbox: d.EmailOutbox}

	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/health", func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
	})
	mux.HandleFunc("GET /api/config", func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, http.StatusOK, map[string]any{"version": opt.Version, "languages": domain.Languages,
			"passwordMinLength": domain.MinPasswordLen})
	})

	// Konto (diagram "Uwierzytelnianie i konto użytkownika")
	mux.HandleFunc("POST /api/auth/register", auth.Register)
	mux.HandleFunc("POST /api/auth/login", auth.Login)
	mux.HandleFunc("POST /api/auth/logout", auth.Logout)
	mux.HandleFunc("POST /api/auth/password-reset/request", auth.RequestReset)
	mux.HandleFunc("POST /api/auth/password-reset/confirm", auth.ConfirmReset)
	mux.HandleFunc("GET /api/me", authed(auth.Me))
	mux.HandleFunc("PUT /api/me/settings", authed(auth.UpdateSettings))
	mux.HandleFunc("PUT /api/me/password", authed(auth.ChangePassword))
	mux.HandleFunc("GET /api/me/sessions", authed(auth.Sessions))
	mux.HandleFunc("DELETE /api/me/sessions/{id}", authed(auth.RevokeSession))
	mux.HandleFunc("POST /api/me/sessions/revoke-others", authed(auth.RevokeOtherSessions))
	mux.HandleFunc("DELETE /api/me", user(auth.DeleteAccount))
	mux.HandleFunc("GET /api/me/export", user(auth.Export))
	mux.HandleFunc("GET /api/me/notifications", user(auth.GetNotifications))
	mux.HandleFunc("PUT /api/me/notifications", user(auth.UpdateNotifications))

	// Słowniki: kategorie (systemowe + własne), typy subskrypcji, waluty, katalog usług
	mux.HandleFunc("GET /api/categories", user(dict.Categories))
	mux.HandleFunc("POST /api/categories", user(mine.CreateCategory))
	mux.HandleFunc("PUT /api/categories/{id}", user(mine.UpdateCategory))
	mux.HandleFunc("DELETE /api/categories/{id}", user(mine.DeleteCategory))
	mux.HandleFunc("GET /api/plan-types", user(mine.Types))
	mux.HandleFunc("POST /api/plan-types", user(mine.CreateType))
	mux.HandleFunc("PUT /api/plan-types/{id}", user(mine.RenameType))
	mux.HandleFunc("DELETE /api/plan-types/{id}", user(mine.DeleteType))
	mux.HandleFunc("GET /api/currencies", user(dict.Currencies))
	mux.HandleFunc("GET /api/catalog", user(cat.List))

	// Subskrypcje (diagram "Zarządzanie subskrypcjami")
	mux.HandleFunc("GET /api/subscriptions", user(subs.List))
	mux.HandleFunc("POST /api/subscriptions", user(subs.Create))
	mux.HandleFunc("POST /api/subscriptions/preview", user(subs.Preview))
	mux.HandleFunc("GET /api/subscriptions/{id}", user(subs.Get))
	mux.HandleFunc("PUT /api/subscriptions/{id}", user(subs.Update))
	mux.HandleFunc("DELETE /api/subscriptions/{id}", user(subs.Delete))
	mux.HandleFunc("POST /api/subscriptions/{id}/pause", user(subs.Pause))
	mux.HandleFunc("POST /api/subscriptions/{id}/resume", user(subs.Resume))
	mux.HandleFunc("POST /api/subscriptions/{id}/respond", user(subs.Respond))
	mux.HandleFunc("PUT /api/subscriptions/{id}/categories", user(subs.SetCategories))

	// Analiza i historia (diagram "Analiza wydatków i historia płatności")
	mux.HandleFunc("GET /api/analytics/summary", user(an.Summary))
	mux.HandleFunc("GET /api/analytics/report", user(an.Report))
	mux.HandleFunc("GET /api/analytics/calendar", user(an.Calendar))
	mux.HandleFunc("GET /api/payments", user(pay.List))
	mux.HandleFunc("GET /api/payments/export.csv", user(pay.ExportCSV))
	mux.HandleFunc("PUT /api/payments/{id}", user(pay.Update))
	mux.HandleFunc("DELETE /api/payments/{id}", user(pay.Delete))

	// Powiadomienia w aplikacji i zgłoszenia
	mux.HandleFunc("GET /api/notifications", user(notif.List))
	mux.HandleFunc("GET /api/notifications/unread-count", user(notif.UnreadCount))
	mux.HandleFunc("POST /api/notifications/read-all", user(notif.MarkAllRead))
	mux.HandleFunc("POST /api/notifications/{id}/read", user(notif.MarkRead))
	mux.HandleFunc("GET /api/support/tickets", user(sup.Mine))
	mux.HandleFunc("POST /api/support/tickets", user(sup.Create))

	// Administracja (diagram "Administracja systemem") - tylko rola ADMIN
	mux.HandleFunc("GET /api/admin/stats", admin(adm.Stats))
	mux.HandleFunc("GET /api/admin/users", admin(adm.Users))
	mux.HandleFunc("POST /api/admin/users/{id}/block", admin(adm.setBlocked(true)))
	mux.HandleFunc("POST /api/admin/users/{id}/unblock", admin(adm.setBlocked(false)))
	mux.HandleFunc("GET /api/admin/categories", admin(adm.Categories))
	mux.HandleFunc("POST /api/admin/categories", admin(adm.CreateCategory))
	mux.HandleFunc("PUT /api/admin/categories/{id}", admin(adm.UpdateCategory))
	mux.HandleFunc("DELETE /api/admin/categories/{id}", admin(adm.DeleteCategory))
	mux.HandleFunc("GET /api/admin/catalog", admin(cat.AdminList))
	mux.HandleFunc("POST /api/admin/catalog", admin(cat.Create))
	mux.HandleFunc("GET /api/admin/catalog/reference", admin(cat.Reference))
	mux.HandleFunc("POST /api/admin/catalog/import", admin(cat.ImportReference))
	mux.HandleFunc("PUT /api/admin/catalog/{id}", admin(cat.Update))
	mux.HandleFunc("DELETE /api/admin/catalog/{id}", admin(cat.Delete))
	mux.HandleFunc("POST /api/admin/catalog/{id}/plans/{plan}/accept", admin(cat.AcceptReference))
	mux.HandleFunc("GET /api/admin/currencies", admin(adm.Currencies))
	mux.HandleFunc("POST /api/admin/currencies", admin(adm.CreateCurrency))
	mux.HandleFunc("POST /api/admin/currencies/refresh", admin(adm.RefreshRates))
	mux.HandleFunc("PUT /api/admin/currencies/{code}", admin(adm.UpdateCurrency))
	mux.HandleFunc("GET /api/admin/tickets", admin(adm.Tickets))
	mux.HandleFunc("PUT /api/admin/tickets/{id}", admin(adm.AnswerTicket))
	mux.HandleFunc("GET /api/admin/events", admin(adm.Events))
	mux.HandleFunc("POST /api/admin/worker/run", admin(adm.RunWorker))
	mux.HandleFunc("GET /api/admin/outbox", admin(adm.Outbox))

	mux.HandleFunc("/api/", apiNotFound) // nieznane endpointy API -> 404 w JSON

	if opt.StaticDir != "" {
		mux.Handle("/", spaHandler(opt.StaticDir))
	}

	return Chain(mux, Recover(d.Logger, d.Events), Logging(d.Logger), CORS(opt.CORSOrigin))
}

// spaHandler serwuje zbudowany frontend. Pliki z katalogu assets mają
// w nazwie skrót zawartości, więc mogą być buforowane na stałe; każda inna
// ścieżka (np. /panel/subscriptions) zwraca index.html - routing po stronie
// przeglądarki, dzięki czemu adresy można dodać do zakładek i odświeżyć.
func spaHandler(dir string) http.Handler {
	root := os.DirFS(dir)
	files := http.FileServerFS(root)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			w.Header().Set("Allow", "GET, HEAD")
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		name := strings.TrimPrefix(path.Clean("/"+r.URL.Path), "/")
		if name != "" {
			if st, err := fs.Stat(root, name); err == nil && !st.IsDir() {
				if strings.HasPrefix(name, "assets/") {
					w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
				} else {
					w.Header().Set("Cache-Control", "no-cache")
				}
				files.ServeHTTP(w, r)
				return
			} else if err != nil && !errors.Is(err, fs.ErrNotExist) {
				http.Error(w, "błąd serwera", http.StatusInternalServerError)
				return
			}
			if path.Ext(name) != "" && !strings.HasSuffix(name, ".html") {
				http.NotFound(w, r) // brakujący plik (np. stary skrypt) - nie podmieniamy na HTML
				return
			}
		}
		index, err := fs.ReadFile(root, "index.html")
		if err != nil {
			http.Error(w, "brak zbudowanego frontendu (npm run build)", http.StatusNotFound)
			return
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Header().Set("Cache-Control", "no-cache")
		_, _ = w.Write(index)
	})
}
