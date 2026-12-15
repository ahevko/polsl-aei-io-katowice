package service

import (
	"context"
	"strings"

	"github.com/ahevko/polsl-aei-io-katowice/backend/internal/domain"
)

// Własne kategorie użytkownika (WF-04): oprócz kategorii systemowych
// użytkownik może tworzyć swoje. Widzi je tylko on; usunięcie kategorii
// przenosi jej subskrypcje do kategorii "Inne".

// palette - kolory proponowane nowym kategoriom (kolejno; ta sama paleta
// kategorialna co na wykresach w interfejsie).
var palette = []string{"#2A78D6", "#EB6834", "#1BAF7A", "#EDA100", "#E87BA4", "#008300", "#6250D6", "#E34948"}

// CreateOwn dodaje kategorię użytkownika.
func (s *CategoryService) CreateOwn(ctx context.Context, userID string, in CategoryInput) (*domain.Category, error) {
	n, err := s.categories.CountByOwner(ctx, userID)
	if err != nil {
		return nil, err
	}
	if n >= domain.MaxUserCategories {
		return nil, domain.NewValidationError("name", "too_many", "osiągnięto limit własnych kategorii", map[string]any{"max": domain.MaxUserCategories})
	}
	if err := s.uniqueName(ctx, userID, "", in.Name); err != nil {
		return nil, err
	}
	c := domain.Category{ID: domain.NewUserCategoryID(), OwnerID: userID, Name: in.Name, Color: in.Color, Position: 100 + n}
	if c.Color == "" {
		if c.Color, err = s.freeColor(ctx, userID); err != nil {
			return nil, err
		}
	}
	if err := c.Validate(); err != nil {
		return nil, err
	}
	return &c, s.categories.Add(ctx, c)
}

// freeColor wybiera z palety kolor najrzadziej używany przez kategorie
// widoczne dla użytkownika (żeby nowa kategoria odróżniała się na wykresach).
func (s *CategoryService) freeColor(ctx context.Context, userID string) (string, error) {
	cats, err := s.categories.List(ctx, userID)
	if err != nil {
		return "", err
	}
	used := map[string]int{}
	for _, c := range cats {
		used[strings.ToUpper(c.Color)]++
	}
	best := palette[0]
	for _, col := range palette {
		if used[col] < used[best] {
			best = col
		}
	}
	return best, nil
}

// UpdateOwn zmienia nazwę lub kolor kategorii użytkownika.
func (s *CategoryService) UpdateOwn(ctx context.Context, userID, id string, in CategoryInput) (*domain.Category, error) {
	c, err := s.own(ctx, userID, id)
	if err != nil {
		return nil, err
	}
	if err := s.uniqueName(ctx, userID, id, in.Name); err != nil {
		return nil, err
	}
	c.Name = in.Name
	if in.Color != "" {
		c.Color = in.Color
	}
	if err := c.Validate(); err != nil {
		return nil, err
	}
	return &c, s.categories.Update(ctx, c)
}

// DeleteOwn usuwa kategorię użytkownika (subskrypcje trafiają do "Inne").
func (s *CategoryService) DeleteOwn(ctx context.Context, userID, id string) (int, error) {
	if _, err := s.own(ctx, userID, id); err != nil {
		return 0, err
	}
	moved, err := s.subs.ReassignCategory(ctx, id, domain.CategoryOther)
	if err != nil {
		return 0, err
	}
	return moved, s.categories.Delete(ctx, id)
}

func (s *CategoryService) own(ctx context.Context, userID, id string) (domain.Category, error) {
	c, err := s.categories.Get(ctx, id)
	if err == nil && c.OwnerID != userID {
		err = domain.ErrNotFound
	}
	return c, err
}

// uniqueName - nazwa nie może powtarzać nazwy kategorii widocznej dla użytkownika.
func (s *CategoryService) uniqueName(ctx context.Context, userID, exceptID, name string) error {
	list, err := s.categories.List(ctx, userID)
	if err != nil {
		return err
	}
	for _, c := range list {
		if c.ID != exceptID && domain.SameName(c.Name, name) {
			return domain.NewConflict("category_exists", "kategoria o tej nazwie już istnieje")
		}
	}
	return nil
}
