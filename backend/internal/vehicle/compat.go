package vehicle

import (
	"math"
	"slices"
)

// Spec is the charging-relevant part of a vehicle variant (auto-filled from the catalog —
// users never type specs).
type Spec struct {
	UsableBatteryKWh float64
	MaxACPowerKW     float64
	MaxDCPowerKW     *float64 // nil = no DC fast charging
	Connectors       []string // connector type codes, e.g. TYPE2, CCS2
}

// ChargerInfo is the charging-relevant part of a charger.
type ChargerInfo struct {
	PowerKW     float64
	CurrentType string // AC | DC
	Connectors  []string
}

// Compatibility describes whether a vehicle can use a charger (business rules 2 + 3).
type Compatibility struct {
	Compatible       bool     `json:"compatible"`
	Connectors       []string `json:"matching_connectors"` // shared connector codes
	EffectivePowerKW float64  `json:"effective_power_kw"`  // 0 when incompatible
	Reason           string   `json:"reason,omitempty"`    // why not compatible
}

// SharedConnectors returns connector codes present on both sides, sorted.
func SharedConnectors(vehicle, charger []string) []string {
	out := []string{}
	for _, c := range charger {
		if slices.Contains(vehicle, c) && !slices.Contains(out, c) {
			out = append(out, c)
		}
	}
	slices.Sort(out)
	return out
}

// EffectivePowerKW = min(charger power, vehicle max power for the charger's current type).
// Returns 0 if the vehicle cannot accept that current type (e.g. DC on a car without DC).
func EffectivePowerKW(chargerKW float64, currentType string, s Spec) float64 {
	var vehicleMax float64
	switch currentType {
	case "AC":
		vehicleMax = s.MaxACPowerKW
	case "DC":
		if s.MaxDCPowerKW == nil {
			return 0
		}
		vehicleMax = *s.MaxDCPowerKW
	default:
		return 0
	}
	if vehicleMax <= 0 || chargerKW <= 0 {
		return 0
	}
	return round1(math.Min(chargerKW, vehicleMax))
}

// Check applies rule 2 (a shared connector is required) and rule 3 (effective power).
func Check(s Spec, c ChargerInfo) Compatibility {
	shared := SharedConnectors(s.Connectors, c.Connectors)
	if len(shared) == 0 {
		return Compatibility{Connectors: shared, Reason: "No matching connector for this vehicle."}
	}
	p := EffectivePowerKW(c.PowerKW, c.CurrentType, s)
	if p == 0 {
		return Compatibility{Connectors: shared, Reason: "This vehicle does not support " + c.CurrentType + " charging."}
	}
	return Compatibility{Compatible: true, Connectors: shared, EffectivePowerKW: p}
}

func round1(v float64) float64 { return math.Round(v*10) / 10 }
