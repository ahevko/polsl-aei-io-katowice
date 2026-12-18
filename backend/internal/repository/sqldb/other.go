package sqldb

import (
	"context"
	"encoding/json"
	"strings"
	"time"

	"github.com/ahevko/polsl-aei-io-katowice/backend/internal/domain"
	"github.com/ahevko/polsl-aei-io-katowice/backend/internal/repository"
)

var (
	_ repository.CategoryRepository     = (*CategoryRepository)(nil)
	_ repository.PaymentRepository      = (*PaymentRepository)(nil)
	_ repository.NotificationRepository = (*NotificationRepository)(nil)
	_ repository.CurrencyRepository     = (*CurrencyRepository)(nil)
	_ repository.SessionRepository      = (*SessionRepository)(nil)
	_ repository.TicketRepository       = (*TicketRepository)(nil)
	_ repository.EventRepository        = (*EventRepository)(nil)
)

// --- kategorie -----------------------------------------------------------------

// CategoryRepository - słownik kategorii (tabela categories, tłumaczenia
// nazw jako JSON).
type CategoryRepository struct{ d *DB }

const categoryCols = "id, name, translations, color, position, COALESCE(owner_id, '')"

func scanCategory(row scanner) (domain.Category, error) {
	var (
		c   domain.Category
		tr  string
		pos int64
	)
	if err := row.Scan(&c.ID, &c.Name, &tr, &c.Color, &pos, &c.OwnerID); err != nil {
		return domain.Category{}, notFound(err)
	}
	c.Position = int(pos)
	c.Translations = map[string]string{}
	_ = json.Unmarshal([]byte(tr), &c.Translations)
	return c, nil
}

func translationsJSON(m map[string]string) string {
	if len(m) == 0 {
		return "{}"
	}
	b, _ := json.Marshal(m)
	return string(b)
}

func (r *CategoryRepository) List(ctx context.Context, ownerID string) ([]domain.Category, error) {
	// najpierw systemowe, potem własne użytkownika
	rows, err := r.d.query(ctx, r.d.sql, "SELECT "+categoryCols+` FROM categories
		WHERE owner_id IS NULL OR owner_id = ? ORDER BY owner_id IS NOT NULL, position, name`, ownerID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []domain.Category
	for rows.Next() {
		c, err := scanCategory(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

func (r *CategoryRepository) Get(ctx context.Context, id string) (domain.Category, error) {
	return scanCategory(r.d.queryRow(ctx, r.d.sql, "SELECT "+categoryCols+" FROM categories WHERE id = ?", id))
}

func (r *CategoryRepository) Add(ctx context.Context, c domain.Category) error {
	_, err := r.d.exec(ctx, r.d.sql, "INSERT INTO categories (id, name, translations, color, position, owner_id) VALUES (?,?,?,?,?,?)",
		c.ID, c.Name, translationsJSON(c.Translations), c.Color, c.Position, nullString(c.OwnerID))
	if isUnique(err) {
		return domain.ErrConflict
	}
	return err
}

func (r *CategoryRepository) Update(ctx context.Context, c domain.Category) error {
	return mustAffect(r.d.exec(ctx, r.d.sql, "UPDATE categories SET name = ?, translations = ?, color = ?, position = ? WHERE id = ?",
		c.Name, translationsJSON(c.Translations), c.Color, c.Position, c.ID))
}

func (r *CategoryRepository) Delete(ctx context.Context, id string) error {
	return mustAffect(r.d.exec(ctx, r.d.sql, "DELETE FROM categories WHERE id = ?", id))
}

func (r *CategoryRepository) ExistAll(ctx context.Context, ownerID string, ids []string) (bool, error) {
	uniq := map[string]bool{}
	args := make([]any, 0, len(ids))
	for _, id := range ids {
		if !uniq[id] {
			uniq[id] = true
			args = append(args, id)
		}
	}
	if len(args) == 0 {
		return true, nil
	}
	n, err := r.d.count(ctx, "SELECT COUNT(*) FROM categories WHERE (owner_id IS NULL OR owner_id = ?) AND id IN ("+
		placeholders(len(args))+")", append([]any{ownerID}, args...)...)
	return n == len(args), err
}

func (r *CategoryRepository) CountByOwner(ctx context.Context, ownerID string) (int, error) {
	return r.d.count(ctx, "SELECT COUNT(*) FROM categories WHERE owner_id = ?", ownerID)
}

// --- płatności -----------------------------------------------------------------

// PaymentRepository - historia płatności (tabela payments).
type PaymentRepository struct{ d *DB }

const paymentCols = `id, user_id, subscription_id, subscription_name, date, amount_minor, currency, source, created_at,
	total_minor, share_bp, covered_minor, group_id`

func scanPayment(row scanner) (*domain.Payment, error) {
	var (
		p             domain.Payment
		cur, src      string
		date, created timeVal
		share         int64
	)
	if err := row.Scan(&p.ID, &p.UserID, &p.SubscriptionID, &p.SubscriptionName, &date, &p.Amount.Minor, &cur, &src, &created,
		&p.Total.Minor, &share, &p.Covered.Minor, &p.GroupID); err != nil {
		return nil, notFound(err)
	}
	p.Date, p.CreatedAt = domain.DateOnly(date.T), created.T
	p.Amount.Currency, p.Source = domain.Currency(cur), domain.PaymentSource(src)
	p.Total.Currency, p.Covered.Currency, p.ShareBP = p.Amount.Currency, p.Amount.Currency, int(share)
	return &p, nil
}

func (r *PaymentRepository) Add(ctx context.Context, p *domain.Payment) error {
	_, err := r.d.exec(ctx, r.d.sql, "INSERT INTO payments ("+paymentCols+") VALUES (?,?,?,?,?,?,?,?,?,?,?,?,?)",
		p.ID, p.UserID, p.SubscriptionID, p.SubscriptionName, r.d.date(p.Date), p.Amount.Minor,
		string(p.Amount.Currency), string(p.Source), r.d.ts(p.CreatedAt), p.Total.Minor, p.ShareBP, p.Covered.Minor, p.GroupID)
	return err
}

func (r *PaymentRepository) ListByUser(ctx context.Context, userID string, q repository.PaymentQuery) ([]*domain.Payment, error) {
	where, args := []string{"user_id = ?"}, []any{userID}
	if q.SubscriptionID != "" {
		where, args = append(where, "subscription_id = ?"), append(args, q.SubscriptionID)
	}
	if !q.From.IsZero() {
		where, args = append(where, "date >= ?"), append(args, r.d.date(q.From))
	}
	if !q.To.IsZero() {
		where, args = append(where, "date <= ?"), append(args, r.d.date(q.To))
	}
	rows, err := r.d.query(ctx, r.d.sql, "SELECT "+paymentCols+" FROM payments WHERE "+strings.Join(where, " AND ")+
		" ORDER BY date DESC, subscription_name", args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []*domain.Payment
	for rows.Next() {
		p, err := scanPayment(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

func (r *PaymentRepository) GetByID(ctx context.Context, id string) (*domain.Payment, error) {
	return scanPayment(r.d.queryRow(ctx, r.d.sql, "SELECT "+paymentCols+" FROM payments WHERE id = ?", id))
}

func (r *PaymentRepository) Update(ctx context.Context, p *domain.Payment) error {
	return mustAffect(r.d.exec(ctx, r.d.sql, `UPDATE payments SET date = ?, amount_minor = ?, currency = ?, total_minor = ?,
		covered_minor = ? WHERE id = ?`, r.d.date(p.Date), p.Amount.Minor, string(p.Amount.Currency), p.Total.Minor, p.Covered.Minor, p.ID))
}

func (r *PaymentRepository) Delete(ctx context.Context, id string) error {
	return mustAffect(r.d.exec(ctx, r.d.sql, "DELETE FROM payments WHERE id = ?", id))
}

func (r *PaymentRepository) Exists(ctx context.Context, subscriptionID string, date time.Time) (bool, error) {
	n, err := r.d.count(ctx, "SELECT COUNT(*) FROM payments WHERE subscription_id = ? AND date = ?", subscriptionID, r.d.date(date))
	return n > 0, err
}

func (r *PaymentRepository) DeleteBySubscription(ctx context.Context, subscriptionID string) error {
	_, err := r.d.exec(ctx, r.d.sql, "DELETE FROM payments WHERE subscription_id = ?", subscriptionID)
	return err
}

func (r *PaymentRepository) DeleteByUser(ctx context.Context, userID string) error {
	_, err := r.d.exec(ctx, r.d.sql, "DELETE FROM payments WHERE user_id = ?", userID)
	return err
}

func (r *PaymentRepository) Count(ctx context.Context) (int, error) {
	return r.d.count(ctx, "SELECT COUNT(*) FROM payments")
}

// --- powiadomienia -------------------------------------------------------------

// NotificationRepository - wysłane powiadomienia (tabela notifications).
type NotificationRepository struct{ d *DB }

const notificationCols = "id, user_id, subscription_id, kind, channel, payment_date, days_before, title, body, sent_at, read_at"

func scanNotification(row scanner) (*domain.Notification, error) {
	var (
		n                        domain.Notification
		sub                      *string
		kind, ch                 string
		days                     int64
		payDate, sent, readAtVal timeVal
	)
	if err := row.Scan(&n.ID, &n.UserID, &sub, &kind, &ch, &payDate, &days, &n.Title, &n.Body, &sent, &readAtVal); err != nil {
		return nil, notFound(err)
	}
	if sub != nil {
		n.SubscriptionID = *sub
	}
	n.Kind, n.Channel, n.DaysBefore = domain.NotificationKind(kind), domain.Channel(ch), int(days)
	n.PaymentDate, n.SentAt, n.ReadAt = payDate.ptr(), sent.T, readAtVal.ptr()
	return &n, nil
}

func nullString(s string) any {
	if s == "" {
		return nil
	}
	return s
}

func (r *NotificationRepository) Add(ctx context.Context, n *domain.Notification) error {
	var payDate any
	if n.PaymentDate != nil {
		payDate = r.d.date(*n.PaymentDate)
	}
	_, err := r.d.exec(ctx, r.d.sql, "INSERT INTO notifications ("+notificationCols+", dedupe_key) VALUES (?,?,?,?,?,?,?,?,?,?,?,?)",
		n.ID, n.UserID, nullString(n.SubscriptionID), string(n.Kind), string(n.Channel), payDate, n.DaysBefore,
		n.Title, n.Body, r.d.ts(n.SentAt), r.d.nts(n.ReadAt), nullString(n.DedupeKey))
	if isUnique(err) {
		return domain.ErrConflict
	}
	return err
}

func (r *NotificationRepository) ExistsKey(ctx context.Context, key string) (bool, error) {
	n, err := r.d.count(ctx, "SELECT COUNT(*) FROM notifications WHERE dedupe_key = ?", key)
	return n > 0, err
}

func (r *NotificationRepository) ListByUser(ctx context.Context, userID string, q repository.NotificationQuery) ([]*domain.Notification, error) {
	where, args := []string{"user_id = ?"}, []any{userID}
	if q.Channel != "" {
		where, args = append(where, "channel = ?"), append(args, string(q.Channel))
	}
	if q.UnreadOnly {
		where = append(where, "read_at IS NULL")
	}
	limit := q.Limit
	if limit <= 0 {
		limit = 100
	}
	rows, err := r.d.query(ctx, r.d.sql, "SELECT "+notificationCols+" FROM notifications WHERE "+strings.Join(where, " AND ")+
		" ORDER BY sent_at DESC LIMIT ?", append(args, limit)...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []*domain.Notification
	for rows.Next() {
		n, err := scanNotification(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, n)
	}
	return out, rows.Err()
}

func (r *NotificationRepository) CountUnread(ctx context.Context, userID string) (int, error) {
	return r.d.count(ctx, "SELECT COUNT(*) FROM notifications WHERE user_id = ? AND channel = ? AND read_at IS NULL",
		userID, string(domain.ChannelPush))
}

func (r *NotificationRepository) MarkRead(ctx context.Context, userID, id string, at time.Time) error {
	n, err := r.d.count(ctx, "SELECT COUNT(*) FROM notifications WHERE id = ? AND user_id = ?", id, userID)
	if err != nil {
		return err
	}
	if n == 0 {
		return domain.ErrNotFound
	}
	_, err = r.d.exec(ctx, r.d.sql, "UPDATE notifications SET read_at = ? WHERE id = ? AND user_id = ? AND read_at IS NULL",
		r.d.ts(at), id, userID)
	return err
}

func (r *NotificationRepository) MarkAllRead(ctx context.Context, userID string, at time.Time) error {
	_, err := r.d.exec(ctx, r.d.sql, "UPDATE notifications SET read_at = ? WHERE user_id = ? AND read_at IS NULL", r.d.ts(at), userID)
	return err
}

func (r *NotificationRepository) DeleteByUser(ctx context.Context, userID string) error {
	_, err := r.d.exec(ctx, r.d.sql, "DELETE FROM notifications WHERE user_id = ?", userID)
	return err
}

// --- waluty --------------------------------------------------------------------

// CurrencyRepository - słownik walut i kursów (tabela currencies).
type CurrencyRepository struct{ d *DB }

func scanCurrency(row scanner) (domain.CurrencyRate, error) {
	var (
		c       domain.CurrencyRate
		code    string
		active  boolVal
		updated timeVal
	)
	if err := row.Scan(&code, &c.RatePLN, &active, &c.Source, &updated); err != nil {
		return domain.CurrencyRate{}, notFound(err)
	}
	c.Code, c.Active, c.UpdatedAt = domain.Currency(code), bool(active), updated.T
	return c, nil
}

func (r *CurrencyRepository) List(ctx context.Context) ([]domain.CurrencyRate, error) {
	rows, err := r.d.query(ctx, r.d.sql, "SELECT code, rate_pln, active, source, updated_at FROM currencies ORDER BY code")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []domain.CurrencyRate
	for rows.Next() {
		c, err := scanCurrency(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

func (r *CurrencyRepository) Get(ctx context.Context, code domain.Currency) (domain.CurrencyRate, error) {
	return scanCurrency(r.d.queryRow(ctx, r.d.sql, "SELECT code, rate_pln, active, source, updated_at FROM currencies WHERE code = ?", string(code)))
}

func (r *CurrencyRepository) Add(ctx context.Context, c domain.CurrencyRate) error {
	_, err := r.d.exec(ctx, r.d.sql, "INSERT INTO currencies (code, rate_pln, active, source, updated_at) VALUES (?,?,?,?,?)",
		string(c.Code), c.RatePLN, r.d.bool(c.Active), c.Source, r.d.ts(c.UpdatedAt))
	if isUnique(err) {
		return domain.ErrConflict
	}
	return err
}

func (r *CurrencyRepository) Update(ctx context.Context, c domain.CurrencyRate) error {
	return mustAffect(r.d.exec(ctx, r.d.sql, "UPDATE currencies SET rate_pln = ?, active = ?, source = ?, updated_at = ? WHERE code = ?",
		c.RatePLN, r.d.bool(c.Active), c.Source, r.d.ts(c.UpdatedAt), string(c.Code)))
}

// --- sesje ---------------------------------------------------------------------

// SessionRepository - sesje logowania (tabela sessions, tylko skróty tokenów).
type SessionRepository struct{ d *DB }

const sessionCols = "id, token_hash, user_id, created_at, expires_at, last_seen_at, user_agent, ip"

func scanSession(row scanner) (*domain.Session, error) {
	var (
		s                       domain.Session
		created, expires, ltime timeVal
	)
	if err := row.Scan(&s.ID, &s.TokenHash, &s.UserID, &created, &expires, &ltime, &s.UserAgent, &s.IP); err != nil {
		return nil, notFound(err)
	}
	s.CreatedAt, s.ExpiresAt, s.LastSeenAt = created.T, expires.T, ltime.T
	return &s, nil
}

func (r *SessionRepository) Add(ctx context.Context, s *domain.Session) error {
	_, err := r.d.exec(ctx, r.d.sql, "INSERT INTO sessions ("+sessionCols+") VALUES (?,?,?,?,?,?,?,?)",
		s.ID, s.TokenHash, s.UserID, r.d.ts(s.CreatedAt), r.d.ts(s.ExpiresAt), r.d.ts(s.LastSeenAt), s.UserAgent, s.IP)
	return err
}

func (r *SessionRepository) GetByTokenHash(ctx context.Context, hash string) (*domain.Session, error) {
	return scanSession(r.d.queryRow(ctx, r.d.sql, "SELECT "+sessionCols+" FROM sessions WHERE token_hash = ?", hash))
}

func (r *SessionRepository) ListByUser(ctx context.Context, userID string) ([]*domain.Session, error) {
	rows, err := r.d.query(ctx, r.d.sql, "SELECT "+sessionCols+" FROM sessions WHERE user_id = ? ORDER BY last_seen_at DESC", userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []*domain.Session
	for rows.Next() {
		s, err := scanSession(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, s)
	}
	return out, rows.Err()
}

func (r *SessionRepository) Touch(ctx context.Context, id string, at time.Time) error {
	return mustAffect(r.d.exec(ctx, r.d.sql, "UPDATE sessions SET last_seen_at = ? WHERE id = ?", r.d.ts(at), id))
}

func (r *SessionRepository) Delete(ctx context.Context, id string) error {
	return mustAffect(r.d.exec(ctx, r.d.sql, "DELETE FROM sessions WHERE id = ?", id))
}

func (r *SessionRepository) DeleteByUser(ctx context.Context, userID, exceptID string) error {
	_, err := r.d.exec(ctx, r.d.sql, "DELETE FROM sessions WHERE user_id = ? AND id <> ?", userID, exceptID)
	return err
}

func (r *SessionRepository) DeleteExpired(ctx context.Context, now time.Time) (int, error) {
	return affected(r.d.exec(ctx, r.d.sql, "DELETE FROM sessions WHERE expires_at <= ?", r.d.ts(now)))
}

// --- zgłoszenia ----------------------------------------------------------------

// TicketRepository - zgłoszenia użytkowników (tabela tickets).
type TicketRepository struct{ d *DB }

const ticketCols = "id, user_id, category, subject, message, status, admin_reply, replied_at, created_at, updated_at"

func scanTicket(row scanner) (*domain.SupportTicket, error) {
	var (
		t                         domain.SupportTicket
		cat, status               string
		replied, created, updated timeVal
	)
	if err := row.Scan(&t.ID, &t.UserID, &cat, &t.Subject, &t.Message, &status, &t.AdminReply, &replied, &created, &updated); err != nil {
		return nil, notFound(err)
	}
	t.Category, t.Status = domain.TicketCategory(cat), domain.TicketStatus(status)
	t.RepliedAt, t.CreatedAt, t.UpdatedAt = replied.ptr(), created.T, updated.T
	return &t, nil
}

func (r *TicketRepository) listWhere(ctx context.Context, where string, args ...any) ([]*domain.SupportTicket, error) {
	rows, err := r.d.query(ctx, r.d.sql, "SELECT "+ticketCols+" FROM tickets WHERE "+where+" ORDER BY created_at DESC", args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []*domain.SupportTicket
	for rows.Next() {
		t, err := scanTicket(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, t)
	}
	return out, rows.Err()
}

func (r *TicketRepository) Add(ctx context.Context, t *domain.SupportTicket) error {
	_, err := r.d.exec(ctx, r.d.sql, "INSERT INTO tickets ("+ticketCols+") VALUES (?,?,?,?,?,?,?,?,?,?)",
		t.ID, t.UserID, string(t.Category), t.Subject, t.Message, string(t.Status), t.AdminReply,
		r.d.nts(t.RepliedAt), r.d.ts(t.CreatedAt), r.d.ts(t.UpdatedAt))
	return err
}

func (r *TicketRepository) GetByID(ctx context.Context, id string) (*domain.SupportTicket, error) {
	return scanTicket(r.d.queryRow(ctx, r.d.sql, "SELECT "+ticketCols+" FROM tickets WHERE id = ?", id))
}

func (r *TicketRepository) ListByUser(ctx context.Context, userID string) ([]*domain.SupportTicket, error) {
	return r.listWhere(ctx, "user_id = ?", userID)
}

func (r *TicketRepository) List(ctx context.Context, status domain.TicketStatus) ([]*domain.SupportTicket, error) {
	if status == "" {
		return r.listWhere(ctx, "1=1")
	}
	return r.listWhere(ctx, "status = ?", string(status))
}

func (r *TicketRepository) Update(ctx context.Context, t *domain.SupportTicket) error {
	return mustAffect(r.d.exec(ctx, r.d.sql, "UPDATE tickets SET status = ?, admin_reply = ?, replied_at = ?, updated_at = ? WHERE id = ?",
		string(t.Status), t.AdminReply, r.d.nts(t.RepliedAt), r.d.ts(t.UpdatedAt), t.ID))
}

func (r *TicketRepository) CountByStatus(ctx context.Context, status domain.TicketStatus) (int, error) {
	if status == "" {
		return r.d.count(ctx, "SELECT COUNT(*) FROM tickets")
	}
	return r.d.count(ctx, "SELECT COUNT(*) FROM tickets WHERE status = ?", string(status))
}

// --- dziennik systemowy --------------------------------------------------------

// EventRepository - dziennik diagnostyczny (tabela events).
type EventRepository struct{ d *DB }

func (r *EventRepository) Add(ctx context.Context, e *domain.SystemEvent) error {
	_, err := r.d.exec(ctx, r.d.sql, "INSERT INTO events (id, at, level, kind, message, actor) VALUES (?,?,?,?,?,?)",
		e.ID, r.d.ts(e.At), string(e.Level), e.Kind, e.Message, e.Actor)
	return err
}

func (r *EventRepository) List(ctx context.Context, level domain.EventLevel, limit int) ([]*domain.SystemEvent, error) {
	if limit <= 0 {
		limit = 200
	}
	where, args := "1=1", []any{}
	if level != "" {
		where, args = "level = ?", append(args, string(level))
	}
	rows, err := r.d.query(ctx, r.d.sql, "SELECT id, at, level, kind, message, actor FROM events WHERE "+where+
		" ORDER BY at DESC LIMIT ?", append(args, limit)...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []*domain.SystemEvent
	for rows.Next() {
		var (
			e     domain.SystemEvent
			at    timeVal
			level string
		)
		if err := rows.Scan(&e.ID, &at, &level, &e.Kind, &e.Message, &e.Actor); err != nil {
			return nil, err
		}
		e.At, e.Level = at.T, domain.EventLevel(level)
		out = append(out, &e)
	}
	return out, rows.Err()
}

func (r *EventRepository) DeleteBefore(ctx context.Context, t time.Time) (int, error) {
	return affected(r.d.exec(ctx, r.d.sql, "DELETE FROM events WHERE at < ?", r.d.ts(t)))
}
