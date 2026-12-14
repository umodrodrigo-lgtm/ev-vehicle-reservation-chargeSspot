package admin

import (
	"net/http"
	"slices"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"

	"github.com/chargespot/backend/internal/db"
	"github.com/chargespot/backend/internal/httpx"
	"github.com/chargespot/backend/internal/notification"
)

func (h *Handler) listVariants(c *gin.Context) {
	var active *bool
	if v := q(c, "active"); v != nil {
		b, err := strconv.ParseBool(*v)
		if err != nil {
			httpx.Fail(c, httpx.Validation(map[string]any{"active": "Must be true or false."}))
			return
		}
		active = &b
	}
	p := httpx.ParsePage(c)
	ctx := c.Request.Context()
	rows, err := h.store.AdminListVariants(ctx, db.AdminListVariantsParams{Active: active, Search: q(c, "q"), Lim: p.Limit(), Off: p.Offset()})
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	total, err := h.store.AdminCountVariants(ctx, db.AdminCountVariantsParams{Active: active, Search: q(c, "q")})
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	c.JSON(http.StatusOK, httpx.NewList(rows, p, total))
}

type variantInput struct {
	BrandName          string   `json:"brand_name" validate:"required,min=1,max=60"`
	ModelName          string   `json:"model_name" validate:"required,min=1,max=60"`
	BodyType           string   `json:"body_type" validate:"required,oneof=hatchback sedan suv crossover mpv pickup van other"`
	VariantName        string   `json:"variant_name" validate:"required,min=1,max=80"`
	YearFrom           int32    `json:"year_from" validate:"gte=2000,lte=2100"`
	YearTo             *int32   `json:"year_to" validate:"omitempty,gte=2000,lte=2100"`
	BatteryCapacityKWh float64  `json:"battery_capacity_kwh" validate:"gt=0,lte=300"`
	UsableBatteryKWh   float64  `json:"usable_battery_kwh" validate:"gt=0,lte=300"`
	MaxACPowerKW       float64  `json:"max_ac_power_kw" validate:"gt=0,lte=50"`
	MaxDCPowerKW       *float64 `json:"max_dc_power_kw" validate:"omitempty,gt=0,lte=400"`
	RangeKM            int32    `json:"range_km" validate:"gt=0,lte=2000"`
	IsActive           bool     `json:"is_active"`
	Connectors         []string `json:"connectors" validate:"required,min=1,max=4"`
}

func (in *variantInput) check() error {
	in.BrandName, in.ModelName, in.VariantName = strings.TrimSpace(in.BrandName), strings.TrimSpace(in.ModelName), strings.TrimSpace(in.VariantName)
	d := map[string]any{}
	if in.UsableBatteryKWh > in.BatteryCapacityKWh {
		d["usable_battery_kwh"] = "Can’t be more than the battery capacity."
	}
	if in.YearTo != nil && *in.YearTo < in.YearFrom {
		d["year_to"] = "Can’t be before the first year."
	}
	codes := []string{}
	for _, c := range in.Connectors {
		c = strings.ToUpper(strings.TrimSpace(c))
		if !slices.Contains(codes, c) {
			codes = append(codes, c)
		}
	}
	in.Connectors = codes
	if len(d) > 0 {
		return httpx.Validation(d)
	}
	return nil
}

// saveVariant creates (id == nil) or updates a variant, creating the brand and model by name
// when they don't exist yet.
func (h *Handler) saveVariant(c *gin.Context, id *uuid.UUID, in variantInput) (uuid.UUID, error) {
	ctx := c.Request.Context()
	types, err := h.store.AdminConnectorTypes(ctx, in.Connectors)
	if err != nil {
		return uuid.Nil, err
	}
	if len(types) != len(in.Connectors) {
		return uuid.Nil, httpx.Validation(map[string]any{"connectors": "Unknown connector type."})
	}
	hasDC := slices.ContainsFunc(types, func(t db.AdminConnectorTypesRow) bool { return t.CurrentType == "DC" })
	if hasDC && in.MaxDCPowerKW == nil {
		return uuid.Nil, httpx.Validation(map[string]any{"max_dc_power_kw": "Required when the car has a DC plug."})
	}
	var out uuid.UUID
	err = h.store.ExecTx(ctx, func(q *db.Queries) error {
		brand, err := q.AdminUpsertBrand(ctx, in.BrandName)
		if err != nil {
			return err
		}
		model, err := q.AdminUpsertModel(ctx, db.AdminUpsertModelParams{BrandID: brand, Name: in.ModelName, BodyType: in.BodyType})
		if err != nil {
			return err
		}
		if id == nil {
			out, err = q.AdminCreateVariant(ctx, db.AdminCreateVariantParams{ModelID: model, VariantName: in.VariantName,
				YearFrom: in.YearFrom, YearTo: in.YearTo, BatteryCapacityKwh: in.BatteryCapacityKWh, UsableBatteryKwh: in.UsableBatteryKWh,
				MaxAcPowerKw: in.MaxACPowerKW, MaxDcPowerKw: in.MaxDCPowerKW, RangeKm: in.RangeKM, IsActive: in.IsActive})
		} else {
			out, err = q.AdminUpdateVariant(ctx, db.AdminUpdateVariantParams{ID: *id, ModelID: model, VariantName: in.VariantName,
				YearFrom: in.YearFrom, YearTo: in.YearTo, BatteryCapacityKwh: in.BatteryCapacityKWh, UsableBatteryKwh: in.UsableBatteryKWh,
				MaxAcPowerKw: in.MaxACPowerKW, MaxDcPowerKw: in.MaxDCPowerKW, RangeKm: in.RangeKM, IsActive: in.IsActive})
		}
		if err != nil {
			return err
		}
		if err := q.AdminClearVariantConnectors(ctx, out); err != nil {
			return err
		}
		_, err = q.AdminAddVariantConnectors(ctx, db.AdminAddVariantConnectorsParams{VariantID: out, Codes: in.Connectors})
		return err
	})
	if err != nil {
		if db.IsNotFound(err) {
			return uuid.Nil, httpx.NotFound("Variant")
		}
		if c, ok := db.UniqueViolation(err); ok && strings.Contains(c, "variant") {
			return uuid.Nil, httpx.Validation(map[string]any{"variant_name": "This model already has a variant with this name and first year."})
		}
		return uuid.Nil, err
	}
	return out, nil
}

func (h *Handler) createVariant(c *gin.Context) {
	var in variantInput
	if err := httpx.BindJSON(c, &in); err != nil {
		httpx.Fail(c, err)
		return
	}
	if err := in.check(); err != nil {
		httpx.Fail(c, err)
		return
	}
	id, err := h.saveVariant(c, nil, in)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	h.log(c, "catalog.variant.create", "vehicle_variant", id, map[string]any{"name": in.BrandName + " " + in.ModelName + " " + in.VariantName})
	h.writeVariant(c, id, http.StatusCreated)
}

func (h *Handler) updateVariant(c *gin.Context) {
	id, ok := httpx.ParamUUID(c, "id", "Variant")
	if !ok {
		return
	}
	var in variantInput
	if err := httpx.BindJSON(c, &in); err != nil {
		httpx.Fail(c, err)
		return
	}
	if err := in.check(); err != nil {
		httpx.Fail(c, err)
		return
	}
	if _, err := h.saveVariant(c, &id, in); err != nil {
		httpx.Fail(c, err)
		return
	}
	h.log(c, "catalog.variant.update", "vehicle_variant", id, map[string]any{"after": in})
	h.writeVariant(c, id, http.StatusOK)
}

func (h *Handler) writeVariant(c *gin.Context, id uuid.UUID, code int) {
	v, err := h.store.GetVariantDetail(c.Request.Context(), id)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	c.JSON(code, v)
}

// ===== "Can't find my car?" requests =====

func (h *Handler) listVehicleRequests(c *gin.Context) {
	status, ok := qOneOf(c, "status", "pending", "approved", "rejected")
	if !ok {
		return
	}
	p := httpx.ParsePage(c)
	ctx := c.Request.Context()
	rows, err := h.store.AdminListVehicleRequests(ctx, db.AdminListVehicleRequestsParams{Status: status, Lim: p.Limit(), Off: p.Offset()})
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	total, err := h.store.AdminCountVehicleRequests(ctx, status)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	c.JSON(http.StatusOK, httpx.NewList(rows, p, total))
}

type resolveInput struct {
	Status    string     `json:"status" validate:"required,oneof=approved rejected"`
	AdminNote *string    `json:"admin_note" validate:"omitempty,max=500"`
	VariantID *uuid.UUID `json:"variant_id"` // the catalog entry that now covers the car (approved)
}

func (h *Handler) resolveVehicleRequest(c *gin.Context) {
	id, ok := httpx.ParamUUID(c, "id", "Request")
	if !ok {
		return
	}
	var in resolveInput
	if err := httpx.BindJSON(c, &in); err != nil {
		httpx.Fail(c, err)
		return
	}
	in.AdminNote = trimPtr(in.AdminNote)
	ctx := c.Request.Context()
	if in.Status == "approved" {
		if in.VariantID == nil {
			httpx.Fail(c, httpx.Validation(map[string]any{"variant_id": "Pick the catalog variant that covers this car."}))
			return
		}
		if ok, err := h.store.AdminVariantExists(ctx, *in.VariantID); err != nil {
			httpx.Fail(c, err)
			return
		} else if !ok {
			httpx.Fail(c, httpx.Validation(map[string]any{"variant_id": "Variant not found."}))
			return
		}
	} else {
		in.VariantID = nil
	}
	actor := h.userID(c)
	r, err := h.store.AdminResolveVehicleRequest(ctx, db.AdminResolveVehicleRequestParams{ID: id, Status: in.Status,
		AdminNote: in.AdminNote, ResolvedVariantID: in.VariantID, ReviewedBy: &actor})
	if err != nil {
		if db.IsNotFound(err) {
			httpx.Fail(c, httpx.Conflict("already_resolved", "This request was already handled (or doesn’t exist)."))
			return
		}
		httpx.Fail(c, err)
		return
	}
	h.log(c, "vehicle_request.resolve", "vehicle_request", id, map[string]any{"status": in.Status, "variant_id": in.VariantID})
	car := r.BrandName + " " + r.ModelName
	msg := notification.Message{Type: "vehicle_request", Link: "/app/vehicles/new"}
	if in.Status == "approved" {
		msg.Title = "Your car is now in ChargeSpot"
		msg.Body = "We added the " + car + " to the catalog. You can add it to My vehicles now."
	} else {
		msg.Title = "About your car request"
		msg.Body = "We couldn’t add the " + car + " to the catalog."
		msg.Link = "/app/vehicles"
	}
	if in.AdminNote != nil {
		msg.Body += " Note from the team: " + *in.AdminNote
	}
	h.notify.Send(ctx, r.UserID, msg)
	c.JSON(http.StatusOK, r)
}
