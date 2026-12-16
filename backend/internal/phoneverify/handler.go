package phoneverify

import (
	"crypto/subtle"
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"

	"github.com/chargespot/backend/internal/httpx"
	"github.com/chargespot/backend/internal/user"
)

// EventsSecretHeader carries the shared secret on voice-service callbacks.
const EventsSecretHeader = "X-Voice-Secret"

type Handler struct {
	svc    *Service
	userID func(*gin.Context) uuid.UUID
}

func NewHandler(svc *Service, userID func(*gin.Context) uuid.UUID) *Handler {
	return &Handler{svc: svc, userID: userID}
}

// RegisterMe mounts the verify-page routes on a signed-in group that is NOT behind the
// verified-phone gate. `limit` is the per-IP auth limiter.
func (h *Handler) RegisterMe(rg *gin.RouterGroup, limit gin.HandlerFunc) {
	g := rg.Group("/auth/phone")
	g.GET("/status", h.status)
	g.POST("/call", limit, h.call)
	g.POST("/verify", limit, h.verify)
}

// RegisterEvents mounts the callback the voice service reports call progress to. It is
// protected by a shared secret and is meant to be reachable from the voice server only.
func (h *Handler) RegisterEvents(r gin.IRouter, secret string) {
	r.POST("/internal/voice/events", requireSecret(secret), h.event)
}

func (h *Handler) status(c *gin.Context) {
	v, err := h.svc.Status(c.Request.Context(), h.userID(c))
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	c.Header("Cache-Control", "no-store")
	c.JSON(http.StatusOK, v)
}

func (h *Handler) call(c *gin.Context) {
	v, err := h.svc.StartCall(c.Request.Context(), h.userID(c), c.ClientIP())
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	c.JSON(http.StatusAccepted, v)
}

func (h *Handler) verify(c *gin.Context) {
	var in struct {
		Code string `json:"code" validate:"required,max=8"`
	}
	if err := httpx.BindJSON(c, &in); err != nil {
		httpx.Fail(c, err)
		return
	}
	u, err := h.svc.Verify(c.Request.Context(), h.userID(c), in.Code, c.ClientIP())
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"user": user.ToPublic(u)})
}

func (h *Handler) event(c *gin.Context) {
	var ev Event
	if err := httpx.BindJSON(c, &ev); err != nil {
		httpx.Fail(c, err)
		return
	}
	if err := h.svc.HandleEvent(c.Request.Context(), ev); err != nil {
		httpx.Fail(c, err)
		return
	}
	c.Status(http.StatusNoContent)
}

func requireSecret(secret string) gin.HandlerFunc {
	return func(c *gin.Context) {
		got := c.GetHeader(EventsSecretHeader)
		if got == "" || subtle.ConstantTimeCompare([]byte(got), []byte(secret)) != 1 {
			httpx.Fail(c, httpx.Unauthorized("Invalid voice service secret."))
			return
		}
		c.Next()
	}
}
