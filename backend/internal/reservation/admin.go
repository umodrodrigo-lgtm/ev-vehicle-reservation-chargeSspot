package reservation

import (
	"context"
	"fmt"
	"strings"

	"github.com/google/uuid"

	"github.com/chargespot/backend/internal/db"
	"github.com/chargespot/backend/internal/notification"
)

// Admin actions on any booking. They never add strikes to the driver.

// AdminView is a booking as an admin sees it: the owner's view plus who booked it.
type AdminView struct {
	View
	User AdminUserRef `json:"user"`
}

type AdminUserRef struct {
	ID            uuid.UUID `json:"id"`
	FullName      string    `json:"full_name"`
	Email         string    `json:"email"`
	Phone         *string   `json:"phone"`
	Status        string    `json:"status"`
	NoShowStrikes int32     `json:"no_show_strikes"`
}

func (s *Service) AdminGet(ctx context.Context, id uuid.UUID) (AdminView, error) {
	owner, err := s.ownerOf(ctx, id)
	if err != nil {
		return AdminView{}, err
	}
	v, err := s.Get(ctx, owner, id)
	if err != nil {
		return AdminView{}, err
	}
	u, err := s.store.GetUserByID(ctx, owner)
	if err != nil {
		return AdminView{}, err
	}
	return AdminView{View: v, User: AdminUserRef{ID: u.ID, FullName: u.FullName, Email: u.Email, Phone: u.Phone,
		Status: u.Status, NoShowStrikes: u.NoShowStrikes}}, nil
}

// AdminCancel cancels a hold or confirmed booking on the operator's behalf (no strike) and
// tells the driver why.
func (s *Service) AdminCancel(ctx context.Context, actorID, id uuid.UUID, reason string) (AdminView, error) {
	reason = strings.TrimSpace(reason)
	var r *string
	if reason != "" {
		r = &reason
	}
	err := s.store.ExecTx(ctx, func(q *db.Queries) error {
		owner, err := q.GetReservationOwner(ctx, id)
		if err != nil {
			if db.IsNotFound(err) {
				return ErrNotFound
			}
			return err
		}
		res, err := q.GetUserReservationForUpdate(ctx, db.GetUserReservationForUpdateParams{ID: id, UserID: owner})
		if err != nil {
			return err
		}
		if res.Status == "checked_in" {
			return ErrStillCharging
		}
		if (res.Status != "confirmed" && res.Status != "pending") || !s.now().Before(res.EndTime) {
			return ErrNotCancellable
		}
		_, err = q.CancelReservation(ctx, db.CancelReservationParams{ID: id, CancelledBy: &actorID, CancelReason: r})
		return err
	})
	if err != nil {
		return AdminView{}, err
	}
	v, err := s.AdminGet(ctx, id)
	if err != nil {
		return AdminView{}, err
	}
	s.publish(v.User.ID, v.ID, v.Status, v.Charger.ID, v.Station.ID)
	body := fmt.Sprintf("We’re sorry: ChargeSpot had to cancel your booking %s at %s (%s).",
		v.Code, v.Station.Name, s.fmtTime(v.StartTime))
	if reason != "" {
		body += " Reason: " + reason + "."
	}
	body += " This doesn’t count against you. Please book another slot."
	s.notify.Send(ctx, v.User.ID, notification.Message{
		Type: "booking_cancelled", Title: "Booking cancelled by ChargeSpot · " + v.Code, Body: body,
		Data: map[string]any{"reservation_id": v.ID, "code": v.Code, "by_admin": true},
		Link: "/app/bookings/" + v.ID.String(),
	})
	return v, nil
}

// AdminCheckIn checks a booking in on the driver's behalf (e.g. their phone died).
func (s *Service) AdminCheckIn(ctx context.Context, id uuid.UUID) (AdminView, error) {
	if _, err := s.checkIn(ctx, id, "admin", func(db.GetReservationForCheckInRow) error { return nil }); err != nil {
		return AdminView{}, err
	}
	return s.AdminGet(ctx, id)
}

// AdminStop ends a running charging session.
func (s *Service) AdminStop(ctx context.Context, id uuid.UUID) (AdminView, error) {
	v, err := s.AdminGet(ctx, id)
	if err != nil {
		return AdminView{}, err
	}
	cs, err := s.runningSession(ctx, id)
	if err != nil {
		return AdminView{}, err
	}
	if _, err := s.endSession(ctx, cs, "stopped", "admin_stopped", v.EndTime); err != nil {
		return AdminView{}, err
	}
	return s.AdminGet(ctx, id)
}

// LiveSession is a running session for the admin "Live charging" board.
type LiveSession struct {
	SessionView
	Code         string    `json:"code"`
	UserID       uuid.UUID `json:"user_id"`
	UserName     string    `json:"user_name"`
	StationID    uuid.UUID `json:"station_id"`
	StationName  string    `json:"station_name"`
	ChargerID    uuid.UUID `json:"charger_id"`
	ChargerLabel string    `json:"charger_label"`
}

func (s *Service) ActiveSessions(ctx context.Context) ([]LiveSession, error) {
	rows, err := s.store.AdminActiveSessions(ctx)
	if err != nil {
		return nil, err
	}
	now := s.now()
	out := make([]LiveSession, 0, len(rows))
	for _, r := range rows {
		cs := db.ChargingSession{ID: r.ID, ReservationID: r.ReservationID, Status: r.Status, StartedAt: r.StartedAt,
			PowerKw: r.PowerKw, KwhDelivered: r.KwhDelivered, StartSoc: r.StartSoc, CurrentSoc: r.CurrentSoc,
			UsableBatteryKwh: r.UsableBatteryKwh, CurrentType: r.CurrentType, TargetSoc: r.TargetSoc}
		out = append(out, LiveSession{SessionView: s.sessionView(cs, r.EndTime, now), Code: r.Code, UserID: r.UserID,
			UserName: r.UserName, StationID: r.StationID, StationName: r.StationName, ChargerID: r.ChargerID,
			ChargerLabel: r.ChargerLabel})
	}
	return out, nil
}
