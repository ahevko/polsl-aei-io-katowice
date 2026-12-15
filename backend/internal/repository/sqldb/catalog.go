package sqldb

import (
	"context"
	"database/sql"

	"github.com/ahevko/polsl-aei-io-katowice/backend/internal/domain"
	"github.com/ahevko/polsl-aei-io-katowice/backend/internal/repository"
)

var (
	_ repository.PlanTypeRepository = (*PlanTypeRepository)(nil)
	_ repository.CatalogRepository  = (*CatalogRepository)(nil)
)

// --- typy subskrypcji ------------------------------------------------------------

// PlanTypeRepository - typy subskrypcji użytkowników (tabela plan_types).
type PlanTypeRepository struct{ d *DB }

const planTypeCols = "id, user_id, name, created_at"

func scanPlanType(row scanner) (*domain.PlanType, error) {
	var (
		t       domain.PlanType
		created timeVal
	)
	if err := row.Scan(&t.ID, &t.UserID, &t.Name, &created); err != nil {
		return nil, notFound(err)
	}
	t.CreatedAt = created.T
	return &t, nil
}

func (r *PlanTypeRepository) ListByUser(ctx context.Context, userID string) ([]*domain.PlanType, error) {
	rows, err := r.d.query(ctx, r.d.sql, "SELECT "+planTypeCols+" FROM plan_types WHERE user_id = ? ORDER BY name", userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []*domain.PlanType
	for rows.Next() {
		t, err := scanPlanType(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, t)
	}
	return out, rows.Err()
}

func (r *PlanTypeRepository) Get(ctx context.Context, id string) (*domain.PlanType, error) {
	return scanPlanType(r.d.queryRow(ctx, r.d.sql, "SELECT "+planTypeCols+" FROM plan_types WHERE id = ?", id))
}

func (r *PlanTypeRepository) Add(ctx context.Context, t *domain.PlanType) error {
	_, err := r.d.exec(ctx, r.d.sql, "INSERT INTO plan_types ("+planTypeCols+") VALUES (?,?,?,?)",
		t.ID, t.UserID, t.Name, r.d.ts(t.CreatedAt))
	return err
}

func (r *PlanTypeRepository) Update(ctx context.Context, t *domain.PlanType) error {
	return mustAffect(r.d.exec(ctx, r.d.sql, "UPDATE plan_types SET name = ? WHERE id = ?", t.Name, t.ID))
}

func (r *PlanTypeRepository) Delete(ctx context.Context, id string) error {
	return mustAffect(r.d.exec(ctx, r.d.sql, "DELETE FROM plan_types WHERE id = ?", id))
}

func (r *PlanTypeRepository) CountUsage(ctx context.Context, id string) (int, error) {
	return r.d.count(ctx, "SELECT COUNT(*) FROM subscriptions WHERE type_id = ?", id)
}

// --- katalog usług ---------------------------------------------------------------

// CatalogRepository - katalog usług (catalog_entries), ich plany
// (catalog_plans) i ceny w walutach (catalog_prices).
type CatalogRepository struct{ d *DB }

func (r *CatalogRepository) List(ctx context.Context, activeOnly bool) ([]*domain.CatalogEntry, error) {
	q := "SELECT id, name, website, COALESCE(category_id, ''), color, active, updated_at FROM catalog_entries"
	var args []any
	if activeOnly {
		q, args = q+" WHERE active = ?", append(args, r.d.bool(true))
	}
	rows, err := r.d.query(ctx, r.d.sql, q+" ORDER BY name", args...)
	if err != nil {
		return nil, err
	}
	var out []*domain.CatalogEntry
	byID := map[string]*domain.CatalogEntry{}
	for rows.Next() {
		var (
			e       domain.CatalogEntry
			active  boolVal
			updated timeVal
		)
		if err := rows.Scan(&e.ID, &e.Name, &e.Website, &e.CategoryID, &e.Color, &active, &updated); err != nil {
			rows.Close()
			return nil, err
		}
		e.Active, e.UpdatedAt, e.Plans = bool(active), updated.T, []domain.CatalogPlan{}
		out = append(out, &e)
		byID[e.ID] = &e
	}
	if err := rows.Close(); err != nil {
		return nil, err
	}
	if len(out) == 0 {
		return out, nil
	}
	return out, r.loadPlans(ctx, byID)
}

// loadPlans wczytuje plany i ceny wszystkich podanych usług dwoma zapytaniami.
func (r *CatalogRepository) loadPlans(ctx context.Context, byID map[string]*domain.CatalogEntry) error {
	rows, err := r.d.query(ctx, r.d.sql, "SELECT entry_id, id, name, cycle, external_ref, position FROM catalog_plans ORDER BY entry_id, position")
	if err != nil {
		return err
	}
	for rows.Next() {
		var (
			entryID, cycle string
			p              domain.CatalogPlan
			pos            int64
		)
		if err := rows.Scan(&entryID, &p.ID, &p.Name, &cycle, &p.ExternalRef, &pos); err != nil {
			rows.Close()
			return err
		}
		p.Cycle, p.Position, p.Prices = domain.BillingCycle(cycle), int(pos), []domain.CatalogPrice{}
		if e := byID[entryID]; e != nil {
			e.Plans = append(e.Plans, p)
		}
	}
	if err := rows.Close(); err != nil {
		return err
	}
	rows, err = r.d.query(ctx, r.d.sql, "SELECT entry_id, plan_id, currency, amount_minor, updated_at FROM catalog_prices ORDER BY currency")
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var (
			entryID, planID, cur string
			pr                   domain.CatalogPrice
			updated              timeVal
		)
		if err := rows.Scan(&entryID, &planID, &cur, &pr.Amount.Minor, &updated); err != nil {
			return err
		}
		pr.Amount.Currency, pr.UpdatedAt = domain.Currency(cur), updated.T
		if e := byID[entryID]; e != nil {
			for i := range e.Plans {
				if e.Plans[i].ID == planID {
					e.Plans[i].Prices = append(e.Plans[i].Prices, pr)
				}
			}
		}
	}
	return rows.Err()
}

func (r *CatalogRepository) Get(ctx context.Context, id string) (*domain.CatalogEntry, error) {
	all, err := r.List(ctx, false)
	if err != nil {
		return nil, err
	}
	for _, e := range all {
		if e.ID == id {
			return e, nil
		}
	}
	return nil, domain.ErrNotFound
}

func (r *CatalogRepository) Save(ctx context.Context, e *domain.CatalogEntry) error {
	return r.d.inTx(ctx, func(tx *sql.Tx) error {
		res, err := r.d.exec(ctx, tx, `UPDATE catalog_entries SET name = ?, website = ?, category_id = ?, color = ?, active = ?,
			updated_at = ? WHERE id = ?`, e.Name, e.Website, nullString(e.CategoryID), e.Color, r.d.bool(e.Active), r.d.ts(e.UpdatedAt), e.ID)
		if n, err := affected(res, err); err != nil {
			return err
		} else if n == 0 {
			if _, err := r.d.exec(ctx, tx, `INSERT INTO catalog_entries (id, name, website, category_id, color, active, updated_at)
				VALUES (?,?,?,?,?,?,?)`, e.ID, e.Name, e.Website, nullString(e.CategoryID), e.Color, r.d.bool(e.Active),
				r.d.ts(e.UpdatedAt)); err != nil {
				return err
			}
		}
		if _, err := r.d.exec(ctx, tx, "DELETE FROM catalog_plans WHERE entry_id = ?", e.ID); err != nil {
			return err
		}
		for _, p := range e.Plans {
			if _, err := r.d.exec(ctx, tx, `INSERT INTO catalog_plans (entry_id, id, name, cycle, external_ref, position)
				VALUES (?,?,?,?,?,?)`, e.ID, p.ID, p.Name, string(p.Cycle), p.ExternalRef, p.Position); err != nil {
				return err
			}
			for _, pr := range p.Prices {
				if _, err := r.d.exec(ctx, tx, `INSERT INTO catalog_prices (entry_id, plan_id, currency, amount_minor, updated_at)
					VALUES (?,?,?,?,?)`, e.ID, p.ID, string(pr.Amount.Currency), pr.Amount.Minor, r.d.ts(pr.UpdatedAt)); err != nil {
					return err
				}
			}
		}
		return nil
	})
}

func (r *CatalogRepository) Delete(ctx context.Context, id string) error {
	return mustAffect(r.d.exec(ctx, r.d.sql, "DELETE FROM catalog_entries WHERE id = ?", id))
}

func (r *CatalogRepository) Count(ctx context.Context) (int, error) {
	return r.d.count(ctx, "SELECT COUNT(*) FROM catalog_entries")
}
