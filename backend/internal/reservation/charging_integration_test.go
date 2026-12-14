package reservation_test

import (
	"math"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/chargespot/backend/internal/reservation"
	"github.com/chargespot/backend/internal/testutil"
)

// booked makes a confirmed booking and moves it to [now+startIn, now+endIn). Holds can't be
// made in the past, so it is booked on a far day (slot n keeps a test's bookings apart) first.
func (e *env) booked(user, car, charger uuid.UUID, n int, startIn, endIn time.Duration) reservation.View {
	e.t.Helper()
	v, err := e.svc.Hold(e.ctx, user, hold(charger, car, day(9).Add(time.Duration(2*n+6)*time.Hour), 60))
	if err != nil {
		e.t.Fatal(err)
	}
	if _, err := e.svc.Confirm(e.ctx, user, v.ID); err != nil {
		e.t.Fatal(err)
	}
	if _, err := e.store.Pool.Exec(e.ctx, `UPDATE reservations SET start_time = now() + $2::interval, end_time = now() + $3::interval,
		reminder_sent_at = now() WHERE id = $1`, v.ID, startIn.String(), endIn.String()); err != nil {
		e.t.Fatal(err)
	}
	return e.get(user, v.ID)
}

func (e *env) get(user, id uuid.UUID) reservation.View {
	e.t.Helper()
	v, err := e.svc.Get(e.ctx, user, id)
	if err != nil {
		e.t.Fatal(err)
	}
	return v
}

func TestProgressMatchesEstimate(t *testing.T) {
	for _, tc := range []struct {
		current     string
		power       float64
		start, stop int
	}{{"AC", 7, 20, 80}, {"DC", 50, 10, 95}, {"DC", 100, 85, 100}} {
		est := reservation.EstimateCharge(60, tc.power, tc.current, tc.start, tc.stop)
		soc, kwh := reservation.Progress(60, tc.power, tc.current, float64(tc.start), float64(tc.stop), est.Minutes)
		if math.Abs(soc-float64(tc.stop)) > 0.01 || math.Abs(kwh-est.EnergyKWh) > 0.1 {
			t.Fatalf("%+v: after the estimated %.1f min got %.2f%% / %.2f kWh, want %d%% / %.1f", tc, est.Minutes, soc, kwh, tc.stop, est.EnergyKWh)
		}
		half, _ := reservation.Progress(60, tc.power, tc.current, float64(tc.start), float64(tc.stop), est.Minutes/2)
		if half <= float64(tc.start) || half >= float64(tc.stop) {
			t.Fatalf("%+v: halfway soc %.2f", tc, half)
		}
		if left := reservation.MinutesToTarget(60, tc.power, tc.current, float64(tc.start), float64(tc.stop)); math.Abs(left-est.Minutes) > 0.01 {
			t.Fatalf("%+v: minutes to target %.2f, want %.2f", tc, left, est.Minutes)
		}
	}
	if soc, kwh := reservation.Progress(60, 7, "AC", 50, 80, 0); soc != 50 || kwh != 0 {
		t.Fatal("no time, no charge")
	}
}

func TestCheckInChargeAndStop(t *testing.T) {
	e := setup(t)
	a, carA := e.driver()
	b, carB := e.driver()
	charger := testutil.NewCharger(t, e.store, testutil.Hours24, 22, "AC", "TYPE2")

	va := e.booked(a, carA, charger, 0, 30*time.Minute, 90*time.Minute)
	if va.CheckInOpensAt == nil || va.QRToken == nil || va.PIN == nil {
		t.Fatalf("confirmed booking should carry its check-in window, QR token and PIN: %+v", va)
	}
	if _, err := e.svc.CheckIn(e.ctx, a, va.ID); code(err) != "too_early" {
		t.Fatalf("check-in 30 min early: %v", err)
	}
	if _, err := e.svc.CheckIn(e.ctx, b, va.ID); code(err) != "not_found" {
		t.Fatalf("someone else's booking: %v", err)
	}
	// A's slot now runs [-30m, +3m): A checks in late but inside the grace period.
	if _, err := e.store.Pool.Exec(e.ctx, `UPDATE reservations SET start_time = now() - interval '5 minutes',
		end_time = now() + interval '3 minutes' WHERE id = $1`, va.ID); err != nil {
		t.Fatal(err)
	}
	va, err := e.svc.CheckIn(e.ctx, a, va.ID)
	if err != nil {
		t.Fatal(err)
	}
	if va.Status != "checked_in" || va.Session == nil || va.Session.Status != "active" || *va.CheckinMethod != "app" {
		t.Fatalf("after check-in: %+v", va)
	}
	if _, err := e.svc.CheckIn(e.ctx, a, va.ID); code(err) != "already_checked_in" {
		t.Fatalf("check in twice: %v", err)
	}

	// B's booking starts after A's (5-minute buffer), so B's window is open while A charges.
	vb := e.booked(b, carB, charger, 1, 8*time.Minute, 68*time.Minute)
	if _, err := e.svc.CheckIn(e.ctx, b, vb.ID); code(err) != "charger_busy" {
		t.Fatalf("check in while the previous car charges: %v", err)
	}
	if _, err := e.svc.Cancel(e.ctx, a, va.ID, reservation.CancelInput{}); code(err) != "not_cancellable" {
		t.Fatalf("cancel while charging: %v", err)
	}

	va, err = e.svc.Stop(e.ctx, a, va.ID)
	if err != nil {
		t.Fatal(err)
	}
	if va.Status != "completed" || va.Session.Status != "stopped" || *va.Session.EndReason != "user_stopped" {
		t.Fatalf("after stop: %+v / %+v", va, va.Session)
	}
	if _, err := e.svc.Stop(e.ctx, a, va.ID); code(err) != "not_charging" {
		t.Fatalf("stop twice: %v", err)
	}
	if !contains(e.note.types(a), "charging_complete") {
		t.Fatalf("A should hear charging finished: %v", e.note.types(a))
	}
	if vb, err = e.svc.CheckIn(e.ctx, b, vb.ID); err != nil || vb.Status != "checked_in" {
		t.Fatalf("B checks in once the charger is free: %v", err)
	}
}

func TestSessionsFinish(t *testing.T) {
	e := setup(t)
	user, car := e.driver()
	charger := testutil.NewCharger(t, e.store, testutil.Hours24, 22, "AC", "TYPE2")

	// Target reached: pretend it has been charging for 10 hours.
	v := e.booked(user, car, charger, 0, -time.Minute, 2*time.Hour)
	if _, err := e.svc.CheckIn(e.ctx, user, v.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := e.store.Pool.Exec(e.ctx, `UPDATE charging_sessions SET started_at = now() - interval '10 hours' WHERE reservation_id = $1`, v.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := e.svc.TickSessions(e.ctx); err != nil {
		t.Fatal(err)
	}
	v = e.get(user, v.ID)
	s := v.Session
	if v.Status != "completed" || s.Status != "completed" || *s.EndReason != "target_reached" || math.Abs(s.CurrentSoC-80) > 0.01 ||
		math.Abs(s.KWhDelivered-v.EstimatedKWh) > 0.2 {
		t.Fatalf("target reached: %+v / %+v", v, s)
	}

	// Time up: the booking ended before the car got there.
	w := e.booked(user, car, charger, 1, 3*time.Hour, 4*time.Hour)
	if _, err := e.store.Pool.Exec(e.ctx, `UPDATE reservations SET start_time = now() - interval '2 minutes',
		end_time = now() + interval '1 minute' WHERE id = $1`, w.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := e.svc.CheckIn(e.ctx, user, w.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := e.store.Pool.Exec(e.ctx, `UPDATE reservations SET end_time = now() - interval '1 second' WHERE id = $1`, w.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := e.store.Pool.Exec(e.ctx, `UPDATE charging_sessions SET started_at = now() - interval '30 minutes' WHERE reservation_id = $1`, w.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := e.svc.TickSessions(e.ctx); err != nil {
		t.Fatal(err)
	}
	w = e.get(user, w.ID)
	if w.Status != "completed" || *w.Session.EndReason != "time_up" || w.Session.CurrentSoC >= 80 || w.Session.CurrentSoC <= 20 {
		t.Fatalf("time up: %+v / %+v", w, w.Session)
	}
}

func TestKioskCheckIn(t *testing.T) {
	e := setup(t)
	user, car := e.driver()
	charger := testutil.NewCharger(t, e.store, testutil.Hours24, 22, "AC", "TYPE2")
	other := testutil.NewCharger(t, e.store, testutil.Hours24, 22, "AC", "TYPE2")

	v := e.booked(user, car, charger, 0, 2*time.Minute, 30*time.Minute)
	wrong := "000000"
	if *v.PIN == wrong {
		wrong = "111111"
	}
	if _, err := e.svc.KioskCheckInPIN(e.ctx, charger, wrong); code(err) != "checkin_not_found" {
		t.Fatalf("wrong PIN: %v", err)
	}
	if _, err := e.svc.KioskCheckInPIN(e.ctx, other, *v.PIN); code(err) != "checkin_not_found" {
		t.Fatalf("right PIN, wrong charger: %v", err)
	}
	if _, err := e.svc.KioskCheckInQR(e.ctx, other, *v.QRToken); code(err) != "wrong_charger" {
		t.Fatalf("QR at the wrong charger: %v", err)
	}
	res, err := e.svc.KioskCheckInPIN(e.ctx, charger, *v.PIN)
	if err != nil {
		t.Fatal(err)
	}
	if res.Code != v.Code || res.FirstName != "Test" {
		t.Fatalf("kiosk result: %+v", res)
	}
	if *e.get(user, v.ID).CheckinMethod != "pin" {
		t.Fatal("method should be pin")
	}

	w := e.booked(user, car, other, 1, 4*time.Minute, 40*time.Minute)
	if _, err := e.svc.KioskCheckInQR(e.ctx, uuid.Nil, "nope"); code(err) != "checkin_not_found" {
		t.Fatalf("unknown QR: %v", err)
	}
	if _, err := e.svc.KioskCheckInQR(e.ctx, uuid.Nil, *w.QRToken); err != nil {
		t.Fatalf("QR scanned with a phone: %v", err)
	}
	if *e.get(user, w.ID).CheckinMethod != "qr" {
		t.Fatal("method should be qr")
	}
}

func TestNoShowAndWarning(t *testing.T) {
	e := setup(t)
	user, car := e.driver()
	charger := testutil.NewCharger(t, e.store, testutil.Hours24, 22, "AC", "TYPE2")
	rules, err := e.store.GetBookingRules(e.ctx)
	if err != nil {
		t.Fatal(err)
	}
	grace := time.Duration(rules.GraceMinutes) * time.Minute

	// Window closes in 2 minutes: one warning, sent once.
	warn := e.booked(user, car, charger, 0, -(grace - 2*time.Minute), time.Hour)
	for range 2 {
		if _, err := e.svc.SendCheckInWarnings(e.ctx); err != nil {
			t.Fatal(err)
		}
	}
	if n := count(e.note.types(user), "checkin_closing"); n != 1 {
		t.Fatalf("check-in warnings: %d, want 1", n)
	}
	if _, err := e.svc.Cancel(e.ctx, user, warn.ID, reservation.CancelInput{}); err != nil {
		t.Fatal(err)
	}

	// Window closed a minute ago: no-show, one strike.
	missed := e.booked(user, car, charger, 1, -(grace + time.Minute), 2*time.Hour)
	if _, err := e.svc.CheckIn(e.ctx, user, missed.ID); code(err) != "checkin_closed" {
		t.Fatalf("check in after the window: %v", err)
	}
	before, _ := e.store.GetUserByID(e.ctx, user)
	if _, err := e.svc.MarkNoShows(e.ctx); err != nil {
		t.Fatal(err)
	}
	after, _ := e.store.GetUserByID(e.ctx, user)
	if got := e.get(user, missed.ID).Status; got != "no_show" {
		t.Fatalf("status %s, want no_show", got)
	}
	if after.NoShowStrikes != before.NoShowStrikes+1 && after.BookingBlockedUntil == nil {
		t.Fatalf("strikes %d → %d", before.NoShowStrikes, after.NoShowStrikes)
	}
	if !contains(e.note.types(user), "no_show") {
		t.Fatal("driver should hear about the missed booking")
	}
}

func TestAdminActions(t *testing.T) {
	e := setup(t)
	user, car := e.driver()
	admin := testutil.NewUser(t, e.store)
	charger := testutil.NewCharger(t, e.store, testutil.Hours24, 22, "AC", "TYPE2")

	v := e.booked(user, car, charger, 0, 2*time.Minute, time.Hour)
	av, err := e.svc.AdminCheckIn(e.ctx, v.ID)
	if err != nil || av.Status != "checked_in" || av.User.ID != user {
		t.Fatalf("admin check-in: %v %+v", err, av)
	}
	if _, err := e.svc.AdminCancel(e.ctx, admin.ID, v.ID, "test"); code(err) != "still_charging" {
		t.Fatalf("admin cancel while charging: %v", err)
	}
	if live, err := e.svc.ActiveSessions(e.ctx); err != nil || !containsFn(live, func(l reservation.LiveSession) bool { return l.Code == v.Code }) {
		t.Fatalf("live sessions: %v", err)
	}
	if av, err = e.svc.AdminStop(e.ctx, v.ID); err != nil || *av.Session.EndReason != "admin_stopped" {
		t.Fatalf("admin stop: %v", err)
	}

	before, _ := e.store.GetUserByID(e.ctx, user)
	w := e.booked(user, car, charger, 1, 10*time.Minute, time.Hour) // inside the free-cancel cutoff
	if av, err = e.svc.AdminCancel(e.ctx, admin.ID, w.ID, "Site closed"); err != nil || av.Status != "cancelled" {
		t.Fatalf("admin cancel: %v", err)
	}
	after, _ := e.store.GetUserByID(e.ctx, user)
	if after.NoShowStrikes != before.NoShowStrikes {
		t.Fatal("an admin cancellation must not add a strike")
	}
}

func contains(list []string, s string) bool { return count(list, s) > 0 }

func count(list []string, s string) int {
	n := 0
	for _, x := range list {
		if x == s {
			n++
		}
	}
	return n
}

func containsFn[T any](list []T, f func(T) bool) bool {
	for _, x := range list {
		if f(x) {
			return true
		}
	}
	return false
}
