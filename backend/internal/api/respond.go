// Package api - warstwa prezentacji po stronie serwera: REST API (JSON)
// wywoływane przez aplikację SPA (React). Odpowiada za mapowanie HTTP <->
// serwisy, bezpieczeństwo żądań (sesje, CSRF, nagłówki) oraz konwersję
// modelu domenowego na obiekty DTO.
package api

import (
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"math"
	"net/http"
	"strings"

	"github.com/ahevko/polsl-aei-io-katowice/backend/internal/domain"
)

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

// Kody błędów w odpowiedziach - frontend rozpoznaje po nich rodzaj problemu
// i wyświetla komunikat w wybranym języku.
const (
	codeValidation   = "validation"
	codeNotFound     = "not_found"
	codeConflict     = "conflict"
	codeUnauthorized = "unauthorized"
	codeForbidden    = "forbidden"
	codeLocked       = "account_locked"
	codeRateLimited  = "rate_limited"
	codeInvalidState = "invalid_state"
	codeTooLarge     = "payload_too_large"
	codeCSRF         = "csrf"
	codeInternal     = "internal"
)

// errorDTO - jednolity format błędu API.
type errorDTO struct {
	Error  string         `json:"error"`
	Code   string         `json:"code"`
	Field  string         `json:"field,omitempty"`
	Reason string         `json:"reason,omitempty"`
	Params map[string]any `json:"params,omitempty"`
}

// errorLogger - zapis nieoczekiwanych błędów (ustawiany przez router).
var errorLogger = func(err error) { log.Printf("błąd wewnętrzny: %v", err) }

// writeError mapuje błędy dziedzinowe na kody HTTP.
func writeError(w http.ResponseWriter, err error) {
	var (
		ve *domain.ValidationError
		ce *domain.ConflictError
		rl *domain.RateLimitError
		mb *http.MaxBytesError
	)
	switch {
	case errors.As(err, &mb):
		writeJSON(w, http.StatusRequestEntityTooLarge, errorDTO{Error: "za duże żądanie", Code: codeTooLarge, Reason: "payload_too_large"})
	case errors.As(err, &ve):
		writeJSON(w, http.StatusBadRequest, errorDTO{Error: ve.Message, Code: codeValidation, Field: ve.Field, Reason: ve.Reason, Params: ve.Params})
	case errors.As(err, &rl):
		secs := int(math.Ceil(rl.RetryAfter.Seconds()))
		w.Header().Set("Retry-After", fmt.Sprint(secs))
		writeJSON(w, http.StatusTooManyRequests, errorDTO{Error: rl.Error(), Code: codeRateLimited, Reason: "rate_limited",
			Params: map[string]any{"minutes": int(math.Ceil(rl.RetryAfter.Minutes()))}})
	case errors.As(err, &ce):
		writeJSON(w, http.StatusConflict, errorDTO{Error: ce.Message, Code: codeConflict, Reason: ce.Reason})
	case errors.Is(err, domain.ErrValidation):
		writeJSON(w, http.StatusBadRequest, errorDTO{Error: err.Error(), Code: codeValidation})
	case errors.Is(err, domain.ErrNotFound):
		writeJSON(w, http.StatusNotFound, errorDTO{Error: "nie znaleziono", Code: codeNotFound})
	case errors.Is(err, domain.ErrConflict):
		writeJSON(w, http.StatusConflict, errorDTO{Error: "konflikt danych", Code: codeConflict})
	case errors.Is(err, domain.ErrUnauthorized):
		writeJSON(w, http.StatusUnauthorized, errorDTO{Error: "niepoprawny e-mail lub hasło albo sesja wygasła", Code: codeUnauthorized})
	case errors.Is(err, domain.ErrAccountLocked):
		writeJSON(w, http.StatusForbidden, errorDTO{Error: "konto zostało zablokowane przez administratora", Code: codeLocked})
	case errors.Is(err, domain.ErrForbidden):
		writeJSON(w, http.StatusForbidden, errorDTO{Error: "brak uprawnień", Code: codeForbidden})
	case errors.Is(err, domain.ErrInvalidState):
		writeJSON(w, http.StatusConflict, errorDTO{Error: "operacja niedozwolona w obecnym stanie", Code: codeInvalidState})
	default:
		errorLogger(err)
		writeJSON(w, http.StatusInternalServerError, errorDTO{Error: "błąd wewnętrzny serwera", Code: codeInternal})
	}
}

// apiNotFound - nieznany endpoint pod /api/ zwraca JSON zamiast strony SPA.
func apiNotFound(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusNotFound, errorDTO{Error: "nieznany endpoint API", Code: codeNotFound})
}

// maxJSONBody - limit rozmiaru zwykłego żądania JSON.
const maxJSONBody = 64 << 10

func decodeJSON(w http.ResponseWriter, r *http.Request, dst any) error {
	if r.Body == nil {
		return domain.NewValidationError("body", "body_missing", "brak danych w żądaniu", nil)
	}
	if ct := r.Header.Get("Content-Type"); ct != "" && !strings.HasPrefix(ct, "application/json") {
		return domain.NewValidationError("body", "body_format", "oczekiwano danych JSON", nil)
	}
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxJSONBody))
	dec.DisallowUnknownFields()
	if err := dec.Decode(dst); err != nil {
		var mb *http.MaxBytesError
		if errors.As(err, &mb) {
			return err
		}
		return domain.NewValidationError("body", "body_format", "niepoprawny format danych (JSON)", nil)
	}
	return nil
}
