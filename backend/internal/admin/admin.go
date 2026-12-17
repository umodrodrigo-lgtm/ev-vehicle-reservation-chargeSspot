// Package admin contains the admin panel API (/api/v1/admin/*). Every route requires
// role=admin and a session started from the admin app (scope=admin). Every change is written
// to the audit log.
package admin

import (
	"context"
	"net/http"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"

	"github.com/chargespot/backend/internal/audit"
	"github.com/chargespot/backend/internal/charger"
	"github.com/chargespot/backend/internal/db"
	"github.com/chargespot/backend/internal/httpx"
	"github.com/chargespot/backend/internal/notification"
	"github.com/chargespot/backend/internal/reservation"
	"github.com/chargespot/backend/internal/ws"
)

// Notifier is the part of notification.Notifier admin actions use.
type Notifier interface {
	Send(ctx context.Context, userID uuid.UUID, m notification.Message)
}

type Handler struct {
	store    *db.Store
	audit    *audit.Logger
	bookings *reservation.Service
	chargers *charger.Service
	hub      *ws.Hub
	notify   Notifier
	loc      *time.Location
	userID   func(*gin.Context) uuid.UUID
}

type Deps struct {
	Store    *db.Store
	Audit    *audit.Logger
	Bookings *reservation.Service
	Chargers *charger.Service
	Hub      *ws.Hub
	Notify   Notifier
	Loc      *time.Location
	UserID   func(*gin.Context) uuid.UUID
}

func NewHandler(d Deps) *Handler {
	return &Handler{store: d.Store, audit: d.Audit, bookings: d.Bookings, chargers: d.Chargers, hub: d.Hub,
		notify: d.Notify, loc: d.Loc, userID: d.UserID}
}

// Register mounts every admin route on rg (already guarded by auth + role).
func (h *Handler) Register(rg *gin.RouterGroup) {
	NewSettingsHandler(h.store, h.audit, h.userID).Register(rg)

	rg.GET("/me", h.me)
	rg.GET("/dashboard", h.dashboard)

	rg.GET("/stations", h.listStations)
	rg.POST("/stations", h.createStation)
	rg.GET("/stations/:id", h.getStation)
	rg.PUT("/stations/:id", h.updateStation)
	rg.DELETE("/stations/:id", h.deleteStation)
	rg.POST("/stations/:id/chargers", h.createCharger)
	rg.PUT("/chargers/:id", h.updateCharger)
	rg.DELETE("/chargers/:id", h.deleteCharger)
	rg.GET("/chargers/:id/maintenance", h.listMaintenance)
	rg.POST("/chargers/:id/maintenance", h.createMaintenance)
	rg.DELETE("/maintenance/:id", h.deleteMaintenance)

	rg.GET("/reservations", h.listReservations)
	rg.GET("/reservations/export.csv", h.exportReservations)
	rg.GET("/reservations/:id", h.getReservation)
	rg.POST("/reservations/:id/cancel", h.cancelReservation)
	rg.POST("/reservations/:id/check-in", h.checkInReservation)
	rg.POST("/reservations/:id/stop", h.stopReservation)
	rg.GET("/sessions/active", h.activeSessions)

	rg.GET("/users", h.listUsers)
	rg.GET("/users/:id", h.getUser)
	rg.PATCH("/users/:id", h.updateUser)
	rg.DELETE("/users/:id", h.deleteUser)
	rg.GET("/phone-verifications", h.listPhoneVerifications)
	rg.GET("/phone-verifications/summary", h.phoneVerificationSummary)

	rg.GET("/catalog/variants", h.listVariants)
	rg.POST("/catalog/variants", h.createVariant)
	rg.PUT("/catalog/variants/:id", h.updateVariant)
	rg.GET("/vehicle-requests", h.listVehicleRequests)
	rg.POST("/vehicle-requests/:id/resolve", h.resolveVehicleRequest)

	rg.GET("/reviews", h.listReviews)
	rg.PATCH("/reviews/:id", h.updateReview)
	rg.GET("/reports", h.listReports)
	rg.PATCH("/reports/:id", h.updateReport)
	rg.GET("/messages", h.listMessages)
	rg.PATCH("/messages/:id", h.updateMessage)
	rg.GET("/audit", h.listAudit)
}

// ===== helpers =====

func (h *Handler) log(c *gin.Context, action, entity string, id any, meta map[string]any) {
	actor := h.userID(c)
	eid := ""
	switch v := id.(type) {
	case uuid.UUID:
		eid = v.String()
	case string:
		eid = v
	}
	h.audit.Log(c.Request.Context(), audit.Entry{ActorID: &actor, Action: action, Entity: entity, EntityID: eid,
		IP: c.ClientIP(), Metadata: meta})
}

// q returns a trimmed query parameter, or nil when empty.
func q(c *gin.Context, name string) *string {
	if v := strings.TrimSpace(c.Query(name)); v != "" {
		return &v
	}
	return nil
}

// qOneOf is q restricted to allowed values (anything else is a 422).
func qOneOf(c *gin.Context, name string, allowed ...string) (*string, bool) {
	v := q(c, name)
	if v == nil {
		return nil, true
	}
	for _, a := range allowed {
		if *v == a {
			return v, true
		}
	}
	httpx.Fail(c, httpx.Validation(map[string]any{name: "Must be one of: " + strings.Join(allowed, ", ") + "."}))
	return nil, false
}

func qUUID(c *gin.Context, name string) (*uuid.UUID, bool) {
	v := q(c, name)
	if v == nil {
		return nil, true
	}
	id, err := uuid.Parse(*v)
	if err != nil {
		httpx.Fail(c, httpx.Validation(map[string]any{name: "Must be an id."}))
		return nil, false
	}
	return &id, true
}

// qDate parses a local YYYY-MM-DD; end=true returns the start of the next day.
func (h *Handler) qDate(c *gin.Context, name string, end bool) (*time.Time, bool) {
	v := q(c, name)
	if v == nil {
		return nil, true
	}
	d, err := time.ParseInLocation("2006-01-02", *v, h.loc)
	if err != nil {
		httpx.Fail(c, httpx.Validation(map[string]any{name: "Use the format YYYY-MM-DD."}))
		return nil, false
	}
	if end {
		d = d.AddDate(0, 0, 1)
	}
	d = d.UTC()
	return &d, true
}

func trimPtr(s *string) *string {
	if s == nil {
		return nil
	}
	t := strings.TrimSpace(*s)
	if t == "" {
		return nil
	}
	return &t
}

func (h *Handler) me(c *gin.Context) {
	u, err := h.store.GetUserByID(c.Request.Context(), h.userID(c))
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"id": u.ID, "full_name": u.FullName, "email": u.Email, "role": u.Role})
}
