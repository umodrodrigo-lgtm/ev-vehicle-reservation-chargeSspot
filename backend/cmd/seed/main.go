// Command seed loads ChargeSpot data into the database in DATABASE_URL.
//
//	seed                      local demo: catalog, sample stations and demo users (known passwords)
//	seed -catalog-only        production: connector types and the vehicle catalog only
//	seed -catalog-only -sample-stations    ...plus the fictional sample stations
//	ADMIN_PASSWORD=... seed -admin-email you@example.com -admin-name "Your Name"
//	                          create an admin (or reset an existing account to admin with this password)
//
// The admin password is read from the ADMIN_PASSWORD environment variable so it doesn't
// appear in the process list or shell history.
package main

import (
	"context"
	"flag"
	"log/slog"
	"net/mail"
	"os"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/chargespot/backend/db/seed"
	"github.com/chargespot/backend/internal/config"
	"github.com/chargespot/backend/internal/httpx"
)

func main() {
	catalogOnly := flag.Bool("catalog-only", false, "load connector types and the vehicle catalog, without demo users")
	sampleStations := flag.Bool("sample-stations", false, "with -catalog-only: also load the fictional sample stations")
	adminEmail := flag.String("admin-email", "", "create or update this admin account (password from ADMIN_PASSWORD)")
	adminName := flag.String("admin-name", "ChargeSpot Admin", "full name for -admin-email")
	flag.Parse()

	config.LoadDotEnv()
	dsn := os.Getenv("DATABASE_URL")
	if dsn == "" {
		fail("DATABASE_URL is not set")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()

	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		fail("connect", "err", err)
	}
	defer pool.Close()

	if *adminEmail != "" {
		pw := os.Getenv("ADMIN_PASSWORD")
		if _, err := mail.ParseAddress(*adminEmail); err != nil {
			fail("-admin-email is not a valid email address")
		}
		if p := httpx.PasswordProblem(pw); p != "" {
			fail("ADMIN_PASSWORD: " + p)
		}
		if err := seed.UpsertAdmin(ctx, pool, *adminName, *adminEmail, pw); err != nil {
			fail("admin", "err", err)
		}
		slog.Info("admin account ready", "email", *adminEmail)
		return
	}

	opts := seed.Options{SampleStations: true, DemoUsers: true}
	if *catalogOnly {
		opts = seed.Options{SampleStations: *sampleStations}
	}
	if err := seed.RunWith(ctx, pool, opts); err != nil {
		fail("seed failed", "err", err)
	}

	var stations, chargers, variants, users int
	_ = pool.QueryRow(ctx, `SELECT (SELECT count(*) FROM stations), (SELECT count(*) FROM chargers),
		(SELECT count(*) FROM vehicle_variants), (SELECT count(*) FROM users)`).Scan(&stations, &chargers, &variants, &users)
	slog.Info("seed complete", "stations", stations, "chargers", chargers, "vehicle_variants", variants, "users", users)
}

func fail(msg string, args ...any) {
	slog.Error(msg, args...)
	os.Exit(1)
}
