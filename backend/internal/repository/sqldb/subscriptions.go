package sqldb

import (
	"context"
	"database/sql"
	"strings"
	"time"

	"github.com/ahevko/polsl-aei-io-katowice/backend/internal/domain"
	"github.com/ahevko/polsl-aei-io-katowice/backend/internal/repository"
)

var _ repository.SubscriptionRepository = (*SubscriptionRepository)(nil)

// SubscriptionRepository - subskrypcje (tabela subscriptions) razem z
// uczestnikami (subscription_members) i kategoriami każdego użytkownika
// (tabela łącząca subscription_categories). Subskrypcja to jeden agregat:
// zapis nadpisuje uczestników i kategorie w jednej transakcji.
type SubscriptionRepository struct{ d *DB }

// catAgg - kategorie jednego użytkownika subskrypcji w jednej kolumnie
// (funkcja agregująca zależy od silnika).
func (r *SubscriptionRepository) catAgg(subCol, userCol string) string {
	if r.d.dialect == Postgres {
		return `(SELECT string_agg(category_id, ',' ORDER BY position) FROM subscription_categories sc
		WHERE sc.subscription_id = ` + subCol + ` AND sc.user_id = ` + userCol + `)`
	}
	return `(SELECT GROUP_CONCAT(category_id) FROM (SELECT category_id FROM subscription_categories sc
		WHERE sc.subscription_id = ` + subCol + ` AND sc.user_id = ` + userCol + ` ORDER BY sc.position))`
}

func (r *SubscriptionRepository) selectSQL() string {
	return `SELECT s.id, s.user_id, s.name, s.price_minor, s.currency, s.cycle, s.next_payment_date, s.status,
		s.notes, s.url, s.created_at, COALESCE(` + r.catAgg("s.id", "s.user_id") + `, ''),
		COALESCE(s.type_id, ''), COALESCE((SELECT name FROM plan_types t WHERE t.id = s.type_id), ''), s.owner_share_bp,
		COALESCE((SELECT email FROM users u WHERE u.id = s.user_id), '')
		FROM subscriptions s`
}

const subOrder = " ORDER BY s.next_payment_date, s.name"

func splitIDs(s string) []string {
	if s == "" {
		return []string{}
	}
	return strings.Split(s, ",")
}

func scanSub(row scanner) (*domain.Subscription, error) {
	var (
		s                        domain.Subscription
		cur, cycle, status, cats string
		next, created            timeVal
		share                    int64
	)
	if err := row.Scan(&s.ID, &s.UserID, &s.Name, &s.Price.Minor, &cur, &cycle, &next, &status, &s.Notes, &s.URL, &created, &cats,
		&s.TypeID, &s.TypeName, &share, &s.OwnerEmail); err != nil {
		return nil, notFound(err)
	}
	s.Price.Currency, s.Cycle, s.Status = domain.Currency(cur), domain.BillingCycle(cycle), domain.SubscriptionStatus(status)
	s.NextPaymentDate, s.CreatedAt = domain.DateOnly(next.T), created.T
	s.CategoryIDs, s.OwnerShareBP, s.Members = splitIDs(cats), int(share), []domain.Member{}
	return &s, nil
}

// loadMembers dokleja uczestników do wczytanych subskrypcji (jedno zapytanie
// na paczkę subskrypcji zamiast osobnego dla każdej).
func (r *SubscriptionRepository) loadMembers(ctx context.Context, subs []*domain.Subscription) error {
	byID := map[string]*domain.Subscription{}
	for _, s := range subs {
		byID[s.ID] = s
	}
	const chunk = 400
	for start := 0; start < len(subs); start += chunk {
		end := min(start+chunk, len(subs))
		args := make([]any, 0, end-start)
		for _, s := range subs[start:end] {
			args = append(args, s.ID)
		}
		rows, err := r.d.query(ctx, r.d.sql, `SELECT m.subscription_id, m.user_id, u.email, m.share_bp, m.status, m.can_edit,
			m.invited_at, m.responded_at, COALESCE(`+r.catAgg("m.subscription_id", "m.user_id")+`, '')
			FROM subscription_members m JOIN users u ON u.id = m.user_id
			WHERE m.subscription_id IN (`+placeholders(len(args))+`) ORDER BY m.invited_at, u.email`, args...)
		if err != nil {
			return err
		}
		for rows.Next() {
			var (
				subID, status, cats string
				m                   domain.Member
				share               int64
				canEdit             boolVal
				invited, responded  timeVal
			)
			if err := rows.Scan(&subID, &m.UserID, &m.Email, &share, &status, &canEdit, &invited, &responded, &cats); err != nil {
				rows.Close()
				return err
			}
			m.ShareBP, m.Status, m.CanEdit = int(share), domain.MemberStatus(status), bool(canEdit)
			m.InvitedAt, m.RespondedAt, m.CategoryIDs = invited.T, responded.ptr(), splitIDs(cats)
			if s := byID[subID]; s != nil {
				s.Members = append(s.Members, m)
			}
		}
		if err := rows.Close(); err != nil {
			return err
		}
	}
	return nil
}

func (r *SubscriptionRepository) list(ctx context.Context, where string, args ...any) ([]*domain.Subscription, error) {
	rows, err := r.d.query(ctx, r.d.sql, r.selectSQL()+" WHERE "+where+subOrder, args...)
	if err != nil {
		return nil, err
	}
	var out []*domain.Subscription
	for rows.Next() {
		s, err := scanSub(rows)
		if err != nil {
			rows.Close()
			return nil, err
		}
		out = append(out, s)
	}
	if err := rows.Close(); err != nil {
		return nil, err
	}
	return out, r.loadMembers(ctx, out)
}

func (r *SubscriptionRepository) saveCats(ctx context.Context, tx *sql.Tx, subID, userID string, cats []string) error {
	for i, c := range cats {
		if _, err := r.d.exec(ctx, tx, `INSERT INTO subscription_categories (subscription_id, user_id, category_id, position)
			VALUES (?,?,?,?) ON CONFLICT DO NOTHING`, subID, userID, c, i); err != nil {
			return err
		}
	}
	return nil
}

// saveParts nadpisuje uczestników i kategorie subskrypcji w ramach transakcji.
func (r *SubscriptionRepository) saveParts(ctx context.Context, tx *sql.Tx, s *domain.Subscription) error {
	for _, q := range []string{"DELETE FROM subscription_categories WHERE subscription_id = ?",
		"DELETE FROM subscription_members WHERE subscription_id = ?"} {
		if _, err := r.d.exec(ctx, tx, q, s.ID); err != nil {
			return err
		}
	}
	if err := r.saveCats(ctx, tx, s.ID, s.UserID, s.CategoryIDs); err != nil {
		return err
	}
	for _, m := range s.Members {
		if _, err := r.d.exec(ctx, tx, `INSERT INTO subscription_members (subscription_id, user_id, share_bp, status, can_edit,
			invited_at, responded_at) VALUES (?,?,?,?,?,?,?)`, s.ID, m.UserID, m.ShareBP, string(m.Status), r.d.bool(m.CanEdit),
			r.d.ts(m.InvitedAt), r.d.nts(m.RespondedAt)); err != nil {
			return err
		}
		if err := r.saveCats(ctx, tx, s.ID, m.UserID, m.CategoryIDs); err != nil {
			return err
		}
	}
	return nil
}

func (r *SubscriptionRepository) Add(ctx context.Context, s *domain.Subscription) error {
	return r.d.inTx(ctx, func(tx *sql.Tx) error {
		if _, err := r.d.exec(ctx, tx, `INSERT INTO subscriptions (id, user_id, name, price_minor, currency, cycle,
			next_payment_date, status, notes, url, created_at, type_id, owner_share_bp) VALUES (?,?,?,?,?,?,?,?,?,?,?,?,?)`,
			s.ID, s.UserID, s.Name, s.Price.Minor, string(s.Price.Currency), string(s.Cycle),
			r.d.date(s.NextPaymentDate), string(s.Status), s.Notes, s.URL, r.d.ts(s.CreatedAt),
			nullString(s.TypeID), s.OwnerShareBP); err != nil {
			return err
		}
		return r.saveParts(ctx, tx, s)
	})
}

func (r *SubscriptionRepository) GetByID(ctx context.Context, id string) (*domain.Subscription, error) {
	s, err := scanSub(r.d.queryRow(ctx, r.d.sql, r.selectSQL()+" WHERE s.id = ?", id))
	if err != nil {
		return nil, err
	}
	return s, r.loadMembers(ctx, []*domain.Subscription{s})
}

func (r *SubscriptionRepository) ListByUser(ctx context.Context, userID string) ([]*domain.Subscription, error) {
	return r.list(ctx, `s.user_id = ? OR EXISTS (SELECT 1 FROM subscription_members m
		WHERE m.subscription_id = s.id AND m.user_id = ?)`, userID, userID)
}

func (r *SubscriptionRepository) ListActive(ctx context.Context) ([]*domain.Subscription, error) {
	return r.list(ctx, "s.status = ?", string(domain.StatusActive))
}

func (r *SubscriptionRepository) ListDue(ctx context.Context, day time.Time) ([]*domain.Subscription, error) {
	return r.list(ctx, "s.status = ? AND s.next_payment_date <= ?", string(domain.StatusActive), r.d.date(domain.DateOnly(day)))
}

func (r *SubscriptionRepository) Update(ctx context.Context, s *domain.Subscription) error {
	return r.d.inTx(ctx, func(tx *sql.Tx) error {
		if err := mustAffect(r.d.exec(ctx, tx, `UPDATE subscriptions SET name = ?, price_minor = ?, currency = ?, cycle = ?,
			next_payment_date = ?, status = ?, notes = ?, url = ?, type_id = ?, owner_share_bp = ? WHERE id = ?`,
			s.Name, s.Price.Minor, string(s.Price.Currency), string(s.Cycle), r.d.date(s.NextPaymentDate), string(s.Status),
			s.Notes, s.URL, nullString(s.TypeID), s.OwnerShareBP, s.ID)); err != nil {
			return err
		}
		return r.saveParts(ctx, tx, s)
	})
}

func (r *SubscriptionRepository) Delete(ctx context.Context, id string) error {
	return mustAffect(r.d.exec(ctx, r.d.sql, "DELETE FROM subscriptions WHERE id = ?", id))
}

func (r *SubscriptionRepository) DeleteByUser(ctx context.Context, userID string) error {
	_, err := r.d.exec(ctx, r.d.sql, "DELETE FROM subscriptions WHERE user_id = ?", userID)
	return err
}

func (r *SubscriptionRepository) CountByUser(ctx context.Context, userID string) (int, error) {
	return r.d.count(ctx, "SELECT COUNT(*) FROM subscriptions WHERE user_id = ?", userID)
}

func (r *SubscriptionRepository) Count(ctx context.Context) (int, error) {
	return r.d.count(ctx, "SELECT COUNT(*) FROM subscriptions")
}

func (r *SubscriptionRepository) CountByCategory(ctx context.Context, categoryID string) (int, error) {
	return r.d.count(ctx, "SELECT COUNT(*) FROM subscription_categories WHERE category_id = ?", categoryID)
}

// ReassignCategory - subskrypcje z kategorii from trafiają do to (jeśli już
// jej nie miały - osobno dla każdego użytkownika), a powiązania z from są
// usuwane.
func (r *SubscriptionRepository) ReassignCategory(ctx context.Context, from, to string) (int, error) {
	var n int
	err := r.d.inTx(ctx, func(tx *sql.Tx) error {
		var cnt int64
		if err := r.d.queryRow(ctx, tx, "SELECT COUNT(*) FROM subscription_categories WHERE category_id = ?", from).Scan(&cnt); err != nil {
			return err
		}
		n = int(cnt)
		if _, err := r.d.exec(ctx, tx, `INSERT INTO subscription_categories (subscription_id, user_id, category_id, position)
			SELECT subscription_id, user_id, ?, 99 FROM subscription_categories WHERE category_id = ?
			ON CONFLICT DO NOTHING`, to, from); err != nil {
			return err
		}
		_, err := r.d.exec(ctx, tx, "DELETE FROM subscription_categories WHERE category_id = ?", from)
		return err
	})
	return n, err
}
