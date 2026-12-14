package db

// Verifies schema-level guarantees against a migrated + seeded database (DATABASE_URL).

import (
	"context"
	"os"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

func TestReservationExclusionConstraintPreventsDoubleBooking(t *testing.T) {
	dsn := os.Getenv("DATABASE_URL")
	if dsn == "" {
		t.Skip("DATABASE_URL not set; skipping integration test")
	}
	ctx := context.Background()
	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()

	tx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback(ctx) //nolint:errcheck — everything here is rolled back

	var userID, vehicleID, chargerID, connID string
	err = tx.QueryRow(ctx, `
		SELECT uv.user_id, uv.id, ch.id, cc.connector_type_id
		FROM user_vehicles uv, chargers ch JOIN charger_connectors cc ON cc.charger_id = ch.id
		WHERE uv.deleted_at IS NULL LIMIT 1`).Scan(&userID, &vehicleID, &chargerID, &connID)
	if err != nil {
		t.Skipf("needs seed data (make seed): %v", err)
	}

	start := time.Now().UTC().Add(48 * time.Hour).Truncate(time.Hour)
	insert := func(code string, s, e time.Time, status string) error {
		_, err := tx.Exec(ctx, `SAVEPOINT sp`)
		if err != nil {
			return err
		}
		_, err = tx.Exec(ctx, `
			INSERT INTO reservations (code, user_id, user_vehicle_id, charger_id, connector_type_id, start_time, end_time,
			                          start_soc, target_soc, estimated_kwh, effective_power_kw, status, qr_token, pin)
			VALUES ($1, $2, $3, $4, $5, $6, $7, 20, 80, 30, 50, $8, $1 || '-qr', '123456')`,
			code, userID, vehicleID, chargerID, connID, s, e, status)
		if err != nil {
			_, _ = tx.Exec(ctx, `ROLLBACK TO SAVEPOINT sp`)
			return err
		}
		_, _ = tx.Exec(ctx, `RELEASE SAVEPOINT sp`)
		return nil
	}

	if err := insert("T-1", start, start.Add(time.Hour), "confirmed"); err != nil {
		t.Fatalf("first booking: %v", err)
	}
	err = insert("T-2", start.Add(30*time.Minute), start.Add(90*time.Minute), "pending")
	if _, ok := ExclusionViolation(err); !ok {
		t.Fatalf("overlapping active booking must violate exclusion constraint, got %v", err)
	}
	if err := insert("T-3", start.Add(time.Hour), start.Add(2*time.Hour), "pending"); err != nil {
		t.Fatalf("back-to-back booking ([) ranges) should be allowed: %v", err)
	}
	if err := insert("T-4", start.Add(15*time.Minute), start.Add(45*time.Minute), "cancelled"); err != nil {
		t.Fatalf("cancelled bookings must not block the slot: %v", err)
	}
}

func TestStationNearbySearchUsesGeography(t *testing.T) {
	dsn := os.Getenv("DATABASE_URL")
	if dsn == "" {
		t.Skip("DATABASE_URL not set; skipping integration test")
	}
	ctx := context.Background()
	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()

	// Colombo Fort; 10 km radius should include Colombo stations but not Kandy/Galle.
	var n, far int
	err = pool.QueryRow(ctx, `
		SELECT count(*) FILTER (WHERE ST_DWithin(location, ST_SetSRID(ST_MakePoint(79.8428, 6.9344), 4326)::geography, 10000)),
		       count(*) FILTER (WHERE ST_DWithin(location, ST_SetSRID(ST_MakePoint(79.8428, 6.9344), 4326)::geography, 10000)
		                         AND city IN ('Kandy', 'Galle'))
		FROM stations`).Scan(&n, &far)
	if err != nil {
		t.Fatal(err)
	}
	if n < 5 || far != 0 {
		t.Fatalf("nearby search: got %d within 10 km (%d from Kandy/Galle)", n, far)
	}
}
