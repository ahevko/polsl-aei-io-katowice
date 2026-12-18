package api

import (
	"net/http"
	"strconv"

	"github.com/ahevko/polsl-aei-io-katowice/backend/internal/domain"
	"github.com/ahevko/polsl-aei-io-katowice/backend/internal/notify"
	"github.com/ahevko/polsl-aei-io-katowice/backend/internal/repository"
	"github.com/ahevko/polsl-aei-io-katowice/backend/internal/service"
)

// AdminHandler - kontroler diagramu "Administracja systemem": przegląd
// kont, zgłoszenia, dziennik i stan systemu.
// Wszystkie akcje wymagają roli ADMIN (RequireAdmin).
type AdminHandler struct {
	admin   *service.AdminService
	support *service.SupportService
	events  *service.EventLog
	outbox  *notify.EmailSimulator // nil, gdy działa prawdziwy SMTP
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

// --- waluty (UC "Zarządzaj słownikiem walut", extend: "Aktualizuj kursy walut") ------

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
