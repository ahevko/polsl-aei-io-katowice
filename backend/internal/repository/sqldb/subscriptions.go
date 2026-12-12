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

// SubscriptionRepository - subskrypcje (tabela subscriptions) + przypisane
// kategorie (tabela łącząca subscription_categories).
type SubscriptionRepository struct{ d *DB }

// selectSQL - kategorie doklejamy jednym podzapytaniem, żeby nie odpytywać
// bazy osobno dla każdej subskrypcji (funkcja agregująca zależy od silnika).
func (r *SubscriptionRepository) selectSQL() string {
	agg := `(SELECT GROUP_CONCAT(category_id) FROM (SELECT category_id FROM subscription_categories sc
		WHERE sc.subscription_id = s.id ORDER BY sc.position))`
	if r.d.dialect == Postgres {
		agg = `(SELECT string_agg(category_id, ',' ORDER BY position) FROM subscription_categories sc
		WHERE sc.subscription_id = s.id)`
	}
	return `SELECT s.id, s.user_id, s.name, s.price_minor, s.currency, s.cycle, s.next_payment_date, s.status,
		s.notes, s.url, s.created_at, COALESCE(` + agg + `, '') FROM subscriptions s`
}

const subOrder = " ORDER BY s.next_payment_date, s.name"

func scanSub(row scanner) (*domain.Subscription, error) {
	var (
		s                        domain.Subscription
		cur, cycle, status, cats string
		next, created            timeVal
	)
	if err := row.Scan(&s.ID, &s.UserID, &s.Name, &s.Price.Minor, &cur, &cycle, &next, &status, &s.Notes, &s.URL, &created, &cats); err != nil {
		return nil, notFound(err)
	}
	s.Price.Currency, s.Cycle, s.Status = domain.Currency(cur), domain.BillingCycle(cycle), domain.SubscriptionStatus(status)
	s.NextPaymentDate, s.CreatedAt = domain.DateOnly(next.T), created.T
	s.CategoryIDs = []string{}
	if cats != "" {
		s.CategoryIDs = strings.Split(cats, ",")
	}
	return &s, nil
}

func (r *SubscriptionRepository) list(ctx context.Context, where string, args ...any) ([]*domain.Subscription, error) {
	rows, err := r.d.query(ctx, r.d.sql, r.selectSQL()+" WHERE "+where+subOrder, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []*domain.Subscription
	for rows.Next() {
		s, err := scanSub(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, s)
	}
	return out, rows.Err()
}

// saveCategories nadpisuje kategorie subskrypcji w ramach transakcji.
func (r *SubscriptionRepository) saveCategories(ctx context.Context, tx *sql.Tx, s *domain.Subscription) error {
	if _, err := r.d.exec(ctx, tx, "DELETE FROM subscription_categories WHERE subscription_id = ?", s.ID); err != nil {
		return err
	}
	for i, c := range s.CategoryIDs {
		if _, err := r.d.exec(ctx, tx, `INSERT INTO subscription_categories (subscription_id, category_id, position)
			VALUES (?,?,?) ON CONFLICT DO NOTHING`, s.ID, c, i); err != nil {
			return err
		}
	}
	return nil
}

func (r *SubscriptionRepository) Add(ctx context.Context, s *domain.Subscription) error {
	return r.d.inTx(ctx, func(tx *sql.Tx) error {
		if _, err := r.d.exec(ctx, tx, `INSERT INTO subscriptions (id, user_id, name, price_minor, currency, cycle,
			next_payment_date, status, notes, url, created_at) VALUES (?,?,?,?,?,?,?,?,?,?,?)`,
			s.ID, s.UserID, s.Name, s.Price.Minor, string(s.Price.Currency), string(s.Cycle),
			r.d.date(s.NextPaymentDate), string(s.Status), s.Notes, s.URL, r.d.ts(s.CreatedAt)); err != nil {
			return err
		}
		return r.saveCategories(ctx, tx, s)
	})
}

func (r *SubscriptionRepository) GetByID(ctx context.Context, id string) (*domain.Subscription, error) {
	return scanSub(r.d.queryRow(ctx, r.d.sql, r.selectSQL()+" WHERE s.id = ?", id))
}

func (r *SubscriptionRepository) ListByUser(ctx context.Context, userID string) ([]*domain.Subscription, error) {
	return r.list(ctx, "s.user_id = ?", userID)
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
			next_payment_date = ?, status = ?, notes = ?, url = ? WHERE id = ?`, s.Name, s.Price.Minor, string(s.Price.Currency),
			string(s.Cycle), r.d.date(s.NextPaymentDate), string(s.Status), s.Notes, s.URL, s.ID)); err != nil {
			return err
		}
		return r.saveCategories(ctx, tx, s)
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
// jej nie miały), a powiązania z from są usuwane.
func (r *SubscriptionRepository) ReassignCategory(ctx context.Context, from, to string) (int, error) {
	var n int
	err := r.d.inTx(ctx, func(tx *sql.Tx) error {
		var cnt int64
		if err := r.d.queryRow(ctx, tx, "SELECT COUNT(*) FROM subscription_categories WHERE category_id = ?", from).Scan(&cnt); err != nil {
			return err
		}
		n = int(cnt)
		if _, err := r.d.exec(ctx, tx, `INSERT INTO subscription_categories (subscription_id, category_id, position)
			SELECT subscription_id, ?, 99 FROM subscription_categories WHERE category_id = ?
			ON CONFLICT DO NOTHING`, to, from); err != nil {
			return err
		}
		_, err := r.d.exec(ctx, tx, "DELETE FROM subscription_categories WHERE category_id = ?", from)
		return err
	})
	return n, err
}
