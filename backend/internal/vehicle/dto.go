// Package vehicle owns the EV catalog (brand → model → variant), users' vehicles,
// "can't find my car" requests and connector compatibility rules.
package vehicle

import (
	"time"

	"github.com/google/uuid"

	"github.com/chargespot/backend/internal/db"
)

type Brand struct {
	ID         uuid.UUID `json:"id"`
	Name       string    `json:"name"`
	LogoURL    *string   `json:"logo_url"`
	ModelCount int32     `json:"model_count"`
}

type Model struct {
	ID           uuid.UUID `json:"id"`
	BrandID      uuid.UUID `json:"brand_id"`
	Name         string    `json:"name"`
	BodyType     string    `json:"body_type"`
	ImageURL     *string   `json:"image_url"`
	VariantCount int32     `json:"variant_count"`
}

// Variant carries the auto-filled specs shown on the "specs card".
type Variant struct {
	ID                 uuid.UUID `json:"id"`
	ModelID            uuid.UUID `json:"model_id"`
	VariantName        string    `json:"variant_name"`
	YearFrom           int32     `json:"year_from"`
	YearTo             *int32    `json:"year_to"`
	BatteryCapacityKWh float64   `json:"battery_capacity_kwh"`
	UsableBatteryKWh   float64   `json:"usable_battery_kwh"`
	MaxACPowerKW       float64   `json:"max_ac_power_kw"`
	MaxDCPowerKW       *float64  `json:"max_dc_power_kw"`
	RangeKM            int32     `json:"range_km"`
	Connectors         []string  `json:"connectors"`
	// Present on detail responses.
	BrandID   *uuid.UUID `json:"brand_id,omitempty"`
	BrandName string     `json:"brand_name,omitempty"`
	ModelName string     `json:"model_name,omitempty"`
	BodyType  string     `json:"body_type,omitempty"`
}

func (v Variant) Spec() Spec {
	return Spec{UsableBatteryKWh: v.UsableBatteryKWh, MaxACPowerKW: v.MaxACPowerKW, MaxDCPowerKW: v.MaxDCPowerKW, Connectors: v.Connectors}
}

type UserVehicle struct {
	ID        uuid.UUID `json:"id"`
	Nickname  *string   `json:"nickname"`
	PlateNo   *string   `json:"plate_no"`
	IsDefault bool      `json:"is_default"`
	CreatedAt time.Time `json:"created_at"`
	Variant   Variant   `json:"variant"`
}

func (u UserVehicle) Spec() Spec { return u.Variant.Spec() }

func userVehicleFromRow(r db.ListUserVehiclesRow) UserVehicle {
	brandID := r.BrandID
	return UserVehicle{
		ID: r.ID, Nickname: r.Nickname, PlateNo: r.PlateNo, IsDefault: r.IsDefault, CreatedAt: r.CreatedAt,
		Variant: Variant{
			ID: r.VariantID, ModelID: r.ModelID, VariantName: r.VariantName, YearFrom: r.YearFrom, YearTo: r.YearTo,
			BatteryCapacityKWh: r.BatteryCapacityKwh, UsableBatteryKWh: r.UsableBatteryKwh,
			MaxACPowerKW: r.MaxAcPowerKw, MaxDCPowerKW: r.MaxDcPowerKw, RangeKM: r.RangeKm, Connectors: r.Connectors,
			BrandID: &brandID, BrandName: r.BrandName, ModelName: r.ModelName, BodyType: r.BodyType,
		},
	}
}

type Request struct {
	ID          uuid.UUID  `json:"id"`
	BrandName   string     `json:"brand_name"`
	ModelName   string     `json:"model_name"`
	VariantName *string    `json:"variant_name"`
	Year        *int32     `json:"year"`
	Notes       *string    `json:"notes"`
	Status      string     `json:"status"`
	AdminNote   *string    `json:"admin_note"`
	ReviewedAt  *time.Time `json:"reviewed_at"`
	CreatedAt   time.Time  `json:"created_at"`
}

func requestFromDB(r db.VehicleRequest) Request {
	return Request{ID: r.ID, BrandName: r.BrandName, ModelName: r.ModelName, VariantName: r.VariantName, Year: r.Year,
		Notes: r.Notes, Status: r.Status, AdminNote: r.AdminNote, ReviewedAt: r.ReviewedAt, CreatedAt: r.CreatedAt}
}
