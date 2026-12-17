package admin

import (
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"

	"github.com/chargespot/backend/internal/db"
	"github.com/chargespot/backend/internal/httpx"
	"github.com/chargespot/backend/internal/notification"
	"github.com/chargespot/backend/internal/user"
)

func (h *Handler) listUsers(c *gin.Context) {
	role, ok := qOneOf(c, "role", "client", "admin")
	if !ok {
		return
	}
	status, ok := qOneOf(c, "status", "active", "blocked")
	if !ok {
		return
	}
	phone, ok := qOneOf(c, "phone", "verified", "unverified")
	if !ok {
		return
	}
	var phoneVerified *bool
	if phone != nil {
		v := *phone == "verified"
		phoneVerified = &v
	}
	p := httpx.ParsePage(c)
	ctx := c.Request.Context()
	rows, err := h.store.ListUsers(ctx, db.ListUsersParams{Role: role, Status: status, PhoneVerified: phoneVerified, Search: q(c, "q"), Lim: p.Limit(), Off: p.Offset()})
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	total, err := h.store.CountUsers(ctx, db.CountUsersParams{Role: role, Status: status, PhoneVerified: phoneVerified, Search: q(c, "q")})
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	out := make([]user.Public, 0, len(rows))
	for _, u := range rows {
		out = append(out, user.ToPublic(u)) // never the password hash
	}
	c.JSON(http.StatusOK, httpx.NewList(out, p, total))
}

func (h *Handler) getUser(c *gin.Context) {
	id, ok := httpx.ParamUUID(c, "id", "User")
	if !ok {
		return
	}
	h.writeUser(c, id)
}

func (h *Handler) writeUser(c *gin.Context, id uuid.UUID) {
	ctx := c.Request.Context()
	u, err := h.store.GetUserByID(ctx, id)
	if err != nil {
		if db.IsNotFound(err) {
			httpx.Fail(c, httpx.NotFound("User"))
			return
		}
		httpx.Fail(c, err)
		return
	}
	stats, err := h.store.AdminUserStats(ctx, id)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	vehicles, err := h.store.ListUserVehicles(ctx, db.ListUserVehiclesParams{UserID: id})
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"user": user.ToPublic(u), "stats": stats, "vehicles": vehicles})
}

type userPatch struct {
	Status       *string `json:"status" validate:"omitempty,oneof=active blocked"`
	ClearStrikes bool    `json:"clear_strikes"`
	Reason       *string `json:"reason" validate:"omitempty,max=300"`
}

// updateUser blocks/unblocks an account or clears its missed-booking strikes. Blocking signs
// the user out everywhere and cancels their upcoming bookings.
func (h *Handler) updateUser(c *gin.Context) {
	id, ok := httpx.ParamUUID(c, "id", "User")
	if !ok {
		return
	}
	var in userPatch
	if err := httpx.BindJSON(c, &in); err != nil {
		httpx.Fail(c, err)
		return
	}
	actor := h.userID(c)
	ctx := c.Request.Context()
	u, err := h.store.GetUserByID(ctx, id)
	if err != nil {
		if db.IsNotFound(err) {
			httpx.Fail(c, httpx.NotFound("User"))
			return
		}
		httpx.Fail(c, err)
		return
	}
	reason := ""
	if r := trimPtr(in.Reason); r != nil {
		reason = *r
	}
	if in.Status != nil && *in.Status != u.Status {
		if id == actor {
			httpx.Fail(c, httpx.Conflict("self_block", "You can’t block your own account."))
			return
		}
		if _, err := h.store.SetUserStatus(ctx, db.SetUserStatusParams{ID: id, Status: *in.Status}); err != nil {
			httpx.Fail(c, err)
			return
		}
		meta := map[string]any{"from": u.Status, "to": *in.Status, "reason": reason}
		if *in.Status == "blocked" {
			if err := h.store.RevokeAllUserRefreshTokens(ctx, id); err != nil {
				httpx.Fail(c, err)
				return
			}
			meta["cancelled_bookings"] = h.cancelUpcoming(c, id)
		} else {
			h.notify.Send(ctx, id, notification.Message{Type: "account", Title: "Your account is active again",
				Body: "You can sign in and book chargers again.", Link: "/app"})
		}
		h.log(c, "user.status", "user", id, meta)
	}
	if in.ClearStrikes {
		if _, err := h.store.ResetUserStrikes(ctx, id); err != nil {
			httpx.Fail(c, err)
			return
		}
		h.log(c, "user.clear_strikes", "user", id, map[string]any{"strikes": u.NoShowStrikes, "blocked_until": u.BookingBlockedUntil})
		if u.NoShowStrikes > 0 || u.BookingBlockedUntil != nil {
			h.notify.Send(ctx, id, notification.Message{Type: "account", Title: "Missed-booking strikes cleared",
				Body: "ChargeSpot cleared your missed-booking strikes. You can book again.", Link: "/app/bookings"})
		}
	}
	h.writeUser(c, id)
}

// cancelUpcoming cancels a blocked user's upcoming bookings so the chargers free up.
func (h *Handler) cancelUpcoming(c *gin.Context, userID uuid.UUID) int {
	ctx := c.Request.Context()
	now := time.Now().UTC()
	from := now.Add(-24 * time.Hour)
	n := 0
	for _, st := range []string{"confirmed", "pending"} {
		status := st
		rows, err := h.store.AdminListReservations(ctx, db.AdminListReservationsParams{UserID: &userID, Status: &status, FromTime: &from, Lim: 100})
		if err != nil {
			continue
		}
		for _, r := range rows {
			if !r.EndTime.After(now) {
				continue
			}
			if _, err := h.bookings.AdminCancel(ctx, h.userID(c), r.ID, "Account blocked"); err == nil {
				n++
			}
		}
	}
	return n
}

// deleteUser deletes an account. An account without bookings is removed with everything tied to
// it. One with booking history is anonymised instead, because bookings, charging sessions and
// charger records must keep pointing at it: name, email, phone and password are wiped, sign-in is
// locked, upcoming bookings are cancelled, personal extras (reviews, favourites, notifications,
// sessions, phone verifications) are removed, and it no longer appears in the user list.
func (h *Handler) deleteUser(c *gin.Context) {
	id, ok := httpx.ParamUUID(c, "id", "User")
	if !ok {
		return
	}
	if id == h.userID(c) {
		httpx.Fail(c, httpx.Conflict("self_delete", "You can’t delete your own account."))
		return
	}
	ctx := c.Request.Context()
	u, err := h.store.GetUserByID(ctx, id)
	if err != nil || u.DeletedAt != nil {
		if err == nil || db.IsNotFound(err) {
			httpx.Fail(c, httpx.NotFound("User"))
			return
		}
		httpx.Fail(c, err)
		return
	}
	if u.Role == "admin" && u.Status == "active" {
		role, status := "admin", "active"
		admins, err := h.store.CountUsers(ctx, db.CountUsersParams{Role: &role, Status: &status})
		if err != nil {
			httpx.Fail(c, err)
			return
		}
		if admins <= 1 {
			httpx.Fail(c, httpx.Conflict("last_admin", "This is the only active admin account. Add another admin first."))
			return
		}
	}
	bookings, err := h.store.CountAllUserReservations(ctx, id)
	if err != nil {
		httpx.Fail(c, err)
		return
	}

	if bookings == 0 {
		n, err := h.store.DeleteUser(ctx, id)
		if err != nil {
			httpx.Fail(c, err)
			return
		}
		if n == 1 {
			h.log(c, "user.delete", "user", id, map[string]any{"mode": "deleted", "role": u.Role})
			c.JSON(http.StatusOK, gin.H{"mode": "deleted", "bookings": 0, "cancelled_bookings": 0})
			return
		}
		// A booking was made in the meantime: anonymise instead.
	}

	cancelled := h.cancelUpcoming(c, id)
	err = h.store.ExecTx(ctx, func(q *db.Queries) error {
		if _, err := q.AnonymizeUser(ctx, db.AnonymizeUserParams{
			ID:    id,
			Email: "deleted-" + id.String() + "@deleted.invalid",
			// Not a valid password hash, so no password can ever match it.
			PasswordHash: "!deleted",
		}); err != nil {
			return err
		}
		return q.DeleteUserPersonalData(ctx, id)
	})
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	h.log(c, "user.delete", "user", id, map[string]any{"mode": "anonymized", "role": u.Role, "bookings": bookings, "cancelled_bookings": cancelled})
	c.JSON(http.StatusOK, gin.H{"mode": "anonymized", "bookings": bookings, "cancelled_bookings": cancelled})
}
