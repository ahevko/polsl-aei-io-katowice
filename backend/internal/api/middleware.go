package api

import (
	"context"
	"errors"
	"log"
	"net"
	"net/http"
	"strings"
	"time"

	"github.com/ahevko/polsl-aei-io-katowice/backend/internal/domain"
	"github.com/ahevko/polsl-aei-io-katowice/backend/internal/service"
)

// Middleware - wzorzec ŁAŃCUCH ZOBOWIĄZAŃ / DEKORATOR: każde ogniwo
// opakowuje kolejny http.Handler i może przerwać przetwarzanie żądania.
type Middleware func(http.Handler) http.Handler

// Chain składa middleware w kolejności podania (pierwszy = zewnętrzny).
func Chain(h http.Handler, mws ...Middleware) http.Handler {
	for i := len(mws) - 1; i >= 0; i-- {
		h = mws[i](h)
	}
	return h
}

// Logging zapisuje metodę, ścieżkę (bez parametrów zapytania - mogą
// zawierać dane użytkownika), status i czas obsługi żądania API.
func Logging(logger *log.Logger) Middleware {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			start := time.Now()
			rec := &statusRecorder{ResponseWriter: w, status: http.StatusOK}
			next.ServeHTTP(rec, r)
			if strings.HasPrefix(r.URL.Path, "/api/") {
				logger.Printf("%s %s -> %d (%s)", r.Method, r.URL.Path, rec.status, time.Since(start).Round(time.Microsecond))
			}
		})
	}
}

type statusRecorder struct {
	http.ResponseWriter
	status int
}

func (s *statusRecorder) WriteHeader(code int) {
	s.status = code
	s.ResponseWriter.WriteHeader(code)
}

// Recover zamienia panikę w odpowiedź 500 zamiast zatrzymania serwera
// i zapisuje zdarzenie w dzienniku administratora.
func Recover(logger *log.Logger, events *service.EventLog) Middleware {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			defer func() {
				if v := recover(); v != nil {
					if v == http.ErrAbortHandler {
						panic(v)
					}
					logger.Printf("panic: %v", v)
					events.Error(r.Context(), service.EventServerError, "", "panic przy %s %s: %v", r.Method, r.URL.Path, v)
					writeJSON(w, http.StatusInternalServerError, errorDTO{Error: "błąd wewnętrzny serwera", Code: codeInternal})
				}
			}()
			next.ServeHTTP(w, r)
		})
	}
}

// CORS - tylko dla serwera deweloperskiego Vite na innym porcie (w trybie
// produkcyjnym frontend jest serwowany z tego samego adresu i CORS jest wyłączony).
func CORS(allowedOrigin string) Middleware {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if allowedOrigin != "" && r.Header.Get("Origin") == allowedOrigin {
				w.Header().Set("Access-Control-Allow-Origin", allowedOrigin)
				w.Header().Set("Access-Control-Allow-Credentials", "true")
				w.Header().Set("Access-Control-Allow-Headers", "Content-Type, X-Requested-With")
				w.Header().Set("Access-Control-Allow-Methods", "GET, POST, PUT, DELETE, OPTIONS")
				w.Header().Add("Vary", "Origin")
				if r.Method == http.MethodOptions {
					w.WriteHeader(http.StatusNoContent)
					return
				}
			}
			next.ServeHTTP(w, r)
		})
	}
}

// --- uwierzytelnianie --------------------------------------------------------------

// SessionCookie - nazwa ciasteczka sesji (HttpOnly - niedostępne dla JavaScript).
const SessionCookie = "sm_session"

type ctxKey int

const (
	userKey ctxKey = iota + 1
	sessionKey
)

// AuthMiddleware - wymaga ważnej sesji i odpowiedniej roli. Konto
// administratora nie ma dostępu do funkcji zwykłego użytkownika (i odwrotnie).
type AuthMiddleware struct {
	auth *service.AuthService
}

func NewAuthMiddleware(auth *service.AuthService) *AuthMiddleware {
	return &AuthMiddleware{auth: auth}
}

func (m *AuthMiddleware) require(next http.HandlerFunc, allowed ...domain.Role) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		c, err := r.Cookie(SessionCookie)
		if err != nil {
			writeError(w, domain.ErrUnauthorized)
			return
		}
		u, sess, err := m.auth.Authenticate(r.Context(), c.Value)
		if err != nil {
			if errors.Is(err, domain.ErrUnauthorized) || errors.Is(err, domain.ErrAccountLocked) {
				clearSessionCookie(w, r)
			}
			writeError(w, err)
			return
		}
		ok := len(allowed) == 0
		for _, role := range allowed {
			ok = ok || u.Role == role
		}
		if !ok {
			writeError(w, domain.ErrForbidden)
			return
		}
		ctx := context.WithValue(r.Context(), userKey, u)
		ctx = context.WithValue(ctx, sessionKey, sess)
		next(w, r.WithContext(ctx))
	}
}

// RequireAuth - dowolny zalogowany (użytkownik albo administrator).
func (m *AuthMiddleware) RequireAuth(next http.HandlerFunc) http.HandlerFunc { return m.require(next) }

// RequireUser - tylko zwykły użytkownik (dane finansowe, subskrypcje).
func (m *AuthMiddleware) RequireUser(next http.HandlerFunc) http.HandlerFunc {
	return m.require(next, domain.RoleUser)
}

// RequireAdmin - tylko administrator (panel administracyjny).
func (m *AuthMiddleware) RequireAdmin(next http.HandlerFunc) http.HandlerFunc {
	return m.require(next, domain.RoleAdmin)
}

// currentUser odczytuje zalogowanego użytkownika z kontekstu żądania.
func currentUser(r *http.Request) *domain.User {
	u, _ := r.Context().Value(userKey).(*domain.User)
	return u
}

func currentSession(r *http.Request) *domain.Session {
	s, _ := r.Context().Value(sessionKey).(*domain.Session)
	return s
}

// --- ciasteczko sesji ---------------------------------------------------------------

// cookieSecure - czy ciasteczko ma atrybut Secure (HTTPS). Ustawiane z
// konfiguracji; dodatkowo włączane automatycznie dla połączeń TLS.
var cookieSecure = false

func isSecure(r *http.Request) bool {
	return cookieSecure || r.TLS != nil || r.Header.Get("X-Forwarded-Proto") == "https" && trustProxy
}

func setSessionCookie(w http.ResponseWriter, r *http.Request, token string, sess *domain.Session, remember bool) {
	c := &http.Cookie{Name: SessionCookie, Value: token, Path: "/api", HttpOnly: true, Secure: isSecure(r), SameSite: http.SameSiteStrictMode}
	if remember {
		c.Expires = sess.ExpiresAt
		c.MaxAge = int(time.Until(sess.ExpiresAt).Seconds())
	}
	http.SetCookie(w, c)
}

func clearSessionCookie(w http.ResponseWriter, r *http.Request) {
	http.SetCookie(w, &http.Cookie{Name: SessionCookie, Value: "", Path: "/api", HttpOnly: true, Secure: isSecure(r),
		SameSite: http.SameSiteStrictMode, MaxAge: -1, Expires: time.Unix(0, 0)})
}

// --- dane klienta ---------------------------------------------------------------

// trustProxy - czy ufać nagłówkom X-Forwarded-* (serwer za reverse proxy).
var trustProxy = false

// clientIP zwraca adres klienta (używany do limitów prób logowania).
func clientIP(r *http.Request) string {
	if trustProxy {
		if fwd := r.Header.Get("X-Forwarded-For"); fwd != "" {
			first, _, _ := strings.Cut(fwd, ",")
			return strings.TrimSpace(first)
		}
	}
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return host
}

func clientInfo(r *http.Request) service.ClientInfo {
	return service.ClientInfo{UserAgent: r.UserAgent(), IP: clientIP(r)}
}
