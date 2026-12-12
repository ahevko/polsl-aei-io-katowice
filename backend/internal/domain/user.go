package domain

import (
	"net/mail"
	"sort"
	"strings"
	"time"
	"unicode"
)

// Role - rola użytkownika w systemie (aktorzy z diagramu UC).
type Role string

const (
	RoleUser  Role = "USER"
	RoleAdmin Role = "ADMIN"
)

// Languages - języki interfejsu i wiadomości e-mail. Nowy język dodaje się
// tutaj oraz w szablonach wiadomości (notify) i plikach tłumaczeń frontendu.
var Languages = []string{"pl", "en"}

// DefaultLanguage - język domyślny.
const DefaultLanguage = "pl"

// Limity hasła (wymaganie pozafunkcjonalne: bezpieczeństwo).
const (
	MinPasswordLen = 8
	MaxPasswordLen = 128 // ogranicza koszt haszowania bardzo długich haseł
)

// MaxBudgetMinor - górna granica miesięcznego budżetu (1 000 000,00).
const MaxBudgetMinor = 100_000_000

// User - konto użytkownika (WF-05).
type User struct {
	ID           string     `json:"id"`
	Email        string     `json:"email"`
	PasswordHash string     `json:"-"`
	BaseCurrency Currency   `json:"baseCurrency"`
	Role         Role       `json:"role"`
	Language     string     `json:"language"`
	CreatedAt    time.Time  `json:"createdAt"`
	LastLoginAt  *time.Time `json:"lastLoginAt,omitempty"`
	Blocked      bool       `json:"blocked"`
	// miesięczny budżet na subskrypcje w walucie bazowej (0 = brak)
	BudgetMinor int64 `json:"budgetMinor"`
	// ustawienia powiadomień (UC "Skonfiguruj powiadomienia", WF-02)
	NotifyEnabled bool  `json:"notifyEnabled"`
	NotifyEmail   bool  `json:"notifyEmail"`
	NotifyPush    bool  `json:"notifyPush"`
	ReminderDays  []int `json:"reminderDays"`
}

// DefaultReminderDays - przypomnienia 3 dni i 1 dzień przed płatnością (WSS).
var DefaultReminderDays = []int{3, 1}

// NormalizeEmail - login porównujemy bez względu na wielkość liter.
func NormalizeEmail(email string) string { return strings.ToLower(strings.TrimSpace(email)) }

// ValidateEmail sprawdza format adresu e-mail.
func ValidateEmail(email string) error {
	if len(email) > 254 {
		return invalid("email", "email_invalid", "niepoprawny adres e-mail")
	}
	addr, err := mail.ParseAddress(email)
	if err != nil || addr.Address != email || !strings.Contains(email[strings.LastIndex(email, "@")+1:], ".") {
		return invalid("email", "email_invalid", "niepoprawny adres e-mail")
	}
	return nil
}

// commonPasswords - najpopularniejsze hasła z wycieków, odrzucane od razu.
var commonPasswords = map[string]bool{
	"12345678": true, "123456789": true, "1234567890": true, "password": true, "password1": true,
	"qwerty123": true, "qwertyuiop": true, "11111111": true, "abc12345": true, "haslo123": true,
	"zaq12wsx": true, "polska123": true, "iloveyou1": true, "admin123": true, "welcome1": true,
	"passw0rd": true, "qwerty12": true, "1qaz2wsx": true, "football1": true, "monkey123": true,
}

// ValidatePassword - polityka haseł: 8-128 znaków, co najmniej jedna litera
// i jedna cyfra, hasło nie może być popularne ani zawierać loginu.
func ValidatePassword(pw, email string) error {
	if len([]rune(pw)) < MinPasswordLen {
		return invalidP("password", "password_short", "hasło musi mieć co najmniej 8 znaków", map[string]any{"min": MinPasswordLen})
	}
	if len(pw) > MaxPasswordLen {
		return invalidP("password", "password_long", "hasło może mieć maksymalnie 128 znaków", map[string]any{"max": MaxPasswordLen})
	}
	var letter, digit bool
	for _, r := range pw {
		letter = letter || unicode.IsLetter(r)
		digit = digit || unicode.IsDigit(r)
	}
	if !letter || !digit {
		return invalid("password", "password_weak", "hasło musi zawierać literę i cyfrę")
	}
	lower := strings.ToLower(pw)
	if commonPasswords[lower] {
		return invalid("password", "password_common", "to hasło jest zbyt popularne")
	}
	if local, _, ok := strings.Cut(NormalizeEmail(email), "@"); ok && len(local) >= 4 && strings.Contains(lower, local) {
		return invalid("password", "password_contains_email", "hasło nie może zawierać adresu e-mail")
	}
	return nil
}

// ParseLanguage sprawdza, czy język jest obsługiwany.
func ParseLanguage(s string) (string, error) {
	s = strings.ToLower(strings.TrimSpace(s))
	for _, l := range Languages {
		if l == s {
			return s, nil
		}
	}
	return "", invalid("language", "language_unsupported", "nieobsługiwany język")
}

// NewUser tworzy konto zwykłego użytkownika z walutą bazową PLN.
func NewUser(email, passwordHash, language string, now time.Time) (*User, error) {
	email = NormalizeEmail(email)
	if err := ValidateEmail(email); err != nil {
		return nil, err
	}
	if _, err := ParseLanguage(language); err != nil {
		language = DefaultLanguage
	}
	return &User{
		ID:            NewID(),
		Email:         email,
		PasswordHash:  passwordHash,
		BaseCurrency:  PLN,
		Role:          RoleUser,
		Language:      language,
		CreatedAt:     now,
		NotifyEnabled: true,
		NotifyEmail:   true,
		NotifyPush:    true,
		ReminderDays:  append([]int(nil), DefaultReminderDays...),
	}, nil
}

// NewAdmin tworzy konto administratora. Administrator nie zarządza własnymi
// subskrypcjami - jego konto służy wyłącznie do administracji systemem.
func NewAdmin(email, passwordHash string, now time.Time) (*User, error) {
	u, err := NewUser(email, passwordHash, DefaultLanguage, now)
	if err != nil {
		return nil, err
	}
	u.Role = RoleAdmin
	u.NotifyEnabled, u.NotifyEmail, u.NotifyPush = false, false, false
	return u, nil
}

// IsAdmin - czy konto jest kontem administratora.
func (u *User) IsAdmin() bool { return u.Role == RoleAdmin }

// ChangeBaseCurrency - UC "Ustaw walutę domyślną".
func (u *User) ChangeBaseCurrency(c Currency) error {
	if !c.IsValid() {
		return invalid("currency", "currency_format", "niepoprawny kod waluty")
	}
	u.BaseCurrency = c
	return nil
}

// SetLanguage zmienia język interfejsu i wiadomości.
func (u *User) SetLanguage(lang string) error {
	l, err := ParseLanguage(lang)
	if err != nil {
		return err
	}
	u.Language = l
	return nil
}

// SetBudget ustawia miesięczny budżet (0 wyłącza budżet).
func (u *User) SetBudget(minor int64) error {
	if minor < 0 || minor > MaxBudgetMinor {
		return invalid("budget", "budget_range", "budżet musi mieścić się w zakresie 0-1 000 000")
	}
	u.BudgetMinor = minor
	return nil
}

// RecordLogin zapamiętuje czas ostatniego logowania.
func (u *User) RecordLogin(now time.Time) { u.LastLoginAt = &now }

// Block - moderacja konta przez administratora.
func (u *User) Block() error {
	if u.IsAdmin() {
		return ErrInvalidState
	}
	u.Blocked = true
	return nil
}

// Unblock przywraca dostęp do konta.
func (u *User) Unblock() { u.Blocked = false }

// UpdateNotificationSettings - UC "Skonfiguruj powiadomienia": włączenie /
// wyłączenie przypomnień, kanały (e-mail, push) i wybór, ile dni przed
// płatnością mają przychodzić.
func (u *User) UpdateNotificationSettings(enabled bool, days []int, email, push bool) error {
	if enabled && len(days) == 0 {
		return invalid("daysBefore", "reminder_days_required", "wybierz co najmniej jeden dzień")
	}
	if enabled && !email && !push {
		return invalid("channels", "channel_required", "wybierz co najmniej jeden kanał powiadomień")
	}
	seen := map[int]bool{}
	clean := make([]int, 0, len(days))
	for _, d := range days {
		if d < 1 || d > 14 {
			return invalidP("daysBefore", "reminder_days_range", "przypomnienie można ustawić od 1 do 14 dni przed płatnością", map[string]any{"min": 1, "max": 14})
		}
		if !seen[d] {
			seen[d] = true
			clean = append(clean, d)
		}
	}
	if len(clean) > 3 {
		return invalidP("daysBefore", "reminder_days_max", "można ustawić maksymalnie 3 przypomnienia", map[string]any{"max": 3})
	}
	sort.Sort(sort.Reverse(sort.IntSlice(clean)))
	u.NotifyEnabled = enabled
	u.NotifyEmail, u.NotifyPush = email, push
	u.ReminderDays = clean
	return nil
}
