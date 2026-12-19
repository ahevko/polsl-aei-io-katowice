package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"strconv"
	"time"

	"github.com/ahevko/polsl-aei-io-katowice/backend/internal/repository"
	"github.com/ahevko/polsl-aei-io-katowice/backend/internal/repository/memory"
	"github.com/ahevko/polsl-aei-io-katowice/backend/internal/repository/sqldb"
)

// config - konfiguracja serwera. Każdą opcję można podać flagą albo zmienną
// środowiskową (wygodne w Dockerze); hasła tylko przez zmienne środowiskowe,
// żeby nie trafiały do historii poleceń.
type config struct {
	Addr           string
	DB             string // sqlite | memory
	SQLitePath     string
	StaticDir      string
	DevCORS        string
	SecureCookies  bool
	TrustProxy     bool
	WorkerInterval time.Duration
	Rates          string // nbp | simulator | off
	AdminEmail     string
	AdminPassword  string
	SeedDemo       bool
	PricingURL     string
	PricingKey     string
}

func env(key, def string) string {
	if v, ok := os.LookupEnv(key); ok && v != "" {
		return v
	}
	return def
}

func envBool(key string, def bool) bool {
	if v, err := strconv.ParseBool(os.Getenv(key)); err == nil {
		return v
	}
	return def
}

func loadConfig() config {
	var c config
	flag.StringVar(&c.Addr, "addr", env("ADDR", ":8080"), "adres nasłuchiwania HTTP (ADDR)")
	flag.StringVar(&c.DB, "db", env("DB", "sqlite"), "baza danych: sqlite albo memory (DB)")
	flag.StringVar(&c.SQLitePath, "sqlite", env("SQLITE_PATH", "data/app.db"), "plik bazy dla -db sqlite (SQLITE_PATH)")
	flag.StringVar(&c.StaticDir, "static", env("STATIC_DIR", "../frontend/dist"), "katalog zbudowanego frontendu (STATIC_DIR)")
	flag.StringVar(&c.DevCORS, "dev-cors", env("DEV_CORS", ""), "Origin dopuszczony przez CORS - tylko do pracy nad frontendem (DEV_CORS)")
	flag.BoolVar(&c.SecureCookies, "secure-cookies", envBool("SECURE_COOKIES", false), "ciasteczka tylko przez HTTPS (SECURE_COOKIES)")
	flag.BoolVar(&c.TrustProxy, "trust-proxy", envBool("TRUST_PROXY", false), "serwer za reverse proxy - ufaj X-Forwarded-For (TRUST_PROXY)")
	flag.DurationVar(&c.WorkerInterval, "worker-interval", time.Hour, "co ile uruchamiać Workera")
	flag.StringVar(&c.Rates, "rates", env("RATES_SOURCE", "nbp"), "źródło kursów walut: nbp, simulator albo off (RATES_SOURCE)")
	flag.StringVar(&c.AdminEmail, "admin-email", env("ADMIN_EMAIL", ""), "e-mail konta administratora tworzonego przy starcie (ADMIN_EMAIL); hasło: ADMIN_PASSWORD")
	flag.BoolVar(&c.SeedDemo, "seed-demo", envBool("SEED_DEMO", true), "konto demo@example.com z przykładowymi danymi (SEED_DEMO)")
	flag.StringVar(&c.PricingURL, "pricing-url", env("PRICING_API_URL", ""),
		"adres Pricing API z cenami referencyjnymi katalogu; pusty = brak (PRICING_API_URL); klucz: PRICING_API_KEY")
	flag.Parse()
	c.PricingKey = os.Getenv("PRICING_API_KEY")
	c.AdminPassword = os.Getenv("ADMIN_PASSWORD")
	return c
}

// openStorage wybiera implementację warstwy danych. Dzięki wzorcowi
// Repozytorium reszta aplikacji nie wie, która baza jest używana.
func openStorage(ctx context.Context, c config) (repository.Repositories, func(context.Context) error, error) {
	switch c.DB {
	case "sqlite":
		db, err := sqldb.Open(ctx, sqldb.SQLite, c.SQLitePath)
		if err != nil {
			return repository.Repositories{}, nil, err
		}
		return db.Repositories(), db.Ping, nil
	case "memory":
		return memory.New(), nil, nil
	}
	return repository.Repositories{}, nil, fmt.Errorf("nieznany rodzaj bazy %q (dozwolone: sqlite, memory)", c.DB)
}
