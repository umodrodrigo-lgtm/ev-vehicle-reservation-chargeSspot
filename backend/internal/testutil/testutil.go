// Package testutil provides helpers for integration tests that run against the
// migrated + seeded database in DATABASE_URL. Tests are skipped when it is not set.
package testutil

import (
	"context"
	"os"
	"sync"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/chargespot/backend/internal/config"
	"github.com/chargespot/backend/internal/db"
)

var (
	lockOnce sync.Once
	lockErr  error
	lockConn *pgx.Conn // kept referenced: a collected connection would close and drop the lock
)

// serialize makes integration tests from different packages take turns: `go test ./...` runs
// packages in parallel, and they share one database (e.g. booking tests add stations that the
// station-search tests would count). The first call in a test process takes a Postgres advisory
// lock on its own connection and keeps it until the process exits.
func serialize(dsn string) error {
	lockOnce.Do(func() {
		if lockConn, lockErr = pgx.Connect(context.Background(), dsn); lockErr != nil {
			return
		}
		_, lockErr = lockConn.Exec(context.Background(), `SELECT pg_advisory_lock(7303105)`) // released when the process exits
	})
	return lockErr
}

// Store connects to DATABASE_URL or skips the test.
func Store(t *testing.T) *db.Store {
	t.Helper()
	config.LoadDotEnv()
	dsn := os.Getenv("DATABASE_URL")
	if dsn == "" {
		t.Skip("DATABASE_URL not set; skipping integration test")
	}
	if err := serialize(dsn); err != nil {
		t.Fatal(err)
	}
	pool, err := pgxpool.New(context.Background(), dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	return db.NewStore(pool)
}

// NewUser creates a throwaway client user, deleted (with dependent rows) after the test.
func NewUser(t *testing.T, store *db.Store) db.User {
	t.Helper()
	ctx := context.Background()
	u, err := store.CreateUser(ctx, db.CreateUserParams{
		FullName: "Test User", Email: "it-" + uuid.NewString()[:8] + "@example.test",
		PasswordHash: "x", Role: "client",
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		ctx := context.Background()
		_, _ = store.Pool.Exec(ctx, `DELETE FROM charging_sessions WHERE reservation_id IN (SELECT id FROM reservations WHERE user_id = $1)`, u.ID)
		_, _ = store.Pool.Exec(ctx, `DELETE FROM reservations WHERE user_id = $1`, u.ID)
		_, _ = store.Pool.Exec(ctx, `DELETE FROM audit_logs WHERE actor_id = $1`, u.ID)
		_, _ = store.Pool.Exec(ctx, `DELETE FROM users WHERE id = $1`, u.ID)
	})
	return u
}

// VariantID looks up a seeded variant by brand / model / variant name.
func VariantID(t *testing.T, store *db.Store, brand, model, variant string) uuid.UUID {
	t.Helper()
	var id uuid.UUID
	err := store.Pool.QueryRow(context.Background(), `
		SELECT v.id FROM vehicle_variants v
		JOIN vehicle_models m ON m.id = v.model_id JOIN vehicle_brands b ON b.id = m.brand_id
		WHERE b.name = $1 AND m.name = $2 AND v.variant_name = $3`, brand, model, variant).Scan(&id)
	if err != nil {
		t.Skipf("seed data missing (make seed): %v", err)
	}
	return id
}

// StationID looks up a seeded station by name.
func StationID(t *testing.T, store *db.Store, name string) uuid.UUID {
	t.Helper()
	var id uuid.UUID
	if err := store.Pool.QueryRow(context.Background(), `SELECT id FROM stations WHERE name = $1`, name).Scan(&id); err != nil {
		t.Skipf("seed data missing (make seed): %v", err)
	}
	return id
}

// Hours24 and HoursDay are opening_hours documents for test stations.
const (
	Hours24  = `{"mon":[{"open":"00:00","close":"24:00"}],"tue":[{"open":"00:00","close":"24:00"}],"wed":[{"open":"00:00","close":"24:00"}],"thu":[{"open":"00:00","close":"24:00"}],"fri":[{"open":"00:00","close":"24:00"}],"sat":[{"open":"00:00","close":"24:00"}],"sun":[{"open":"00:00","close":"24:00"}]}`
	HoursDay = `{"mon":[{"open":"06:00","close":"22:00"}],"tue":[{"open":"06:00","close":"22:00"}],"wed":[{"open":"06:00","close":"22:00"}],"thu":[{"open":"06:00","close":"22:00"}],"fri":[{"open":"06:00","close":"22:00"}],"sat":[{"open":"06:00","close":"22:00"}],"sun":[{"open":"06:00","close":"22:00"}]}`
)

// NewCharger creates a throwaway station with one charger (removed with its bookings after
// the test), so booking tests never collide with demo data or with each other.
func NewCharger(t *testing.T, store *db.Store, hours string, powerKW float64, current string, connectors ...string) uuid.UUID {
	t.Helper()
	ctx := context.Background()
	var stationID, chargerID uuid.UUID
	err := store.Pool.QueryRow(ctx, `
		INSERT INTO stations (name, address, city, location, opening_hours)
		VALUES ($1, 'Test Road', 'Testville', ST_SetSRID(ST_MakePoint(79.85, 6.93), 4326)::geography, $2::jsonb)
		RETURNING id`, "IT station "+uuid.NewString()[:8], hours).Scan(&stationID)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		ctx := context.Background()
		_, _ = store.Pool.Exec(ctx, `DELETE FROM charging_sessions WHERE reservation_id IN (SELECT r.id FROM reservations r JOIN chargers c ON c.id = r.charger_id WHERE c.station_id = $1)`, stationID)
		_, _ = store.Pool.Exec(ctx, `DELETE FROM reservations WHERE charger_id IN (SELECT id FROM chargers WHERE station_id = $1)`, stationID)
		_, _ = store.Pool.Exec(ctx, `DELETE FROM stations WHERE id = $1`, stationID)
	})
	if err := store.Pool.QueryRow(ctx, `
		INSERT INTO chargers (station_id, label, power_kw, current_type) VALUES ($1, 'T-1', $2, $3) RETURNING id`,
		stationID, powerKW, current).Scan(&chargerID); err != nil {
		t.Fatal(err)
	}
	if _, err := store.Pool.Exec(ctx, `
		INSERT INTO charger_connectors (charger_id, connector_type_id)
		SELECT $1, id FROM connector_types WHERE code = ANY ($2::text[])`, chargerID, connectors); err != nil {
		t.Fatal(err)
	}
	return chargerID
}
