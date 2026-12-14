package reservation

import (
	"net/http"
	"strconv"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"

	"github.com/chargespot/backend/internal/httpx"
)

type Handler struct {
	svc    *Service
	userID func(*gin.Context) uuid.UUID
}

func NewHandler(svc *Service, userID func(*gin.Context) uuid.UUID) *Handler {
	return &Handler{svc: svc, userID: userID}
}

// RegisterPublic mounts the booking rules and charger availability (no sign-in needed).
func (h *Handler) RegisterPublic(rg *gin.RouterGroup) {
	rg.GET("/booking-rules", h.rules)
	rg.GET("/chargers/:id/availability", h.availability)
}

// RegisterMe mounts the signed-in user's booking endpoints.
func (h *Handler) RegisterMe(rg *gin.RouterGroup) {
	rg.POST("/me/reservations/quote", h.quote)
	rg.POST("/me/reservations", h.hold)
	rg.GET("/me/reservations", h.list)
	rg.GET("/me/reservations/:id", h.get)
	rg.POST("/me/reservations/:id/confirm", h.confirm)
	rg.POST("/me/reservations/:id/cancel", h.cancel)
	rg.DELETE("/me/reservations/:id", h.release)
	rg.POST("/me/reservations/:id/check-in", h.checkIn)
	rg.POST("/me/reservations/:id/stop", h.stop)
}

// RegisterKiosk mounts the charger-screen check-in endpoints (public, rate-limited): what a
// charger's touch screen or QR scanner would call.
func (h *Handler) RegisterKiosk(rg *gin.RouterGroup, limit gin.HandlerFunc) {
	rg.POST("/kiosk/chargers/:id/check-in", limit, h.kioskPIN)
	rg.POST("/kiosk/check-in", limit, h.kioskQR)
}

func (h *Handler) rules(c *gin.Context) {
	r, err := h.svc.Rules(c.Request.Context())
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	c.JSON(http.StatusOK, r)
}

func (h *Handler) availability(c *gin.Context) {
	id, ok := httpx.ParamUUID(c, "id", "Charger")
	if !ok {
		return
	}
	var dur int64
	if raw := c.Query("duration_minutes"); raw != "" {
		var err error
		if dur, err = strconv.ParseInt(raw, 10, 32); err != nil || dur <= 0 {
			httpx.Fail(c, httpx.Validation(map[string]any{"duration_minutes": "Must be a whole number of minutes."}))
			return
		}
	}
	a, err := h.svc.Availability(c.Request.Context(), id, c.Query("date"), int32(dur))
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	c.JSON(http.StatusOK, a)
}

func (h *Handler) quote(c *gin.Context) {
	var in QuoteInput
	if err := httpx.BindJSON(c, &in); err != nil {
		httpx.Fail(c, err)
		return
	}
	q, err := h.svc.Quote(c.Request.Context(), h.userID(c), in)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	c.JSON(http.StatusOK, q)
}

func (h *Handler) hold(c *gin.Context) {
	var in HoldInput
	if err := httpx.BindJSON(c, &in); err != nil {
		httpx.Fail(c, err)
		return
	}
	v, err := h.svc.Hold(c.Request.Context(), h.userID(c), in)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	c.JSON(http.StatusCreated, v)
}

func (h *Handler) list(c *gin.Context) {
	scope := c.DefaultQuery("scope", "upcoming")
	res, err := h.svc.List(c.Request.Context(), h.userID(c), scope, httpx.ParsePage(c))
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	c.JSON(http.StatusOK, res)
}

func (h *Handler) get(c *gin.Context) {
	id, ok := httpx.ParamUUID(c, "id", "Booking")
	if !ok {
		return
	}
	v, err := h.svc.Get(c.Request.Context(), h.userID(c), id)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	c.JSON(http.StatusOK, v)
}

func (h *Handler) confirm(c *gin.Context) {
	id, ok := httpx.ParamUUID(c, "id", "Booking")
	if !ok {
		return
	}
	v, err := h.svc.Confirm(c.Request.Context(), h.userID(c), id)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	c.JSON(http.StatusOK, v)
}

func (h *Handler) cancel(c *gin.Context) {
	id, ok := httpx.ParamUUID(c, "id", "Booking")
	if !ok {
		return
	}
	var in CancelInput
	if c.Request.ContentLength != 0 {
		if err := httpx.BindJSON(c, &in); err != nil {
			httpx.Fail(c, err)
			return
		}
	}
	res, err := h.svc.Cancel(c.Request.Context(), h.userID(c), id, in)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	c.JSON(http.StatusOK, res)
}

func (h *Handler) release(c *gin.Context) {
	id, ok := httpx.ParamUUID(c, "id", "Booking")
	if !ok {
		return
	}
	if err := h.svc.Release(c.Request.Context(), h.userID(c), id); err != nil {
		httpx.Fail(c, err)
		return
	}
	c.Status(http.StatusNoContent)
}

func (h *Handler) checkIn(c *gin.Context) {
	id, ok := httpx.ParamUUID(c, "id", "Booking")
	if !ok {
		return
	}
	v, err := h.svc.CheckIn(c.Request.Context(), h.userID(c), id)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	c.JSON(http.StatusOK, v)
}

func (h *Handler) stop(c *gin.Context) {
	id, ok := httpx.ParamUUID(c, "id", "Booking")
	if !ok {
		return
	}
	v, err := h.svc.Stop(c.Request.Context(), h.userID(c), id)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	c.JSON(http.StatusOK, v)
}

type kioskPINInput struct {
	PIN string `json:"pin" validate:"required,len=6,numeric"`
}

func (h *Handler) kioskPIN(c *gin.Context) {
	chargerID, ok := httpx.ParamUUID(c, "id", "Charger")
	if !ok {
		return
	}
	var in kioskPINInput
	if err := httpx.BindJSON(c, &in); err != nil {
		httpx.Fail(c, err)
		return
	}
	res, err := h.svc.KioskCheckInPIN(c.Request.Context(), chargerID, in.PIN)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	c.JSON(http.StatusOK, res)
}

type kioskQRInput struct {
	Token     string     `json:"token" validate:"required,max=100"`
	ChargerID *uuid.UUID `json:"charger_id"` // the scanning charger; omitted when scanned with a phone
}

func (h *Handler) kioskQR(c *gin.Context) {
	var in kioskQRInput
	if err := httpx.BindJSON(c, &in); err != nil {
		httpx.Fail(c, err)
		return
	}
	var charger uuid.UUID
	if in.ChargerID != nil {
		charger = *in.ChargerID
	}
	res, err := h.svc.KioskCheckInQR(c.Request.Context(), charger, in.Token)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	c.JSON(http.StatusOK, res)
}
