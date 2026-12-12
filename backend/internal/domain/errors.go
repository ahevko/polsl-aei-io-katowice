// Package domain zawiera model dziedzinowy systemu (encje, obiekty wartości
// i reguły biznesowe niezależne od infrastruktury).
package domain

import (
	"errors"
	"fmt"
	"time"
)

// Błędy dziedzinowe - warstwa prezentacji mapuje je na kody HTTP.
var (
	ErrNotFound      = errors.New("nie znaleziono zasobu")
	ErrValidation    = errors.New("błąd walidacji")
	ErrConflict      = errors.New("konflikt danych")
	ErrUnauthorized  = errors.New("brak autoryzacji")
	ErrForbidden     = errors.New("brak uprawnień")
	ErrInvalidState  = errors.New("niedozwolona zmiana stanu")
	ErrAccountLocked = errors.New("konto zablokowane")
)

// ValidationError opisuje niepoprawną wartość konkretnego pola.
// Reason to stały kod przyczyny (np. "required", "too_long") - frontend
// tłumaczy go na wybrany język, a Message jest opisem awaryjnym po polsku.
type ValidationError struct {
	Field   string
	Reason  string
	Message string
	Params  map[string]any
}

func (e *ValidationError) Error() string { return fmt.Sprintf("%s: %s", e.Field, e.Message) }

// Is pozwala używać errors.Is(err, ErrValidation).
func (e *ValidationError) Is(target error) bool { return target == ErrValidation }

// NewValidationError - konstruktor dla innych warstw (serwisy, API).
func NewValidationError(field, reason, msg string, params map[string]any) *ValidationError {
	return &ValidationError{Field: field, Reason: reason, Message: msg, Params: params}
}

func invalid(field, reason, msg string) error {
	return &ValidationError{Field: field, Reason: reason, Message: msg}
}

func invalidP(field, reason, msg string, params map[string]any) error {
	return &ValidationError{Field: field, Reason: reason, Message: msg, Params: params}
}

// RateLimitError - zbyt wiele prób w krótkim czasie (logowanie, reset hasła).
type RateLimitError struct {
	RetryAfter time.Duration
}

func (e *RateLimitError) Error() string {
	return fmt.Sprintf("zbyt wiele prób, spróbuj ponownie za %s", e.RetryAfter.Round(time.Second))
}

// ConflictError - konflikt z dodatkowym kodem przyczyny (np. email_taken).
type ConflictError struct {
	Reason  string
	Message string
}

func (e *ConflictError) Error() string        { return e.Message }
func (e *ConflictError) Is(target error) bool { return target == ErrConflict }
func NewConflict(reason, msg string) *ConflictError {
	return &ConflictError{Reason: reason, Message: msg}
}
