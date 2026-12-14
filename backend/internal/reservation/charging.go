package reservation

import (
	"context"
	"fmt"
	"math"
	"net/http"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/chargespot/backend/internal/db"
	"github.com/chargespot/backend/internal/httpx"
	"github.com/chargespot/backend/internal/notification"
	"github.com/chargespot/backend/internal/ws"
)

// Check-in and charging (Phase 6).
//
// A confirmed booking can be checked in from EarlyCheckInMinutes before its start until
// grace_minutes after it (never after the booking ends): in the app, by typing the PIN on the
// charger's screen, by scanning the booking's QR code at the charger, or by an admin. Check-in
// starts a simulated charging session that runs until the target charge is reached, the
// booking ends, or someone stops it. Bookings nobody checks in to become no-shows and count
// as a strike.

const (
	// EarlyCheckInMinutes: check-in opens this long before the start (if the charger is free).
	EarlyCheckInMinutes = 10
	// CheckInWarnMinutes: "check-in closes soon" goes out this long before the window closes.
	CheckInWarnMinutes = 5
)

var (
	ErrAlreadyCheckedIn = httpx.Conflict("already_checked_in", "This booking is already checked in.")
	ErrNotConfirmedYet  = httpx.Conflict("not_confirmed", "Confirm this booking before checking in.")
	ErrCheckInClosed    = httpx.Conflict("checkin_closed", "The check-in window for this booking has closed.")
	ErrChargerBusy      = httpx.Conflict("charger_busy", "The previous driver is still charging here. Please wait a moment and try again.")
	ErrNotCharging      = httpx.Conflict("not_charging", "This booking isn’t charging right now.")
	ErrStillCharging    = httpx.Conflict("still_charging", "This booking is charging. Stop the session instead of cancelling.")
	ErrPINNotFound      = httpx.New(http.StatusNotFound, "checkin_not_found",
		"No booking on this charger matches that PIN right now. Check the PIN and your booking time.")
	ErrQRNotFound = httpx.New(http.StatusNotFound, "checkin_not_found", "This QR code doesn’t match a booking.")
)

func errTooEarly(opens time.Time, loc *time.Location) *httpx.Error {
	return httpx.New(http.StatusConflict, "too_early",
		"Check-in opens at "+opens.In(loc).Format("3:04 pm")+".").WithDetails(map[string]any{"opens_at": opens})
}

func errNotCheckInable(status string) *httpx.Error {
	return httpx.Conflict("not_checkinable", "This booking can’t be checked in ("+strings.ReplaceAll(status, "_", " ")+").")
}

// SetHub makes the service push live updates (nil = none).
func (s *Service) SetHub(h *ws.Hub) { s.hub = h }

// SetSimSpeed speeds up simulated charging (1 = real time).
func (s *Service) SetSimSpeed(x float64) {
	if x > 0 {
		s.simSpeed = x
	}
}

// CheckInWindow returns when check-in opens and closes for a booking.
func CheckInWindow(start, end time.Time, graceMinutes int32) (opens, closes time.Time) {
	opens = start.Add(-EarlyCheckInMinutes * time.Minute)
	closes = start.Add(time.Duration(graceMinutes) * time.Minute)
	if end.Before(closes) {
		closes = end
	}
	return opens, closes
}

// ===== Live updates =====

func (s *Service) publish(userID, id uuid.UUID, status string, chargerID, stationID uuid.UUID) {
	s.hub.ToUserAndAdmins(userID, ws.Event{Type: ws.ReservationUpdated, Data: map[string]any{"id": id, "status": status}})
	s.hub.Broadcast(ws.Event{Type: ws.ChargerStatus, Data: map[string]any{"charger_id": chargerID, "station_id": stationID}})
}

// ===== Session view =====

// SessionView is a charging session with live (simulated) values.
type SessionView struct {
	ID            uuid.UUID  `json:"id"`
	ReservationID uuid.UUID  `json:"reservation_id"`
	Status        string     `json:"status"` // active | completed | stopped
	StartedAt     time.Time  `json:"started_at"`
	EndedAt       *time.Time `json:"ended_at"`
	EndReason     *string    `json:"end_reason"` // target_reached | time_up | user_stopped | admin_stopped
	PowerKW       float64    `json:"power_kw"`   // charger output for this car
	ChargingKW    float64    `json:"charging_kw"`
	KWhDelivered  float64    `json:"kwh_delivered"`
	StartSoC      int32      `json:"start_soc"`
	CurrentSoC    float64    `json:"current_soc"`
	TargetSoC     int32      `json:"target_soc"`
	// For an active session: when it is expected to stop (target reached or booking end).
	EstimatedFinishAt *time.Time `json:"estimated_finish_at"`
	EndsBy            time.Time  `json:"ends_by"`
	SimSpeed          float64    `json:"sim_speed"`
}

func round1(x float64) float64 { return math.Round(x*10) / 10 }

func (s *Service) sessionView(cs db.ChargingSession, bookingEnd, now time.Time) SessionView {
	v := SessionView{
		ID: cs.ID, ReservationID: cs.ReservationID, Status: cs.Status, StartedAt: cs.StartedAt, EndedAt: cs.EndedAt,
		EndReason: cs.EndReason, PowerKW: cs.PowerKw, KWhDelivered: round1(cs.KwhDelivered), StartSoC: cs.StartSoc,
		CurrentSoC: round1(cs.CurrentSoc), TargetSoC: cs.TargetSoc, EndsBy: bookingEnd, SimSpeed: s.simSpeed,
	}
	if cs.Status != "active" {
		return v
	}
	soc, kwh := s.live(cs, minTime(now, bookingEnd))
	v.CurrentSoC, v.KWhDelivered = round1(soc), round1(kwh)
	v.ChargingKW = round1(batteryRateKW(cs.PowerKw, cs.CurrentType, soc))
	left := MinutesToTarget(cs.UsableBatteryKwh, cs.PowerKw, cs.CurrentType, soc, float64(cs.TargetSoc)) / s.simSpeed
	finish := now.Add(time.Duration(left * float64(time.Minute))).Truncate(time.Second)
	if bookingEnd.Before(finish) {
		finish = bookingEnd
	}
	v.EstimatedFinishAt = &finish
	return v
}

// live computes the simulated charge of an active session at now.
func (s *Service) live(cs db.ChargingSession, now time.Time) (soc, kwh float64) {
	minutes := now.Sub(cs.StartedAt).Minutes() * s.simSpeed
	return Progress(cs.UsableBatteryKwh, cs.PowerKw, cs.CurrentType, float64(cs.StartSoc), float64(cs.TargetSoc), minutes)
}

// ===== Check-in =====

// CheckInResult is what a charger screen shows after a successful check-in.
type CheckInResult struct {
	Code         string    `json:"code"`
	FirstName    string    `json:"first_name"`
	ChargerLabel string    `json:"charger_label"`
	StationName  string    `json:"station_name"`
	TargetSoC    int32     `json:"target_soc"`
	EndsBy       time.Time `json:"ends_by"`
}

// checkIn checks a booking in and starts charging. allow vets who is asking.
func (s *Service) checkIn(ctx context.Context, id uuid.UUID, method string, allow func(db.GetReservationForCheckInRow) error) (db.GetReservationForCheckInRow, error) {
	now := s.now()
	var r db.GetReservationForCheckInRow
	err := s.store.ExecTx(ctx, func(q *db.Queries) error {
		var err error
		if r, err = q.GetReservationForCheckIn(ctx, id); err != nil {
			if db.IsNotFound(err) {
				return ErrNotFound
			}
			return err
		}
		if err := allow(r); err != nil {
			return err
		}
		switch r.Status {
		case "confirmed":
		case "checked_in":
			return ErrAlreadyCheckedIn
		case "pending":
			return ErrNotConfirmedYet
		default:
			return errNotCheckInable(r.Status)
		}
		rules, err := q.GetBookingRules(ctx)
		if err != nil {
			return err
		}
		opens, closes := CheckInWindow(r.StartTime, r.EndTime, rules.GraceMinutes)
		if now.Before(opens) {
			return errTooEarly(opens, s.loc)
		}
		if !now.Before(closes) {
			return ErrCheckInClosed
		}
		if r.ChargerStatus != "available" {
			return ErrChargerUnavailable
		}
		if _, err := q.LockCharger(ctx, r.ChargerID); err != nil {
			return err
		}
		if n, err := q.CountChargingOnCharger(ctx, db.CountChargingOnChargerParams{ChargerID: r.ChargerID, ExceptID: r.ID}); err != nil {
			return err
		} else if n > 0 {
			return ErrChargerBusy
		}
		if _, err := q.MarkCheckedIn(ctx, db.MarkCheckedInParams{ID: r.ID, Method: &method}); err != nil {
			return err
		}
		_, err = q.CreateChargingSession(ctx, db.CreateChargingSessionParams{
			ReservationID: r.ID, PowerKw: r.EffectivePowerKw, StartSoc: r.StartSoc, TargetSoc: r.TargetSoc,
			UsableBatteryKwh: r.UsableBatteryKwh, CurrentType: r.CurrentType,
		})
		return err
	})
	if err != nil {
		return r, err
	}
	s.publish(r.UserID, r.ID, "checked_in", r.ChargerID, r.StationID)
	s.hub.ToAdmins(ws.Event{Type: ws.AdminActivity, Data: map[string]any{"kind": "checked_in", "code": r.Code, "method": method}})
	return r, nil
}

// CheckIn checks in the user's own booking from the app.
func (s *Service) CheckIn(ctx context.Context, userID, id uuid.UUID) (View, error) {
	_, err := s.checkIn(ctx, id, "app", func(r db.GetReservationForCheckInRow) error {
		if r.UserID != userID {
			return ErrNotFound
		}
		return nil
	})
	if err != nil {
		return View{}, err
	}
	return s.Get(ctx, userID, id)
}

// KioskCheckInPIN checks in with the PIN typed on a charger's screen.
func (s *Service) KioskCheckInPIN(ctx context.Context, chargerID uuid.UUID, pin string) (CheckInResult, error) {
	pin = strings.TrimSpace(pin)
	if len(pin) != 6 || strings.Trim(pin, "0123456789") != "" {
		return CheckInResult{}, httpx.Validation(map[string]any{"pin": "Enter the 6-digit PIN from your booking."})
	}
	rules, err := s.store.GetBookingRules(ctx)
	if err != nil {
		return CheckInResult{}, err
	}
	id, err := s.store.FindCheckInByPIN(ctx, db.FindCheckInByPINParams{
		ChargerID: chargerID, Pin: pin, EarlyMinutes: EarlyCheckInMinutes, GraceMinutes: rules.GraceMinutes,
	})
	if err != nil {
		if db.IsNotFound(err) {
			return CheckInResult{}, ErrPINNotFound
		}
		return CheckInResult{}, err
	}
	return s.kioskResult(ctx, id, "pin", func(db.GetReservationForCheckInRow) error { return nil })
}

// KioskCheckInQR checks in with the token from the booking's QR code, scanned at chargerID
// (zero = scanned with a phone, so any charger of the booking).
func (s *Service) KioskCheckInQR(ctx context.Context, chargerID uuid.UUID, token string) (CheckInResult, error) {
	token = strings.TrimSpace(token)
	if token == "" || len(token) > 100 {
		return CheckInResult{}, ErrQRNotFound
	}
	id, err := s.store.FindReservationByQRToken(ctx, token)
	if err != nil {
		if db.IsNotFound(err) {
			return CheckInResult{}, ErrQRNotFound
		}
		return CheckInResult{}, err
	}
	return s.kioskResult(ctx, id, "qr", func(r db.GetReservationForCheckInRow) error {
		if chargerID != uuid.Nil && r.ChargerID != chargerID {
			return httpx.Conflict("wrong_charger", "This booking is for a different charger.")
		}
		return nil
	})
}

func (s *Service) kioskResult(ctx context.Context, id uuid.UUID, method string, allow func(db.GetReservationForCheckInRow) error) (CheckInResult, error) {
	r, err := s.checkIn(ctx, id, method, allow)
	if err != nil {
		return CheckInResult{}, err
	}
	v, err := s.Get(ctx, r.UserID, id)
	if err != nil {
		return CheckInResult{}, err
	}
	u, err := s.store.GetUserByID(ctx, r.UserID)
	if err != nil {
		return CheckInResult{}, err
	}
	return CheckInResult{Code: v.Code, FirstName: firstName(u.FullName), ChargerLabel: v.Charger.Label,
		StationName: v.Station.Name, TargetSoC: v.TargetSoC, EndsBy: v.EndTime}, nil
}

func firstName(full string) string {
	if i := strings.IndexByte(full, ' '); i > 0 {
		return full[:i]
	}
	return full
}

// ===== Stopping and finishing =====

// endSession stops a running session and completes its booking. ok is false if it had
// already ended.
func (s *Service) endSession(ctx context.Context, cs db.ChargingSession, status, reason string, bookingEnd time.Time) (ok bool, err error) {
	soc, kwh := s.live(cs, minTime(s.now(), bookingEnd))
	err = s.store.ExecTx(ctx, func(q *db.Queries) error {
		ended, err := q.EndChargingSession(ctx, db.EndChargingSessionParams{
			ID: cs.ID, Status: status, EndReason: &reason, KwhDelivered: kwh, CurrentSoc: soc,
		})
		if err != nil {
			if db.IsNotFound(err) {
				return nil
			}
			return err
		}
		ok = true
		cs = ended
		return q.CompleteReservation(ctx, cs.ReservationID)
	})
	if err != nil || !ok {
		return ok, err
	}
	s.afterSessionEnd(ctx, cs)
	return true, nil
}

func (s *Service) afterSessionEnd(ctx context.Context, cs db.ChargingSession) {
	userID, err := s.ownerOf(ctx, cs.ReservationID)
	if err != nil {
		return
	}
	v, err := s.Get(ctx, userID, cs.ReservationID)
	if err != nil {
		return
	}
	s.publish(userID, v.ID, v.Status, v.Charger.ID, v.Station.ID)
	reason := ""
	if cs.EndReason != nil {
		reason = *cs.EndReason
	}
	title := "Charging finished · " + v.Code
	why := map[string]string{
		"target_reached": "Your car reached " + fmt.Sprint(cs.TargetSoc) + "%.",
		"time_up":        "Your booked time is over.",
		"user_stopped":   "You stopped charging.",
		"admin_stopped":  "Charging was stopped by ChargeSpot staff.",
	}[reason]
	end := 0
	if cs.EndSoc != nil {
		end = int(*cs.EndSoc)
	}
	s.notify.Send(ctx, userID, notification.Message{
		Type: "charging_complete", Title: title,
		Body: fmt.Sprintf("%s Added %.1f kWh at %s (now at %d%%). Please move your car so the next driver can charge.",
			why, cs.KwhDelivered, v.Station.Name, end),
		Data: map[string]any{"reservation_id": v.ID, "code": v.Code, "reason": reason},
		Link: "/app/bookings/" + v.ID.String(),
	})
}

func (s *Service) ownerOf(ctx context.Context, reservationID uuid.UUID) (uuid.UUID, error) {
	id, err := s.store.GetReservationOwner(ctx, reservationID)
	if err != nil && db.IsNotFound(err) {
		return uuid.Nil, ErrNotFound
	}
	return id, err
}

func (s *Service) runningSession(ctx context.Context, reservationID uuid.UUID) (db.ChargingSession, error) {
	cs, err := s.store.GetSessionByReservation(ctx, reservationID)
	if err != nil {
		if db.IsNotFound(err) {
			return cs, ErrNotCharging
		}
		return cs, err
	}
	if cs.Status != "active" {
		return cs, ErrNotCharging
	}
	return cs, nil
}

// Stop ends the user's charging session early.
func (s *Service) Stop(ctx context.Context, userID, id uuid.UUID) (View, error) {
	v, err := s.Get(ctx, userID, id) // ownership
	if err != nil {
		return View{}, err
	}
	cs, err := s.runningSession(ctx, id)
	if err != nil {
		return View{}, err
	}
	if _, err := s.endSession(ctx, cs, "stopped", "user_stopped", v.EndTime); err != nil {
		return View{}, err
	}
	return s.Get(ctx, userID, id)
}

// ===== Background work =====

// TickSessions advances every running session; it ends those that reached their target or
// whose booking is over. Returns how many ended.
func (s *Service) TickSessions(ctx context.Context) (int, error) {
	rows, err := s.store.ListActiveSessions(ctx)
	if err != nil {
		return 0, err
	}
	now := s.now()
	ended := 0
	for _, r := range rows {
		cs := db.ChargingSession{ID: r.ID, ReservationID: r.ReservationID, Status: r.Status, StartedAt: r.StartedAt,
			PowerKw: r.PowerKw, KwhDelivered: r.KwhDelivered, StartSoc: r.StartSoc, CurrentSoc: r.CurrentSoc,
			UsableBatteryKwh: r.UsableBatteryKwh, CurrentType: r.CurrentType, TargetSoc: r.TargetSoc}
		soc, kwh := s.live(cs, minTime(now, r.EndTime))
		var reason string
		switch {
		case soc >= float64(cs.TargetSoc)-1e-9:
			reason = "target_reached"
		case !now.Before(r.EndTime):
			reason = "time_up"
		}
		if reason != "" {
			if ok, err := s.endSession(ctx, cs, "completed", reason, r.EndTime); err != nil {
				return ended, err
			} else if ok {
				ended++
			}
			continue
		}
		if err := s.store.UpdateSessionProgress(ctx, db.UpdateSessionProgressParams{ID: cs.ID, KwhDelivered: kwh, CurrentSoc: soc}); err != nil {
			return ended, err
		}
		s.hub.ToUserAndAdmins(r.UserID, ws.Event{Type: ws.SessionProgress, Data: s.sessionView(cs, r.EndTime, now)})
	}
	return ended, nil
}

// MarkNoShows turns confirmed bookings nobody checked in to into no-shows, adds a strike to
// each driver, and tells them.
func (s *Service) MarkNoShows(ctx context.Context) (int, error) {
	type hit struct {
		row  db.ClaimNoShowsRow
		user db.User
	}
	var hits []hit
	var rules db.BookingRule
	err := s.store.ExecTx(ctx, func(q *db.Queries) error {
		var err error
		if rules, err = q.GetBookingRules(ctx); err != nil {
			return err
		}
		rows, err := q.ClaimNoShows(ctx, rules.GraceMinutes)
		if err != nil {
			return err
		}
		for _, r := range rows {
			u, err := q.AddNoShowStrike(ctx, db.AddNoShowStrikeParams{ID: r.UserID, MaxStrikes: rules.MaxStrikes, BlockDays: rules.BlockDays})
			if err != nil {
				return err
			}
			hits = append(hits, hit{r, u})
		}
		return nil
	})
	if err != nil {
		return 0, err
	}
	now := s.now()
	for _, h := range hits {
		v, err := s.Get(ctx, h.row.UserID, h.row.ID)
		if err != nil {
			continue
		}
		s.publish(h.row.UserID, v.ID, v.Status, v.Charger.ID, v.Station.ID)
		body := fmt.Sprintf("Nobody checked in to booking %s at %s (%s), so it was marked as missed and counts as a strike.",
			v.Code, v.Station.Name, s.fmtTime(v.StartTime))
		if h.user.NoShowStrikes == 0 && h.user.BookingBlockedUntil != nil && h.user.BookingBlockedUntil.After(now) {
			body += " You’ve reached the strike limit, so booking is paused until " + s.fmtTime(*h.user.BookingBlockedUntil) + "."
		} else {
			body += fmt.Sprintf(" Strikes: %d of %d.", h.user.NoShowStrikes, rules.MaxStrikes)
		}
		s.notify.Send(ctx, h.row.UserID, notification.Message{
			Type: "no_show", Title: "Missed booking · " + v.Code, Body: body,
			Data: map[string]any{"reservation_id": v.ID, "code": v.Code},
			Link: "/app/bookings/" + v.ID.String(),
		})
	}
	return len(hits), nil
}

// SendCheckInWarnings tells drivers who haven't checked in that their window closes soon.
func (s *Service) SendCheckInWarnings(ctx context.Context) (int, error) {
	rules, err := s.store.GetBookingRules(ctx)
	if err != nil {
		return 0, err
	}
	rows, err := s.store.ClaimCheckInWarnings(ctx, db.ClaimCheckInWarningsParams{GraceMinutes: rules.GraceMinutes, LeadMinutes: CheckInWarnMinutes})
	if err != nil {
		return 0, err
	}
	for _, r := range rows {
		v, err := s.Get(ctx, r.UserID, r.ID)
		if err != nil {
			continue
		}
		_, closes := CheckInWindow(v.StartTime, v.EndTime, rules.GraceMinutes)
		s.notify.Send(ctx, r.UserID, notification.Message{
			Type:  "checkin_closing",
			Title: "Check in by " + s.fmtClock(closes) + " · " + v.Code,
			Body: fmt.Sprintf("You haven’t checked in at %s (charger %s) yet. Check in by %s or the booking counts as missed.",
				v.Station.Name, v.Charger.Label, s.fmtClock(closes)),
			Data: map[string]any{"reservation_id": v.ID, "code": v.Code},
			Link: "/app/bookings/" + v.ID.String(),
		})
	}
	return len(rows), nil
}

func minTime(a, b time.Time) time.Time {
	if b.Before(a) {
		return b
	}
	return a
}
