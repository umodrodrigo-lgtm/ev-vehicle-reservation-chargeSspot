package reservation

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/chargespot/backend/internal/db"
	"github.com/chargespot/backend/internal/httpx"
	"github.com/chargespot/backend/internal/notification"
	"github.com/chargespot/backend/internal/vehicle"
	"github.com/chargespot/backend/internal/ws"
)

const (
	// MaxActivePerUser caps upcoming bookings (holds included) per user.
	MaxActivePerUser = 3
	// ReminderLeadMinutes: the reminder goes out this long before the start.
	ReminderLeadMinutes = 60
	// startGrace lets a slot that began moments ago still be booked (a slow click).
	startGrace = 2 * time.Minute
)

var (
	ErrNotFound           = httpx.NotFound("Booking")
	ErrSlotTaken          = httpx.Conflict("slot_taken", "That time was just booked by someone else. Please pick another slot.")
	ErrMaintenance        = httpx.Conflict("charger_maintenance", "This charger has planned maintenance at that time. Please pick another slot.")
	ErrOwnOverlap         = httpx.Conflict("overlapping_booking", "You already have a booking at this time.")
	ErrChargerUnavailable = httpx.Conflict("charger_unavailable", "This charger isn’t taking bookings right now.")
	ErrHoldExpired        = httpx.New(http.StatusGone, "hold_expired", "Your hold on this slot has expired. Please pick a time again.")
	ErrNotPending         = httpx.Conflict("not_pending", "This booking is no longer waiting for confirmation.")
	ErrNotCancellable     = httpx.Conflict("not_cancellable", "This booking can’t be cancelled any more.")
	ErrTooManyActive      = httpx.New(http.StatusUnprocessableEntity, "booking_limit",
		fmt.Sprintf("You can have up to %d upcoming bookings. Cancel one to book another.", MaxActivePerUser))
	ErrAccountBlocked = httpx.Forbidden("Your account is blocked. Please contact support.")
)

func errBlocked(until time.Time, loc *time.Location) *httpx.Error {
	return httpx.New(http.StatusForbidden, "booking_blocked",
		"You’ve missed too many bookings, so booking is paused until "+until.In(loc).Format("Mon 2 Jan, 3:04 pm")+".").
		WithDetails(map[string]any{"until": until})
}

// Notifier is the part of notification.Notifier the engine uses (swappable in tests).
type Notifier interface {
	Send(ctx context.Context, userID uuid.UUID, m notification.Message)
}

type Service struct {
	store    *db.Store
	vehicles *vehicle.Service
	notify   Notifier
	loc      *time.Location
	now      func() time.Time
	hub      *ws.Hub // live updates; nil = none
	simSpeed float64 // charging simulation speed-up (1 = real time)
}

func NewService(store *db.Store, vehicles *vehicle.Service, notify Notifier, loc *time.Location) *Service {
	return &Service{store: store, vehicles: vehicles, notify: notify, loc: loc, now: func() time.Time { return time.Now().UTC() }, simSpeed: 1}
}

// SetClock replaces the clock (tests only).
func (s *Service) SetClock(now func() time.Time) { s.now = now }

func (s *Service) fmtTime(t time.Time) string  { return t.In(s.loc).Format("Mon 2 Jan, 3:04 pm") }
func (s *Service) fmtClock(t time.Time) string { return t.In(s.loc).Format("3:04 pm") }

// ===== Booking rules (public) =====

type Rules struct {
	SlotMinutes         int32  `json:"slot_minutes"`
	BufferMinutes       int32  `json:"buffer_minutes"`
	GraceMinutes        int32  `json:"grace_minutes"`
	MaxAdvanceDays      int32  `json:"max_advance_days"`
	CancelCutoffMinutes int32  `json:"cancel_cutoff_minutes"`
	MaxStrikes          int32  `json:"max_strikes"`
	HoldMinutes         int32  `json:"hold_minutes"`
	BlockDays           int32  `json:"block_days"`
	MinBookingMinutes   int32  `json:"min_booking_minutes"` // already rounded to whole slots
	MaxBookingMinutes   int32  `json:"max_booking_minutes"`
	MaxActiveBookings   int    `json:"max_active_bookings"`
	Timezone            string `json:"timezone"`
}

func (s *Service) Rules(ctx context.Context) (Rules, error) {
	r, err := s.store.GetBookingRules(ctx)
	if err != nil {
		return Rules{}, err
	}
	lo, hi := DurationBounds(r.SlotMinutes, r.MinBookingMinutes, r.MaxBookingMinutes)
	return Rules{
		SlotMinutes: r.SlotMinutes, BufferMinutes: r.BufferMinutes, GraceMinutes: r.GraceMinutes,
		MaxAdvanceDays: r.MaxAdvanceDays, CancelCutoffMinutes: r.CancelCutoffMinutes, MaxStrikes: r.MaxStrikes,
		HoldMinutes: r.HoldMinutes, BlockDays: r.BlockDays, MinBookingMinutes: lo, MaxBookingMinutes: hi,
		MaxActiveBookings: MaxActivePerUser, Timezone: s.loc.String(),
	}, nil
}

// ===== Quote: what a charge would look like on this charger =====

type QuoteInput struct {
	ChargerID     uuid.UUID `json:"charger_id" validate:"required"`
	UserVehicleID uuid.UUID `json:"user_vehicle_id" validate:"required"`
	StartSoC      int32     `json:"start_soc" validate:"gte=0,lte=99"`
	TargetSoC     int32     `json:"target_soc" validate:"gte=1,lte=100"`
	Connector     string    `json:"connector" validate:"omitempty,max=20"` // optional; defaults to the first shared plug
}

type Quote struct {
	ChargerID        uuid.UUID `json:"charger_id"`
	UserVehicleID    uuid.UUID `json:"user_vehicle_id"`
	Connectors       []string  `json:"connectors"` // plugs both the car and the charger have
	Connector        string    `json:"connector"`  // the one that will be used
	EffectivePowerKW float64   `json:"effective_power_kw"`
	EstimatedKWh     float64   `json:"estimated_kwh"`
	EstimatedMinutes int       `json:"estimated_minutes"`
	SuggestedMinutes int32     `json:"suggested_minutes"`
	ReachesTarget    bool      `json:"reaches_target"` // false if even the longest booking won't get there
	MinMinutes       int32     `json:"min_minutes"`
	MaxMinutes       int32     `json:"max_minutes"`
	SlotMinutes      int32     `json:"slot_minutes"`
}

// prepared is everything a quote or hold needs, loaded and checked.
type prepared struct {
	rules   db.BookingRule
	charger db.GetChargerRow
	quote   Quote
	lo, hi  int32
}

func (s *Service) prepare(ctx context.Context, userID uuid.UUID, in QuoteInput) (prepared, error) {
	if err := httpx.Validate(in); err != nil {
		return prepared{}, err
	}
	if in.TargetSoC <= in.StartSoC {
		return prepared{}, httpx.Validation(map[string]any{"target_soc": "Must be higher than the current charge."})
	}
	rules, err := s.store.GetBookingRules(ctx)
	if err != nil {
		return prepared{}, err
	}
	car, err := s.vehicles.GetMine(ctx, userID, in.UserVehicleID)
	if err != nil {
		return prepared{}, err
	}
	ch, err := s.store.GetCharger(ctx, db.GetChargerParams{ID: in.ChargerID, At: s.now()})
	if err != nil {
		if db.IsNotFound(err) {
			return prepared{}, httpx.NotFound("Charger")
		}
		return prepared{}, err
	}
	if ch.StationStatus != "active" {
		return prepared{}, httpx.NotFound("Charger")
	}
	if ch.Status != "available" {
		return prepared{}, ErrChargerUnavailable
	}
	compat := vehicle.Check(car.Spec(), vehicle.ChargerInfo{PowerKW: ch.PowerKw, CurrentType: ch.CurrentType, Connectors: ch.Connectors})
	if !compat.Compatible {
		return prepared{}, httpx.New(http.StatusUnprocessableEntity, "incompatible_vehicle", compat.Reason)
	}
	conn := compat.Connectors[0]
	if c := strings.ToUpper(strings.TrimSpace(in.Connector)); c != "" {
		if !slices.Contains(compat.Connectors, c) {
			return prepared{}, httpx.Validation(map[string]any{"connector": "Pick a plug that both your car and this charger have."})
		}
		conn = c
	}

	est := EstimateCharge(car.Variant.UsableBatteryKWh, compat.EffectivePowerKW, ch.CurrentType, int(in.StartSoC), int(in.TargetSoC))
	lo, hi := DurationBounds(rules.SlotMinutes, rules.MinBookingMinutes, rules.MaxBookingMinutes)
	suggested, reaches := SuggestDuration(est.Minutes, rules.SlotMinutes, lo, hi)
	return prepared{
		rules: rules, charger: ch, lo: lo, hi: hi,
		quote: Quote{
			ChargerID: ch.ID, UserVehicleID: car.ID, Connectors: compat.Connectors, Connector: conn,
			EffectivePowerKW: compat.EffectivePowerKW, EstimatedKWh: est.EnergyKWh, EstimatedMinutes: int(est.Minutes + 0.999),
			SuggestedMinutes: suggested, ReachesTarget: reaches, MinMinutes: lo, MaxMinutes: hi, SlotMinutes: rules.SlotMinutes,
		},
	}, nil
}

func (s *Service) Quote(ctx context.Context, userID uuid.UUID, in QuoteInput) (Quote, error) {
	p, err := s.prepare(ctx, userID, in)
	return p.quote, err
}

// ===== Availability: which start times are free on a day =====

type Slot struct {
	Start     time.Time `json:"start"`
	End       time.Time `json:"end"`
	Available bool      `json:"available"`
	// Why not: past | too_far | closes | booked | maintenance
	Reason string `json:"reason,omitempty"`
}

type Availability struct {
	ChargerID       uuid.UUID `json:"charger_id"`
	Date            string    `json:"date"` // YYYY-MM-DD, local
	Timezone        string    `json:"timezone"`
	DurationMinutes int32     `json:"duration_minutes"`
	SlotMinutes     int32     `json:"slot_minutes"`
	BufferMinutes   int32     `json:"buffer_minutes"`
	BookableFrom    time.Time `json:"bookable_from"`
	BookableUntil   time.Time `json:"bookable_until"`
	Slots           []Slot    `json:"slots"` // start times inside opening hours, in order
}

func (s *Service) checkDuration(minutes, slot, lo, hi int32) error {
	if minutes%slot != 0 || minutes < lo || minutes > hi {
		return httpx.Validation(map[string]any{"duration_minutes": fmt.Sprintf(
			"Choose %d to %d minutes in steps of %d.", lo, hi, slot)})
	}
	return nil
}

// Availability lists start times on `date` (local, YYYY-MM-DD; empty = today) for a booking of
// durationMinutes (0 = the shortest allowed). A start is available when the whole booking fits
// in opening hours and keeps the buffer clear of other bookings and maintenance.
func (s *Service) Availability(ctx context.Context, chargerID uuid.UUID, date string, durationMinutes int32) (Availability, error) {
	rules, err := s.store.GetBookingRules(ctx)
	if err != nil {
		return Availability{}, err
	}
	now := s.now()
	ch, err := s.store.GetCharger(ctx, db.GetChargerParams{ID: chargerID, At: now})
	if err != nil {
		if db.IsNotFound(err) {
			return Availability{}, httpx.NotFound("Charger")
		}
		return Availability{}, err
	}
	if ch.StationStatus != "active" {
		return Availability{}, httpx.NotFound("Charger")
	}
	if ch.Status != "available" {
		return Availability{}, ErrChargerUnavailable
	}
	lo, hi := DurationBounds(rules.SlotMinutes, rules.MinBookingMinutes, rules.MaxBookingMinutes)
	if durationMinutes == 0 {
		durationMinutes = lo
	}
	if err := s.checkDuration(durationMinutes, rules.SlotMinutes, lo, hi); err != nil {
		return Availability{}, err
	}

	var day time.Time
	if date == "" {
		ln := now.In(s.loc)
		day = time.Date(ln.Year(), ln.Month(), ln.Day(), 0, 0, 0, 0, s.loc)
	} else if day, err = time.ParseInLocation("2006-01-02", date, s.loc); err != nil {
		return Availability{}, httpx.Validation(map[string]any{"date": "Use the format YYYY-MM-DD."})
	}
	dayEnd := day.AddDate(0, 0, 1)
	slot := time.Duration(rules.SlotMinutes) * time.Minute
	dur := time.Duration(durationMinutes) * time.Minute
	buffer := time.Duration(rules.BufferMinutes) * time.Minute
	from := slotCeil(now.Add(-startGrace), slot, s.loc)
	until := now.Add(time.Duration(rules.MaxAdvanceDays) * 24 * time.Hour)

	open, err := OpenIntervals(ch.OpeningHours, day, dayEnd.Add(dur), s.loc)
	if err != nil {
		return Availability{}, err
	}
	busy, err := s.store.ListBusyIntervals(ctx, db.ListBusyIntervalsParams{
		ChargerID: chargerID, FromTime: day.Add(-buffer), ToTime: dayEnd.Add(dur + buffer),
	})
	if err != nil {
		return Availability{}, err
	}

	out := Availability{
		ChargerID: chargerID, Date: day.Format("2006-01-02"), Timezone: s.loc.String(), DurationMinutes: durationMinutes,
		SlotMinutes: rules.SlotMinutes, BufferMinutes: rules.BufferMinutes, BookableFrom: from, BookableUntil: until,
		Slots: []Slot{},
	}
	for t := day; t.Before(dayEnd); t = t.Add(slot) {
		if !isOpenAt(open, t) {
			continue
		}
		sl := Slot{Start: t.UTC(), End: t.Add(dur).UTC()}
		switch {
		case t.Before(from):
			sl.Reason = "past"
		case t.After(until):
			sl.Reason = "too_far"
		case !Covers(open, t, t.Add(dur)):
			sl.Reason = "closes"
		default:
			sl.Reason = conflict(busy, t, t.Add(dur), buffer)
		}
		sl.Available = sl.Reason == ""
		out.Slots = append(out.Slots, sl)
	}
	return out, nil
}

// conflict returns "booked" / "maintenance" if [start, end) widened by buffer overlaps busy time.
func conflict(busy []db.ListBusyIntervalsRow, start, end time.Time, buffer time.Duration) string {
	for _, b := range busy {
		if b.StartTime.Before(end.Add(buffer)) && b.EndTime.After(start.Add(-buffer)) {
			return b.Kind
		}
	}
	return ""
}

// ===== Hold → confirm =====

type HoldInput struct {
	ChargerID       uuid.UUID `json:"charger_id" validate:"required"`
	UserVehicleID   uuid.UUID `json:"user_vehicle_id" validate:"required"`
	StartSoC        int32     `json:"start_soc" validate:"gte=0,lte=99"`
	TargetSoC       int32     `json:"target_soc" validate:"gte=1,lte=100"`
	Connector       string    `json:"connector" validate:"omitempty,max=20"`
	StartTime       time.Time `json:"start_time" validate:"required"`
	DurationMinutes int32     `json:"duration_minutes" validate:"required"`
}

func (s *Service) checkCanBook(u db.User, now time.Time) error {
	if u.Status != "active" {
		return ErrAccountBlocked
	}
	if u.BookingBlockedUntil != nil && u.BookingBlockedUntil.After(now) {
		return errBlocked(*u.BookingBlockedUntil, s.loc)
	}
	return nil
}

// Hold reserves a slot for rules.hold_minutes while the user reviews and confirms it.
func (s *Service) Hold(ctx context.Context, userID uuid.UUID, in HoldInput) (View, error) {
	if err := httpx.Validate(in); err != nil {
		return View{}, err
	}
	now := s.now()
	u, err := s.store.GetUserByID(ctx, userID)
	if err != nil {
		return View{}, err
	}
	if err := s.checkCanBook(u, now); err != nil {
		return View{}, err
	}
	p, err := s.prepare(ctx, userID, QuoteInput{ChargerID: in.ChargerID, UserVehicleID: in.UserVehicleID,
		StartSoC: in.StartSoC, TargetSoC: in.TargetSoC, Connector: in.Connector})
	if err != nil {
		return View{}, err
	}
	rules := p.rules
	if err := s.checkDuration(in.DurationMinutes, rules.SlotMinutes, p.lo, p.hi); err != nil {
		return View{}, err
	}
	slot := time.Duration(rules.SlotMinutes) * time.Minute
	start := in.StartTime.UTC()
	end := start.Add(time.Duration(in.DurationMinutes) * time.Minute)
	switch {
	case !onSlot(start, slot, s.loc):
		return View{}, httpx.Validation(map[string]any{"start_time": fmt.Sprintf("Start on a %d-minute mark.", rules.SlotMinutes)})
	case start.Before(now.Add(-startGrace)):
		return View{}, httpx.Validation(map[string]any{"start_time": "That time has already passed."})
	case start.After(now.Add(time.Duration(rules.MaxAdvanceDays) * 24 * time.Hour)):
		return View{}, httpx.Validation(map[string]any{"start_time": fmt.Sprintf("You can book up to %d days ahead.", rules.MaxAdvanceDays)})
	}
	open, err := OpenIntervals(p.charger.OpeningHours, start, end, s.loc)
	if err != nil {
		return View{}, err
	}
	if !Covers(open, start, end) {
		return View{}, httpx.Validation(map[string]any{"start_time": "The station is closed for part of that time."})
	}
	conn, err := s.store.GetConnectorTypeByCode(ctx, p.quote.Connector)
	if err != nil {
		return View{}, err
	}
	buffer := time.Duration(rules.BufferMinutes) * time.Minute
	hold := now.Add(time.Duration(rules.HoldMinutes) * time.Minute)

	var id uuid.UUID
	create := func() error {
		return s.store.ExecTx(ctx, func(q *db.Queries) error {
			// Lock order: user, then charger.
			u, err := q.LockUser(ctx, userID)
			if err != nil {
				return err
			}
			if err := s.checkCanBook(u, now); err != nil {
				return err
			}
			if n, err := q.CountUserActive(ctx, userID); err != nil {
				return err
			} else if n >= MaxActivePerUser {
				return ErrTooManyActive
			}
			if n, err := q.CountUserOverlaps(ctx, db.CountUserOverlapsParams{UserID: userID, StartTime: start, EndTime: end}); err != nil {
				return err
			} else if n > 0 {
				return ErrOwnOverlap
			}
			if _, err := q.LockCharger(ctx, in.ChargerID); err != nil {
				return err
			}
			if _, err := q.DeleteExpiredHolds(ctx, &in.ChargerID); err != nil {
				return err
			}
			busy, err := q.ListBusyIntervals(ctx, db.ListBusyIntervalsParams{
				ChargerID: in.ChargerID, FromTime: start.Add(-buffer), ToTime: end.Add(buffer),
			})
			if err != nil {
				return err
			}
			switch conflict(busy, start, end, buffer) {
			case "booked":
				return ErrSlotTaken
			case "maintenance":
				return ErrMaintenance
			}
			r, err := q.CreateReservation(ctx, db.CreateReservationParams{
				Code: newCode(), UserID: userID, UserVehicleID: in.UserVehicleID, ChargerID: in.ChargerID,
				ConnectorTypeID: conn.ID, StartTime: start, EndTime: end, StartSoc: in.StartSoC, TargetSoc: in.TargetSoC,
				EstimatedKwh: p.quote.EstimatedKWh, EffectivePowerKw: p.quote.EffectivePowerKW, HoldExpiresAt: &hold,
				QrToken: newQRToken(), Pin: newPIN(),
			})
			if err != nil {
				if _, ok := db.ExclusionViolation(err); ok {
					return ErrSlotTaken // backstop: the database refuses overlapping bookings
				}
				return err
			}
			id = r.ID
			return nil
		})
	}
	// A booking reference collision (1 in ~900 million) just retries with a new code.
	for attempt := 0; ; attempt++ {
		err = create()
		if c, ok := db.UniqueViolation(err); ok && c == "reservations_code_key" && attempt < 3 {
			continue
		}
		break
	}
	if err != nil {
		return View{}, err
	}
	v, err := s.Get(ctx, userID, id)
	if err == nil {
		s.publish(userID, v.ID, v.Status, v.Charger.ID, v.Station.ID)
	}
	return v, err
}

// Confirm turns the user's hold into a booking. Confirming twice is harmless.
func (s *Service) Confirm(ctx context.Context, userID, id uuid.UUID) (View, error) {
	now := s.now()
	confirmed := false
	err := s.store.ExecTx(ctx, func(q *db.Queries) error {
		r, err := q.GetUserReservationForUpdate(ctx, db.GetUserReservationForUpdateParams{ID: id, UserID: userID})
		if err != nil {
			if db.IsNotFound(err) {
				return ErrNotFound
			}
			return err
		}
		switch {
		case r.Status == "confirmed":
			return nil
		case r.Status != "pending":
			return ErrNotPending
		case r.HoldExpiresAt == nil || !r.HoldExpiresAt.After(now):
			return ErrHoldExpired
		}
		if _, err := q.ConfirmReservation(ctx, db.ConfirmReservationParams{ID: id, ReminderLeadMinutes: ReminderLeadMinutes}); err != nil {
			return err
		}
		confirmed = true
		return nil
	})
	if err != nil {
		return View{}, err
	}
	v, err := s.Get(ctx, userID, id)
	if err != nil {
		return View{}, err
	}
	if confirmed {
		s.publish(userID, v.ID, v.Status, v.Charger.ID, v.Station.ID)
		s.notify.Send(ctx, userID, notification.Message{
			Type:  "booking_confirmed",
			Title: "Booking confirmed · " + v.Code,
			Body: fmt.Sprintf("You’re booked at %s, charger %s, on %s – %s. Arrive on time: check-in opens at your start time.",
				v.Station.Name, v.Charger.Label, s.fmtTime(v.StartTime), s.fmtClock(v.EndTime)),
			Data: map[string]any{"reservation_id": v.ID, "code": v.Code},
			Link: "/app/bookings/" + v.ID.String(),
		})
	}
	return v, nil
}

// Release deletes the user's own unconfirmed hold (e.g. they went back to pick another time).
func (s *Service) Release(ctx context.Context, userID, id uuid.UUID) error {
	n, err := s.store.DeleteHold(ctx, db.DeleteHoldParams{ID: id, UserID: userID})
	if err != nil {
		return err
	}
	if n == 0 {
		if _, err := s.store.GetReservationDetail(ctx, db.GetReservationDetailParams{ID: id, UserID: userID}); err != nil {
			if db.IsNotFound(err) {
				return ErrNotFound
			}
			return err
		}
		return ErrNotPending
	}
	return nil
}

// ===== Cancel =====

type CancelInput struct {
	Reason *string `json:"reason" validate:"omitempty,max=500"`
}

type CancelResult struct {
	Booking View `json:"booking"`
	// Late is true when the cancellation came after the free-cancellation cutoff and
	// counted as a no-show strike.
	Late         bool       `json:"late"`
	Strikes      int32      `json:"strikes"`       // the user's strikes after this cancellation
	BlockedUntil *time.Time `json:"blocked_until"` // set when this strike paused booking
}

// Cancel cancels a confirmed booking. Up to cancel_cutoff_minutes before the start it is free;
// after that (until the booking ends) it counts as a no-show strike.
func (s *Service) Cancel(ctx context.Context, userID, id uuid.UUID, in CancelInput) (CancelResult, error) {
	if err := httpx.Validate(in); err != nil {
		return CancelResult{}, err
	}
	var reason *string
	if in.Reason != nil {
		if t := strings.TrimSpace(*in.Reason); t != "" {
			reason = &t
		}
	}
	now := s.now()
	var res CancelResult
	err := s.store.ExecTx(ctx, func(q *db.Queries) error {
		rules, err := q.GetBookingRules(ctx)
		if err != nil {
			return err
		}
		r, err := q.GetUserReservationForUpdate(ctx, db.GetUserReservationForUpdateParams{ID: id, UserID: userID})
		if err != nil {
			if db.IsNotFound(err) {
				return ErrNotFound
			}
			return err
		}
		if r.Status != "confirmed" || !now.Before(r.EndTime) {
			return ErrNotCancellable
		}
		if _, err := q.CancelReservation(ctx, db.CancelReservationParams{ID: id, CancelledBy: &userID, CancelReason: reason}); err != nil {
			return err
		}
		cutoff := r.StartTime.Add(-time.Duration(rules.CancelCutoffMinutes) * time.Minute)
		if !now.Before(cutoff) {
			res.Late = true
			u, err := q.AddNoShowStrike(ctx, db.AddNoShowStrikeParams{ID: userID, MaxStrikes: rules.MaxStrikes, BlockDays: rules.BlockDays})
			if err != nil {
				return err
			}
			res.Strikes = u.NoShowStrikes
			if u.BookingBlockedUntil != nil && u.BookingBlockedUntil.After(now) && u.NoShowStrikes == 0 {
				res.BlockedUntil = u.BookingBlockedUntil
			}
		} else {
			u, err := q.GetUserByID(ctx, userID)
			if err != nil {
				return err
			}
			res.Strikes = u.NoShowStrikes
		}
		return nil
	})
	if err != nil {
		return CancelResult{}, err
	}
	if res.Booking, err = s.Get(ctx, userID, id); err != nil {
		return CancelResult{}, err
	}
	v := res.Booking
	s.publish(userID, v.ID, v.Status, v.Charger.ID, v.Station.ID)
	body := fmt.Sprintf("Your booking %s at %s (%s) is cancelled.", v.Code, v.Station.Name, s.fmtTime(v.StartTime))
	switch {
	case res.BlockedUntil != nil:
		body += " It was a late cancellation, and you’ve reached the strike limit, so booking is paused until " + s.fmtTime(*res.BlockedUntil) + "."
	case res.Late:
		body += fmt.Sprintf(" It was within the free-cancellation window, so it counts as a strike (%d so far).", res.Strikes)
	}
	s.notify.Send(ctx, userID, notification.Message{
		Type: "booking_cancelled", Title: "Booking cancelled · " + v.Code, Body: body,
		Data: map[string]any{"reservation_id": v.ID, "code": v.Code, "late": res.Late},
		Link: "/app/bookings/" + v.ID.String(),
	})
	return res, nil
}

// ===== Read =====

func (s *Service) Get(ctx context.Context, userID, id uuid.UUID) (View, error) {
	r, err := s.store.GetReservationDetail(ctx, db.GetReservationDetailParams{ID: id, UserID: userID})
	if err != nil {
		if db.IsNotFound(err) {
			return View{}, ErrNotFound
		}
		return View{}, err
	}
	rules, err := s.store.GetBookingRules(ctx)
	if err != nil {
		return View{}, err
	}
	now := s.now()
	v := toView(r, rules, now)
	if r.Status == "checked_in" || r.Status == "completed" {
		if cs, err := s.store.GetSessionByReservation(ctx, id); err == nil {
			sv := s.sessionView(cs, r.EndTime, now)
			v.Session = &sv
		} else if !db.IsNotFound(err) {
			return View{}, err
		}
	}
	return v, nil
}

// List returns the user's bookings: scope "upcoming" (soonest first) or "past" (newest first).
func (s *Service) List(ctx context.Context, userID uuid.UUID, scope string, p httpx.Page) (httpx.List[View], error) {
	if scope != "upcoming" && scope != "past" {
		return httpx.List[View]{}, httpx.Validation(map[string]any{"scope": "Must be one of: upcoming, past."})
	}
	rows, err := s.store.ListUserReservations(ctx, db.ListUserReservationsParams{UserID: userID, Scope: scope, Lim: p.Limit(), Off: p.Offset()})
	if err != nil {
		return httpx.List[View]{}, err
	}
	total, err := s.store.CountUserReservations(ctx, db.CountUserReservationsParams{UserID: userID, Scope: scope})
	if err != nil {
		return httpx.List[View]{}, err
	}
	rules, err := s.store.GetBookingRules(ctx)
	if err != nil {
		return httpx.List[View]{}, err
	}
	now := s.now()
	out := make([]View, 0, len(rows))
	for _, r := range rows {
		out = append(out, toView(db.GetReservationDetailRow(r), rules, now))
	}
	return httpx.NewList(out, p, total), nil
}

// ===== Background work (run by package jobs) =====

// ReleaseExpiredHolds deletes holds nobody confirmed in time.
func (s *Service) ReleaseExpiredHolds(ctx context.Context) (int64, error) {
	return s.store.DeleteExpiredHolds(ctx, nil)
}

// SendDueReminders notifies users whose booking starts within the reminder lead time.
func (s *Service) SendDueReminders(ctx context.Context) (int, error) {
	due, err := s.store.ClaimDueReminders(ctx, ReminderLeadMinutes)
	if err != nil {
		return 0, err
	}
	for _, d := range due {
		v, err := s.Get(ctx, d.UserID, d.ID)
		if err != nil {
			if !errors.Is(err, ErrNotFound) {
				return 0, err
			}
			continue
		}
		s.notify.Send(ctx, d.UserID, notification.Message{
			Type:  "booking_reminder",
			Title: "Starts at " + s.fmtClock(v.StartTime) + " · " + v.Code,
			Body: fmt.Sprintf("Your charging slot at %s (charger %s, %s) starts at %s. Your check-in PIN is in the app.",
				v.Station.Name, v.Charger.Label, v.Station.Address, s.fmtClock(v.StartTime)),
			Data: map[string]any{"reservation_id": v.ID, "code": v.Code},
			Link: "/app/bookings/" + v.ID.String(),
		})
	}
	return len(due), nil
}
