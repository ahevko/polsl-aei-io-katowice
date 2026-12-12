package api

import (
	"time"

	"github.com/ahevko/polsl-aei-io-katowice/backend/internal/domain"
	"github.com/ahevko/polsl-aei-io-katowice/backend/internal/service"
)

const (
	dateLayout = "2006-01-02"
)

// --- żądania (Data Transfer Objects) -----------------------------------------------

type registerRequest struct {
	Email    string `json:"email"`
	Password string `json:"password"`
	Language string `json:"language"`
}

type loginRequest struct {
	Email    string `json:"email"`
	Password string `json:"password"`
	Remember bool   `json:"remember"`
}

type subscriptionRequest struct {
	Name            string   `json:"name"`
	Amount          float64  `json:"amount"`
	Currency        string   `json:"currency"`
	Cycle           string   `json:"cycle"`
	NextPaymentDate string   `json:"nextPaymentDate"`
	CategoryIDs     []string `json:"categoryIds"`
	Notes           string   `json:"notes"`
	URL             string   `json:"url"`
}

func (r subscriptionRequest) toInput() (service.SubscriptionInput, error) {
	d, err := parseDate("nextPaymentDate", r.NextPaymentDate)
	if err != nil {
		return service.SubscriptionInput{}, err
	}
	return service.SubscriptionInput{Name: r.Name, Amount: r.Amount, Currency: r.Currency, Cycle: r.Cycle,
		NextPaymentDate: d, CategoryIDs: r.CategoryIDs, Notes: r.Notes, URL: r.URL}, nil
}

type resumeRequest struct {
	NextPaymentDate string `json:"nextPaymentDate"`
}

func parseDate(field, s string) (time.Time, error) {
	t, err := time.Parse(dateLayout, s)
	if err != nil {
		return time.Time{}, domain.NewValidationError(field, "date_format", "oczekiwany format RRRR-MM-DD", nil)
	}
	return t, nil
}

// --- odpowiedzi ----------------------------------------------------------------------

type moneyDTO struct {
	Amount   float64 `json:"amount"`
	Currency string  `json:"currency"`
}

func toMoneyDTO(m domain.Money) moneyDTO {
	return moneyDTO{Amount: m.Amount(), Currency: string(m.Currency)}
}

type userDTO struct {
	ID           string     `json:"id"`
	Email        string     `json:"email"`
	BaseCurrency string     `json:"baseCurrency"`
	Role         string     `json:"role"`
	Language     string     `json:"language"`
	Budget       float64    `json:"budget"`
	CreatedAt    time.Time  `json:"createdAt"`
	LastLoginAt  *time.Time `json:"lastLoginAt,omitempty"`
}

func toUserDTO(u *domain.User) userDTO {
	return userDTO{ID: u.ID, Email: u.Email, BaseCurrency: string(u.BaseCurrency), Role: string(u.Role), Language: u.Language,
		Budget: float64(u.BudgetMinor) / 100, CreatedAt: u.CreatedAt, LastLoginAt: u.LastLoginAt}
}

type subscriptionDTO struct {
	ID              string   `json:"id"`
	Name            string   `json:"name"`
	Price           moneyDTO `json:"price"`
	MonthlyCost     moneyDTO `json:"monthlyCost"`
	Cycle           string   `json:"cycle"`
	NextPaymentDate string   `json:"nextPaymentDate"`
	CategoryIDs     []string `json:"categoryIds"`
	Status          string   `json:"status"`
	Notes           string   `json:"notes"`
	URL             string   `json:"url"`
	CreatedAt       string   `json:"createdAt"`
}

func toSubscriptionDTO(s *domain.Subscription) subscriptionDTO {
	monthly, _ := s.MonthlyCost()
	cats := s.CategoryIDs
	if cats == nil {
		cats = []string{}
	}
	return subscriptionDTO{
		ID: s.ID, Name: s.Name, Price: toMoneyDTO(s.Price), MonthlyCost: toMoneyDTO(monthly),
		Cycle: string(s.Cycle), NextPaymentDate: s.NextPaymentDate.Format(dateLayout),
		CategoryIDs: cats, Status: string(s.Status), Notes: s.Notes, URL: s.URL, CreatedAt: s.CreatedAt.Format(dateLayout),
	}
}

type saveResultDTO struct {
	Subscription subscriptionDTO `json:"subscription"`
}

type categoryDTO struct {
	ID            string            `json:"id"`
	Name          string            `json:"name"`
	Translations  map[string]string `json:"translations"`
	Color         string            `json:"color"`
	Position      int               `json:"position"`
	Protected     bool              `json:"protected"`
	Subscriptions *int              `json:"subscriptions,omitempty"`
}

func toCategoryDTO(c domain.Category) categoryDTO {
	tr := c.Translations
	if tr == nil {
		tr = map[string]string{}
	}
	return categoryDTO{ID: c.ID, Name: c.Name, Translations: tr, Color: c.Color, Position: c.Position, Protected: c.IsProtected()}
}

// --- panel administratora --------------------------------------------------------------
