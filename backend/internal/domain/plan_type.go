package domain

import (
	"strings"
	"time"
	"unicode/utf8"
)

// Limity typów subskrypcji.
const (
	MaxPlanTypes       = 30
	MaxPlanTypeNameLen = 30
)

// PlanType - typ (plan) subskrypcji zdefiniowany przez użytkownika, np.
// Basic, Premium, Max, Rodzinny. Typ opisuje wariant usługi, a kategoria -
// na co wydajemy; subskrypcja ma najwyżej jeden typ.
type PlanType struct {
	ID        string    `json:"id"`
	UserID    string    `json:"userId"`
	Name      string    `json:"name"`
	CreatedAt time.Time `json:"createdAt"`
}

// NewPlanType tworzy typ subskrypcji użytkownika.
func NewPlanType(userID, name string, now time.Time) (*PlanType, error) {
	t := &PlanType{ID: NewID(), UserID: userID, Name: name, CreatedAt: now}
	if err := t.Rename(name); err != nil {
		return nil, err
	}
	return t, nil
}

// Rename zmienia nazwę typu (walidacja długości).
func (t *PlanType) Rename(name string) error {
	name = strings.Join(strings.Fields(name), " ")
	if name == "" {
		return invalid("name", "required", "nazwa jest wymagana")
	}
	if utf8.RuneCountInString(name) > MaxPlanTypeNameLen {
		return invalidP("name", "too_long", "nazwa jest za długa", map[string]any{"max": MaxPlanTypeNameLen})
	}
	t.Name = name
	return nil
}

// SameName - nazwy typów porównujemy bez wielkości liter.
func SameName(a, b string) bool {
	return strings.EqualFold(strings.Join(strings.Fields(a), " "), strings.Join(strings.Fields(b), " "))
}
