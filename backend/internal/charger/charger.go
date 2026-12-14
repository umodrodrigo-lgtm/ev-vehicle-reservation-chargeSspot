// Package charger exposes chargers with live status and per-vehicle compatibility.
// Admin CRUD for chargers arrives in Phase 7.
package charger

import (
	"context"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"

	"github.com/chargespot/backend/internal/db"
	"github.com/chargespot/backend/internal/httpx"
	"github.com/chargespot/backend/internal/vehicle"
)

// View is a charger as returned to clients.
type View struct {
	ID                uuid.UUID              `json:"id"`
	StationID         uuid.UUID              `json:"station_id"`
	StationName       string                 `json:"station_name,omitempty"`
	Label             string                 `json:"label"`
	PowerKW           float64                `json:"power_kw"`
	CurrentType       string                 `json:"current_type"`
	Status            string                 `json:"status"`      // admin-set: available | maintenance | offline
	LiveStatus        string                 `json:"live_status"` // available | reserved | charging | maintenance | offline
	Connectors        []string               `json:"connectors"`
	NextReservationAt *time.Time             `json:"next_reservation_at,omitempty"`
	Compatibility     *vehicle.Compatibility `json:"compatibility,omitempty"` // present when a vehicle was given
}

func (v View) info() vehicle.ChargerInfo {
	return vehicle.ChargerInfo{PowerKW: v.PowerKW, CurrentType: v.CurrentType, Connectors: v.Connectors}
}

// WithCompatibility fills Compatibility for spec (no-op when spec is nil).
func (v *View) WithCompatibility(spec *vehicle.Spec) {
	if spec == nil {
		return
	}
	c := vehicle.Check(*spec, v.info())
	v.Compatibility = &c
}

type Service struct{ store *db.Store }

func NewService(store *db.Store) *Service { return &Service{store: store} }

// ListByStation returns a station's chargers with live status at `at`.
func (s *Service) ListByStation(ctx context.Context, stationID uuid.UUID, at time.Time, spec *vehicle.Spec) ([]View, error) {
	rows, err := s.store.ListStationChargers(ctx, db.ListStationChargersParams{StationID: stationID, At: at})
	if err != nil {
		return nil, err
	}
	out := make([]View, 0, len(rows))
	for _, r := range rows {
		v := View{
			ID: r.ID, StationID: r.StationID, Label: r.Label, PowerKW: r.PowerKw, CurrentType: r.CurrentType,
			Status: r.Status, LiveStatus: r.LiveStatus, Connectors: r.Connectors, NextReservationAt: r.NextReservationAt,
		}
		v.WithCompatibility(spec)
		out = append(out, v)
	}
	return out, nil
}

func (s *Service) Get(ctx context.Context, id uuid.UUID, at time.Time, spec *vehicle.Spec) (View, error) {
	r, err := s.store.GetCharger(ctx, db.GetChargerParams{ID: id, At: at})
	if err != nil {
		if db.IsNotFound(err) {
			return View{}, httpx.NotFound("Charger")
		}
		return View{}, err
	}
	if r.StationStatus != "active" {
		return View{}, httpx.NotFound("Charger")
	}
	v := View{
		ID: r.ID, StationID: r.StationID, StationName: r.StationName, Label: r.Label, PowerKW: r.PowerKw,
		CurrentType: r.CurrentType, Status: r.Status, LiveStatus: r.LiveStatus, Connectors: r.Connectors,
	}
	v.WithCompatibility(spec)
	return v, nil
}

// SpecResolver turns ?vehicle_id / ?variant_id into a vehicle spec (implemented by station.Handler).
type SpecResolver func(*gin.Context) (*vehicle.Spec, bool)

type Handler struct {
	svc     *Service
	resolve SpecResolver
}

func NewHandler(svc *Service, resolve SpecResolver) *Handler {
	return &Handler{svc: svc, resolve: resolve}
}

func (h *Handler) Register(rg *gin.RouterGroup) {
	rg.GET("/chargers/:id", h.get)
}

func (h *Handler) get(c *gin.Context) {
	id, ok := httpx.ParamUUID(c, "id", "Charger")
	if !ok {
		return
	}
	spec, ok := h.resolve(c)
	if !ok {
		return
	}
	v, err := h.svc.Get(c.Request.Context(), id, time.Now().UTC(), spec)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	c.JSON(http.StatusOK, v)
}
