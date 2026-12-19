package api

import (
	"time"

	"github.com/ahevko/polsl-aei-io-katowice/backend/internal/domain"
	"github.com/ahevko/polsl-aei-io-katowice/backend/internal/notify"
	"github.com/ahevko/polsl-aei-io-katowice/backend/internal/service"
)

const (
	dateLayout  = "2006-01-02"
	monthLayout = "2006-01"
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

type settingsRequest struct {
	BaseCurrency *string  `json:"baseCurrency"`
	Language     *string  `json:"language"`
	Budget       *float64 `json:"budget"`
}

type subscriptionRequest struct {
	Name               string   `json:"name"`
	Amount             float64  `json:"amount"`
	Currency           string   `json:"currency"`
	Cycle              string   `json:"cycle"`
	NextPaymentDate    string   `json:"nextPaymentDate"`
	CategoryIDs        []string `json:"categoryIds"`
	Notes              string   `json:"notes"`
	URL                string   `json:"url"`
	RecordPastPayments bool     `json:"recordPastPayments"`
	TypeName           string   `json:"typeName"`
	// Sharing - podział kosztów (tylko właściciel); brak pola = bez zmian.
	Sharing *sharingRequest `json:"sharing"`
}

type sharingRequest struct {
	OwnerShare float64 `json:"ownerShare"` // procent właściciela
	Members    []struct {
		Email    string  `json:"email"`
		Share    float64 `json:"share"`
		CanEdit  bool    `json:"canEdit"`
		Reinvite bool    `json:"reinvite"`
	} `json:"members"`
}

func (r subscriptionRequest) toInput() (service.SubscriptionInput, error) {
	d, err := parseDate("nextPaymentDate", r.NextPaymentDate)
	if err != nil {
		return service.SubscriptionInput{}, err
	}
	in := service.SubscriptionInput{Name: r.Name, Amount: r.Amount, Currency: r.Currency, Cycle: r.Cycle,
		NextPaymentDate: d, CategoryIDs: r.CategoryIDs, Notes: r.Notes, URL: r.URL, RecordPastPayments: r.RecordPastPayments,
		TypeName: r.TypeName}
	if r.Sharing != nil {
		in.Sharing = &service.SharingInput{OwnerSharePercent: r.Sharing.OwnerShare}
		for _, m := range r.Sharing.Members {
			in.Sharing.Members = append(in.Sharing.Members, service.MemberInput{Email: m.Email, SharePercent: m.Share,
				CanEdit: m.CanEdit, Reinvite: m.Reinvite})
		}
	}
	return in, nil
}

type respondRequest struct {
	Accept      bool     `json:"accept"`
	CategoryIDs []string `json:"categoryIds"`
}

type categoriesRequest struct {
	CategoryIDs []string `json:"categoryIds"`
}

type nameRequest struct {
	Name string `json:"name"`
}

type paymentUpdateRequest struct {
	Amount float64 `json:"amount"`
	Date   string  `json:"date"`
}

type resumeRequest struct {
	NextPaymentDate string `json:"nextPaymentDate"`
}

type passwordChangeRequest struct {
	CurrentPassword string `json:"currentPassword"`
	NewPassword     string `json:"newPassword"`
}

type resetRequest struct {
	Email string `json:"email"`
}

type resetConfirmRequest struct {
	Email       string `json:"email"`
	Code        string `json:"code"`
	NewPassword string `json:"newPassword"`
}

type deleteAccountRequest struct {
	Password string `json:"password"`
}

type notificationSettingsDTO struct {
	Enabled    bool  `json:"enabled"`
	DaysBefore []int `json:"daysBefore"`
	Email      bool  `json:"email"`
	Push       bool  `json:"push"`
}

type ticketRequest struct {
	Category string `json:"category"`
	Subject  string `json:"subject"`
	Message  string `json:"message"`
}

type ticketAnswerRequest struct {
	Status string `json:"status"`
	Reply  string `json:"reply"`
}

type categoryRequest struct {
	Name         string            `json:"name"`
	Translations map[string]string `json:"translations"`
	Color        string            `json:"color"`
	Position     *int              `json:"position"`
}

type currencyCreateRequest struct {
	Code string  `json:"code"`
	Rate float64 `json:"rate"`
}

type currencyUpdateRequest struct {
	Rate   *float64 `json:"rate"`
	Active *bool    `json:"active"`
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
	CategoryIDs     []string `json:"categoryIds"` // kategorie oglądającego
	Status          string   `json:"status"`
	Notes           string   `json:"notes"`
	URL             string   `json:"url"`
	CreatedAt       string   `json:"createdAt"`
	TypeID          string   `json:"typeId"`
	TypeName        string   `json:"typeName"`
	// widok oglądającego: rola, uprawnienia i jego udział w kosztach
	Role          string      `json:"role"`
	CanEdit       bool        `json:"canEdit"`
	MyShare       float64     `json:"myShare"` // procent
	MyPrice       moneyDTO    `json:"myPrice"`
	MyMonthlyCost moneyDTO    `json:"myMonthlyCost"`
	MyStatus      string      `json:"myStatus,omitempty"` // status zaproszenia uczestnika
	Shared        bool        `json:"shared"`
	OwnerEmail    string      `json:"ownerEmail"`
	OwnerShare    float64     `json:"ownerShare"`
	Members       []memberDTO `json:"members"`
}

type memberDTO struct {
	Email       string     `json:"email"`
	Share       float64    `json:"share"`
	Status      string     `json:"status"`
	CanEdit     bool       `json:"canEdit"`
	InvitedAt   time.Time  `json:"invitedAt"`
	RespondedAt *time.Time `json:"respondedAt,omitempty"`
}

func toSubscriptionDTO(s *domain.Subscription, viewer string) subscriptionDTO {
	monthly, _ := s.MonthlyCost()
	mine, _ := s.MonthlyCostFor(viewer, false)
	cats := s.CategoriesFor(viewer)
	if cats == nil {
		cats = []string{}
	}
	d := subscriptionDTO{
		ID: s.ID, Name: s.Name, Price: toMoneyDTO(s.Price), MonthlyCost: toMoneyDTO(monthly),
		Cycle: string(s.Cycle), NextPaymentDate: s.NextPaymentDate.Format(dateLayout),
		CategoryIDs: cats, Status: string(s.Status), Notes: s.Notes, URL: s.URL, CreatedAt: s.CreatedAt.Format(dateLayout),
		TypeID: s.TypeID, TypeName: s.TypeName, Role: string(s.RoleOf(viewer)), CanEdit: s.CanEdit(viewer),
		MyMonthlyCost: toMoneyDTO(mine), Shared: s.IsShared(), OwnerEmail: s.OwnerEmail,
		OwnerShare: float64(s.OwnerShareBP) / 100, Members: []memberDTO{},
	}
	share := s.OwnerShareBP
	if m := s.Member(viewer); m != nil && s.UserID != viewer {
		share, d.MyStatus = m.ShareBP, string(m.Status)
	}
	d.MyShare = float64(share) / 100
	d.MyPrice = toMoneyDTO(s.Price.MulRatio(int64(share), domain.FullShare))
	for _, m := range s.Members {
		d.Members = append(d.Members, memberDTO{Email: m.Email, Share: float64(m.ShareBP) / 100, Status: string(m.Status),
			CanEdit: m.CanEdit, InvitedAt: m.InvitedAt, RespondedAt: m.RespondedAt})
	}
	return d
}

type saveResultDTO struct {
	Subscription subscriptionDTO `json:"subscription"`
	Backfilled   int             `json:"backfilled"`
	Reaccept     int             `json:"reaccept"`
}

type previewDTO struct {
	PastPayments    int      `json:"pastPayments"`
	FirstDate       string   `json:"firstDate,omitempty"`
	LastDate        string   `json:"lastDate,omitempty"`
	Total           moneyDTO `json:"total"`
	NextPaymentDate string   `json:"nextPaymentDate"`
}

func toPreviewDTO(p *service.PaymentPreview) previewDTO {
	out := previewDTO{PastPayments: len(p.PastDates), Total: toMoneyDTO(p.Total), NextPaymentDate: p.NextPaymentDate.Format(dateLayout)}
	if n := len(p.PastDates); n > 0 {
		out.FirstDate, out.LastDate = p.PastDates[0].Format(dateLayout), p.PastDates[n-1].Format(dateLayout)
	}
	return out
}

type categoryDTO struct {
	ID            string            `json:"id"`
	Name          string            `json:"name"`
	Translations  map[string]string `json:"translations"`
	Color         string            `json:"color"`
	Position      int               `json:"position"`
	Protected     bool              `json:"protected"`
	Custom        bool              `json:"custom"` // własna kategoria użytkownika
	Subscriptions *int              `json:"subscriptions,omitempty"`
}

func toCategoryDTO(c domain.Category) categoryDTO {
	tr := c.Translations
	if tr == nil {
		tr = map[string]string{}
	}
	return categoryDTO{ID: c.ID, Name: c.Name, Translations: tr, Color: c.Color, Position: c.Position, Protected: c.IsProtected(),
		Custom: c.IsCustom()}
}

type currencyDTO struct {
	Code      string    `json:"code"`
	Rate      float64   `json:"rate"`
	Active    bool      `json:"active"`
	Source    string    `json:"source"`
	UpdatedAt time.Time `json:"updatedAt"`
}

func toCurrencyDTO(c domain.CurrencyRate) currencyDTO {
	return currencyDTO{Code: string(c.Code), Rate: c.RatePLN, Active: c.Active, Source: c.Source, UpdatedAt: c.UpdatedAt}
}

type categoryCostDTO struct {
	CategoryID   string   `json:"categoryId"`
	CategoryName string   `json:"categoryName"`
	Monthly      moneyDTO `json:"monthly"`
}

type subscriptionCostDTO struct {
	SubscriptionID string   `json:"subscriptionId"`
	Name           string   `json:"name"`
	Amount         moneyDTO `json:"amount"`
}

type occurrenceDTO struct {
	Date           string   `json:"date"`
	SubscriptionID string   `json:"subscriptionId"`
	Name           string   `json:"name"`
	Amount         moneyDTO `json:"amount"`
	Converted      moneyDTO `json:"converted"`
	CategoryIDs    []string `json:"categoryIds"`
	Shared         bool     `json:"shared"`
}

func toOccurrenceDTOs(list []service.Occurrence) []occurrenceDTO {
	out := make([]occurrenceDTO, 0, len(list))
	for _, o := range list {
		out = append(out, occurrenceDTO{Date: o.Date.Format(dateLayout), SubscriptionID: o.Subscription.ID, Name: o.Subscription.Name,
			Amount: toMoneyDTO(o.Amount), Converted: toMoneyDTO(o.Converted), CategoryIDs: o.Categories, Shared: o.Subscription.IsShared()})
	}
	return out
}

func toCategoryCostDTOs(list []service.CategoryCost) []categoryCostDTO {
	out := make([]categoryCostDTO, 0, len(list))
	for _, c := range list {
		out = append(out, categoryCostDTO{c.CategoryID, c.CategoryName, toMoneyDTO(c.Monthly)})
	}
	return out
}

func toSubscriptionCostDTOs(list []service.SubscriptionCost) []subscriptionCostDTO {
	out := make([]subscriptionCostDTO, 0, len(list))
	for _, c := range list {
		out = append(out, subscriptionCostDTO{c.SubscriptionID, c.Name, toMoneyDTO(c.Monthly)})
	}
	return out
}

type summaryDTO struct {
	BaseCurrency        string                `json:"baseCurrency"`
	MonthlyTotal        moneyDTO              `json:"monthlyTotal"`
	YearlyTotal         moneyDTO              `json:"yearlyTotal"`
	ActiveSubscriptions int                   `json:"activeSubscriptions"`
	PausedSubscriptions int                   `json:"pausedSubscriptions"`
	ByCategory          []categoryCostDTO     `json:"byCategory"`
	TopSubscriptions    []subscriptionCostDTO `json:"topSubscriptions"`
	Budget              moneyDTO              `json:"budget"`
	Upcoming            []occurrenceDTO       `json:"upcoming"`
	Next30Days          moneyDTO              `json:"next30Days"`
	OpenShares          moneyDTO              `json:"openShares"`
	PendingInvitations  int                   `json:"pendingInvitations"`
	CoverOpen           bool                  `json:"coverOpen"`
}

func toSummaryDTO(s *service.CostSummary) summaryDTO {
	return summaryDTO{BaseCurrency: string(s.BaseCurrency), MonthlyTotal: toMoneyDTO(s.MonthlyTotal),
		YearlyTotal: toMoneyDTO(s.YearlyTotal), ActiveSubscriptions: s.ActiveSubscriptions,
		PausedSubscriptions: s.PausedSubscriptions, ByCategory: toCategoryCostDTOs(s.ByCategory),
		TopSubscriptions: toSubscriptionCostDTOs(s.TopSubscriptions), Budget: toMoneyDTO(s.Budget),
		Upcoming: toOccurrenceDTOs(s.Upcoming), Next30Days: toMoneyDTO(s.Next30Days),
		OpenShares: toMoneyDTO(s.OpenShares), PendingInvitations: s.PendingInvitations, CoverOpen: s.CoverOpen}
}

type monthTotalDTO struct {
	Month     string   `json:"month"`
	Total     moneyDTO `json:"total"`
	Projected bool     `json:"projected"`
}

type reportDTO struct {
	From           string                `json:"from"`
	To             string                `json:"to"`
	BaseCurrency   string                `json:"baseCurrency"`
	Months         []monthTotalDTO       `json:"months"`
	ByCategory     []categoryCostDTO     `json:"byCategory"`
	BySubscription []subscriptionCostDTO `json:"bySubscription"`
	Total          moneyDTO              `json:"total"`
}

func toReportDTO(r *service.PeriodReport) reportDTO {
	out := reportDTO{From: r.From.Format(monthLayout), To: r.To.Format(monthLayout), BaseCurrency: string(r.BaseCurrency),
		Total: toMoneyDTO(r.Total), Months: []monthTotalDTO{}, ByCategory: toCategoryCostDTOs(r.ByCategory),
		BySubscription: toSubscriptionCostDTOs(r.BySubscription)}
	for _, m := range r.Months {
		out.Months = append(out.Months, monthTotalDTO{Month: m.Month.Format(monthLayout), Total: toMoneyDTO(m.Total), Projected: m.Projected})
	}
	return out
}

type paymentDTO struct {
	ID               string   `json:"id"`
	SubscriptionID   string   `json:"subscriptionId"`
	SubscriptionName string   `json:"subscriptionName"`
	Date             string   `json:"date"`
	Amount           moneyDTO `json:"amount"`
	Converted        moneyDTO `json:"converted"`
	Source           string   `json:"source"`
	Total            moneyDTO `json:"total"` // cała płatność (subskrypcja współdzielona)
	Share            float64  `json:"share"` // procent użytkownika
}

func toPaymentDTO(e service.PaymentEntry) paymentDTO {
	p := e.Payment
	share := p.ShareBP
	if share == 0 {
		share = domain.FullShare
	}
	return paymentDTO{ID: p.ID, SubscriptionID: p.SubscriptionID, SubscriptionName: p.SubscriptionName,
		Date: p.Date.Format(dateLayout), Amount: toMoneyDTO(p.Amount), Converted: toMoneyDTO(e.Converted), Source: string(p.Source),
		Total: toMoneyDTO(p.Total), Share: float64(share) / 100}
}

type notificationDTO struct {
	ID             string    `json:"id"`
	Kind           string    `json:"kind"`
	Channel        string    `json:"channel"`
	Title          string    `json:"title"`
	Body           string    `json:"body"`
	SentAt         time.Time `json:"sentAt"`
	Read           bool      `json:"read"`
	SubscriptionID string    `json:"subscriptionId,omitempty"`
	PaymentDate    string    `json:"paymentDate,omitempty"`
	DaysBefore     int       `json:"daysBefore,omitempty"`
}

func toNotificationDTO(n *domain.Notification) notificationDTO {
	d := notificationDTO{ID: n.ID, Kind: string(n.Kind), Channel: string(n.Channel), Title: n.Title, Body: n.Body,
		SentAt: n.SentAt, Read: n.IsRead(), SubscriptionID: n.SubscriptionID, DaysBefore: n.DaysBefore}
	if n.PaymentDate != nil {
		d.PaymentDate = n.PaymentDate.Format(dateLayout)
	}
	return d
}

type sessionDTO struct {
	ID         string    `json:"id"`
	CreatedAt  time.Time `json:"createdAt"`
	LastSeenAt time.Time `json:"lastSeenAt"`
	ExpiresAt  time.Time `json:"expiresAt"`
	UserAgent  string    `json:"userAgent"`
	IP         string    `json:"ip"`
	Current    bool      `json:"current"`
}

type ticketDTO struct {
	ID         string     `json:"id"`
	Category   string     `json:"category"`
	Subject    string     `json:"subject"`
	Message    string     `json:"message"`
	Status     string     `json:"status"`
	AdminReply string     `json:"adminReply"`
	RepliedAt  *time.Time `json:"repliedAt,omitempty"`
	CreatedAt  time.Time  `json:"createdAt"`
	UpdatedAt  time.Time  `json:"updatedAt"`
	UserEmail  string     `json:"userEmail,omitempty"`
}

func toTicketDTO(t *domain.SupportTicket) ticketDTO {
	return ticketDTO{ID: t.ID, Category: string(t.Category), Subject: t.Subject, Message: t.Message, Status: string(t.Status),
		AdminReply: t.AdminReply, RepliedAt: t.RepliedAt, CreatedAt: t.CreatedAt, UpdatedAt: t.UpdatedAt}
}

// --- panel administratora --------------------------------------------------------------

type adminUserDTO struct {
	ID            string     `json:"id"`
	Email         string     `json:"email"`
	Role          string     `json:"role"`
	Language      string     `json:"language"`
	BaseCurrency  string     `json:"baseCurrency"`
	Blocked       bool       `json:"blocked"`
	CreatedAt     time.Time  `json:"createdAt"`
	LastLoginAt   *time.Time `json:"lastLoginAt,omitempty"`
	Subscriptions int        `json:"subscriptions"`
	Tickets       int        `json:"tickets"`
}

func toAdminUserDTO(v service.UserView) adminUserDTO {
	u := v.User
	return adminUserDTO{ID: u.ID, Email: u.Email, Role: string(u.Role), Language: u.Language, BaseCurrency: string(u.BaseCurrency),
		Blocked: u.Blocked, CreatedAt: u.CreatedAt, LastLoginAt: u.LastLoginAt, Subscriptions: v.Subscriptions, Tickets: v.Tickets}
}

type workerDTO struct {
	LastRun          *time.Time `json:"lastRun,omitempty"`
	Day              string     `json:"day,omitempty"`
	PaymentsRecorded int        `json:"paymentsRecorded"`
	RemindersSent    int        `json:"remindersSent"`
	RatesUpdated     int        `json:"ratesUpdated"`
	SessionsRemoved  int        `json:"sessionsRemoved"`
	DurationMs       int64      `json:"durationMs"`
	LastError        string     `json:"lastError,omitempty"`
	IntervalMinutes  int        `json:"intervalMinutes"`
}

func toWorkerDTO(st service.WorkerStatus) workerDTO {
	r := st.LastReport
	d := workerDTO{PaymentsRecorded: r.PaymentsRecorded, RemindersSent: r.RemindersSent, RatesUpdated: r.RatesUpdated,
		SessionsRemoved: r.SessionsRemoved, DurationMs: r.Duration.Milliseconds(), LastError: st.LastError,
		IntervalMinutes: int(st.Interval.Minutes())}
	if !st.LastRun.IsZero() {
		t := st.LastRun
		d.LastRun, d.Day = &t, r.Day.Format(dateLayout)
	}
	return d
}

type adminStatsDTO struct {
	Users             int        `json:"users"`
	Admins            int        `json:"admins"`
	Subscriptions     int        `json:"subscriptions"`
	Payments          int        `json:"payments"`
	OpenTickets       int        `json:"openTickets"`
	InProgressTickets int        `json:"inProgressTickets"`
	Database          string     `json:"database"`
	DatabaseOK        bool       `json:"databaseOk"`
	EmailMode         string     `json:"emailMode"`
	RatesSource       string     `json:"ratesSource"`
	RatesUpdatedAt    *time.Time `json:"ratesUpdatedAt,omitempty"`
	Version           string     `json:"version"`
	StartedAt         time.Time  `json:"startedAt"`
	Worker            workerDTO  `json:"worker"`
}

func toAdminStatsDTO(s *service.AdminStats) adminStatsDTO {
	d := adminStatsDTO{Users: s.Users, Admins: s.Admins, Subscriptions: s.Subscriptions, Payments: s.Payments,
		OpenTickets: s.OpenTickets, InProgressTickets: s.InProgressTickets, Database: s.Info.Database, DatabaseOK: s.DatabaseOK,
		EmailMode: s.Info.EmailMode, RatesSource: s.Info.RatesSource, Version: s.Info.Version, StartedAt: s.Info.StartedAt,
		Worker: toWorkerDTO(s.Worker)}
	if !s.RatesUpdatedAt.IsZero() {
		t := s.RatesUpdatedAt
		d.RatesUpdatedAt = &t
	}
	return d
}

type outboxDTO struct {
	To      string    `json:"to"`
	Subject string    `json:"subject"`
	Body    string    `json:"body"`
	SentAt  time.Time `json:"sentAt"`
}

func toOutboxDTO(m notify.Message) outboxDTO {
	return outboxDTO{To: m.To, Subject: m.Subject, Body: m.Body, SentAt: m.SentAt}
}
