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
		position     INTEGER NOT NULL DEFAULT 0
	);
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
		created_at        TEXT NOT NULL
	);
	CREATE INDEX idx_subscriptions_user ON subscriptions(user_id);
	CREATE INDEX idx_subscriptions_due ON subscriptions(status, next_payment_date);
	CREATE TABLE subscription_categories (
		subscription_id TEXT NOT NULL REFERENCES subscriptions(id) ON DELETE CASCADE,
		category_id     TEXT NOT NULL REFERENCES categories(id),
		position        INTEGER NOT NULL,
		PRIMARY KEY (subscription_id, category_id)
	);
	CREATE TABLE payments (
		id                TEXT PRIMARY KEY,
		user_id           TEXT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
		subscription_id   TEXT NOT NULL REFERENCES subscriptions(id) ON DELETE CASCADE,
		subscription_name TEXT NOT NULL,
		date              TEXT NOT NULL,
		amount_minor      INTEGER NOT NULL,
		currency          TEXT NOT NULL,
		source            TEXT NOT NULL DEFAULT 'AUTO',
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
	CREATE INDEX idx_events_at ON events(at)`,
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
