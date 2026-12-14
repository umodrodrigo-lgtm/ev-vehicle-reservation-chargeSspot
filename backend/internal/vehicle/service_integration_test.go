package vehicle_test

import (
	"context"
	"errors"
	"testing"

	"github.com/google/uuid"

	"github.com/chargespot/backend/internal/httpx"
	"github.com/chargespot/backend/internal/testutil"
	"github.com/chargespot/backend/internal/vehicle"
)

func errCode(err error) string {
	var e *httpx.Error
	if errors.As(err, &e) {
		return e.Code
	}
	return ""
}

func strp(s string) *string { return &s }

func TestCatalogDrillDown(t *testing.T) {
	store := testutil.Store(t)
	svc := vehicle.NewService(store)
	ctx := context.Background()

	brands, err := svc.ListBrands(ctx)
	if err != nil || len(brands) < 6 {
		t.Fatalf("brands: %v %d", err, len(brands))
	}
	var byd vehicle.Brand
	for _, b := range brands {
		if b.Name == "BYD" {
			byd = b
		}
	}
	models, err := svc.ListModels(ctx, byd.ID)
	if err != nil || len(models) != 3 {
		t.Fatalf("BYD models: %v %d", err, len(models))
	}
	variants, err := svc.ListVariants(ctx, models[0].ID)
	if err != nil || len(variants) == 0 || len(variants[0].Connectors) == 0 {
		t.Fatalf("variants: %v %+v", err, variants)
	}
	if _, err := svc.ListModels(ctx, uuid.New()); errCode(err) != "not_found" {
		t.Fatalf("unknown brand: %v", err)
	}
}

func TestMyVehiclesLifecycle(t *testing.T) {
	store := testutil.Store(t)
	svc := vehicle.NewService(store)
	ctx := context.Background()
	u := testutil.NewUser(t, store)
	other := testutil.NewUser(t, store)
	atto := testutil.VariantID(t, store, "BYD", "Atto 3", "Extended Range 60.5 kWh")
	leaf := testutil.VariantID(t, store, "Nissan", "Leaf", "40 kWh")

	first, err := svc.Add(ctx, u.ID, vehicle.AddInput{VariantID: atto, PlateNo: strp(" cab 1234 ")})
	if err != nil {
		t.Fatal(err)
	}
	if !first.IsDefault || *first.PlateNo != "CAB 1234" || first.Variant.UsableBatteryKWh != 60.48 {
		t.Fatalf("first vehicle should be default with normalised plate and auto-filled specs: %+v", first)
	}
	if _, err := svc.Add(ctx, u.ID, vehicle.AddInput{VariantID: leaf, PlateNo: strp("CAB 1234")}); errCode(err) != "plate_taken" {
		t.Fatalf("duplicate plate: %v", err)
	}
	if _, err := svc.Add(ctx, u.ID, vehicle.AddInput{VariantID: uuid.New()}); errCode(err) != "validation_error" {
		t.Fatalf("unknown variant: %v", err)
	}
	if _, err := svc.Add(ctx, u.ID, vehicle.AddInput{VariantID: leaf, PlateNo: strp("<script>")}); errCode(err) != "validation_error" {
		t.Fatalf("bad plate: %v", err)
	}

	second, err := svc.Add(ctx, u.ID, vehicle.AddInput{VariantID: leaf, Nickname: strp("Leafy"), IsDefault: true})
	if err != nil {
		t.Fatal(err)
	}
	list, _ := svc.ListMine(ctx, u.ID)
	if len(list) != 2 || list[0].ID != second.ID || !list[0].IsDefault || list[1].IsDefault {
		t.Fatalf("new default should be first and the only default: %+v", list)
	}

	// Another user cannot see or change it.
	if _, err := svc.GetMine(ctx, other.ID, second.ID); errCode(err) != "not_found" {
		t.Fatalf("other user's vehicle visible: %v", err)
	}
	if err := svc.Delete(ctx, other.ID, second.ID); errCode(err) != "not_found" {
		t.Fatalf("other user deleted vehicle: %v", err)
	}

	upd, err := svc.Update(ctx, u.ID, second.ID, vehicle.UpdateInput{PlateNo: strp("KY-5678")})
	if err != nil || *upd.PlateNo != "KY-5678" || *upd.Nickname != "Leafy" {
		t.Fatalf("update should change plate and keep nickname: %+v %v", upd, err)
	}

	// Deleting the default promotes the remaining vehicle.
	if err := svc.Delete(ctx, u.ID, second.ID); err != nil {
		t.Fatal(err)
	}
	list, _ = svc.ListMine(ctx, u.ID)
	if len(list) != 1 || list[0].ID != first.ID || !list[0].IsDefault {
		t.Fatalf("remaining vehicle should become default: %+v", list)
	}

	// Plate is free again after soft delete.
	if _, err := svc.Add(ctx, u.ID, vehicle.AddInput{VariantID: leaf, PlateNo: strp("KY-5678")}); err != nil {
		t.Fatalf("plate of a deleted vehicle should be reusable: %v", err)
	}
}

func TestVehicleWithActiveBookingCannotBeDeleted(t *testing.T) {
	store := testutil.Store(t)
	svc := vehicle.NewService(store)
	ctx := context.Background()
	u := testutil.NewUser(t, store)
	v, err := svc.Add(ctx, u.ID, vehicle.AddInput{VariantID: testutil.VariantID(t, store, "BYD", "Dolphin", "Standard 44.9 kWh")})
	if err != nil {
		t.Fatal(err)
	}
	_, err = store.Pool.Exec(ctx, `
		INSERT INTO reservations (code, user_id, user_vehicle_id, charger_id, connector_type_id, start_time, end_time,
		  start_soc, target_soc, estimated_kwh, effective_power_kw, status, qr_token, pin)
		SELECT 'IT-' || left(md5(random()::text), 8), $1, $2, c.id, cc.connector_type_id,
		       now() + interval '400 days', now() + interval '400 days 1 hour', 20, 80, 30, 7, 'confirmed',
		       md5(random()::text), '123456'
		FROM chargers c JOIN charger_connectors cc ON cc.charger_id = c.id LIMIT 1`, u.ID, v.ID)
	if err != nil {
		t.Fatal(err)
	}
	if err := svc.Delete(ctx, u.ID, v.ID); errCode(err) != "vehicle_in_use" {
		t.Fatalf("want vehicle_in_use, got %v", err)
	}
}

func TestVehicleRequests(t *testing.T) {
	store := testutil.Store(t)
	svc := vehicle.NewService(store)
	ctx := context.Background()
	u := testutil.NewUser(t, store)
	for i := 0; i < 5; i++ {
		if _, err := svc.CreateRequest(ctx, u.ID, vehicle.RequestInput{BrandName: "Zeekr", ModelName: "X"}); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := svc.CreateRequest(ctx, u.ID, vehicle.RequestInput{BrandName: "Zeekr", ModelName: "X"}); errCode(err) != "request_limit" {
		t.Fatalf("6th pending request: %v", err)
	}
	list, err := svc.ListRequests(ctx, u.ID)
	if err != nil || len(list) != 5 || list[0].Status != "pending" {
		t.Fatalf("list: %v %+v", err, list)
	}
}
