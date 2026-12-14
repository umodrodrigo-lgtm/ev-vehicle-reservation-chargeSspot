// Package admin contains admin-only endpoints (role=admin, scope=admin). Phase 1 provides
// booking-rule settings; the remaining admin modules arrive in Phase 7.
package admin

import (
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"

	"github.com/chargespot/backend/internal/audit"
	"github.com/chargespot/backend/internal/db"
	"github.com/chargespot/backend/internal/httpx"
)

type SettingsHandler struct {
	store  *db.Store
	audit  *audit.Logger
	userID func(*gin.Context) uuid.UUID
}

func NewSettingsHandler(store *db.Store, audit *audit.Logger, userID func(*gin.Context) uuid.UUID) *SettingsHandler {
	return &SettingsHandler{store: store, audit: audit, userID: userID}
}

func (h *SettingsHandler) Register(rg *gin.RouterGroup) {
	rg.GET("/settings/booking-rules", h.get)
	rg.PUT("/settings/booking-rules", h.update)
}

type bookingRulesInput struct {
	SlotMinutes         int32 `json:"slot_minutes" validate:"required,oneof=5 10 15 20 30 60"`
	BufferMinutes       int32 `json:"buffer_minutes" validate:"gte=0,lte=60"`
	GraceMinutes        int32 `json:"grace_minutes" validate:"gte=0,lte=60"`
	MaxAdvanceDays      int32 `json:"max_advance_days" validate:"required,gte=1,lte=90"`
	CancelCutoffMinutes int32 `json:"cancel_cutoff_minutes" validate:"gte=0,lte=1440"`
	MaxStrikes          int32 `json:"max_strikes" validate:"required,gte=1,lte=10"`
	HoldMinutes         int32 `json:"hold_minutes" validate:"required,gte=1,lte=30"`
	BlockDays           int32 `json:"block_days" validate:"required,gte=1,lte=90"`
	MinBookingMinutes   int32 `json:"min_booking_minutes" validate:"required,gte=5"`
	MaxBookingMinutes   int32 `json:"max_booking_minutes" validate:"required,lte=720,gtefield=MinBookingMinutes"`
}

func (h *SettingsHandler) get(c *gin.Context) {
	r, err := h.store.GetBookingRules(c.Request.Context())
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	c.JSON(http.StatusOK, r)
}

func (h *SettingsHandler) update(c *gin.Context) {
	var in bookingRulesInput
	if err := httpx.BindJSON(c, &in); err != nil {
		httpx.Fail(c, err)
		return
	}
	actor := h.userID(c)
	before, err := h.store.GetBookingRules(c.Request.Context())
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	r, err := h.store.UpdateBookingRules(c.Request.Context(), db.UpdateBookingRulesParams{
		SlotMinutes: in.SlotMinutes, BufferMinutes: in.BufferMinutes, GraceMinutes: in.GraceMinutes,
		MaxAdvanceDays: in.MaxAdvanceDays, CancelCutoffMinutes: in.CancelCutoffMinutes, MaxStrikes: in.MaxStrikes,
		HoldMinutes: in.HoldMinutes, BlockDays: in.BlockDays, MinBookingMinutes: in.MinBookingMinutes,
		MaxBookingMinutes: in.MaxBookingMinutes, UpdatedBy: &actor,
	})
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	h.audit.Log(c.Request.Context(), audit.Entry{ActorID: &actor, Action: "settings.booking_rules.update",
		Entity: "booking_rules", EntityID: "1", IP: c.ClientIP(), Metadata: map[string]any{"before": before, "after": r}})
	c.JSON(http.StatusOK, r)
}
