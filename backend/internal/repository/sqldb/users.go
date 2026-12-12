package sqldb

import (
	"context"
	"strconv"
	"strings"

	"github.com/ahevko/polsl-aei-io-katowice/backend/internal/domain"
	"github.com/ahevko/polsl-aei-io-katowice/backend/internal/repository"
)

var _ repository.UserRepository = (*UserRepository)(nil)

// UserRepository - konta użytkowników (tabela users).
type UserRepository struct{ d *DB }

const userCols = `id, email, password_hash, base_currency, role, language, created_at, last_login_at, blocked,
	budget_minor, notify_enabled, notify_email, notify_push, reminder_days`

func scanUser(row scanner) (*domain.User, error) {
	var (
		u                                  domain.User
		cur, role, days                    string
		created, lastLogin                 timeVal
		blocked, enabled, byEmail, viaPush boolVal
	)
	if err := row.Scan(&u.ID, &u.Email, &u.PasswordHash, &cur, &role, &u.Language, &created, &lastLogin, &blocked,
		&u.BudgetMinor, &enabled, &byEmail, &viaPush, &days); err != nil {
		return nil, notFound(err)
	}
	u.BaseCurrency, u.Role, u.CreatedAt, u.LastLoginAt = domain.Currency(cur), domain.Role(role), created.T, lastLogin.ptr()
	u.Blocked, u.NotifyEnabled, u.NotifyEmail, u.NotifyPush = bool(blocked), bool(enabled), bool(byEmail), bool(viaPush)
	u.ReminderDays = []int{}
	for _, p := range strings.Split(days, ",") {
		if n, err := strconv.Atoi(strings.TrimSpace(p)); err == nil {
			u.ReminderDays = append(u.ReminderDays, n)
		}
	}
	return &u, nil
}

func joinDays(days []int) string {
	parts := make([]string, len(days))
	for i, d := range days {
		parts[i] = strconv.Itoa(d)
	}
	return strings.Join(parts, ",")
}

func (r *UserRepository) args(u *domain.User) []any {
	d := r.d
	return []any{u.Email, u.PasswordHash, string(u.BaseCurrency), string(u.Role), u.Language, d.ts(u.CreatedAt),
		d.nts(u.LastLoginAt), d.bool(u.Blocked), u.BudgetMinor, d.bool(u.NotifyEnabled), d.bool(u.NotifyEmail),
		d.bool(u.NotifyPush), joinDays(u.ReminderDays)}
}

func (r *UserRepository) Add(ctx context.Context, u *domain.User) error {
	_, err := r.d.exec(ctx, r.d.sql, "INSERT INTO users ("+userCols+") VALUES (?,?,?,?,?,?,?,?,?,?,?,?,?,?)",
		append([]any{u.ID}, r.args(u)...)...)
	if isUnique(err) {
		return domain.ErrConflict
	}
	return err
}

func (r *UserRepository) GetByID(ctx context.Context, id string) (*domain.User, error) {
	return scanUser(r.d.queryRow(ctx, r.d.sql, "SELECT "+userCols+" FROM users WHERE id = ?", id))
}

func (r *UserRepository) GetByEmail(ctx context.Context, email string) (*domain.User, error) {
	return scanUser(r.d.queryRow(ctx, r.d.sql, "SELECT "+userCols+" FROM users WHERE email = ?", email))
}

func (r *UserRepository) Update(ctx context.Context, u *domain.User) error {
	err := mustAffect(r.d.exec(ctx, r.d.sql, `UPDATE users SET email = ?, password_hash = ?, base_currency = ?, role = ?,
		language = ?, created_at = ?, last_login_at = ?, blocked = ?, budget_minor = ?, notify_enabled = ?, notify_email = ?,
		notify_push = ?, reminder_days = ? WHERE id = ?`, append(r.args(u), u.ID)...))
	if isUnique(err) {
		return domain.ErrConflict
	}
	return err
}

func (r *UserRepository) Delete(ctx context.Context, id string) error {
	return mustAffect(r.d.exec(ctx, r.d.sql, "DELETE FROM users WHERE id = ?", id))
}

func (r *UserRepository) List(ctx context.Context, q repository.UserQuery) ([]*domain.User, int, error) {
	where, args := []string{"1=1"}, []any{}
	if q.Role != "" {
		where, args = append(where, "role = ?"), append(args, string(q.Role))
	}
	if q.Search != "" {
		where, args = append(where, `email LIKE ? ESCAPE '\'`), append(args, likePattern(q.Search))
	}
	cond := strings.Join(where, " AND ")
	total, err := r.d.count(ctx, "SELECT COUNT(*) FROM users WHERE "+cond, args...)
	if err != nil {
		return nil, 0, err
	}
	limit := q.Limit
	if limit <= 0 {
		limit = 50
	}
	rows, err := r.d.query(ctx, r.d.sql, "SELECT "+userCols+" FROM users WHERE "+cond+" ORDER BY created_at DESC LIMIT ? OFFSET ?",
		append(args, limit, q.Offset)...)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	var out []*domain.User
	for rows.Next() {
		u, err := scanUser(rows)
		if err != nil {
			return nil, 0, err
		}
		out = append(out, u)
	}
	return out, total, rows.Err()
}

func (r *UserRepository) Count(ctx context.Context, role domain.Role) (int, error) {
	if role == "" {
		return r.d.count(ctx, "SELECT COUNT(*) FROM users")
	}
	return r.d.count(ctx, "SELECT COUNT(*) FROM users WHERE role = ?", string(role))
}
