package api

import (
	"net/http"

	"github.com/ahevko/polsl-aei-io-katowice/backend/internal/service"
)

// AuthHandler - kontroler UC z diagramu "Uwierzytelnianie i konto użytkownika".
type AuthHandler struct {
	auth *service.AuthService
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
