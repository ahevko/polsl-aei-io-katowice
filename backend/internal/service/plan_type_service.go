package service

import (
	"context"

	"github.com/ahevko/polsl-aei-io-katowice/backend/internal/domain"
	"github.com/ahevko/polsl-aei-io-katowice/backend/internal/repository"
)

// PlanTypeUsage - typ z liczbą subskrypcji, które go używają.
type PlanTypeUsage struct {
	*domain.PlanType
	Subscriptions int
}

// PlanTypeService - typy subskrypcji użytkownika (np. Basic, Premium, Max).
// Typ można utworzyć ręcznie w ustawieniach albo przy zapisie subskrypcji
// (wpisana nazwa, której jeszcze nie ma, tworzy nowy typ).
type PlanTypeService struct {
	types repository.PlanTypeRepository
	clock Clock
}

func NewPlanTypeService(types repository.PlanTypeRepository, clock Clock) *PlanTypeService {
	return &PlanTypeService{types: types, clock: clock}
}

// List - typy użytkownika z liczbą subskrypcji.
func (s *PlanTypeService) List(ctx context.Context, userID string) ([]PlanTypeUsage, error) {
	list, err := s.types.ListByUser(ctx, userID)
	if err != nil {
		return nil, err
	}
	out := make([]PlanTypeUsage, 0, len(list))
	for _, t := range list {
		n, err := s.types.CountUsage(ctx, t.ID)
		if err != nil {
			return nil, err
		}
		out = append(out, PlanTypeUsage{PlanType: t, Subscriptions: n})
	}
	return out, nil
}

// Create dodaje typ (nazwy nie mogą się powtarzać).
func (s *PlanTypeService) Create(ctx context.Context, userID, name string) (*domain.PlanType, error) {
	list, err := s.types.ListByUser(ctx, userID)
	if err != nil {
		return nil, err
	}
	for _, t := range list {
		if domain.SameName(t.Name, name) {
			return nil, domain.NewConflict("type_exists", "taki typ już istnieje")
		}
	}
	if len(list) >= domain.MaxPlanTypes {
		return nil, domain.NewValidationError("name", "too_many", "osiągnięto limit typów", map[string]any{"max": domain.MaxPlanTypes})
	}
	t, err := domain.NewPlanType(userID, name, s.clock.Now())
	if err != nil {
		return nil, err
	}
	return t, s.types.Add(ctx, t)
}

// Rename zmienia nazwę typu (zmiana jest widoczna we wszystkich jego subskrypcjach).
func (s *PlanTypeService) Rename(ctx context.Context, userID, id, name string) (*domain.PlanType, error) {
	t, err := s.own(ctx, userID, id)
	if err != nil {
		return nil, err
	}
	list, err := s.types.ListByUser(ctx, userID)
	if err != nil {
		return nil, err
	}
	for _, other := range list {
		if other.ID != id && domain.SameName(other.Name, name) {
			return nil, domain.NewConflict("type_exists", "taki typ już istnieje")
		}
	}
	if err := t.Rename(name); err != nil {
		return nil, err
	}
	return t, s.types.Update(ctx, t)
}

// Delete usuwa typ; subskrypcje zostają, tylko bez typu.
func (s *PlanTypeService) Delete(ctx context.Context, userID, id string) error {
	if _, err := s.own(ctx, userID, id); err != nil {
		return err
	}
	return s.types.Delete(ctx, id)
}

// Resolve zamienia nazwę typu z formularza na identyfikator typu
// użytkownika - nową nazwę zapisuje jako nowy typ ("" = bez typu).
func (s *PlanTypeService) Resolve(ctx context.Context, userID, name string) (string, error) {
	if name == "" {
		return "", nil
	}
	list, err := s.types.ListByUser(ctx, userID)
	if err != nil {
		return "", err
	}
	for _, t := range list {
		if domain.SameName(t.Name, name) {
			return t.ID, nil
		}
	}
	t, err := s.Create(ctx, userID, name)
	if err != nil {
		if ve, ok := err.(*domain.ValidationError); ok {
			ve.Field = "typeName"
		}
		return "", err
	}
	return t.ID, nil
}

func (s *PlanTypeService) own(ctx context.Context, userID, id string) (*domain.PlanType, error) {
	t, err := s.types.Get(ctx, id)
	if err != nil {
		return nil, err
	}
	if t.UserID != userID {
		return nil, domain.ErrNotFound
	}
	return t, nil
}
