package admin

// Integration tests: need a migrated, seeded database in DATABASE_URL; skipped without it.

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"

	"github.com/chargespot/backend/internal/audit"
	"github.com/chargespot/backend/internal/db"
	"github.com/chargespot/backend/internal/testutil"
)

func deleteRouter(t *testing.T, store *db.Store, actor uuid.UUID) *gin.Engine {
	t.Helper()
	gin.SetMode(gin.TestMode)
	h := NewHandler(Deps{Store: store, Audit: audit.New(store.Queries), Loc: time.UTC,
		UserID: func(*gin.Context) uuid.UUID { return actor }})
	r := gin.New()
	r.DELETE("/users/:id", h.deleteUser)
	return r
}

func doDelete(r *gin.Engine, id uuid.UUID) (int, map[string]any) {
	w := httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodDelete, "/users/"+id.String(), nil))
	var body map[string]any
	_ = json.Unmarshal(w.Body.Bytes(), &body)
	return w.Code, body
}

func TestDeleteUserWithoutBookingsRemovesIt(t *testing.T) {
	store := testutil.Store(t)
	ctx := context.Background()
	admin, u := testutil.NewUser(t, store), testutil.NewUser(t, store)
	if _, err := store.Pool.Exec(ctx, `INSERT INTO favorites (user_id, station_id) SELECT $1, id FROM stations LIMIT 1`, u.ID); err != nil {
		t.Fatal(err)
	}

	code, body := doDelete(deleteRouter(t, store, admin.ID), u.ID)
	if code != http.StatusOK || body["mode"] != "deleted" {
		t.Fatalf("got %d %v", code, body)
	}
	if _, err := store.GetUserByID(ctx, u.ID); !db.IsNotFound(err) {
		t.Fatalf("user still exists: %v", err)
	}
	if code, _ := doDelete(deleteRouter(t, store, admin.ID), u.ID); code != http.StatusNotFound {
		t.Fatalf("second delete: %d", code)
	}
}

func TestDeleteUserWithBookingsAnonymisesIt(t *testing.T) {
	store := testutil.Store(t)
	ctx := context.Background()
	admin, u := testutil.NewUser(t, store), testutil.NewUser(t, store)
	phone := "+94775550199"
	if _, err := store.Pool.Exec(ctx, `UPDATE users SET phone = $2, phone_verified_at = now() WHERE id = $1`, u.ID, phone); err != nil {
		t.Fatal(err)
	}
	charger := testutil.NewCharger(t, store, testutil.Hours24, 22, "AC", "TYPE2")
	var vehicleID, bookingID uuid.UUID
	if err := store.Pool.QueryRow(ctx, `
		INSERT INTO user_vehicles (user_id, variant_id, nickname, plate_no, is_default)
		SELECT $1, id, 'My car', 'CAB-1234', true FROM vehicle_variants LIMIT 1 RETURNING id`, u.ID).Scan(&vehicleID); err != nil {
		t.Skipf("seed data missing: %v", err)
	}
	start := time.Now().Add(-72 * time.Hour)
	if err := store.Pool.QueryRow(ctx, `
		INSERT INTO reservations (code, user_id, user_vehicle_id, charger_id, connector_type_id, start_time, end_time,
		  start_soc, target_soc, estimated_kwh, effective_power_kw, status, qr_token, pin, completed_at)
		SELECT $1, $2, $3, $4, ct.id, $5, $6, 20, 80, 20, 22, 'completed', $7, '123456', $6
		FROM connector_types ct WHERE ct.code = 'TYPE2' RETURNING id`,
		"CS-"+uuid.NewString()[:6], u.ID, vehicleID, charger, start, start.Add(time.Hour), uuid.NewString()).Scan(&bookingID); err != nil {
		t.Fatal(err)
	}

	code, body := doDelete(deleteRouter(t, store, admin.ID), u.ID)
	if code != http.StatusOK || body["mode"] != "anonymized" || body["bookings"] != float64(1) {
		t.Fatalf("got %d %v", code, body)
	}
	got, err := store.GetUserByID(ctx, u.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.FullName != "Deleted user" || got.Email == u.Email || got.Phone != nil || got.PhoneVerifiedAt != nil ||
		got.Status != "blocked" || got.DeletedAt == nil || got.PasswordHash != "!deleted" {
		t.Fatalf("not anonymised: %+v", got)
	}
	var plate, nickname *string
	if err := store.Pool.QueryRow(ctx, `SELECT plate_no, nickname FROM user_vehicles WHERE id = $1`, vehicleID).Scan(&plate, &nickname); err != nil {
		t.Fatal(err)
	}
	if plate != nil || nickname != nil {
		t.Fatalf("car details kept: %v %v", plate, nickname)
	}
	var bookingUser uuid.UUID
	if err := store.Pool.QueryRow(ctx, `SELECT user_id FROM reservations WHERE id = $1`, bookingID).Scan(&bookingUser); err != nil || bookingUser != u.ID {
		t.Fatalf("booking lost: %v %v", bookingUser, err)
	}
	q := u.Email
	if n, err := store.CountUsers(ctx, db.CountUsersParams{Search: &q}); err != nil || n != 0 {
		t.Fatalf("still listed by old email: %d %v", n, err)
	}
	q = "deleted-" + u.ID.String()
	if n, err := store.CountUsers(ctx, db.CountUsersParams{Search: &q}); err != nil || n != 0 {
		t.Fatalf("deleted user listed: %d %v", n, err)
	}
	// The number is free for someone else.
	other := testutil.NewUser(t, store)
	if _, err := store.Pool.Exec(ctx, `UPDATE users SET phone = $2 WHERE id = $1`, other.ID, phone); err != nil {
		t.Fatalf("phone still taken: %v", err)
	}
}

func TestCannotDeleteYourself(t *testing.T) {
	store := testutil.Store(t)
	admin := testutil.NewUser(t, store)
	if code, body := doDelete(deleteRouter(t, store, admin.ID), admin.ID); code != http.StatusConflict {
		t.Fatalf("got %d %v", code, body)
	}
}
