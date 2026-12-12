package api

import (
	"net/http"
	"time"

	"github.com/ahevko/polsl-aei-io-katowice/backend/internal/notify"
	"github.com/ahevko/polsl-aei-io-katowice/backend/internal/service"
)

// DevHandler - endpointy pomocnicze na czas prac i prezentacji prototypu:
// ręczne uruchomienie Workera dla wybranej daty i podgląd symulatora e-mail.
// TODO: przenieść do panelu administratora (etap 5).
type DevHandler struct {
	worker *service.BillingWorker
	outbox *notify.EmailSimulator
}

// RunWorker - POST /api/dev/worker/run?date=RRRR-MM-DD (domyślnie dziś).
func (h *DevHandler) RunWorker(w http.ResponseWriter, r *http.Request) {
	day := time.Now().UTC()
	if q := r.URL.Query().Get("date"); q != "" {
		d, err := parseDate("date", q)
		if err != nil {
			writeError(w, err)
			return
		}
		day = d
	}
	rep, err := h.worker.RunOnce(r.Context(), day)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"day": rep.Day.Format(dateLayout), "paymentsRecorded": rep.PaymentsRecorded,
		"remindersSent": rep.RemindersSent, "ratesUpdated": rep.RatesUpdated})
}

// Outbox - GET /api/dev/outbox: wiadomości wysłane przez symulator e-mail.
func (h *DevHandler) Outbox(w http.ResponseWriter, _ *http.Request) {
	out := []outboxDTO{}
	for _, m := range h.outbox.Outbox() {
		out = append(out, toOutboxDTO(m))
	}
	writeJSON(w, http.StatusOK, out)
}
