package admin

import (
	"encoding/csv"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/gin-gonic/gin"

	"github.com/chargespot/backend/internal/db"
	"github.com/chargespot/backend/internal/httpx"
)

var bookingStatuses = []string{"pending", "confirmed", "checked_in", "completed", "cancelled", "no_show"}

// exportLimit caps a CSV export.
const exportLimit = 5000

func (h *Handler) reservationFilters(c *gin.Context) (db.AdminListReservationsParams, bool) {
	var p db.AdminListReservationsParams
	var ok bool
	if p.Status, ok = qOneOf(c, "status", bookingStatuses...); !ok {
		return p, false
	}
	if p.StationID, ok = qUUID(c, "station_id"); !ok {
		return p, false
	}
	if p.UserID, ok = qUUID(c, "user_id"); !ok {
		return p, false
	}
	if p.FromTime, ok = h.qDate(c, "from", false); !ok {
		return p, false
	}
	if p.ToTime, ok = h.qDate(c, "to", true); !ok {
		return p, false
	}
	p.Search = q(c, "q")
	return p, true
}

func (h *Handler) listReservations(c *gin.Context) {
	f, ok := h.reservationFilters(c)
	if !ok {
		return
	}
	p := httpx.ParsePage(c)
	f.Lim, f.Off = p.Limit(), p.Offset()
	ctx := c.Request.Context()
	rows, err := h.store.AdminListReservations(ctx, f)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	total, err := h.store.AdminCountReservations(ctx, db.AdminCountReservationsParams{Status: f.Status, StationID: f.StationID,
		UserID: f.UserID, FromTime: f.FromTime, ToTime: f.ToTime, Search: f.Search})
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	c.JSON(http.StatusOK, httpx.NewList(rows, p, total))
}

// exportReservations streams the filtered bookings as CSV (times in local time).
func (h *Handler) exportReservations(c *gin.Context) {
	f, ok := h.reservationFilters(c)
	if !ok {
		return
	}
	f.Lim, f.Off = exportLimit, 0
	rows, err := h.store.AdminListReservations(c.Request.Context(), f)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	h.log(c, "reservation.export", "reservation", "", map[string]any{"rows": len(rows)})
	name := "chargespot-bookings-" + time.Now().In(h.loc).Format("2006-01-02") + ".csv"
	c.Header("Content-Type", "text/csv; charset=utf-8")
	c.Header("Content-Disposition", `attachment; filename="`+name+`"`)
	w := csv.NewWriter(c.Writer)
	_ = w.Write([]string{"code", "status", "start", "end", "station", "charger", "current", "customer", "email",
		"estimated_kwh", "delivered_kwh", "checked_in_at", "checkin_method", "created_at"})
	ts := func(t *time.Time) string {
		if t == nil {
			return ""
		}
		return t.In(h.loc).Format("2006-01-02 15:04")
	}
	for _, r := range rows {
		delivered := ""
		if r.KwhDelivered != nil {
			delivered = fmt.Sprintf("%.1f", *r.KwhDelivered)
		}
		method := ""
		if r.CheckinMethod != nil {
			method = *r.CheckinMethod
		}
		_ = w.Write([]string{r.Code, r.Status, ts(&r.StartTime), ts(&r.EndTime), csvSafe(r.StationName), csvSafe(r.ChargerLabel),
			r.CurrentType, csvSafe(r.UserName), csvSafe(r.UserEmail), fmt.Sprintf("%.1f", r.EstimatedKwh), delivered,
			ts(r.CheckedInAt), method, ts(&r.CreatedAt)})
	}
	w.Flush()
}

// csvSafe stops spreadsheet apps from treating a cell as a formula (CSV injection).
func csvSafe(s string) string {
	if s != "" && strings.ContainsRune("=+-@\t\r", rune(s[0])) {
		return "'" + s
	}
	return s
}

func (h *Handler) getReservation(c *gin.Context) {
	id, ok := httpx.ParamUUID(c, "id", "Booking")
	if !ok {
		return
	}
	v, err := h.bookings.AdminGet(c.Request.Context(), id)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	c.JSON(http.StatusOK, v)
}

type cancelInput struct {
	Reason string `json:"reason" validate:"required,min=3,max=300"`
}

func (h *Handler) cancelReservation(c *gin.Context) {
	id, ok := httpx.ParamUUID(c, "id", "Booking")
	if !ok {
		return
	}
	var in cancelInput
	if err := httpx.BindJSON(c, &in); err != nil {
		httpx.Fail(c, err)
		return
	}
	v, err := h.bookings.AdminCancel(c.Request.Context(), h.userID(c), id, in.Reason)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	h.log(c, "reservation.cancel", "reservation", id, map[string]any{"code": v.Code, "reason": in.Reason})
	c.JSON(http.StatusOK, v)
}

func (h *Handler) checkInReservation(c *gin.Context) {
	id, ok := httpx.ParamUUID(c, "id", "Booking")
	if !ok {
		return
	}
	v, err := h.bookings.AdminCheckIn(c.Request.Context(), id)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	h.log(c, "reservation.check_in", "reservation", id, map[string]any{"code": v.Code})
	c.JSON(http.StatusOK, v)
}

func (h *Handler) stopReservation(c *gin.Context) {
	id, ok := httpx.ParamUUID(c, "id", "Booking")
	if !ok {
		return
	}
	v, err := h.bookings.AdminStop(c.Request.Context(), id)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	h.log(c, "session.stop", "reservation", id, map[string]any{"code": v.Code})
	c.JSON(http.StatusOK, v)
}

func (h *Handler) activeSessions(c *gin.Context) {
	rows, err := h.bookings.ActiveSessions(c.Request.Context())
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"data": rows})
}
