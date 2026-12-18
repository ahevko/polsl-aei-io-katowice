// Package sqldb - implementacja repozytoriów na relacyjnej bazie danych
// (database/sql) z bazą SQLite (sterownik modernc.org/sqlite, czyste Go -
// bez kompilatora C i bez osobnego serwera bazy).
//
// Różnice dialektów SQL (znaczniki parametrów, typy dat i wartości
// logicznych, agregacja tekstu) są zamknięte w typie DB - docelowo ten sam
// kod ma obsłużyć też PostgreSQL (etap 5).
package sqldb

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/ahevko/polsl-aei-io-katowice/backend/internal/domain"
	"github.com/ahevko/polsl-aei-io-katowice/backend/internal/repository"

	_ "modernc.org/sqlite" // rejestruje sterownik "sqlite"
)

// Dialect - rodzaj silnika bazy danych.
type Dialect string

const (
	Postgres Dialect = "postgres"
	SQLite   Dialect = "sqlite"
)

// DB - połączenie z bazą wraz z informacją o dialekcie SQL.
type DB struct {
	sql     *sql.DB
	dialect Dialect
}

// Open łączy się z bazą i wykonuje brakujące migracje schematu.
// dsn to ścieżka do pliku bazy.
func Open(ctx context.Context, dialect Dialect, dsn string) (*DB, error) {
	var (
		db  *sql.DB
		err error
	)
	switch dialect {
	case SQLite:
		if dir := filepath.Dir(dsn); dir != "" && dsn != ":memory:" {
			if err := os.MkdirAll(dir, 0o750); err != nil {
				return nil, err
			}
		}
		db, err = sql.Open("sqlite", dsn)
		if err != nil {
			return nil, err
		}
		// SQLite i tak zapisuje jednym wątkiem - jedno połączenie upraszcza
		// sprawę (PRAGMA działają na połączenie, Worker i API nie walczą o blokady).
		db.SetMaxOpenConns(1)
		for _, p := range []string{"PRAGMA foreign_keys = ON", "PRAGMA busy_timeout = 5000", "PRAGMA journal_mode = WAL"} {
			if _, err := db.ExecContext(ctx, p); err != nil {
				db.Close()
				return nil, err
			}
		}
	default:
		return nil, fmt.Errorf("nieznany silnik bazy %q", dialect)
	}
	pingCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	if err := db.PingContext(pingCtx); err != nil {
		db.Close()
		return nil, fmt.Errorf("brak połączenia z bazą danych (%s): %w", dialect, err)
	}
	d := &DB{sql: db, dialect: dialect}
	if err := d.migrate(ctx); err != nil {
		db.Close()
		return nil, fmt.Errorf("migracja bazy: %w", err)
	}
	return d, nil
}

// Close zamyka pulę połączeń.
func (d *DB) Close() error { return d.sql.Close() }

// Dialect zwraca rodzaj silnika.
func (d *DB) Dialect() Dialect { return d.dialect }

// Ping - sprawdzenie dostępności bazy (panel administratora, /api/health).
func (d *DB) Ping(ctx context.Context) error { return d.sql.PingContext(ctx) }

// Repositories zwraca komplet repozytoriów korzystających z tej bazy.
func (d *DB) Repositories() repository.Repositories {
	return repository.Repositories{
		Users:         &UserRepository{d},
		Subscriptions: &SubscriptionRepository{d},
		Categories:    &CategoryRepository{d},
		PlanTypes:     &PlanTypeRepository{d},
		Catalog:       &CatalogRepository{d},
		Payments:      &PaymentRepository{d},
		Notifications: &NotificationRepository{d},
		Currencies:    &CurrencyRepository{d},
		Sessions:      &SessionRepository{d},
		Tickets:       &TicketRepository{d},
		Events:        &EventRepository{d},
		Close:         d.Close,
	}
}

// --- wykonywanie zapytań --------------------------------------------------------

// queryer - wspólny interfejs *sql.DB i *sql.Tx.
type queryer interface {
	ExecContext(ctx context.Context, query string, args ...any) (sql.Result, error)
	QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error)
	QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row
}

// rebind zamienia znaczniki ? na $1, $2… wymagane przez PostgreSQL.
func (d *DB) rebind(q string) string {
	if d.dialect != Postgres {
		return q
	}
	var b strings.Builder
	n := 0
	for _, r := range q {
		if r == '?' {
			n++
			b.WriteString("$" + strconv.Itoa(n))
			continue
		}
		b.WriteRune(r)
	}
	return b.String()
}

func (d *DB) exec(ctx context.Context, q queryer, query string, args ...any) (sql.Result, error) {
	return q.ExecContext(ctx, d.rebind(query), args...)
}

func (d *DB) query(ctx context.Context, q queryer, query string, args ...any) (*sql.Rows, error) {
	return q.QueryContext(ctx, d.rebind(query), args...)
}

func (d *DB) queryRow(ctx context.Context, q queryer, query string, args ...any) *sql.Row {
	return q.QueryRowContext(ctx, d.rebind(query), args...)
}

// inTx wykonuje fn w transakcji (wycofanie przy błędzie).
func (d *DB) inTx(ctx context.Context, fn func(tx *sql.Tx) error) error {
	tx, err := d.sql.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	if err := fn(tx); err != nil {
		_ = tx.Rollback()
		return err
	}
	return tx.Commit()
}

func (d *DB) count(ctx context.Context, query string, args ...any) (int, error) {
	var n int64
	if err := d.queryRow(ctx, d.sql, query, args...).Scan(&n); err != nil {
		return 0, err
	}
	return int(n), nil
}

// --- konwersja wartości (Go -> baza) ---------------------------------------------

// sqliteTS - stała szerokość, żeby porównania tekstowe dat w SQLite działały.
const sqliteTS = "2006-01-02T15:04:05.000000Z"

func (d *DB) ts(t time.Time) any {
	if d.dialect == SQLite {
		return t.UTC().Format(sqliteTS)
	}
	return t.UTC()
}

func (d *DB) nts(t *time.Time) any {
	if t == nil || t.IsZero() {
		return nil
	}
	return d.ts(*t)
}

func (d *DB) date(t time.Time) any {
	if d.dialect == SQLite {
		return t.Format("2006-01-02")
	}
	return domain.DateOnly(t)
}

func (d *DB) bool(b bool) any {
	if d.dialect == SQLite {
		if b {
			return int64(1)
		}
		return int64(0)
	}
	return b
}

// --- konwersja wartości (baza -> Go) ---------------------------------------------

// timeVal odczytuje datę/czas zapisane jako TIMESTAMPTZ/DATE (PostgreSQL)
// albo jako tekst (SQLite).
type timeVal struct {
	T     time.Time
	Valid bool
}

var timeLayouts = []string{sqliteTS, time.RFC3339Nano, "2006-01-02 15:04:05.999999999-07:00", "2006-01-02 15:04:05", "2006-01-02"}

func (v *timeVal) Scan(src any) error {
	switch x := src.(type) {
	case nil:
		v.Valid = false
		return nil
	case time.Time:
		v.T, v.Valid = x.UTC(), true
		return nil
	case []byte:
		return v.parse(string(x))
	case string:
		return v.parse(x)
	}
	return fmt.Errorf("nieobsługiwany typ daty %T", src)
}

func (v *timeVal) parse(s string) error {
	for _, l := range timeLayouts {
		if t, err := time.Parse(l, s); err == nil {
			v.T, v.Valid = t.UTC(), true
			return nil
		}
	}
	return fmt.Errorf("niepoprawna data %q", s)
}

func (v timeVal) ptr() *time.Time {
	if !v.Valid {
		return nil
	}
	t := v.T
	return &t
}

// boolVal odczytuje BOOLEAN (PostgreSQL) albo INTEGER 0/1 (SQLite).
type boolVal bool

func (v *boolVal) Scan(src any) error {
	switch x := src.(type) {
	case bool:
		*v = boolVal(x)
	case int64:
		*v = x != 0
	case []byte:
		*v = boolVal(parseBoolText(string(x)))
	case string:
		*v = boolVal(parseBoolText(x))
	case nil:
		*v = false
	default:
		return fmt.Errorf("nieobsługiwany typ logiczny %T", src)
	}
	return nil
}

func parseBoolText(s string) bool { return s == "1" || s == "t" || s == "true" || s == "TRUE" }

// --- błędy ----------------------------------------------------------------------

// isUnique - naruszenie ograniczenia UNIQUE (SQLite: komunikat, PostgreSQL: SQLSTATE 23505).
func isUnique(err error) bool {
	if err == nil {
		return false
	}
	var pg interface{ SQLState() string }
	if errors.As(err, &pg) {
		return pg.SQLState() == "23505"
	}
	msg := err.Error()
	return strings.Contains(msg, "UNIQUE constraint failed") || strings.Contains(msg, "SQLSTATE 23505")
}

// mustAffect zamienia "0 zmienionych wierszy" na domain.ErrNotFound.
func mustAffect(res sql.Result, err error) error {
	if err != nil {
		return err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if n == 0 {
		return domain.ErrNotFound
	}
	return nil
}

func affected(res sql.Result, err error) (int, error) {
	if err != nil {
		return 0, err
	}
	n, err := res.RowsAffected()
	return int(n), err
}

func notFound(err error) error {
	if errors.Is(err, sql.ErrNoRows) {
		return domain.ErrNotFound
	}
	return err
}

func placeholders(n int) string {
	return strings.TrimSuffix(strings.Repeat("?,", n), ",")
}

// likePattern buduje wzorzec LIKE z tekstu użytkownika (bez znaków specjalnych).
func likePattern(s string) string {
	r := strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`)
	return "%" + r.Replace(strings.ToLower(s)) + "%"
}

type scanner interface{ Scan(...any) error }
