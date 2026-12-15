package service

import (
	"context"
	"encoding/csv"
	"io"
	"strconv"
	"strings"
	"time"

	"github.com/ahevko/polsl-aei-io-katowice/backend/internal/domain"
	"github.com/ahevko/polsl-aei-io-katowice/backend/internal/repository"
)

// Limity importu historii z pliku CSV.
const (
	MaxImportRows  = 2000
	MaxImportBytes = 1 << 20 // 1 MB
)

// PaymentEntry - wpis historii wraz z kwotą przeliczoną na walutę bazową.
type PaymentEntry struct {
	Payment   *domain.Payment
	Converted domain.Money
}

// Wynik przetworzenia wiersza importu.
const (
	ImportOK        = "ok"
	ImportDuplicate = "duplicate"
	ImportError     = "error"
)

// PaymentHistoryService - UC "Przeglądaj historię płatności", "Edycja
// płatności", "Eksportuj dane do CSV" (WF-06) oraz import historii z CSV.
type PaymentHistoryService struct {
	payments   repository.PaymentRepository
	subs       repository.SubscriptionRepository
	users      repository.UserRepository
	currencies *CurrencyService
	converter  *CurrencyConverter
	clock      Clock
}

func NewPaymentHistoryService(payments repository.PaymentRepository, subs repository.SubscriptionRepository, users repository.UserRepository,
	currencies *CurrencyService, converter *CurrencyConverter, clock Clock) *PaymentHistoryService {
	return &PaymentHistoryService{payments: payments, subs: subs, users: users, currencies: currencies, converter: converter, clock: clock}
}

// History zwraca historię płatności (najnowsze na początku) - UC "Przelicz
// kwoty na walutę użytkownika" jest tu dołączony (include).
func (s *PaymentHistoryService) History(ctx context.Context, userID string, q repository.PaymentQuery) ([]PaymentEntry, *domain.User, error) {
	u, err := s.users.GetByID(ctx, userID)
	if err != nil {
		return nil, nil, err
	}
	ps, err := s.payments.ListByUser(ctx, userID, q)
	if err != nil {
		return nil, nil, err
	}
	out := make([]PaymentEntry, 0, len(ps))
	for _, p := range ps {
		conv, err := s.converter.Convert(ctx, p.Amount, u.BaseCurrency)
		if err != nil {
			return nil, nil, err
		}
		out = append(out, PaymentEntry{Payment: p, Converted: conv})
	}
	return out, u, nil
}

func (s *PaymentHistoryService) own(ctx context.Context, userID, id string) (*domain.Payment, error) {
	p, err := s.payments.GetByID(ctx, id)
	if err != nil {
		return nil, err
	}
	if p.UserID != userID {
		return nil, domain.ErrNotFound
	}
	return p, nil
}

// UpdatePayment - UC "Edycja płatności". Można edytować tylko własne wpisy.
func (s *PaymentHistoryService) UpdatePayment(ctx context.Context, userID, id string, amount float64, date time.Time) (*PaymentEntry, error) {
	p, err := s.own(ctx, userID, id)
	if err != nil {
		return nil, err
	}
	if err := p.Edit(amount, date, s.clock.Now()); err != nil {
		return nil, err
	}
	if err := s.payments.Update(ctx, p); err != nil {
		return nil, err
	}
	u, err := s.users.GetByID(ctx, userID)
	if err != nil {
		return nil, err
	}
	conv, err := s.converter.Convert(ctx, p.Amount, u.BaseCurrency)
	if err != nil {
		return nil, err
	}
	return &PaymentEntry{Payment: p, Converted: conv}, nil
}

// DeletePayment usuwa błędny wpis (np. po pomyłce przy imporcie).
func (s *PaymentHistoryService) DeletePayment(ctx context.Context, userID, id string) error {
	if _, err := s.own(ctx, userID, id); err != nil {
		return err
	}
	return s.payments.Delete(ctx, id)
}

// csvSafe chroni przed "wstrzyknięciem formuł" - Excel wykonałby komórkę
// zaczynającą się od =, +, -, @ jako formułę.
func csvSafe(s string) string {
	if s != "" && strings.ContainsRune("=+-@\t\r", rune(s[0])) {
		return "'" + s
	}
	return s
}

func formatAmount(m domain.Money, lang string) string {
	s := strconv.FormatFloat(m.Amount(), 'f', 2, 64)
	if lang == "pl" {
		s = strings.Replace(s, ".", ",", 1)
	}
	return s
}

var csvHeaders = map[string][]string{
	"pl": {"data", "subskrypcja", "kwota", "waluta", "kwota_w_walucie_bazowej", "waluta_bazowa", "zrodlo", "cala_platnosc", "udzial_procent"},
	"en": {"date", "subscription", "amount", "currency", "amount_in_base_currency", "base_currency", "source", "total_payment", "share_percent"},
}

// ExportCSV zapisuje historię w formacie CSV (separator ';' i BOM UTF-8,
// aby plik poprawnie otwierał się w Excelu; w języku polskim przecinek
// dziesiętny). Ten sam format przyjmuje import. "kwota" to część
// użytkownika - przy subskrypcji współdzielonej obok jest cała płatność
// i procent udziału.
func (s *PaymentHistoryService) ExportCSV(ctx context.Context, userID string, q repository.PaymentQuery, w io.Writer) error {
	entries, u, err := s.History(ctx, userID, q)
	if err != nil {
		return err
	}
	if _, err := w.Write([]byte{0xEF, 0xBB, 0xBF}); err != nil {
		return err
	}
	header, ok := csvHeaders[u.Language]
	if !ok {
		header = csvHeaders["pl"]
	}
	cw := csv.NewWriter(w)
	cw.Comma = ';'
	_ = cw.Write(header)
	for _, e := range entries {
		_ = cw.Write([]string{
			e.Payment.Date.Format("2006-01-02"),
			csvSafe(e.Payment.SubscriptionName),
			formatAmount(e.Payment.Amount, u.Language),
			string(e.Payment.Amount.Currency),
			formatAmount(e.Converted, u.Language),
			string(u.BaseCurrency),
			string(e.Payment.Source),
			formatAmount(e.Payment.Total, u.Language),
			formatShare(e.Payment.ShareBP, u.Language),
		})
	}
	cw.Flush()
	return cw.Error()
}

func formatShare(bp int, lang string) string {
	if bp <= 0 {
		bp = domain.FullShare
	}
	s := strconv.FormatFloat(float64(bp)/100, 'f', -1, 64)
	if lang == "pl" {
		s = strings.Replace(s, ".", ",", 1)
	}
	return s
}

// --- import CSV ------------------------------------------------------------------
