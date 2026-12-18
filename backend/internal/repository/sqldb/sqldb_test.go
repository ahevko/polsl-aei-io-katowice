package sqldb

import (
	"context"
	"database/sql"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ahevko/polsl-aei-io-katowice/backend/internal/repository"
	"github.com/ahevko/polsl-aei-io-katowice/backend/internal/repository/repotest"
)

func openSQLite(t *testing.T) *DB {
	t.Helper()
	db, err := Open(context.Background(), SQLite, filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	return db
}

func TestSQLiteContract(t *testing.T) {
	repotest.Run(t, func(t *testing.T) repository.Repositories { return openSQLite(t).Repositories() })
}

func TestRebind(t *testing.T) {
	pg := &DB{dialect: Postgres}
	if got := pg.rebind("a = ? AND b IN (?,?)"); got != "a = $1 AND b IN ($2,$3)" {
		t.Fatal(got)
	}
	lite := &DB{dialect: SQLite}
	if got := lite.rebind("a = ?"); got != "a = ?" {
		t.Fatal(got)
	}
}

// TestMigrationFromPrototype2 - plik bazy z Prototypu #2 (wersja schematu 1)
// jest aktualizowany do wersji końcowej bez utraty danych.
func TestMigrationFromPrototype2(t *testing.T) {
	path := filepath.Join(t.TempDir(), "p2.db")
	raw, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	for _, stmt := range strings.Split(sqliteMigrations[0], ";") {
		if strings.TrimSpace(stmt) != "" {
			if _, err := raw.Exec(stmt); err != nil {
				t.Fatal(err)
			}
		}
	}
	for _, stmt := range []string{
		"PRAGMA user_version = 1",
		"INSERT INTO users (id, email, password_hash, base_currency, role, created_at) VALUES ('u1','a@b.pl','h','PLN','USER','2026-12-01T10:00:00Z')",
		"INSERT INTO categories (id, name) VALUES ('streaming','Streaming')",
		"INSERT INTO subscriptions (id, user_id, name, price_minor, currency, cycle, next_payment_date, status, created_at) VALUES ('s1','u1','Netflix',4900,'PLN','MONTHLY','2026-12-20','ACTIVE','2026-12-01T10:00:00Z')",
		"INSERT INTO subscription_categories VALUES ('s1','u1','streaming',0)",
		"INSERT INTO payments (id, user_id, subscription_id, subscription_name, date, amount_minor, currency, created_at) VALUES ('p1','u1','s1','Netflix','2026-11-20',4900,'PLN','2026-11-20T00:00:00Z')",
	} {
		if _, err := raw.Exec(stmt); err != nil {
			t.Fatal(stmt, err)
		}
	}
	raw.Close()

	db, err := Open(context.Background(), SQLite, path)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	r := db.Repositories()
	ctx := context.Background()
	u, err := r.Users.GetByID(ctx, "u1")
	if err != nil || u.Language != "pl" || !u.NotifyEmail || !u.NotifyEnabled {
		t.Fatalf("użytkownik po migracji: %+v %v", u, err)
	}
	s, err := r.Subscriptions.GetByID(ctx, "s1")
	if err != nil || s.Notes != "" || s.CategoryIDs[0] != "streaming" {
		t.Fatalf("subskrypcja po migracji: %+v %v", s, err)
	}
	ps, _ := r.Payments.ListByUser(ctx, "u1", repository.PaymentQuery{})
	if len(ps) != 1 || ps[0].Source != "AUTO" {
		t.Fatalf("płatności po migracji: %v", ps)
	}
	if n, err := r.Tickets.CountByStatus(ctx, ""); err != nil || n != 0 {
		t.Fatalf("tabela zgłoszeń po migracji: %d %v", n, err)
	}
}
