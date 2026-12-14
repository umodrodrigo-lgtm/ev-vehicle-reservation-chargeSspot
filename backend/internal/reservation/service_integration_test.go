package reservation_test

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/chargespot/backend/internal/db"
	"github.com/chargespot/backend/internal/httpx"
	"github.com/chargespot/backend/internal/notification"
	"github.com/chargespot/backend/internal/reservation"
	"github.com/chargespot/backend/internal/testutil"
	"github.com/chargespot/backend/internal/vehicle"
)

type sent struct {
	user uuid.UUID
	msg  notification.Message
}

type fakeNotifier struct {
	mu  sync.Mutex
	got []sent
}

func (f *fakeNotifier) Send(_ context.Context, u uuid.UUID, m notification.Message) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.got = append(f.got, sent{u, m})
}

func (f *fakeNotifier) types(u uuid.UUID) []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	var out []string
	for _, s := range f.got {
		if s.user == u {
			out = append(out, s.msg.Type)
		}
	}
	return out
}

func code(err error) string {
	var e *httpx.Error
	if errors.As(err, &e) {
		return e.Code
	}
	return ""
}

var colombo, _ = time.LoadLocation("Asia/Colombo")

type env struct {
	t     *testing.T
	store *db.Store
	svc   *reservation.Service
	note  *fakeNotifier
	veh   *vehicle.Service
	ctx   context.Context
}

func setup(t *testing.T) *env {
	store := testutil.Store(t)
	note := &fakeNotifier{}
	veh := vehicle.NewService(store)
	return &env{t: t, store: store, svc: reservation.NewService(store, veh, note, colombo), note: note, veh: veh, ctx: context.Background()}
}

// driver creates a user with a BYD Atto 3 (Type 2 + CCS2).
func (e *env) driver() (uuid.UUID, uuid.UUID) {
	e.t.Helper()
	u := testutil.NewUser(e.t, e.store)
	variant := testutil.VariantID(e.t, e.store, "BYD", "Atto 3", "Extended Range 60.5 kWh")
	car, err := e.veh.Add(e.ctx, u.ID, vehicle.AddInput{VariantID: variant})
	if err != nil {
		e.t.Fatal(err)
	}
	return u.ID, car.ID
}

// day returns local midnight `days` from today, so bookings are always in the future.
func day(days int) time.Time {
	n := time.Now().In(colombo)
	return time.Date(n.Year(), n.Month(), n.Day(), 0, 0, 0, 0, colombo).AddDate(0, 0, days)
}

func hold(charger, car uuid.UUID, start time.Time, minutes int32) reservation.HoldInput {
	return reservation.HoldInput{ChargerID: charger, UserVehicleID: car, StartSoC: 20, TargetSoC: 80, StartTime: start, DurationMinutes: minutes}
}

func TestQuote(t *testing.T) {
	e := setup(t)
	user, car := e.driver()
	ac := testutil.NewCharger(t, e.store, testutil.Hours24, 22, "AC", "TYPE2")
	q, err := e.svc.Quote(e.ctx, user, reservation.QuoteInput{ChargerID: ac, UserVehicleID: car, StartSoC: 20, TargetSoC: 80})
	if err != nil {
		t.Fatal(err)
	}
	// Charging runs at the car's AC limit, not the charger's 22 kW.
	mine, err := e.veh.GetMine(e.ctx, user, car)
	if err != nil {
		t.Fatal(err)
	}
	carAC := mine.Variant.MaxACPowerKW
	if q.Connector != "TYPE2" || q.EffectivePowerKW != min(22, carAC) || q.EstimatedKWh <= 0 || q.SuggestedMinutes%q.SlotMinutes != 0 {
		t.Fatalf("quote: %+v", q)
	}
	if _, err := e.svc.Quote(e.ctx, user, reservation.QuoteInput{ChargerID: ac, UserVehicleID: car, StartSoC: 80, TargetSoC: 50}); code(err) != "validation_error" {
		t.Fatalf("target below start: %v", err)
	}
	chademo := testutil.NewCharger(t, e.store, testutil.Hours24, 50, "DC", "CHADEMO")
	if _, err := e.svc.Quote(e.ctx, user, reservation.QuoteInput{ChargerID: chademo, UserVehicleID: car, StartSoC: 20, TargetSoC: 80}); code(err) != "incompatible_vehicle" {
		t.Fatalf("CHAdeMO-only charger for a CCS2 car: %v", err)
	}
}

func TestHoldConfirmListCancel(t *testing.T) {
	e := setup(t)
	user, car := e.driver()
	charger := testutil.NewCharger(t, e.store, testutil.Hours24, 50, "DC", "CCS2")
	start := day(3).Add(10 * time.Hour)

	v, err := e.svc.Hold(e.ctx, user, hold(charger, car, start, 60))
	if err != nil {
		t.Fatal(err)
	}
	if v.Status != "pending" || v.HoldExpiresAt == nil || v.PIN != nil || v.DurationMinutes != 60 || v.Connector.Code != "CCS2" {
		t.Fatalf("hold: %+v", v)
	}
	// Holds aren't listed until confirmed.
	if l, _ := e.svc.List(e.ctx, user, "upcoming", httpx.Page{Page: 1, PageSize: 20}); l.TotalItems != 0 {
		t.Fatalf("pending hold listed: %+v", l)
	}

	v, err = e.svc.Confirm(e.ctx, user, v.ID)
	if err != nil {
		t.Fatal(err)
	}
	if v.Status != "confirmed" || v.PIN == nil || len(*v.PIN) != 6 || !v.CanCancel || v.FreeCancelUntil == nil {
		t.Fatalf("confirmed: %+v", v)
	}
	if _, err := e.svc.Confirm(e.ctx, user, v.ID); err != nil {
		t.Fatalf("confirming twice should be harmless: %v", err)
	}
	if got := e.note.types(user); len(got) != 1 || got[0] != "booking_confirmed" {
		t.Fatalf("notifications: %v", got)
	}

	// Someone else can't see or cancel it.
	other, _ := e.driver()
	if _, err := e.svc.Get(e.ctx, other, v.ID); code(err) != "not_found" {
		t.Fatalf("other user get: %v", err)
	}
	if _, err := e.svc.Cancel(e.ctx, other, v.ID, reservation.CancelInput{}); code(err) != "not_found" {
		t.Fatalf("other user cancel: %v", err)
	}

	l, err := e.svc.List(e.ctx, user, "upcoming", httpx.Page{Page: 1, PageSize: 20})
	if err != nil || l.TotalItems != 1 || l.Data[0].ID != v.ID {
		t.Fatalf("upcoming: %+v %v", l, err)
	}

	// Three days ahead: a free cancellation, no strike.
	res, err := e.svc.Cancel(e.ctx, user, v.ID, reservation.CancelInput{})
	if err != nil || res.Late || res.Strikes != 0 || res.Booking.Status != "cancelled" || res.Booking.PIN != nil {
		t.Fatalf("cancel: %+v %v", res, err)
	}
	if _, err := e.svc.Cancel(e.ctx, user, v.ID, reservation.CancelInput{}); code(err) != "not_cancellable" {
		t.Fatalf("cancel twice: %v", err)
	}
	past, _ := e.svc.List(e.ctx, user, "past", httpx.Page{Page: 1, PageSize: 20})
	if past.TotalItems != 1 {
		t.Fatalf("past: %+v", past)
	}
	// The slot is free again.
	other, otherCar := e.driver()
	if _, err := e.svc.Hold(e.ctx, other, hold(charger, otherCar, start, 60)); err != nil {
		t.Fatalf("slot should be free after cancel: %v", err)
	}
}

func TestBufferAndAvailability(t *testing.T) {
	e := setup(t)
	a, carA := e.driver()
	b, carB := e.driver()
	charger := testutil.NewCharger(t, e.store, testutil.HoursDay, 22, "AC", "TYPE2")
	d := day(4)
	ten := d.Add(10 * time.Hour)

	if _, err := e.svc.Hold(e.ctx, a, hold(charger, carA, ten, 60)); err != nil {
		t.Fatal(err)
	}
	// Default buffer is 5 min: 11:00 is too close to A's 10:00–11:00, 11:15 is fine.
	if _, err := e.svc.Hold(e.ctx, b, hold(charger, carB, ten.Add(time.Hour), 60)); code(err) != "slot_taken" {
		t.Fatalf("11:00 inside buffer: %v", err)
	}
	if _, err := e.svc.Hold(e.ctx, b, hold(charger, carB, ten.Add(-30*time.Minute), 60)); code(err) != "slot_taken" {
		t.Fatalf("overlap: %v", err)
	}

	av, err := e.svc.Availability(e.ctx, charger, d.Format("2006-01-02"), 60)
	if err != nil {
		t.Fatal(err)
	}
	slots := map[string]reservation.Slot{}
	for _, s := range av.Slots {
		slots[s.Start.In(colombo).Format("15:04")] = s
	}
	if len(av.Slots) != 16*4 { // 06:00–22:00 in 15-minute steps
		t.Fatalf("slot count %d", len(av.Slots))
	}
	for hm, want := range map[string]string{"10:00": "booked", "11:00": "booked", "09:00": "booked", "08:45": "", "11:15": "", "21:00": "", "21:15": "closes"} {
		if got := slots[hm].Reason; got != want {
			t.Errorf("%s: reason %q, want %q", hm, got, want)
		}
	}
	if _, err := e.svc.Hold(e.ctx, b, hold(charger, carB, ten.Add(75*time.Minute), 60)); err != nil {
		t.Fatalf("11:15 should be free: %v", err)
	}
}

func TestHoldValidation(t *testing.T) {
	e := setup(t)
	user, car := e.driver()
	charger := testutil.NewCharger(t, e.store, testutil.HoursDay, 22, "AC", "TYPE2")
	d := day(2)
	cases := map[string]reservation.HoldInput{
		"misaligned start":   hold(charger, car, d.Add(10*time.Hour+7*time.Minute), 60),
		"odd duration":       hold(charger, car, d.Add(10*time.Hour), 50),
		"too long":           hold(charger, car, d.Add(10*time.Hour), 600),
		"after closing":      hold(charger, car, d.Add(21*time.Hour+30*time.Minute), 60),
		"before opening":     hold(charger, car, d.Add(5*time.Hour), 60),
		"in the past":        hold(charger, car, day(-1).Add(10*time.Hour), 60),
		"too far ahead":      hold(charger, car, day(40).Add(10*time.Hour), 60),
		"target below start": {ChargerID: charger, UserVehicleID: car, StartSoC: 50, TargetSoC: 40, StartTime: d.Add(10 * time.Hour), DurationMinutes: 60},
		"someone else's car": hold(charger, uuid.New(), d.Add(10*time.Hour), 60),
		"unknown charger":    hold(uuid.New(), car, d.Add(10*time.Hour), 60),
		"plug the car lacks": {ChargerID: charger, UserVehicleID: car, StartSoC: 20, TargetSoC: 80, Connector: "CHADEMO", StartTime: d.Add(10 * time.Hour), DurationMinutes: 60},
	}
	for name, in := range cases {
		if _, err := e.svc.Hold(e.ctx, user, in); err == nil {
			t.Errorf("%s: expected an error", name)
		} else if c := code(err); c != "validation_error" && c != "not_found" {
			t.Errorf("%s: code %q (%v)", name, c, err)
		}
	}
}

func TestOwnOverlapAndLimit(t *testing.T) {
	e := setup(t)
	user, car := e.driver()
	c1 := testutil.NewCharger(t, e.store, testutil.Hours24, 22, "AC", "TYPE2")
	c2 := testutil.NewCharger(t, e.store, testutil.Hours24, 22, "AC", "TYPE2")
	d := day(5)
	if _, err := e.svc.Hold(e.ctx, user, hold(c1, car, d.Add(9*time.Hour), 60)); err != nil {
		t.Fatal(err)
	}
	// Same time on another charger: one car can't be in two places.
	if _, err := e.svc.Hold(e.ctx, user, hold(c2, car, d.Add(9*time.Hour+30*time.Minute), 60)); code(err) != "overlapping_booking" {
		t.Fatalf("own overlap: %v", err)
	}
	for i := 1; i < reservation.MaxActivePerUser; i++ {
		if _, err := e.svc.Hold(e.ctx, user, hold(c2, car, d.Add(time.Duration(9+2*i)*time.Hour), 60)); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := e.svc.Hold(e.ctx, user, hold(c2, car, d.Add(20*time.Hour), 60)); code(err) != "booking_limit" {
		t.Fatalf("limit: %v", err)
	}
}

// Many drivers grab the same slot at once: exactly one gets it.
func TestConcurrentHoldsSameSlot(t *testing.T) {
	e := setup(t)
	charger := testutil.NewCharger(t, e.store, testutil.Hours24, 50, "DC", "CCS2")
	start := day(6).Add(14 * time.Hour)
	const n = 8
	type driver struct{ user, car uuid.UUID }
	drivers := make([]driver, n)
	for i := range drivers {
		drivers[i].user, drivers[i].car = e.driver()
	}
	var wg sync.WaitGroup
	errs := make([]error, n)
	for i, d := range drivers {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, errs[i] = e.svc.Hold(e.ctx, d.user, hold(charger, d.car, start, 45))
		}()
	}
	wg.Wait()
	ok := 0
	for _, err := range errs {
		switch {
		case err == nil:
			ok++
		case code(err) != "slot_taken":
			t.Errorf("unexpected error: %v", err)
		}
	}
	if ok != 1 {
		t.Fatalf("%d drivers got the slot, want exactly 1", ok)
	}
}

func TestExpiredHold(t *testing.T) {
	e := setup(t)
	a, carA := e.driver()
	b, carB := e.driver()
	charger := testutil.NewCharger(t, e.store, testutil.Hours24, 22, "AC", "TYPE2")
	start := day(7).Add(8 * time.Hour)
	v, err := e.svc.Hold(e.ctx, a, hold(charger, carA, start, 60))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := e.store.Pool.Exec(e.ctx, `UPDATE reservations SET hold_expires_at = now() - interval '1 minute' WHERE id = $1`, v.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := e.svc.Confirm(e.ctx, a, v.ID); code(err) != "hold_expired" {
		t.Fatalf("confirm expired: %v", err)
	}
	// The expired hold no longer blocks the slot.
	if _, err := e.svc.Hold(e.ctx, b, hold(charger, carB, start, 60)); err != nil {
		t.Fatalf("slot should be free once the hold expired: %v", err)
	}
	if _, err := e.svc.Get(e.ctx, a, v.ID); code(err) != "not_found" {
		t.Fatalf("expired hold should be gone: %v", err)
	}
}

func TestReleaseHold(t *testing.T) {
	e := setup(t)
	user, car := e.driver()
	charger := testutil.NewCharger(t, e.store, testutil.Hours24, 22, "AC", "TYPE2")
	v, err := e.svc.Hold(e.ctx, user, hold(charger, car, day(8).Add(12*time.Hour), 30))
	if err != nil {
		t.Fatal(err)
	}
	if err := e.svc.Release(e.ctx, user, v.ID); err != nil {
		t.Fatal(err)
	}
	if err := e.svc.Release(e.ctx, user, v.ID); code(err) != "not_found" {
		t.Fatalf("release twice: %v", err)
	}
}

// Cancelling inside the cutoff counts as a strike; hitting the limit pauses booking.
func TestLateCancelStrikesAndBlock(t *testing.T) {
	e := setup(t)
	user, car := e.driver()
	charger := testutil.NewCharger(t, e.store, testutil.Hours24, 22, "AC", "TYPE2")
	rules, err := e.store.GetBookingRules(e.ctx)
	if err != nil {
		t.Fatal(err)
	}
	// One strike short of the limit.
	if _, err := e.store.Pool.Exec(e.ctx, `UPDATE users SET no_show_strikes = $2 WHERE id = $1`, user, rules.MaxStrikes-1); err != nil {
		t.Fatal(err)
	}
	// Starts within the next slot, i.e. well inside the cancellation cutoff.
	slot := time.Duration(rules.SlotMinutes) * time.Minute
	n := time.Now().In(colombo)
	midnight := time.Date(n.Year(), n.Month(), n.Day(), 0, 0, 0, 0, colombo)
	start := midnight.Add((n.Sub(midnight)/slot + 1) * slot)

	v, err := e.svc.Hold(e.ctx, user, hold(charger, car, start, rules.SlotMinutes*2))
	if err != nil {
		t.Fatal(err)
	}
	if v, err = e.svc.Confirm(e.ctx, user, v.ID); err != nil {
		t.Fatal(err)
	}
	res, err := e.svc.Cancel(e.ctx, user, v.ID, reservation.CancelInput{})
	if err != nil {
		t.Fatal(err)
	}
	if !res.Late || res.BlockedUntil == nil || res.Strikes != 0 {
		t.Fatalf("late cancel at the limit should block: %+v", res)
	}
	if _, err := e.svc.Hold(e.ctx, user, hold(charger, car, day(3).Add(10*time.Hour), 60)); code(err) != "booking_blocked" {
		t.Fatalf("blocked user booking: %v", err)
	}
}

func TestRemindersSentOnce(t *testing.T) {
	e := setup(t)
	user, car := e.driver()
	charger := testutil.NewCharger(t, e.store, testutil.Hours24, 22, "AC", "TYPE2")
	v, err := e.svc.Hold(e.ctx, user, hold(charger, car, day(2).Add(10*time.Hour), 60))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := e.svc.Confirm(e.ctx, user, v.ID); err != nil {
		t.Fatal(err)
	}
	// Pretend it now starts in 30 minutes.
	if _, err := e.store.Pool.Exec(e.ctx, `UPDATE reservations SET start_time = now() + interval '30 minutes',
		end_time = now() + interval '90 minutes' WHERE id = $1`, v.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := e.svc.SendDueReminders(e.ctx); err != nil {
		t.Fatal(err)
	}
	if _, err := e.svc.SendDueReminders(e.ctx); err != nil {
		t.Fatal(err)
	}
	reminders := 0
	for _, ty := range e.note.types(user) {
		if ty == "booking_reminder" {
			reminders++
		}
	}
	if reminders != 1 {
		t.Fatalf("reminders sent: %d, want 1", reminders)
	}
}
