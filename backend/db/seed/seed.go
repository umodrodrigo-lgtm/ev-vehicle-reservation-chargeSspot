// Package seed loads demo data: connector types, the vehicle catalog, stations and chargers
// (catalog.sql, SAMPLE DATA) plus demo users and their vehicles.
package seed

import (
	"context"
	_ "embed"
	"fmt"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"golang.org/x/crypto/bcrypt"
)

//go:embed catalog.sql
var catalogSQL string

// DemoUser is a seeded account. Credentials are documented in README.md (local demo only).
type DemoUser struct {
	FullName string
	Email    string
	Phone    string
	Password string
	Role     string
	// Optional default vehicle: brand / model / variant names from catalog.sql.
	Vehicle *DemoVehicle
}

type DemoVehicle struct {
	Brand, Model, Variant, Nickname, Plate string
}

var DemoUsers = []DemoUser{
	{FullName: "ChargeSpot Admin", Email: "admin@chargespot.local", Phone: "+94770000001", Password: "Admin@12345", Role: "admin"},
	{
		FullName: "Nimal Perera", Email: "nimal@example.com", Phone: "+94770000002", Password: "Demo@12345", Role: "client",
		Vehicle: &DemoVehicle{Brand: "BYD", Model: "Atto 3", Variant: "Extended Range 60.5 kWh", Nickname: "Blue Atto", Plate: "CAB-1234"},
	},
	{
		FullName: "Ayesha Fernando", Email: "ayesha@example.com", Phone: "+94770000003", Password: "Demo@12345", Role: "client",
		Vehicle: &DemoVehicle{Brand: "Nissan", Model: "Leaf", Variant: "40 kWh", Nickname: "Leafy", Plate: "KY-5678"},
	},
}

// Options choose what Run loads. Connector types and the vehicle catalog are always loaded.
type Options struct {
	SampleStations bool // the fictional stations and chargers in catalog.sql
	DemoUsers      bool // DemoUsers, with their known passwords (never in production)
}

// stationsMarker starts the stations part of catalog.sql.
const stationsMarker = "-- ---------------------------------------------------------------------------\n-- Stations"

// Run loads everything (local demo). It is idempotent.
func Run(ctx context.Context, pool *pgxpool.Pool) error {
	return RunWith(ctx, pool, Options{SampleStations: true, DemoUsers: true})
}

// RunWith applies the chosen parts inside a single transaction. It is idempotent.
func RunWith(ctx context.Context, pool *pgxpool.Pool, o Options) error {
	catalog, stations, ok := strings.Cut(strings.ReplaceAll(catalogSQL, "\r\n", "\n"), stationsMarker)
	if !ok {
		return fmt.Errorf("catalog.sql: stations section not found")
	}
	tx, err := pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx) //nolint:errcheck

	// No arguments → pgx uses the simple protocol, which allows the multi-statement script.
	if _, err := tx.Exec(ctx, catalog); err != nil {
		return fmt.Errorf("catalog.sql: %w", err)
	}
	if o.SampleStations {
		if _, err := tx.Exec(ctx, stationsMarker+stations); err != nil {
			return fmt.Errorf("catalog.sql stations: %w", err)
		}
	}
	if !o.DemoUsers {
		return tx.Commit(ctx)
	}
	for _, u := range DemoUsers {
		if err := upsertUser(ctx, tx, u); err != nil {
			return fmt.Errorf("user %s: %w", u.Email, err)
		}
	}
	return tx.Commit(ctx)
}

func upsertUser(ctx context.Context, tx pgx.Tx, u DemoUser) error {
	hash, err := bcrypt.GenerateFromPassword([]byte(u.Password), bcrypt.DefaultCost)
	if err != nil {
		return err
	}
	var userID string
	err = tx.QueryRow(ctx, `
		INSERT INTO users (full_name, email, phone, password_hash, role, phone_verified_at)
		VALUES ($1, $2, $3, $4, $5, now()) -- demo numbers count as verified
		ON CONFLICT (email) DO UPDATE SET full_name = EXCLUDED.full_name
		RETURNING id`, u.FullName, u.Email, u.Phone, string(hash), u.Role).Scan(&userID)
	if err != nil {
		return err
	}
	if u.Vehicle == nil {
		return nil
	}
	v := u.Vehicle
	_, err = tx.Exec(ctx, `
		INSERT INTO user_vehicles (user_id, variant_id, nickname, plate_no, is_default)
		SELECT $1, vv.id, $5, $6, true
		FROM vehicle_variants vv
		JOIN vehicle_models m ON m.id = vv.model_id
		JOIN vehicle_brands b ON b.id = m.brand_id
		WHERE b.name = $2 AND m.name = $3 AND vv.variant_name = $4
		  AND NOT EXISTS (SELECT 1 FROM user_vehicles x WHERE x.user_id = $1 AND x.deleted_at IS NULL)`,
		userID, v.Brand, v.Model, v.Variant, v.Nickname, v.Plate)
	return err
}

// UpsertAdmin creates an admin account, or makes an existing account with this email an
// active admin with the given name and password.
func UpsertAdmin(ctx context.Context, pool *pgxpool.Pool, name, email, password string) error {
	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		return err
	}
	_, err = pool.Exec(ctx, `
		INSERT INTO users (full_name, email, password_hash, role)
		VALUES ($1, $2, $3, 'admin')
		ON CONFLICT (email) DO UPDATE SET full_name = EXCLUDED.full_name, password_hash = EXCLUDED.password_hash,
			role = 'admin', status = 'active'`,
		name, strings.ToLower(strings.TrimSpace(email)), string(hash))
	return err
}
