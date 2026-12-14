package station

import (
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"

	"github.com/chargespot/backend/internal/httpx"
	"github.com/chargespot/backend/internal/vehicle"
)

type Handler struct {
	svc      *Service
	vehicles *vehicle.Service
	// userID returns the caller if authenticated (zero UUID otherwise); routes using it
	// must sit behind OptionalAuth or RequireAuth.
	userID func(*gin.Context) uuid.UUID
}

func NewHandler(svc *Service, vehicles *vehicle.Service, userID func(*gin.Context) uuid.UUID) *Handler {
	return &Handler{svc: svc, vehicles: vehicles, userID: userID}
}

// RegisterPublic mounts read endpoints; `optionalAuth` lets signed-in users get favorites and
// their own vehicle's compatibility.
func (h *Handler) RegisterPublic(rg *gin.RouterGroup, optionalAuth gin.HandlerFunc) {
	rg.GET("/connector-types", h.connectorTypes)
	g := rg.Group("/stations", optionalAuth)
	g.GET("", h.search)
	g.GET("/cities", h.cities)
	g.GET("/:id", h.get)
	g.GET("/:id/chargers", h.chargers)
}

// RegisterMe mounts favorites on an authenticated group.
func (h *Handler) RegisterMe(rg *gin.RouterGroup) {
	rg.GET("/me/favorites", h.favorites)
	rg.PUT("/me/favorites/:station_id", h.addFavorite)
	rg.DELETE("/me/favorites/:station_id", h.removeFavorite)
}

func (h *Handler) caller(c *gin.Context) *uuid.UUID {
	if id := h.userID(c); id != uuid.Nil {
		return &id
	}
	return nil
}

// ResolveSpec reads ?vehicle_id (a signed-in user's vehicle) or ?variant_id (any catalog
// variant, works without login). Returns ok=false after writing an error response.
func (h *Handler) ResolveSpec(c *gin.Context) (*vehicle.Spec, bool) {
	if raw := c.Query("vehicle_id"); raw != "" {
		uid := h.caller(c)
		if uid == nil {
			httpx.Fail(c, httpx.Unauthorized("Sign in to use your saved vehicles."))
			return nil, false
		}
		id, err := uuid.Parse(raw)
		if err != nil {
			httpx.Fail(c, httpx.Validation(map[string]any{"vehicle_id": "Must be a valid id."}))
			return nil, false
		}
		v, err := h.vehicles.GetMine(c.Request.Context(), *uid, id)
		if err != nil {
			httpx.Fail(c, err)
			return nil, false
		}
		spec := v.Spec()
		return &spec, true
	}
	if raw := c.Query("variant_id"); raw != "" {
		id, err := uuid.Parse(raw)
		if err != nil {
			httpx.Fail(c, httpx.Validation(map[string]any{"variant_id": "Must be a valid id."}))
			return nil, false
		}
		v, err := h.vehicles.GetVariant(c.Request.Context(), id)
		if err != nil {
			httpx.Fail(c, err)
			return nil, false
		}
		spec := v.Spec()
		return &spec, true
	}
	return nil, true
}

func parseSearch(c *gin.Context) (SearchInput, error) {
	in := SearchInput{Q: c.Query("q"), City: c.Query("city"), At: time.Now().UTC()}
	details := map[string]any{}
	float := func(name string) *float64 {
		raw := c.Query(name)
		if raw == "" {
			return nil
		}
		v, err := strconv.ParseFloat(raw, 64)
		if err != nil {
			details[name] = "Must be a number."
			return nil
		}
		return &v
	}
	boolean := func(name string) bool {
		v, _ := strconv.ParseBool(c.Query(name))
		return v
	}
	in.Lat, in.Lng = float("lat"), float("lng")
	in.RadiusKM = float("radius_km")
	in.MinPowerKW = float("min_power_kw")
	if in.Lat != nil && (*in.Lat < -90 || *in.Lat > 90) {
		details["lat"] = "Must be between -90 and 90."
	}
	if in.Lng != nil && (*in.Lng < -180 || *in.Lng > 180) {
		details["lng"] = "Must be between -180 and 180."
	}
	if (in.Lat == nil) != (in.Lng == nil) {
		details["lat"] = "Provide both lat and lng."
	}
	if raw := c.Query("connector"); raw != "" {
		in.Connectors = strings.Split(raw, ",")
	}
	switch cur := strings.ToUpper(c.Query("current")); cur {
	case "", "AC", "DC":
		in.Current = cur
	default:
		details["current"] = "Must be AC or DC."
	}
	in.OpenNow = boolean("open_now")
	in.AvailableNow = boolean("available") || boolean("available_now")
	in.Page = httpx.ParsePageMax(c, 500) // the map shows every match
	if v, err := strconv.Atoi(c.Query("page_size")); err == nil && v > 100 {
		in.Page.PageSize = min(v, 200) // map views may load up to 200 markers at once
	}
	if len(details) > 0 {
		return in, httpx.Validation(details)
	}
	return in, nil
}

func (h *Handler) search(c *gin.Context) {
	in, err := parseSearch(c)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	spec, ok := h.ResolveSpec(c)
	if !ok {
		return
	}
	in.Spec = spec
	in.UserID = h.caller(c)
	out, err := h.svc.Search(c.Request.Context(), in)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	c.JSON(http.StatusOK, out)
}

func (h *Handler) get(c *gin.Context) {
	id, ok := httpx.ParamUUID(c, "id", "Station")
	if !ok {
		return
	}
	spec, ok := h.ResolveSpec(c)
	if !ok {
		return
	}
	d, err := h.svc.Get(c.Request.Context(), id, h.caller(c), spec, time.Now().UTC())
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	c.JSON(http.StatusOK, d)
}

func (h *Handler) chargers(c *gin.Context) {
	id, ok := httpx.ParamUUID(c, "id", "Station")
	if !ok {
		return
	}
	spec, ok := h.ResolveSpec(c)
	if !ok {
		return
	}
	d, err := h.svc.Get(c.Request.Context(), id, nil, spec, time.Now().UTC())
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"data": d.Chargers})
}

func (h *Handler) cities(c *gin.Context) {
	out, err := h.svc.Cities(c.Request.Context())
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"data": out})
}

func (h *Handler) connectorTypes(c *gin.Context) {
	out, err := h.svc.ConnectorTypes(c.Request.Context())
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	c.Header("Cache-Control", "public, max-age=300")
	c.JSON(http.StatusOK, gin.H{"data": out})
}

func (h *Handler) favorites(c *gin.Context) {
	in, err := parseSearch(c)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	in.UserID = h.caller(c)
	in.FavoritesOnly = true
	out, err := h.svc.Search(c.Request.Context(), in)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	c.JSON(http.StatusOK, out)
}

func (h *Handler) addFavorite(c *gin.Context) {
	id, ok := httpx.ParamUUID(c, "station_id", "Station")
	if !ok {
		return
	}
	if err := h.svc.AddFavorite(c.Request.Context(), h.userID(c), id); err != nil {
		httpx.Fail(c, err)
		return
	}
	c.Status(http.StatusNoContent)
}

func (h *Handler) removeFavorite(c *gin.Context) {
	id, ok := httpx.ParamUUID(c, "station_id", "Station")
	if !ok {
		return
	}
	if err := h.svc.RemoveFavorite(c.Request.Context(), h.userID(c), id); err != nil {
		httpx.Fail(c, err)
		return
	}
	c.Status(http.StatusNoContent)
}
