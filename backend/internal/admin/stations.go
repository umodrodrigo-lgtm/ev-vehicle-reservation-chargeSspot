package admin

import (
	"encoding/json"
	"fmt"
	"net/http"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"

	"github.com/chargespot/backend/internal/db"
	"github.com/chargespot/backend/internal/httpx"
	"github.com/chargespot/backend/internal/ws"
)

// Stations live in Sri Lanka; coordinates outside this box are almost certainly typos.
const minLat, maxLat, minLng, maxLng = 5.7, 10.0, 79.4, 82.0

var (
	dayKeys     = []string{"mon", "tue", "wed", "thu", "fri", "sat", "sun"}
	hmPattern   = regexp.MustCompile(`^([01][0-9]|2[0-3]):[0-5][0-9]$`)
	amenityList = []string{"parking", "restroom", "cafe", "food", "wifi", "shopping", "convenience_store"}
)

type hoursRange struct {
	Open  string `json:"open"`
	Close string `json:"close"`
}

type stationInput struct {
	Name         string                  `json:"name" validate:"required,min=2,max=120"`
	Description  *string                 `json:"description" validate:"omitempty,max=1000"`
	Address      string                  `json:"address" validate:"required,min=3,max=200"`
	City         string                  `json:"city" validate:"required,min=2,max=60"`
	Lat          float64                 `json:"lat"`
	Lng          float64                 `json:"lng"`
	OpeningHours map[string][]hoursRange `json:"opening_hours" validate:"required"`
	Amenities    []string                `json:"amenities" validate:"max=12"`
	Phone        *string                 `json:"phone" validate:"omitempty,e164"`
	Status       string                  `json:"status" validate:"required,oneof=active disabled"`
}

// normalize validates the input and returns the opening-hours JSON to store.
func (in *stationInput) normalize() ([]byte, error) {
	in.Name, in.Address, in.City = strings.TrimSpace(in.Name), strings.TrimSpace(in.Address), strings.TrimSpace(in.City)
	in.Description, in.Phone = trimPtr(in.Description), trimPtr(in.Phone)
	details := map[string]any{}
	if in.Lat < minLat || in.Lat > maxLat {
		details["lat"] = fmt.Sprintf("Latitude must be between %.1f and %.1f (Sri Lanka).", minLat, maxLat)
	}
	if in.Lng < minLng || in.Lng > maxLng {
		details["lng"] = fmt.Sprintf("Longitude must be between %.1f and %.1f (Sri Lanka).", minLng, maxLng)
	}
	seen := map[string]bool{}
	amen := []string{}
	for _, a := range in.Amenities {
		a = strings.TrimSpace(strings.ToLower(a))
		if !slices.Contains(amenityList, a) {
			details["amenities"] = "Unknown amenity “" + a + "”."
			continue
		}
		if !seen[a] {
			seen[a] = true
			amen = append(amen, a)
		}
	}
	in.Amenities = amen
	hours := map[string][]hoursRange{}
	for k := range in.OpeningHours {
		if !slices.Contains(dayKeys, k) {
			details["opening_hours"] = "Unknown day “" + k + "”."
		}
	}
	for _, d := range dayKeys {
		rs := in.OpeningHours[d]
		if len(rs) > 4 {
			details["opening_hours."+d] = "At most 4 opening periods a day."
		}
		slices.SortFunc(rs, func(a, b hoursRange) int { return strings.Compare(a.Open, b.Open) })
		for i, r := range rs {
			if !hmPattern.MatchString(r.Open) || !(hmPattern.MatchString(r.Close) || r.Close == "24:00") {
				details["opening_hours."+d] = "Use 24-hour times like 06:00 and 22:00 (24:00 for midnight)."
				break
			}
			if r.Close <= r.Open {
				details["opening_hours."+d] = "Closing time must be after opening time."
				break
			}
			if i > 0 && r.Open < rs[i-1].Close {
				details["opening_hours."+d] = "Opening periods overlap."
				break
			}
		}
		if rs == nil {
			rs = []hoursRange{}
		}
		hours[d] = rs
	}
	if len(details) > 0 {
		return nil, httpx.Validation(details)
	}
	return json.Marshal(hours)
}

func (h *Handler) listStations(c *gin.Context) {
	status, ok := qOneOf(c, "status", "active", "disabled")
	if !ok {
		return
	}
	p := httpx.ParsePage(c)
	ctx := c.Request.Context()
	rows, err := h.store.AdminListStations(ctx, db.AdminListStationsParams{Status: status, City: q(c, "city"), Search: q(c, "q"), Lim: p.Limit(), Off: p.Offset()})
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	total, err := h.store.AdminCountStations(ctx, db.AdminCountStationsParams{Status: status, City: q(c, "city"), Search: q(c, "q")})
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	c.JSON(http.StatusOK, httpx.NewList(rows, p, total))
}

func (h *Handler) getStation(c *gin.Context) {
	id, ok := httpx.ParamUUID(c, "id", "Station")
	if !ok {
		return
	}
	h.writeStation(c, id, http.StatusOK)
}

func (h *Handler) writeStation(c *gin.Context, id uuid.UUID, code int) {
	ctx := c.Request.Context()
	now := time.Now().UTC()
	s, err := h.store.GetStation(ctx, db.GetStationParams{ID: id, At: now})
	if err != nil {
		if db.IsNotFound(err) {
			httpx.Fail(c, httpx.NotFound("Station"))
			return
		}
		httpx.Fail(c, err)
		return
	}
	chargers, err := h.chargers.ListByStation(ctx, id, now, nil)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	c.JSON(code, gin.H{
		"id": s.ID, "name": s.Name, "description": s.Description, "address": s.Address, "city": s.City,
		"lat": s.Lat, "lng": s.Lng, "opening_hours": s.OpeningHours, "amenities": s.Amenities, "phone": s.Phone,
		"status": s.Status, "avg_rating": s.AvgRating, "review_count": s.ReviewCount, "is_open_now": s.IsOpenNow,
		"created_at": s.CreatedAt, "updated_at": s.UpdatedAt, "chargers": chargers,
	})
}

func (h *Handler) createStation(c *gin.Context) {
	var in stationInput
	if err := httpx.BindJSON(c, &in); err != nil {
		httpx.Fail(c, err)
		return
	}
	hours, err := in.normalize()
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	id, err := h.store.AdminCreateStation(c.Request.Context(), db.AdminCreateStationParams{
		Name: in.Name, Description: in.Description, Address: in.Address, City: in.City, Lat: in.Lat, Lng: in.Lng,
		OpeningHours: hours, Amenities: in.Amenities, Phone: in.Phone, Status: in.Status,
	})
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	h.log(c, "station.create", "station", id, map[string]any{"name": in.Name})
	h.writeStation(c, id, http.StatusCreated)
}

func (h *Handler) updateStation(c *gin.Context) {
	id, ok := httpx.ParamUUID(c, "id", "Station")
	if !ok {
		return
	}
	var in stationInput
	if err := httpx.BindJSON(c, &in); err != nil {
		httpx.Fail(c, err)
		return
	}
	hours, err := in.normalize()
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	_, err = h.store.AdminUpdateStation(c.Request.Context(), db.AdminUpdateStationParams{
		ID: id, Name: in.Name, Description: in.Description, Address: in.Address, City: in.City, Lat: in.Lat, Lng: in.Lng,
		OpeningHours: hours, Amenities: in.Amenities, Phone: in.Phone, Status: in.Status,
	})
	if err != nil {
		if db.IsNotFound(err) {
			httpx.Fail(c, httpx.NotFound("Station"))
			return
		}
		httpx.Fail(c, err)
		return
	}
	h.log(c, "station.update", "station", id, map[string]any{"name": in.Name, "status": in.Status})
	h.hub.Broadcast(ws.Event{Type: ws.ChargerStatus, Data: map[string]any{"station_id": id}})
	h.writeStation(c, id, http.StatusOK)
}

func (h *Handler) deleteStation(c *gin.Context) {
	id, ok := httpx.ParamUUID(c, "id", "Station")
	if !ok {
		return
	}
	ctx := c.Request.Context()
	if n, err := h.store.AdminCountStationReservations(ctx, id); err != nil {
		httpx.Fail(c, err)
		return
	} else if n > 0 {
		httpx.Fail(c, httpx.Conflict("station_in_use",
			fmt.Sprintf("This station has %d bookings on record, so it can’t be deleted. Disable it instead.", n)))
		return
	}
	n, err := h.store.AdminDeleteStation(ctx, id)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	if n == 0 {
		httpx.Fail(c, httpx.NotFound("Station"))
		return
	}
	h.log(c, "station.delete", "station", id, nil)
	c.Status(http.StatusNoContent)
}

// ===== Chargers =====

type chargerInput struct {
	Label       string   `json:"label" validate:"required,min=1,max=20"`
	PowerKW     float64  `json:"power_kw" validate:"gt=0,lte=400"`
	CurrentType string   `json:"current_type" validate:"required,oneof=AC DC"`
	Status      string   `json:"status" validate:"required,oneof=available maintenance offline"`
	Connectors  []string `json:"connectors" validate:"required,min=1,max=4"`
}

// checkConnectors makes sure every plug exists and matches the charger's current type.
func (h *Handler) checkConnectors(c *gin.Context, in *chargerInput) bool {
	in.Label = strings.TrimSpace(in.Label)
	codes := []string{}
	for _, cd := range in.Connectors {
		cd = strings.ToUpper(strings.TrimSpace(cd))
		if !slices.Contains(codes, cd) {
			codes = append(codes, cd)
		}
	}
	in.Connectors = codes
	types, err := h.store.AdminConnectorTypes(c.Request.Context(), codes)
	if err != nil {
		httpx.Fail(c, err)
		return false
	}
	if len(types) != len(codes) {
		httpx.Fail(c, httpx.Validation(map[string]any{"connectors": "Unknown connector type."}))
		return false
	}
	for _, t := range types {
		if t.CurrentType != in.CurrentType {
			httpx.Fail(c, httpx.Validation(map[string]any{"connectors": fmt.Sprintf("%s is a %s plug, but this charger is %s.", t.Code, t.CurrentType, in.CurrentType)}))
			return false
		}
	}
	return true
}

func labelTaken(err error) bool {
	c, ok := db.UniqueViolation(err)
	return ok && c == "chargers_station_id_label_key"
}

var errLabelTaken = httpx.Validation(map[string]any{"label": "Another charger at this station already has this label."})

func (h *Handler) createCharger(c *gin.Context) {
	stationID, ok := httpx.ParamUUID(c, "id", "Station")
	if !ok {
		return
	}
	var in chargerInput
	if err := httpx.BindJSON(c, &in); err != nil {
		httpx.Fail(c, err)
		return
	}
	if !h.checkConnectors(c, &in) {
		return
	}
	ctx := c.Request.Context()
	var ch db.Charger
	err := h.store.ExecTx(ctx, func(q *db.Queries) error {
		var err error
		if ch, err = q.AdminCreateCharger(ctx, db.AdminCreateChargerParams{StationID: stationID, Label: in.Label,
			PowerKw: in.PowerKW, CurrentType: in.CurrentType, Status: in.Status}); err != nil {
			return err
		}
		_, err = q.AdminAddChargerConnectors(ctx, db.AdminAddChargerConnectorsParams{ChargerID: ch.ID, Codes: in.Connectors})
		return err
	})
	if err != nil {
		if labelTaken(err) {
			httpx.Fail(c, errLabelTaken)
			return
		}
		if c2, ok := db.ForeignKeyViolation(err); ok && strings.Contains(c2, "station") {
			httpx.Fail(c, httpx.NotFound("Station"))
			return
		}
		httpx.Fail(c, err)
		return
	}
	h.log(c, "charger.create", "charger", ch.ID, map[string]any{"station_id": stationID, "label": in.Label})
	h.hub.Broadcast(ws.Event{Type: ws.ChargerStatus, Data: map[string]any{"charger_id": ch.ID, "station_id": stationID}})
	h.writeStation(c, stationID, http.StatusCreated)
}

func (h *Handler) updateCharger(c *gin.Context) {
	id, ok := httpx.ParamUUID(c, "id", "Charger")
	if !ok {
		return
	}
	var in chargerInput
	if err := httpx.BindJSON(c, &in); err != nil {
		httpx.Fail(c, err)
		return
	}
	if !h.checkConnectors(c, &in) {
		return
	}
	ctx := c.Request.Context()
	before, err := h.store.AdminGetChargerRow(ctx, id)
	if err != nil {
		if db.IsNotFound(err) {
			httpx.Fail(c, httpx.NotFound("Charger"))
			return
		}
		httpx.Fail(c, err)
		return
	}
	err = h.store.ExecTx(ctx, func(q *db.Queries) error {
		if _, err := q.AdminUpdateCharger(ctx, db.AdminUpdateChargerParams{ID: id, Label: in.Label, PowerKw: in.PowerKW,
			CurrentType: in.CurrentType, Status: in.Status}); err != nil {
			return err
		}
		if err := q.AdminClearChargerConnectors(ctx, id); err != nil {
			return err
		}
		_, err := q.AdminAddChargerConnectors(ctx, db.AdminAddChargerConnectorsParams{ChargerID: id, Codes: in.Connectors})
		return err
	})
	if err != nil {
		if labelTaken(err) {
			httpx.Fail(c, errLabelTaken)
			return
		}
		httpx.Fail(c, err)
		return
	}
	h.log(c, "charger.update", "charger", id, map[string]any{
		"before": map[string]any{"label": before.Label, "power_kw": before.PowerKw, "current_type": before.CurrentType, "status": before.Status},
		"after":  in,
	})
	h.hub.Broadcast(ws.Event{Type: ws.ChargerStatus, Data: map[string]any{"charger_id": id, "station_id": before.StationID}})
	h.writeStation(c, before.StationID, http.StatusOK)
}

func (h *Handler) deleteCharger(c *gin.Context) {
	id, ok := httpx.ParamUUID(c, "id", "Charger")
	if !ok {
		return
	}
	ctx := c.Request.Context()
	ch, err := h.store.AdminGetChargerRow(ctx, id)
	if err != nil {
		if db.IsNotFound(err) {
			httpx.Fail(c, httpx.NotFound("Charger"))
			return
		}
		httpx.Fail(c, err)
		return
	}
	if n, err := h.store.AdminCountChargerReservations(ctx, id); err != nil {
		httpx.Fail(c, err)
		return
	} else if n > 0 {
		httpx.Fail(c, httpx.Conflict("charger_in_use",
			fmt.Sprintf("This charger has %d bookings on record, so it can’t be deleted. Set it to offline instead.", n)))
		return
	}
	if _, err := h.store.AdminDeleteCharger(ctx, id); err != nil {
		httpx.Fail(c, err)
		return
	}
	h.log(c, "charger.delete", "charger", id, map[string]any{"station_id": ch.StationID, "label": ch.Label})
	h.hub.Broadcast(ws.Event{Type: ws.ChargerStatus, Data: map[string]any{"charger_id": id, "station_id": ch.StationID}})
	c.Status(http.StatusNoContent)
}

// ===== Maintenance =====

func (h *Handler) listMaintenance(c *gin.Context) {
	id, ok := httpx.ParamUUID(c, "id", "Charger")
	if !ok {
		return
	}
	rows, err := h.store.AdminListMaintenance(c.Request.Context(), db.AdminListMaintenanceParams{
		ChargerID: id, Since: time.Now().UTC().Add(-7 * 24 * time.Hour)})
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"data": rows})
}

type maintenanceInput struct {
	StartTime         time.Time `json:"start_time" validate:"required"`
	EndTime           time.Time `json:"end_time" validate:"required"`
	Reason            string    `json:"reason" validate:"required,min=3,max=200"`
	CancelConflicting bool      `json:"cancel_conflicting"`
}

func (h *Handler) createMaintenance(c *gin.Context) {
	id, ok := httpx.ParamUUID(c, "id", "Charger")
	if !ok {
		return
	}
	var in maintenanceInput
	if err := httpx.BindJSON(c, &in); err != nil {
		httpx.Fail(c, err)
		return
	}
	in.Reason = strings.TrimSpace(in.Reason)
	start, end := in.StartTime.UTC(), in.EndTime.UTC()
	switch {
	case !end.After(start):
		httpx.Fail(c, httpx.Validation(map[string]any{"end_time": "Must be after the start."}))
		return
	case !end.After(time.Now()):
		httpx.Fail(c, httpx.Validation(map[string]any{"end_time": "Must be in the future."}))
		return
	case end.Sub(start) > 30*24*time.Hour:
		httpx.Fail(c, httpx.Validation(map[string]any{"end_time": "A maintenance block can last at most 30 days. Set the charger offline for longer work."}))
		return
	}
	ctx := c.Request.Context()
	ch, err := h.store.AdminGetChargerRow(ctx, id)
	if err != nil {
		if db.IsNotFound(err) {
			httpx.Fail(c, httpx.NotFound("Charger"))
			return
		}
		httpx.Fail(c, err)
		return
	}
	conflicts, err := h.store.AdminConflictingReservations(ctx, db.AdminConflictingReservationsParams{ChargerID: id, StartTime: start, EndTime: end})
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	charging := slices.ContainsFunc(conflicts, func(r db.AdminConflictingReservationsRow) bool { return r.Status == "checked_in" })
	if len(conflicts) > 0 && (!in.CancelConflicting || charging) {
		msg := fmt.Sprintf("%d booking(s) fall in this window. Cancel them too, or pick another time.", len(conflicts))
		if charging {
			msg = "A car is charging on this charger during that window. Stop the session first, or start maintenance later."
		}
		httpx.Fail(c, httpx.Conflict("maintenance_conflicts", msg).WithDetails(map[string]any{"bookings": conflicts}))
		return
	}
	actor := h.userID(c)
	// Block first: from now on new holds see the maintenance and are refused.
	m, err := h.store.AdminCreateMaintenance(ctx, db.AdminCreateMaintenanceParams{ChargerID: id, StartTime: start, EndTime: end,
		Reason: in.Reason, CreatedBy: &actor})
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	cancelled := 0
	for _, r := range conflicts {
		if _, err := h.bookings.AdminCancel(ctx, actor, r.ID, "Charger maintenance: "+in.Reason); err == nil {
			cancelled++
			h.log(c, "reservation.cancel", "reservation", r.ID, map[string]any{"reason": "maintenance", "code": r.Code})
		}
	}
	h.log(c, "maintenance.create", "charger", id, map[string]any{"start": start, "end": end, "reason": in.Reason, "cancelled_bookings": cancelled})
	h.hub.Broadcast(ws.Event{Type: ws.ChargerStatus, Data: map[string]any{"charger_id": id, "station_id": ch.StationID}})
	c.JSON(http.StatusCreated, gin.H{"maintenance": m, "cancelled_bookings": cancelled})
}

func (h *Handler) deleteMaintenance(c *gin.Context) {
	id, ok := httpx.ParamUUID(c, "id", "Maintenance block")
	if !ok {
		return
	}
	m, err := h.store.AdminDeleteMaintenance(c.Request.Context(), id)
	if err != nil {
		if db.IsNotFound(err) {
			httpx.Fail(c, httpx.NotFound("Maintenance block"))
			return
		}
		httpx.Fail(c, err)
		return
	}
	h.log(c, "maintenance.delete", "charger", m.ChargerID, map[string]any{"start": m.StartTime, "end": m.EndTime, "reason": m.Reason})
	h.hub.Broadcast(ws.Event{Type: ws.ChargerStatus, Data: map[string]any{"charger_id": m.ChargerID}})
	c.Status(http.StatusNoContent)
}
