package sqldb

import (
	"context"
	"database/sql"
	"fmt"
	"strings"
)

// Migracje schematu - kolejne wersje dopisujemy na końcu listy. Numer
// wersji zapisujemy w PRAGMA user_version. Każdą instrukcję wykonujemy
// osobno (średnik rozdziela).

// sqliteMigrations - schemat w typach SQLite (daty jako tekst ISO 8601,
// wartości logiczne jako 0/1). Wersja 1 to schemat Prototypu #2, więc pliki
// bazy z prototypu są aktualizowane, a nie zakładane od nowa.
var sqliteMigrations = []string{
	// 1: schemat Prototypu #2
	`CREATE TABLE users (
		id             TEXT PRIMARY KEY,
		email          TEXT NOT NULL UNIQUE,
		password_hash  TEXT NOT NULL,
		base_currency  TEXT NOT NULL,
		role           TEXT NOT NULL,
		language       TEXT NOT NULL DEFAULT 'pl',
		created_at     TEXT NOT NULL,
		last_login_at  TEXT,
		blocked        INTEGER NOT NULL DEFAULT 0,
		budget_minor   INTEGER NOT NULL DEFAULT 0,
		notify_enabled INTEGER NOT NULL DEFAULT 1,
		notify_email   INTEGER NOT NULL DEFAULT 1,
		notify_push    INTEGER NOT NULL DEFAULT 1,
		reminder_days  TEXT NOT NULL DEFAULT '3,1'
	);
	CREATE TABLE categories (
		id           TEXT PRIMARY KEY,
		name         TEXT NOT NULL,
		translations TEXT NOT NULL DEFAULT '{}',
		color        TEXT NOT NULL DEFAULT '',
		position     INTEGER NOT NULL DEFAULT 0,
		owner_id     TEXT REFERENCES users(id) ON DELETE CASCADE
	);
	CREATE INDEX idx_categories_owner ON categories(owner_id);
	CREATE TABLE plan_types (
		id         TEXT PRIMARY KEY,
		user_id    TEXT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
		name       TEXT NOT NULL,
		created_at TEXT NOT NULL
	);
	CREATE INDEX idx_plan_types_user ON plan_types(user_id);
	CREATE TABLE subscriptions (
		id                TEXT PRIMARY KEY,
		user_id           TEXT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
		name              TEXT NOT NULL,
		price_minor       INTEGER NOT NULL CHECK (price_minor > 0),
		currency          TEXT NOT NULL,
		cycle             TEXT NOT NULL,
		next_payment_date TEXT NOT NULL,
		status            TEXT NOT NULL,
		notes             TEXT NOT NULL DEFAULT '',
		url               TEXT NOT NULL DEFAULT '',
		created_at        TEXT NOT NULL,
		type_id           TEXT REFERENCES plan_types(id) ON DELETE SET NULL,
		owner_share_bp    INTEGER NOT NULL DEFAULT 10000
	);
	CREATE INDEX idx_subscriptions_user ON subscriptions(user_id);
	CREATE INDEX idx_subscriptions_due ON subscriptions(status, next_payment_date);
	CREATE TABLE subscription_members (
		subscription_id TEXT NOT NULL REFERENCES subscriptions(id) ON DELETE CASCADE,
		user_id         TEXT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
		share_bp        INTEGER NOT NULL CHECK (share_bp > 0 AND share_bp < 10000),
		status          TEXT NOT NULL,
		can_edit        INTEGER NOT NULL DEFAULT 0,
		invited_at      TEXT NOT NULL,
		responded_at    TEXT,
		PRIMARY KEY (subscription_id, user_id)
	);
	CREATE INDEX idx_subscription_members_user ON subscription_members(user_id);
	CREATE TABLE subscription_categories (
		subscription_id TEXT NOT NULL REFERENCES subscriptions(id) ON DELETE CASCADE,
		user_id         TEXT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
		category_id     TEXT NOT NULL REFERENCES categories(id) ON DELETE CASCADE,
		position        INTEGER NOT NULL,
		PRIMARY KEY (subscription_id, user_id, category_id)
	);
	CREATE INDEX idx_subscription_categories_category ON subscription_categories(category_id);
	CREATE TABLE payments (
		id                TEXT PRIMARY KEY,
		user_id           TEXT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
		subscription_id   TEXT NOT NULL REFERENCES subscriptions(id) ON DELETE CASCADE,
		subscription_name TEXT NOT NULL,
		date              TEXT NOT NULL,
		amount_minor      INTEGER NOT NULL,
		currency          TEXT NOT NULL,
		source            TEXT NOT NULL DEFAULT 'AUTO',
		total_minor       INTEGER NOT NULL DEFAULT 0,
		share_bp          INTEGER NOT NULL DEFAULT 10000,
		covered_minor     INTEGER NOT NULL DEFAULT 0,
		group_id          TEXT NOT NULL DEFAULT '',
		created_at        TEXT NOT NULL
	);
	CREATE INDEX idx_payments_user ON payments(user_id, date);
	CREATE INDEX idx_payments_subscription ON payments(subscription_id, date);
	CREATE TABLE notifications (
		id              TEXT PRIMARY KEY,
		user_id         TEXT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
		subscription_id TEXT REFERENCES subscriptions(id) ON DELETE CASCADE,
		kind            TEXT NOT NULL,
		channel         TEXT NOT NULL,
		payment_date    TEXT,
		days_before     INTEGER NOT NULL DEFAULT 0,
		title           TEXT NOT NULL DEFAULT '',
		body            TEXT NOT NULL DEFAULT '',
		sent_at         TEXT NOT NULL,
		read_at         TEXT,
		dedupe_key      TEXT UNIQUE
	);
	CREATE INDEX idx_notifications_user ON notifications(user_id, sent_at);
	CREATE TABLE currencies (
		code       TEXT PRIMARY KEY,
		rate_pln   REAL NOT NULL CHECK (rate_pln > 0),
		active     INTEGER NOT NULL DEFAULT 1,
		source     TEXT NOT NULL,
		updated_at TEXT NOT NULL
	);
	CREATE TABLE sessions (
		id           TEXT PRIMARY KEY,
		token_hash   TEXT NOT NULL UNIQUE,
		user_id      TEXT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
		created_at   TEXT NOT NULL,
		expires_at   TEXT NOT NULL,
		last_seen_at TEXT NOT NULL,
		user_agent   TEXT NOT NULL DEFAULT '',
		ip           TEXT NOT NULL DEFAULT ''
	);
	CREATE INDEX idx_sessions_user ON sessions(user_id);
	CREATE TABLE events (
		id      TEXT PRIMARY KEY,
		at      TEXT NOT NULL,
		level   TEXT NOT NULL,
		kind    TEXT NOT NULL,
		message TEXT NOT NULL,
		actor   TEXT NOT NULL DEFAULT ''
	);
	CREATE INDEX idx_events_at ON events(at);
	CREATE TABLE catalog_entries (
		id          TEXT PRIMARY KEY,
		name        TEXT NOT NULL,
		website     TEXT NOT NULL DEFAULT '',
		category_id TEXT REFERENCES categories(id) ON DELETE SET NULL,
		color       TEXT NOT NULL DEFAULT '',
		active      INTEGER NOT NULL DEFAULT 1,
		updated_at  TEXT NOT NULL
	);
	CREATE TABLE catalog_plans (
		entry_id     TEXT NOT NULL REFERENCES catalog_entries(id) ON DELETE CASCADE,
		id           TEXT NOT NULL,
		name         TEXT NOT NULL,
		cycle        TEXT NOT NULL,
		external_ref TEXT NOT NULL DEFAULT '',
		position     INTEGER NOT NULL DEFAULT 0,
		PRIMARY KEY (entry_id, id)
	);
	CREATE TABLE catalog_prices (
		entry_id     TEXT NOT NULL,
		plan_id      TEXT NOT NULL,
		currency     TEXT NOT NULL,
		amount_minor INTEGER NOT NULL CHECK (amount_minor > 0),
		updated_at   TEXT NOT NULL,
		PRIMARY KEY (entry_id, plan_id, currency),
		FOREIGN KEY (entry_id, plan_id) REFERENCES catalog_plans(entry_id, id) ON DELETE CASCADE
	)`,
	// 2: zgłoszenia do pomocy (wersja końcowa)
	`CREATE TABLE tickets (
		id          TEXT PRIMARY KEY,
		user_id     TEXT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
		category    TEXT NOT NULL,
		subject     TEXT NOT NULL,
		message     TEXT NOT NULL,
		status      TEXT NOT NULL,
		admin_reply TEXT NOT NULL DEFAULT '',
		replied_at  TEXT,
		created_at  TEXT NOT NULL,
		updated_at  TEXT NOT NULL
	);
	CREATE INDEX idx_tickets_status ON tickets(status, created_at)`,
}

func (d *DB) migrate(ctx context.Context) error {
	return d.migrateSQLite(ctx)
}

func runStatements(ctx context.Context, tx *sql.Tx, script string) error {
	for _, stmt := range strings.Split(script, ";") {
		if strings.TrimSpace(stmt) == "" {
			continue
		}
		if _, err := tx.ExecContext(ctx, stmt); err != nil {
			return fmt.Errorf("%w\n%s", err, strings.TrimSpace(stmt))
		}
	}
	return nil
}

func (d *DB) migrateSQLite(ctx context.Context) error {
	var version int
	if err := d.sql.QueryRowContext(ctx, "PRAGMA user_version").Scan(&version); err != nil {
		return err
	}
	for i := version; i < len(sqliteMigrations); i++ {
		err := d.inTx(ctx, func(tx *sql.Tx) error {
			if err := runStatements(ctx, tx, sqliteMigrations[i]); err != nil {
				return err
			}
			_, err := tx.ExecContext(ctx, fmt.Sprintf("PRAGMA user_version = %d", i+1))
			return err
		})
		if err != nil {
			return fmt.Errorf("wersja %d: %w", i+1, err)
		}
	}
	return nil
}
