package api

import (
	"net/http"
	"strconv"

	"github.com/ahevko/polsl-aei-io-katowice/backend/internal/domain"
	"github.com/ahevko/polsl-aei-io-katowice/backend/internal/notify"
	"github.com/ahevko/polsl-aei-io-katowice/backend/internal/repository"
	"github.com/ahevko/polsl-aei-io-katowice/backend/internal/service"
)

// AdminHandler - kontroler diagramu "Administracja systemem": słowniki
// (waluty, kategorie), przegląd kont, zgłoszenia, dziennik i stan systemu.
// Wszystkie akcje wymagają roli ADMIN (RequireAdmin).
type AdminHandler struct {
	admin      *service.AdminService
	categories *service.CategoryService
	currencies *service.CurrencyService
	support    *service.SupportService
	events     *service.EventLog
	outbox     *notify.EmailSimulator // nil, gdy działa prawdziwy SMTP
}

func actor(r *http.Request) string { return notify.MaskEmail(currentUser(r).Email) }

func (h *AdminHandler) Stats(w http.ResponseWriter, r *http.Request) {
	st, err := h.admin.Stats(r.Context())
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, toAdminStatsDTO(st))
}

// Users - UC "Przeglądaj konta użytkowników": ?q=&page=&role=
func (h *AdminHandler) Users(w http.ResponseWriter, r *http.Request) {
	page, _ := strconv.Atoi(r.URL.Query().Get("page"))
	if page < 1 {
		page = 1
	}
	const perPage = 20
	q := repository.UserQuery{Search: r.URL.Query().Get("q"), Offset: (page - 1) * perPage, Limit: perPage}
	switch role := domain.Role(r.URL.Query().Get("role")); role {
	case domain.RoleUser, domain.RoleAdmin:
		q.Role = role
	}
	list, total, err := h.admin.Users(r.Context(), q)
	if err != nil {
		writeError(w, err)
		return
	}
	items := make([]adminUserDTO, 0, len(list))
	for _, v := range list {
		items = append(items, toAdminUserDTO(v))
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items, "total": total, "page": page, "perPage": perPage})
}

func (h *AdminHandler) setBlocked(blocked bool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		u, err := h.admin.SetBlocked(r.Context(), actor(r), r.PathValue("id"), blocked)
		if err != nil {
			writeError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, toAdminUserDTO(service.UserView{User: u}))
	}
}

// --- kategorie (UC "Zarządzaj kategoriami domyślnymi") -------------------------------

func (h *AdminHandler) Categories(w http.ResponseWriter, r *http.Request) {
	list, err := h.categories.ListWithUsage(r.Context())
	if err != nil {
		writeError(w, err)
		return
	}
	out := make([]categoryDTO, 0, len(list))
	for _, c := range list {
		d := toCategoryDTO(c.Category)
		n := c.Subscriptions
		d.Subscriptions = &n
		out = append(out, d)
	}
	writeJSON(w, http.StatusOK, out)
}

func (h *AdminHandler) CreateCategory(w http.ResponseWriter, r *http.Request) {
	var req categoryRequest
	if err := decodeJSON(w, r, &req); err != nil {
		writeError(w, err)
		return
	}
	c, err := h.categories.Create(r.Context(), actor(r), service.CategoryInput(req))
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, toCategoryDTO(*c))
}

func (h *AdminHandler) UpdateCategory(w http.ResponseWriter, r *http.Request) {
	var req categoryRequest
	if err := decodeJSON(w, r, &req); err != nil {
		writeError(w, err)
		return
	}
	c, err := h.categories.Update(r.Context(), actor(r), r.PathValue("id"), service.CategoryInput(req))
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, toCategoryDTO(*c))
}

func (h *AdminHandler) DeleteCategory(w http.ResponseWriter, r *http.Request) {
	moved, err := h.categories.Delete(r.Context(), actor(r), r.PathValue("id"))
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]int{"moved": moved})
}

// --- waluty (UC "Zarządzaj słownikiem walut", extend: "Aktualizuj kursy walut") ------

func (h *AdminHandler) Currencies(w http.ResponseWriter, r *http.Request) {
	list, err := h.currencies.List(r.Context())
	if err != nil {
		writeError(w, err)
		return
	}
	out := make([]currencyDTO, 0, len(list))
	for _, c := range list {
		out = append(out, toCurrencyDTO(c))
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": out, "apiSource": h.currencies.SourceName()})
}

func (h *AdminHandler) CreateCurrency(w http.ResponseWriter, r *http.Request) {
	var req currencyCreateRequest
	if err := decodeJSON(w, r, &req); err != nil {
		writeError(w, err)
		return
	}
	c, err := h.currencies.Add(r.Context(), actor(r), req.Code, req.Rate)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, toCurrencyDTO(*c))
}

func (h *AdminHandler) UpdateCurrency(w http.ResponseWriter, r *http.Request) {
	var req currencyUpdateRequest
	if err := decodeJSON(w, r, &req); err != nil {
		writeError(w, err)
		return
	}
	code, err := domain.ParseCurrency(r.PathValue("code"))
	if err != nil {
		writeError(w, err)
		return
	}
	c, err := h.currencies.Update(r.Context(), actor(r), code, req.Rate, req.Active)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, toCurrencyDTO(*c))
}

func (h *AdminHandler) RefreshRates(w http.ResponseWriter, r *http.Request) {
	res, err := h.currencies.Refresh(r.Context(), actor(r))
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"source": res.Source, "effectiveDate": res.Effective.Format(dateLayout),
		"updated": res.Updated, "missing": res.Missing})
}

// --- zgłoszenia ---------------------------------------------------------------------

func (h *AdminHandler) Tickets(w http.ResponseWriter, r *http.Request) {
	list, err := h.support.List(r.Context(), r.URL.Query().Get("status"))
	if err != nil {
		writeError(w, err)
		return
	}
	out := make([]ticketDTO, 0, len(list))
	for _, v := range list {
		d := toTicketDTO(v.Ticket)
		d.UserEmail = v.UserEmail
		out = append(out, d)
	}
	writeJSON(w, http.StatusOK, out)
}

func (h *AdminHandler) AnswerTicket(w http.ResponseWriter, r *http.Request) {
	var req ticketAnswerRequest
	if err := decodeJSON(w, r, &req); err != nil {
		writeError(w, err)
		return
	}
	t, err := h.support.Answer(r.Context(), actor(r), r.PathValue("id"), req.Status, req.Reply)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, toTicketDTO(t))
}

// --- system -------------------------------------------------------------------------

func (h *AdminHandler) Events(w http.ResponseWriter, r *http.Request) {
	level := domain.EventLevel(r.URL.Query().Get("level"))
	switch level {
	case "", domain.LevelInfo, domain.LevelWarn, domain.LevelError:
	default:
		level = ""
	}
	limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
	list, err := h.events.List(r.Context(), level, limit)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, list)
}

func (h *AdminHandler) RunWorker(w http.ResponseWriter, r *http.Request) {
	if _, err := h.admin.RunWorker(r.Context(), actor(r)); err != nil {
		writeError(w, err)
		return
	}
	st, err := h.admin.Stats(r.Context())
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, toWorkerDTO(st.Worker))
}

// Outbox - podgląd symulatora e-mail (tylko gdy nie skonfigurowano SMTP).
func (h *AdminHandler) Outbox(w http.ResponseWriter, _ *http.Request) {
	if h.outbox == nil {
		writeJSON(w, http.StatusOK, []outboxDTO{})
		return
	}
	msgs := h.outbox.Outbox()
	out := make([]outboxDTO, 0, len(msgs))
	for _, m := range msgs {
		out = append(out, toOutboxDTO(m))
	}
	writeJSON(w, http.StatusOK, out)
}
