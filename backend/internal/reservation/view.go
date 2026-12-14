// Package reservation is the booking engine: charge estimates, slot availability, holds,
// confirmation, cancellation (with no-show strikes for late cancels) and the user's bookings.
//
// Booking is two-step. Holding a slot creates a `pending` reservation that blocks the charger
// for hold_minutes; confirming turns it into `confirmed`. Expired holds are deleted by the next
// booking on that charger and by the background sweep (see package jobs).
package reservation

import (
	"time"

	"github.com/google/uuid"

	"github.com/chargespot/backend/internal/db"
)

type StationRef struct {
	ID      uuid.UUID `json:"id"`
	Name    string    `json:"name"`
	Address string    `json:"address"`
	City    string    `json:"city"`
	Lat     float64   `json:"lat"`
	Lng     float64   `json:"lng"`
	Phone   *string   `json:"phone"`
}

type ChargerRef struct {
	ID          uuid.UUID `json:"id"`
	Label       string    `json:"label"`
	PowerKW     float64   `json:"power_kw"`
	CurrentType string    `json:"current_type"`
}

type ConnectorRef struct {
	Code string `json:"code"`
	Name string `json:"name"`
}

type VehicleRef struct {
	ID          uuid.UUID `json:"id"`
	Name        string    `json:"name"` // nickname, or "Brand Model"
	Model       string    `json:"model"`
	VariantName string    `json:"variant_name"`
	PlateNo     *string   `json:"plate_no"`
}

// View is a booking as shown to its owner.
type View struct {
	ID               uuid.UUID  `json:"id"`
	Code             string     `json:"code"`
	Status           string     `json:"status"` // pending | confirmed | checked_in | completed | cancelled | no_show
	StartTime        time.Time  `json:"start_time"`
	EndTime          time.Time  `json:"end_time"`
	DurationMinutes  int        `json:"duration_minutes"`
	StartSoC         int32      `json:"start_soc"`
	TargetSoC        int32      `json:"target_soc"`
	EstimatedKWh     float64    `json:"estimated_kwh"`
	EffectivePowerKW float64    `json:"effective_power_kw"`
	HoldExpiresAt    *time.Time `json:"hold_expires_at"`
	PIN              *string    `json:"pin"`      // shown once the booking is confirmed
	QRToken          *string    `json:"qr_token"` // encoded in the check-in QR code; same visibility as the PIN
	CheckinMethod    *string    `json:"checkin_method"`
	ConfirmedAt      *time.Time `json:"confirmed_at"`
	CheckedInAt      *time.Time `json:"checked_in_at"`
	CompletedAt      *time.Time `json:"completed_at"`
	CancelledAt      *time.Time `json:"cancelled_at"`
	CancelReason     *string    `json:"cancel_reason"`
	CreatedAt        time.Time  `json:"created_at"`

	Station   StationRef   `json:"station"`
	Charger   ChargerRef   `json:"charger"`
	Connector ConnectorRef `json:"connector"`
	Vehicle   VehicleRef   `json:"vehicle"`

	// Cancellation policy, for confirmed bookings: free until FreeCancelUntil, after that a
	// cancellation counts as a no-show strike. CanCancel is false once the booking has ended.
	CanCancel       bool       `json:"can_cancel"`
	FreeCancelUntil *time.Time `json:"free_cancel_until"`

	// Check-in window, for confirmed bookings.
	CheckInOpensAt  *time.Time `json:"checkin_opens_at"`
	CheckInClosesAt *time.Time `json:"checkin_closes_at"`

	// The charging session, once checked in (single-booking reads only).
	Session *SessionView `json:"session,omitempty"`
}

func toView(r db.GetReservationDetailRow, rules db.BookingRule, now time.Time) View {
	name := r.BrandName + " " + r.ModelName
	model := name
	if r.VehicleNickname != nil && *r.VehicleNickname != "" {
		name = *r.VehicleNickname
	}
	v := View{
		ID: r.ID, Code: r.Code, Status: r.Status, StartTime: r.StartTime, EndTime: r.EndTime,
		DurationMinutes: int(r.EndTime.Sub(r.StartTime).Minutes()), StartSoC: r.StartSoc, TargetSoC: r.TargetSoc,
		EstimatedKWh: r.EstimatedKwh, EffectivePowerKW: r.EffectivePowerKw, HoldExpiresAt: r.HoldExpiresAt,
		ConfirmedAt: r.ConfirmedAt, CheckedInAt: r.CheckedInAt, CompletedAt: r.CompletedAt,
		CancelledAt: r.CancelledAt, CancelReason: r.CancelReason, CreatedAt: r.CreatedAt, CheckinMethod: r.CheckinMethod,
		Station: StationRef{ID: r.StationID, Name: r.StationName, Address: r.StationAddress, City: r.StationCity,
			Lat: r.StationLat, Lng: r.StationLng, Phone: r.StationPhone},
		Charger:   ChargerRef{ID: r.ChargerID, Label: r.ChargerLabel, PowerKW: r.ChargerPowerKw, CurrentType: r.CurrentType},
		Connector: ConnectorRef{Code: r.ConnectorCode, Name: r.ConnectorName},
		Vehicle:   VehicleRef{ID: r.UserVehicleID, Name: name, Model: model, VariantName: r.VariantName, PlateNo: r.VehiclePlateNo},
	}
	if r.Status == "confirmed" || r.Status == "checked_in" {
		pin, qr := r.Pin, r.QrToken
		v.PIN, v.QRToken = &pin, &qr
	}
	if r.Status == "confirmed" {
		until := r.StartTime.Add(-time.Duration(rules.CancelCutoffMinutes) * time.Minute)
		v.FreeCancelUntil = &until
		v.CanCancel = now.Before(r.EndTime)
		opens, closes := CheckInWindow(r.StartTime, r.EndTime, rules.GraceMinutes)
		v.CheckInOpensAt, v.CheckInClosesAt = &opens, &closes
	}
	return v
}
