package user

import (
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"

	"github.com/chargespot/backend/internal/httpx"
)

type Handler struct {
	svc    *Service
	userID func(*gin.Context) uuid.UUID
}

// NewHandler takes userID to read the authenticated user (avoids an import cycle with middleware).
func NewHandler(svc *Service, userID func(*gin.Context) uuid.UUID) *Handler {
	return &Handler{svc: svc, userID: userID}
}

// Register mounts /me routes on an authenticated group.
func (h *Handler) Register(rg *gin.RouterGroup) {
	rg.GET("/me", h.me)
	rg.PATCH("/me", h.update)
	rg.PUT("/me/password", h.changePassword)
}

func (h *Handler) me(c *gin.Context) {
	u, err := h.svc.Get(c.Request.Context(), h.userID(c))
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	c.JSON(http.StatusOK, ToPublic(u))
}

func (h *Handler) update(c *gin.Context) {
	var in UpdateProfileInput
	if err := httpx.BindJSON(c, &in); err != nil {
		httpx.Fail(c, err)
		return
	}
	u, err := h.svc.UpdateProfile(c.Request.Context(), h.userID(c), in)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	c.JSON(http.StatusOK, ToPublic(u))
}

func (h *Handler) changePassword(c *gin.Context) {
	var in ChangePasswordInput
	if err := httpx.BindJSON(c, &in); err != nil {
		httpx.Fail(c, err)
		return
	}
	if err := h.svc.ChangePassword(c.Request.Context(), h.userID(c), in, c.ClientIP()); err != nil {
		httpx.Fail(c, err)
		return
	}
	c.Status(http.StatusNoContent)
}
