package domain

import (
	"regexp"
	"strings"
	"unicode/utf8"
)

// CategoryOther - kategoria zastępcza: nie można jej usunąć, trafiają do niej
// subskrypcje z usuniętych kategorii.
const CategoryOther = "other"

// MaxCategoryNameLen - limit długości nazwy kategorii.
const MaxCategoryNameLen = 40

var (
	categoryIDPattern = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{1,29}$`)
	colorPattern      = regexp.MustCompile(`^#[0-9a-fA-F]{6}$`)
)

// MaxUserCategories - ile własnych kategorii może utworzyć użytkownik.
const MaxUserCategories = 30

// Category - kategoria wydatku (WF-04). Kategorie domyślne są słownikiem
// systemowym zarządzanym przez administratora (UC "Zarządzaj kategoriami
// domyślnymi", OwnerID = ""), a każdy użytkownik może dodać własne
// (OwnerID = jego identyfikator) - widzi je tylko on. Name to nazwa w języku
// domyślnym (polskim), Translations - nazwy w pozostałych językach.
type Category struct {
	ID           string            `json:"id"`
	OwnerID      string            `json:"ownerId,omitempty"`
	Name         string            `json:"name"`
	Translations map[string]string `json:"translations"`
	Color        string            `json:"color"`
	Position     int               `json:"position"`
}

// NameIn zwraca nazwę w podanym języku (lub nazwę domyślną).
func (c Category) NameIn(lang string) string {
	if n := c.Translations[lang]; n != "" {
		return n
	}
	return c.Name
}

// IsCustom - kategoria własna użytkownika (nie systemowa).
func (c Category) IsCustom() bool { return c.OwnerID != "" }

// VisibleTo - kategorię systemową widzą wszyscy, własną tylko jej autor.
func (c Category) VisibleTo(userID string) bool { return c.OwnerID == "" || c.OwnerID == userID }

// NewUserCategoryID - identyfikator kategorii własnej (litera "u" + losowe znaki).
func NewUserCategoryID() string { return "u" + NewID() }

// IsProtected - kategorii "Inne" nie można usunąć.
func (c Category) IsProtected() bool { return c.ID == CategoryOther }

// Validate sprawdza dane kategorii.
func (c *Category) Validate() error {
	c.Name = strings.TrimSpace(c.Name)
	if !categoryIDPattern.MatchString(c.ID) {
		return invalid("id", "category_id_invalid", "identyfikator: 2-30 znaków, małe litery, cyfry i myślniki")
	}
	if c.Name == "" {
		return invalid("name", "required", "nazwa jest wymagana")
	}
	if utf8.RuneCountInString(c.Name) > MaxCategoryNameLen {
		return invalidP("name", "too_long", "nazwa jest za długa", map[string]any{"max": MaxCategoryNameLen})
	}
	clean := map[string]string{}
	for lang, name := range c.Translations {
		name = strings.TrimSpace(name)
		if _, err := ParseLanguage(lang); err != nil || name == "" || lang == DefaultLanguage {
			continue
		}
		if utf8.RuneCountInString(name) > MaxCategoryNameLen {
			return invalidP("translations."+lang, "too_long", "nazwa jest za długa", map[string]any{"max": MaxCategoryNameLen})
		}
		clean[lang] = name
	}
	c.Translations = clean
	if c.Color != "" && !colorPattern.MatchString(c.Color) {
		return invalid("color", "color_invalid", "kolor w formacie #RRGGBB")
	}
	return nil
}

// SlugFromName tworzy identyfikator kategorii z nazwy (np. "Gry wideo" -> gry-wideo).
func SlugFromName(name string) string {
	repl := strings.NewReplacer("ą", "a", "ć", "c", "ę", "e", "ł", "l", "ń", "n", "ó", "o", "ś", "s", "ź", "z", "ż", "z")
	s := repl.Replace(strings.ToLower(strings.TrimSpace(name)))
	var b strings.Builder
	dash := false
	for _, r := range s {
		switch {
		case r >= 'a' && r <= 'z', r >= '0' && r <= '9':
			b.WriteRune(r)
			dash = false
		case !dash && b.Len() > 0:
			b.WriteByte('-')
			dash = true
		}
	}
	out := strings.Trim(b.String(), "-")
	if len(out) > 30 {
		out = strings.Trim(out[:30], "-")
	}
	return out
}

// DefaultCategories - słownik kategorii zgodny ze słownikiem projektu.
// Kolory to kolejne pozycje palety kategorialnej sprawdzonej pod kątem
// rozróżnialności (także przy daltonizmie); "Inne" jest neutralnie szare.
func DefaultCategories() []Category {
	return []Category{
		{ID: "streaming", Name: "Streaming", Translations: map[string]string{"en": "Streaming"}, Color: "#2A78D6", Position: 1},
		{ID: "music", Name: "Muzyka", Translations: map[string]string{"en": "Music"}, Color: "#EB6834", Position: 2},
		{ID: "software", Name: "Oprogramowanie", Translations: map[string]string{"en": "Software"}, Color: "#1BAF7A", Position: 3},
		{ID: "cloud", Name: "Chmura", Translations: map[string]string{"en": "Cloud"}, Color: "#EDA100", Position: 4},
		{ID: "education", Name: "Edukacja", Translations: map[string]string{"en": "Education"}, Color: "#E87BA4", Position: 5},
		{ID: "gaming", Name: "Gry", Translations: map[string]string{"en": "Gaming"}, Color: "#008300", Position: 6},
		{ID: CategoryOther, Name: "Inne", Translations: map[string]string{"en": "Other"}, Color: "#8A8FA3", Position: 99},
	}
}
