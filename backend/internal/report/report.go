// Package report lets signed-in drivers report a problem at a station ("charger fault",
// "bay blocked", ...). Admins work through the reports in the admin panel.
package report

import (
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"

	"github.com/chargespot/backend/internal/db"
	"github.com/chargespot/backend/internal/httpx"
	"github.com/chargespot/backend/internal/ws"
)

// MaxPerDay caps reports per user per 24 hours (spam guard).
const MaxPerDay = 10

type Handler struct {
	store  *db.Store
	hub    *ws.Hub
	userID func(*gin.Context) uuid.UUID
}

func NewHandler(store *db.Store, hub *ws.Hub, userID func(*gin.Context) uuid.UUID) *Handler {
	return &Handler{store: store, hub: hub, userID: userID}
}

func (h *Handler) Register(rg *gin.RouterGroup) {
	rg.POST("/me/reports", h.create)
	rg.GET("/me/reports", h.list)
}

type createInput struct {
	StationID     uuid.UUID  `json:"station_id" validate:"required"`
	ChargerID     *uuid.UUID `json:"charger_id"`
	ReservationID *uuid.UUID `json:"reservation_id"`
	Type          string     `json:"type" validate:"required,oneof=charger_fault connector_damaged bay_blocked safety wrong_info other"`
	Description   string     `json:"description" validate:"required,min=10,max=2000"`
}

func (h *Handler) create(c *gin.Context) {
	var in createInput
	if err := httpx.BindJSON(c, &in); err != nil {
		httpx.Fail(c, err)
		return
	}
	in.Description = strings.TrimSpace(in.Description)
	if len(in.Description) < 10 {
		httpx.Fail(c, httpx.Validation(map[string]any{"description": "Tell us a little more (at least 10 characters)."}))
		return
	}
	ctx, uid := c.Request.Context(), h.userID(c)
	if ok, err := h.store.StationExists(ctx, in.StationID); err != nil {
		httpx.Fail(c, err)
		return
	} else if !ok {
		httpx.Fail(c, httpx.NotFound("Station"))
		return
	}
	if in.ChargerID != nil {
		ok, err := h.store.ChargerBelongsToStation(ctx, db.ChargerBelongsToStationParams{ChargerID: *in.ChargerID, StationID: in.StationID})
		if err != nil {
			httpx.Fail(c, err)
			return
		}
		if !ok {
			httpx.Fail(c, httpx.Validation(map[string]any{"charger_id": "That charger isn’t at this station."}))
			return
		}
	}
	if in.ReservationID != nil {
		ok, err := h.store.UserReservationAtStation(ctx, db.UserReservationAtStationParams{
			ReservationID: *in.ReservationID, UserID: uid, StationID: in.StationID})
		if err != nil {
			httpx.Fail(c, err)
			return
		}
		if !ok {
			httpx.Fail(c, httpx.Validation(map[string]any{"reservation_id": "That booking isn’t yours or isn’t at this station."}))
			return
		}
	}
	if n, err := h.store.CountUserOpenReportsToday(ctx, uid); err != nil {
		httpx.Fail(c, err)
		return
	} else if n >= MaxPerDay {
		httpx.Fail(c, httpx.New(http.StatusTooManyRequests, "too_many_reports", "You’ve sent a lot of reports today. Please try again tomorrow."))
		return
	}
	r, err := h.store.CreateIssueReport(ctx, db.CreateIssueReportParams{
		UserID: uid, StationID: in.StationID, ChargerID: in.ChargerID, ReservationID: in.ReservationID,
		Type: in.Type, Description: in.Description,
	})
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	h.hub.ToAdmins(ws.Event{Type: ws.AdminActivity, Data: map[string]any{"kind": "report", "id": r.ID, "type": r.Type}})
	c.JSON(http.StatusCreated, r)
}

func (h *Handler) list(c *gin.Context) {
	rows, err := h.store.ListUserIssueReports(c.Request.Context(), h.userID(c))
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"data": rows})
}
