package api

import (
	"encoding/json"
	"math"
	"net/http"
	"time"

	"github.com/ahevko/polsl-aei-io-katowice/backend/internal/domain"
	"github.com/ahevko/polsl-aei-io-katowice/backend/internal/service"
)

// AuthHandler - kontroler UC z diagramu "Uwierzytelnianie i konto użytkownika".
type AuthHandler struct {
	auth     *service.AuthService
	accounts *service.AccountService
	sessions *service.SessionService
}

// Register - UC "Zarejestruj konto". Po rejestracji użytkownik jest od razu
// zalogowany (ciasteczko sesji).
func (h *AuthHandler) Register(w http.ResponseWriter, r *http.Request) {
	var req registerRequest
	if err := decodeJSON(w, r, &req); err != nil {
		writeError(w, err)
		return
	}
	if _, err := h.auth.Register(r.Context(), req.Email, req.Password, req.Language, clientInfo(r)); err != nil {
		writeError(w, err)
		return
	}
	res, err := h.auth.Login(r.Context(), req.Email, req.Password, false, clientInfo(r))
	if err != nil {
		writeError(w, err)
		return
	}
	setSessionCookie(w, r, res.Token, res.Session, false)
	writeJSON(w, http.StatusCreated, toUserDTO(res.User))
}

// Login - UC "Zaloguj się".
func (h *AuthHandler) Login(w http.ResponseWriter, r *http.Request) {
	var req loginRequest
	if err := decodeJSON(w, r, &req); err != nil {
		writeError(w, err)
		return
	}
	res, err := h.auth.Login(r.Context(), req.Email, req.Password, req.Remember, clientInfo(r))
	if err != nil {
		writeError(w, err)
		return
	}
	setSessionCookie(w, r, res.Token, res.Session, req.Remember)
	writeJSON(w, http.StatusOK, toUserDTO(res.User))
}

// Logout - UC "Wyloguj się". Działa także przy wygasłej sesji.
func (h *AuthHandler) Logout(w http.ResponseWriter, r *http.Request) {
	if c, err := r.Cookie(SessionCookie); err == nil {
		_ = h.auth.Logout(r.Context(), c.Value)
	}
	clearSessionCookie(w, r)
	w.WriteHeader(http.StatusNoContent)
}

func (h *AuthHandler) Me(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, toUserDTO(currentUser(r)))
}

// UpdateSettings - UC "Ustaw walutę domyślną" + język i budżet.
func (h *AuthHandler) UpdateSettings(w http.ResponseWriter, r *http.Request) {
	var req settingsRequest
	if err := decodeJSON(w, r, &req); err != nil {
		writeError(w, err)
		return
	}
	in := service.AccountSettings{BaseCurrency: req.BaseCurrency, Language: req.Language}
	if req.Budget != nil {
		if math.IsNaN(*req.Budget) || math.IsInf(*req.Budget, 0) {
			writeError(w, domain.NewValidationError("budget", "budget_range", "niepoprawny budżet", nil))
			return
		}
		minor := int64(math.Round(*req.Budget * 100))
		in.BudgetMinor = &minor
	}
	u := currentUser(r)
	if u.IsAdmin() { // konto administratora nie prowadzi własnych finansów
		in.BaseCurrency, in.BudgetMinor = nil, nil
	}
	updated, err := h.accounts.UpdateSettings(r.Context(), u.ID, in)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, toUserDTO(updated))
}

// ChangePassword - UC "Zmień hasło".
func (h *AuthHandler) ChangePassword(w http.ResponseWriter, r *http.Request) {
	var req passwordChangeRequest
	if err := decodeJSON(w, r, &req); err != nil {
		writeError(w, err)
		return
	}
	if err := h.accounts.ChangePassword(r.Context(), currentUser(r).ID, currentSession(r).ID, req.CurrentPassword, req.NewPassword); err != nil {
		writeError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// RequestReset - UC "Zresetuj hasło", krok 1: kod na e-mail. Odpowiedź
// jest zawsze taka sama (nie zdradzamy, czy konto istnieje).
func (h *AuthHandler) RequestReset(w http.ResponseWriter, r *http.Request) {
	var req resetRequest
	if err := decodeJSON(w, r, &req); err != nil {
		writeError(w, err)
		return
	}
	if err := h.accounts.RequestPasswordReset(r.Context(), req.Email, clientIP(r)); err != nil {
		writeError(w, err)
		return
	}
	w.WriteHeader(http.StatusAccepted)
}

// ConfirmReset - krok 2: kod + nowe hasło.
func (h *AuthHandler) ConfirmReset(w http.ResponseWriter, r *http.Request) {
	var req resetConfirmRequest
	if err := decodeJSON(w, r, &req); err != nil {
		writeError(w, err)
		return
	}
	if err := h.accounts.ResetPassword(r.Context(), req.Email, req.Code, req.NewPassword); err != nil {
		writeError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// DeleteAccount - UC "Usuń konto" (include: Potwierdź usunięcie konta).
func (h *AuthHandler) DeleteAccount(w http.ResponseWriter, r *http.Request) {
	var req deleteAccountRequest
	if err := decodeJSON(w, r, &req); err != nil {
		writeError(w, err)
		return
	}
	if err := h.accounts.DeleteAccount(r.Context(), currentUser(r).ID, req.Password); err != nil {
		writeError(w, err)
		return
	}
	clearSessionCookie(w, r)
	w.WriteHeader(http.StatusNoContent)
}

// GetNotifications / UpdateNotifications - UC "Skonfiguruj powiadomienia".
func (h *AuthHandler) GetNotifications(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, toNotificationSettingsDTO(currentUser(r)))
}

func (h *AuthHandler) UpdateNotifications(w http.ResponseWriter, r *http.Request) {
	var req notificationSettingsDTO
	if err := decodeJSON(w, r, &req); err != nil {
		writeError(w, err)
		return
	}
	u, err := h.accounts.UpdateNotificationSettings(r.Context(), currentUser(r).ID, req.Enabled, req.DaysBefore, req.Email, req.Push)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, toNotificationSettingsDTO(u))
}

func toNotificationSettingsDTO(u *domain.User) notificationSettingsDTO {
	days := u.ReminderDays
	if days == nil {
		days = []int{}
	}
	return notificationSettingsDTO{Enabled: u.NotifyEnabled, DaysBefore: days, Email: u.NotifyEmail, Push: u.NotifyPush}
}

// Sessions - aktywne sesje (urządzenia) zalogowanego użytkownika.
func (h *AuthHandler) Sessions(w http.ResponseWriter, r *http.Request) {
	list, err := h.sessions.List(r.Context(), currentUser(r).ID)
	if err != nil {
		writeError(w, err)
		return
	}
	cur := currentSession(r).ID
	out := make([]sessionDTO, 0, len(list))
	for _, s := range list {
		out = append(out, sessionDTO{ID: s.ID, CreatedAt: s.CreatedAt, LastSeenAt: s.LastSeenAt, ExpiresAt: s.ExpiresAt,
			UserAgent: s.UserAgent, IP: s.IP, Current: s.ID == cur})
	}
	writeJSON(w, http.StatusOK, out)
}

func (h *AuthHandler) RevokeSession(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if id == currentSession(r).ID {
		writeError(w, domain.NewValidationError("id", "session_current", "bieżącą sesję zakończ przyciskiem Wyloguj", nil))
		return
	}
	if err := h.sessions.RevokeByID(r.Context(), currentUser(r).ID, id); err != nil {
		writeError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *AuthHandler) RevokeOtherSessions(w http.ResponseWriter, r *http.Request) {
	if err := h.sessions.RevokeAll(r.Context(), currentUser(r).ID, currentSession(r).ID); err != nil {
		writeError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// Export - pobranie wszystkich swoich danych (JSON).
func (h *AuthHandler) Export(w http.ResponseWriter, r *http.Request) {
	data, err := h.accounts.Export(r.Context(), currentUser(r).ID)
	if err != nil {
		writeError(w, err)
		return
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Content-Disposition", `attachment; filename="submonitor-dane-`+time.Now().Format(dateLayout)+`.json"`)
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	_ = enc.Encode(data)
}
