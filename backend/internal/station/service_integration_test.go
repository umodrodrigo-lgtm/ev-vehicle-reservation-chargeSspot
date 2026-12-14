package station_test

import (
	"context"
	"slices"
	"testing"
	"time"

	"github.com/chargespot/backend/internal/charger"
	"github.com/chargespot/backend/internal/httpx"
	"github.com/chargespot/backend/internal/station"
	"github.com/chargespot/backend/internal/testutil"
	"github.com/chargespot/backend/internal/vehicle"
)

func f(v float64) *float64 { return &v }

var (
	colomboLat, colomboLng = 6.9344, 79.8428
	page                   = httpx.Page{Page: 1, PageSize: 100}
	colombo                = time.FixedZone("Asia/Colombo", 5*3600+1800)
	// A Wednesday 12:00 and 23:30 in Sri Lanka.
	noon        = time.Date(2026, 12, 9, 12, 0, 0, 0, colombo).UTC()
	lateEvening = time.Date(2026, 12, 9, 23, 30, 0, 0, colombo).UTC()
)

func newSvc(t *testing.T) (*station.Service, *vehicle.Service) {
	store := testutil.Store(t)
	return station.NewService(store, charger.NewService(store)), vehicle.NewService(store)
}

func TestSearchNearbySortedByDistanceWithinRadius(t *testing.T) {
	svc, _ := newSvc(t)
	res, err := svc.Search(context.Background(), station.SearchInput{
		Lat: f(colomboLat), Lng: f(colomboLng), RadiusKM: f(10), Page: page, At: noon,
	})
	if err != nil {
		t.Fatal(err)
	}
	if res.TotalItems < 5 || int(res.TotalItems) != len(res.Data) {
		t.Fatalf("expected Colombo stations within 10 km, got %d/%d", len(res.Data), res.TotalItems)
	}
	if res.Data[0].Name != "Colombo Fort Charging Hub" || *res.Data[0].DistanceM > 50 {
		t.Fatalf("nearest should be Colombo Fort: %+v", res.Data[0])
	}
	for i := 1; i < len(res.Data); i++ {
		if *res.Data[i].DistanceM < *res.Data[i-1].DistanceM || *res.Data[i].DistanceM > 10_000 {
			t.Fatalf("not sorted / outside radius at %d", i)
		}
		if res.Data[i].City != "Colombo" {
			t.Fatalf("unexpected city %s", res.Data[i].City)
		}
	}
}

func TestSearchCompatibilityFiltersForLeaf(t *testing.T) {
	svc, vehicles := newSvc(t)
	ctx := context.Background()
	store := testutil.Store(t)
	leaf, err := vehicles.GetVariant(ctx, testutil.VariantID(t, store, "Nissan", "Leaf", "40 kWh"))
	if err != nil {
		t.Fatal(err)
	}
	spec := leaf.Spec()

	// DC only: a Leaf can only use CHAdeMO DC chargers.
	res, err := svc.Search(ctx, station.SearchInput{Spec: &spec, Current: "DC", Page: page, At: noon})
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Data) == 0 {
		t.Fatal("expected CHAdeMO stations")
	}
	for _, s := range res.Data {
		if !slices.Contains(s.Connectors, "CHADEMO") {
			t.Errorf("%s has no CHAdeMO: %v", s.Name, s.Connectors)
		}
		if s.ChargersCompatible == nil || *s.ChargersCompatible == 0 {
			t.Errorf("%s: compatible count missing", s.Name)
		}
	}
	// Battaramulla's only DC charger is CCS2-only, so it must not match DC for a Leaf.
	for _, s := range res.Data {
		if s.Name == "Battaramulla Office Park Chargers" {
			t.Error("CCS2-only DC station matched for a CHAdeMO car")
		}
	}

	// A connector the Leaf doesn't have yields nothing.
	res, _ = svc.Search(ctx, station.SearchInput{Spec: &spec, Connectors: []string{"GBT"}, Page: page, At: noon})
	if res.TotalItems != 0 {
		t.Fatalf("GBT for a Leaf should match nothing, got %d", res.TotalItems)
	}
}

func TestSearchFiltersSameChargerAndAvailability(t *testing.T) {
	svc, _ := newSvc(t)
	ctx := context.Background()

	// >=100 kW CCS2 DC.
	res, err := svc.Search(ctx, station.SearchInput{Connectors: []string{"ccs2"}, Current: "DC", MinPowerKW: f(100), Page: page, At: noon})
	if err != nil {
		t.Fatal(err)
	}
	names := []string{}
	for _, s := range res.Data {
		names = append(names, s.Name)
		if s.MaxPowerKW < 100 {
			t.Errorf("%s max power %v", s.Name, s.MaxPowerKW)
		}
	}
	for _, want := range []string{"Colombo Fort Charging Hub", "Rajagiriya Fast Charge", "Galle Expressway Exit Fast Charge"} {
		if !slices.Contains(names, want) {
			t.Errorf("missing %s in %v", want, names)
		}
	}

	// Nugegoda's only DC charger is offline: DC + available must exclude it.
	res, _ = svc.Search(ctx, station.SearchInput{Current: "DC", AvailableNow: true, City: "Colombo", Page: page, At: noon})
	for _, s := range res.Data {
		if s.Name == "Nugegoda Junction EV Point" {
			t.Error("Nugegoda has no available DC charger")
		}
	}
}

func TestOpenNowUsesColomboTime(t *testing.T) {
	svc, _ := newSvc(t)
	ctx := context.Background()
	all, _ := svc.Search(ctx, station.SearchInput{Page: page, At: lateEvening})
	open, err := svc.Search(ctx, station.SearchInput{OpenNow: true, Page: page, At: lateEvening})
	if err != nil {
		t.Fatal(err)
	}
	// At 23:30 only the 24h stations (5 in the seed) are open.
	if open.TotalItems != 5 || all.TotalItems <= open.TotalItems {
		t.Fatalf("open at 23:30 = %d of %d", open.TotalItems, all.TotalItems)
	}
	for _, s := range open.Data {
		if !s.IsOpenNow {
			t.Errorf("%s reported closed", s.Name)
		}
	}
	atNoon, _ := svc.Search(ctx, station.SearchInput{OpenNow: true, Page: page, At: noon})
	if atNoon.TotalItems != all.TotalItems {
		t.Fatalf("all stations should be open at noon on a weekday: %d/%d", atNoon.TotalItems, all.TotalItems)
	}
}

func TestStationDetailLiveStatusAndCompatibility(t *testing.T) {
	svc, vehicles := newSvc(t)
	ctx := context.Background()
	store := testutil.Store(t)
	id := testutil.StationID(t, store, "Bambalapitiya Mall Charging")
	atto, _ := vehicles.GetVariant(ctx, testutil.VariantID(t, store, "BYD", "Atto 3", "Extended Range 60.5 kWh"))
	spec := atto.Spec()

	d, err := svc.Get(ctx, id, nil, &spec, noon)
	if err != nil {
		t.Fatal(err)
	}
	if d.ChargersTotal != 3 || d.ChargersAvailable != 2 {
		t.Fatalf("expected 3 chargers, 2 available (AC-2 maintenance): %+v", d.Summary)
	}
	for _, c := range d.Chargers {
		if c.Compatibility == nil || !c.Compatibility.Compatible {
			t.Errorf("%s should be compatible with Atto 3 (Type 2)", c.Label)
		}
		if c.Compatibility.EffectivePowerKW != 7 {
			t.Errorf("%s effective power = %v, want 7 (car AC limit)", c.Label, c.Compatibility.EffectivePowerKW)
		}
		if c.Label == "AC-2" && c.LiveStatus != "maintenance" {
			t.Errorf("AC-2 live status = %s", c.LiveStatus)
		}
	}

	// A reservation covering "now" makes the charger reserved; a checked-in one makes it charging.
	u := testutil.NewUser(t, store)
	var uvID string
	_ = store.Pool.QueryRow(ctx, `INSERT INTO user_vehicles (user_id, variant_id, is_default) VALUES ($1, $2, true) RETURNING id`,
		u.ID, atto.ID).Scan(&uvID)
	ac1 := d.Chargers[0]
	for _, c := range d.Chargers {
		if c.Label == "AC-1" {
			ac1 = c
		}
	}
	_, err = store.Pool.Exec(ctx, `
		INSERT INTO reservations (code, user_id, user_vehicle_id, charger_id, connector_type_id, start_time, end_time,
		  start_soc, target_soc, estimated_kwh, effective_power_kw, status, qr_token, pin)
		SELECT 'IT-' || left(md5(random()::text), 8), $1, $2, $3, ct.id, $4::timestamptz - interval '10 minutes',
		       $4::timestamptz + interval '50 minutes', 20, 80, 30, 7, 'confirmed', md5(random()::text), '123456'
		FROM connector_types ct WHERE ct.code = 'TYPE2'`, u.ID, uvID, ac1.ID, noon)
	if err != nil {
		t.Fatal(err)
	}
	d, _ = svc.Get(ctx, id, nil, nil, noon)
	for _, c := range d.Chargers {
		if c.ID == ac1.ID && c.LiveStatus != "reserved" {
			t.Errorf("AC-1 should be reserved, got %s", c.LiveStatus)
		}
		if c.Compatibility != nil {
			t.Error("no compatibility expected without a vehicle")
		}
	}
	_, _ = store.Pool.Exec(ctx, `UPDATE reservations SET status = 'checked_in' WHERE user_id = $1`, u.ID)
	d, _ = svc.Get(ctx, id, nil, nil, noon)
	for _, c := range d.Chargers {
		if c.ID == ac1.ID && c.LiveStatus != "charging" {
			t.Errorf("AC-1 should be charging, got %s", c.LiveStatus)
		}
	}
	if d.ChargersAvailable != 1 {
		t.Errorf("available should drop to 1, got %d", d.ChargersAvailable)
	}
}

func TestFavorites(t *testing.T) {
	svc, _ := newSvc(t)
	ctx := context.Background()
	store := testutil.Store(t)
	u := testutil.NewUser(t, store)
	id := testutil.StationID(t, store, "Galle Fort Gate Charging")

	if err := svc.AddFavorite(ctx, u.ID, id); err != nil {
		t.Fatal(err)
	}
	if err := svc.AddFavorite(ctx, u.ID, id); err != nil {
		t.Fatalf("adding twice should be idempotent: %v", err)
	}
	res, _ := svc.Search(ctx, station.SearchInput{UserID: &u.ID, FavoritesOnly: true, Page: page, At: noon})
	if res.TotalItems != 1 || !res.Data[0].IsFavorite {
		t.Fatalf("favorites: %+v", res)
	}
	d, _ := svc.Get(ctx, id, &u.ID, nil, noon)
	if !d.IsFavorite {
		t.Fatal("detail should report favorite")
	}
	_ = svc.RemoveFavorite(ctx, u.ID, id)
	res, _ = svc.Search(ctx, station.SearchInput{UserID: &u.ID, FavoritesOnly: true, Page: page, At: noon})
	if res.TotalItems != 0 {
		t.Fatal("favorite not removed")
	}
}
