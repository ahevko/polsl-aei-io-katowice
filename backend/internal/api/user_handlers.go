package api

import (
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/ahevko/polsl-aei-io-katowice/backend/internal/domain"
	"github.com/ahevko/polsl-aei-io-katowice/backend/internal/repository"
	"github.com/ahevko/polsl-aei-io-katowice/backend/internal/service"
)

// --- subskrypcje (diagram "Zarządzanie subskrypcjami") ---------------------------

// SubscriptionHandler - kontroler UC zarządzania subskrypcjami.
type SubscriptionHandler struct {
	subs   *service.SubscriptionService
	search *service.SubscriptionSearchService
}

// List - UC "Przeglądaj listę subskrypcji" (extend: Filtruj i sortuj):
// ?q=&category=&status=ACTIVE|PAUSED&cycle=&sort=next|name|cost&order=asc|desc
func (h *SubscriptionHandler) List(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	f, err := service.ParseSubscriptionFilter(q.Get("q"), q.Get("category"), q.Get("status"), q.Get("cycle"), q.Get("sort"), q.Get("order"))
	if err != nil {
		writeError(w, err)
		return
	}
	subs, err := h.search.Search(r.Context(), currentUser(r).ID, f)
	if err != nil {
		writeError(w, err)
		return
	}
	out := make([]subscriptionDTO, 0, len(subs))
	for _, s := range subs {
		out = append(out, toSubscriptionDTO(s, currentUser(r).ID))
	}
	writeJSON(w, http.StatusOK, out)
}

func (h *SubscriptionHandler) Get(w http.ResponseWriter, r *http.Request) {
	s, err := h.subs.Get(r.Context(), currentUser(r).ID, r.PathValue("id"))
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, toSubscriptionDTO(s, currentUser(r).ID))
}

func (h *SubscriptionHandler) Create(w http.ResponseWriter, r *http.Request) {
	in, ok := readSubscriptionInput(w, r)
	if !ok {
		return
	}
	res, err := h.subs.Create(r.Context(), currentUser(r).ID, in)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, saveResultDTO{Subscription: toSubscriptionDTO(res.Subscription, currentUser(r).ID), Backfilled: res.Backfilled})
}

// Preview - podgląd: ile płatności z przeszłości trafi do historii.
func (h *SubscriptionHandler) Preview(w http.ResponseWriter, r *http.Request) {
	in, ok := readSubscriptionInput(w, r)
	if !ok {
		return
	}
	p, err := h.subs.Preview(r.Context(), in)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, toPreviewDTO(p))
}

func (h *SubscriptionHandler) Update(w http.ResponseWriter, r *http.Request) {
	in, ok := readSubscriptionInput(w, r)
	if !ok {
		return
	}
	res, err := h.subs.Update(r.Context(), currentUser(r).ID, r.PathValue("id"), in)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, saveResultDTO{Subscription: toSubscriptionDTO(res.Subscription, currentUser(r).ID), Backfilled: res.Backfilled,
		Reaccept: res.Reaccept})
}

func (h *SubscriptionHandler) Delete(w http.ResponseWriter, r *http.Request) {
	if err := h.subs.Delete(r.Context(), currentUser(r).ID, r.PathValue("id")); err != nil {
		writeError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *SubscriptionHandler) Pause(w http.ResponseWriter, r *http.Request) {
	s, err := h.subs.Pause(r.Context(), currentUser(r).ID, r.PathValue("id"))
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, toSubscriptionDTO(s, currentUser(r).ID))
}

func (h *SubscriptionHandler) Resume(w http.ResponseWriter, r *http.Request) {
	var req resumeRequest
	if err := decodeJSON(w, r, &req); err != nil {
		writeError(w, err)
		return
	}
	d, err := parseDate("nextPaymentDate", req.NextPaymentDate)
	if err != nil {
		writeError(w, err)
		return
	}
	s, err := h.subs.Resume(r.Context(), currentUser(r).ID, r.PathValue("id"), d)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, toSubscriptionDTO(s, currentUser(r).ID))
}

func readSubscriptionInput(w http.ResponseWriter, r *http.Request) (service.SubscriptionInput, bool) {
	var req subscriptionRequest
	if err := decodeJSON(w, r, &req); err != nil {
		writeError(w, err)
		return service.SubscriptionInput{}, false
	}
	in, err := req.toInput()
	if err != nil {
		writeError(w, err)
		return service.SubscriptionInput{}, false
	}
	return in, true
}

// --- słowniki --------------------------------------------------------------------

// DictionaryHandler - słowniki potrzebne w formularzach (kategorie, waluty).
type DictionaryHandler struct {
	categories *service.CategoryService
	currencies *service.CurrencyService
}

func (h *DictionaryHandler) Categories(w http.ResponseWriter, r *http.Request) {
	cs, err := h.categories.List(r.Context(), currentUser(r).ID)
	if err != nil {
		writeError(w, err)
		return
	}
	out := make([]categoryDTO, 0, len(cs))
	for _, c := range cs {
		out = append(out, toCategoryDTO(c))
	}
	writeJSON(w, http.StatusOK, out)
}

func (h *DictionaryHandler) Currencies(w http.ResponseWriter, r *http.Request) {
	cs, err := h.currencies.Active(r.Context())
	if err != nil {
		writeError(w, err)
		return
	}
	out := make([]currencyDTO, 0, len(cs))
	for _, c := range cs {
		out = append(out, toCurrencyDTO(c))
	}
	writeJSON(w, http.StatusOK, out)
}

// --- analiza (diagram "Analiza wydatków i historia płatności") ---------------------

// AnalyticsHandler - kontroler UC analizy wydatków.
type AnalyticsHandler struct {
	analytics *service.AnalyticsService
	reports   *service.ReportService
}

// analyticsOptions - ?cover=1: właściciel liczy jako swoje udziały
// nieprzyjęte przez uczestników subskrypcji współdzielonych.
func analyticsOptions(r *http.Request) service.AnalyticsOptions {
	return service.AnalyticsOptions{CoverOpen: r.URL.Query().Get("cover") == "1"}
}

func (h *AnalyticsHandler) Summary(w http.ResponseWriter, r *http.Request) {
	s, err := h.analytics.Summary(r.Context(), currentUser(r).ID, analyticsOptions(r))
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, toSummaryDTO(s))
}

func parseMonth(field, s string, def time.Time) (time.Time, error) {
	if s == "" {
		return def, nil
	}
	t, err := time.Parse(monthLayout, s)
	if err != nil {
		return time.Time{}, domain.NewValidationError(field, "month_format", "oczekiwany format RRRR-MM", nil)
	}
	return t, nil
}

// Report - UC "Zmień okres analizy" / "Generuj raport graficzny":
// ?from=RRRR-MM&to=RRRR-MM (domyślnie 5 miesięcy wstecz i 6 do przodu).
func (h *AnalyticsHandler) Report(w http.ResponseWriter, r *http.Request) {
	now := time.Now().UTC()
	from, err := parseMonth("from", r.URL.Query().Get("from"), now.AddDate(0, -5, 0))
	if err != nil {
		writeError(w, err)
		return
	}
	to, err := parseMonth("to", r.URL.Query().Get("to"), now.AddDate(0, 6, 0))
	if err != nil {
		writeError(w, err)
		return
	}
	rep, err := h.reports.Report(r.Context(), currentUser(r).ID, analyticsOptions(r), from, to)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, toReportDTO(rep))
}

// Calendar - terminy płatności w przedziale ?from=RRRR-MM-DD&to=RRRR-MM-DD.
func (h *AnalyticsHandler) Calendar(w http.ResponseWriter, r *http.Request) {
	from, err := parseDate("from", r.URL.Query().Get("from"))
	if err != nil {
		writeError(w, err)
		return
	}
	to, err := parseDate("to", r.URL.Query().Get("to"))
	if err != nil {
		writeError(w, err)
		return
	}
	list, base, err := h.analytics.Upcoming(r.Context(), currentUser(r).ID, analyticsOptions(r), from, to)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"baseCurrency": base, "payments": toOccurrenceDTOs(list)})
}

// --- historia płatności --------------------------------------------------------------

// PaymentHandler - UC "Przeglądaj historię płatności", "Edycja płatności",
// "Eksportuj dane do CSV" oraz import CSV.
type PaymentHandler struct {
	history *service.PaymentHistoryService
}

func paymentQuery(r *http.Request) (repository.PaymentQuery, error) {
	q := repository.PaymentQuery{SubscriptionID: r.URL.Query().Get("subscriptionId")}
	var err error
	if s := r.URL.Query().Get("from"); s != "" {
		if q.From, err = parseDate("from", s); err != nil {
			return q, err
		}
	}
	if s := r.URL.Query().Get("to"); s != "" {
		if q.To, err = parseDate("to", s); err != nil {
			return q, err
		}
	}
	return q, nil
}

func (h *PaymentHandler) List(w http.ResponseWriter, r *http.Request) {
	q, err := paymentQuery(r)
	if err != nil {
		writeError(w, err)
		return
	}
	entries, _, err := h.history.History(r.Context(), currentUser(r).ID, q)
	if err != nil {
		writeError(w, err)
		return
	}
	out := make([]paymentDTO, 0, len(entries))
	for _, e := range entries {
		out = append(out, toPaymentDTO(e))
	}
	writeJSON(w, http.StatusOK, out)
}

func (h *PaymentHandler) Update(w http.ResponseWriter, r *http.Request) {
	var req paymentUpdateRequest
	if err := decodeJSON(w, r, &req); err != nil {
		writeError(w, err)
		return
	}
	d, err := parseDate("date", req.Date)
	if err != nil {
		writeError(w, err)
		return
	}
	e, err := h.history.UpdatePayment(r.Context(), currentUser(r).ID, r.PathValue("id"), req.Amount, d)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, toPaymentDTO(*e))
}

func (h *PaymentHandler) Delete(w http.ResponseWriter, r *http.Request) {
	if err := h.history.DeletePayment(r.Context(), currentUser(r).ID, r.PathValue("id")); err != nil {
		writeError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *PaymentHandler) ExportCSV(w http.ResponseWriter, r *http.Request) {
	q, err := paymentQuery(r)
	if err != nil {
		writeError(w, err)
		return
	}
	w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Content-Disposition", `attachment; filename="historia-platnosci-`+time.Now().Format(dateLayout)+`.csv"`)
	if err := h.history.ExportCSV(r.Context(), currentUser(r).ID, q, w); err != nil {
		writeError(w, err)
	}
}

// --- powiadomienia w aplikacji ---------------------------------------------------------

// NotificationHandler - skrzynka powiadomień (ikona dzwonka).
type NotificationHandler struct {
	notifications *service.NotificationService
}

func (h *NotificationHandler) List(w http.ResponseWriter, r *http.Request) {
	q := repository.NotificationQuery{UnreadOnly: r.URL.Query().Get("unread") == "1"}
	switch ch := domain.Channel(strings.ToUpper(r.URL.Query().Get("channel"))); ch {
	case domain.ChannelEmail, domain.ChannelPush:
		q.Channel = ch
	}
	q.Limit, _ = strconv.Atoi(r.URL.Query().Get("limit"))
	list, unread, err := h.notifications.Inbox(r.Context(), currentUser(r).ID, q)
	if err != nil {
		writeError(w, err)
		return
	}
	items := make([]notificationDTO, 0, len(list))
	for _, n := range list {
		items = append(items, toNotificationDTO(n))
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items, "unread": unread})
}

func (h *NotificationHandler) UnreadCount(w http.ResponseWriter, r *http.Request) {
	n, err := h.notifications.UnreadCount(r.Context(), currentUser(r).ID)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]int{"unread": n})
}

func (h *NotificationHandler) MarkRead(w http.ResponseWriter, r *http.Request) {
	if err := h.notifications.MarkRead(r.Context(), currentUser(r).ID, r.PathValue("id")); err != nil {
		writeError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *NotificationHandler) MarkAllRead(w http.ResponseWriter, r *http.Request) {
	if err := h.notifications.MarkAllRead(r.Context(), currentUser(r).ID); err != nil {
		writeError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// --- zgłoszenia do administratora --------------------------------------------------------

// SupportHandler - użytkownik zgłasza problem / pytanie.
type SupportHandler struct {
	support *service.SupportService
}

func (h *SupportHandler) Mine(w http.ResponseWriter, r *http.Request) {
	list, err := h.support.Mine(r.Context(), currentUser(r).ID)
	if err != nil {
		writeError(w, err)
		return
	}
	out := make([]ticketDTO, 0, len(list))
	for _, t := range list {
		out = append(out, toTicketDTO(t))
	}
	writeJSON(w, http.StatusOK, out)
}

func (h *SupportHandler) Create(w http.ResponseWriter, r *http.Request) {
	var req ticketRequest
	if err := decodeJSON(w, r, &req); err != nil {
		writeError(w, err)
		return
	}
	t, err := h.support.Create(r.Context(), currentUser(r), req.Category, req.Subject, req.Message)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, toTicketDTO(t))
}
