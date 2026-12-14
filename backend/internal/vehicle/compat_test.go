package vehicle

import (
	"slices"
	"testing"
)

func ptr(f float64) *float64 { return &f }

var (
	atto3  = Spec{UsableBatteryKWh: 60.48, MaxACPowerKW: 7, MaxDCPowerKW: ptr(88), Connectors: []string{"TYPE2", "CCS2"}}
	leaf   = Spec{UsableBatteryKWh: 39, MaxACPowerKW: 6.6, MaxDCPowerKW: ptr(50), Connectors: []string{"TYPE2", "CHADEMO"}}
	acOnly = Spec{UsableBatteryKWh: 30, MaxACPowerKW: 11, Connectors: []string{"TYPE2", "CCS2"}}
)

func TestEffectivePower(t *testing.T) {
	cases := []struct {
		name    string
		kw      float64
		current string
		spec    Spec
		want    float64
	}{
		{"AC limited by car onboard charger", 22, "AC", atto3, 7},
		{"AC limited by charger", 3.7, "AC", atto3, 3.7},
		{"DC limited by car", 120, "DC", atto3, 88},
		{"DC limited by charger", 50, "DC", atto3, 50},
		{"DC on car without DC", 50, "DC", acOnly, 0},
		{"unknown current", 50, "XX", atto3, 0},
		{"Leaf 6.6 kW on 7.4 kW AC", 7.4, "AC", leaf, 6.6},
	}
	for _, tc := range cases {
		if got := EffectivePowerKW(tc.kw, tc.current, tc.spec); got != tc.want {
			t.Errorf("%s: got %v want %v", tc.name, got, tc.want)
		}
	}
}

func TestCheckCompatibility(t *testing.T) {
	ccsDC := ChargerInfo{PowerKW: 120, CurrentType: "DC", Connectors: []string{"CCS2"}}
	chademoDC := ChargerInfo{PowerKW: 50, CurrentType: "DC", Connectors: []string{"CHADEMO"}}
	dualDC := ChargerInfo{PowerKW: 60, CurrentType: "DC", Connectors: []string{"CHADEMO", "CCS2"}}
	type2AC := ChargerInfo{PowerKW: 22, CurrentType: "AC", Connectors: []string{"TYPE2"}}
	gbt := ChargerInfo{PowerKW: 60, CurrentType: "DC", Connectors: []string{"GBT"}}

	if c := Check(atto3, ccsDC); !c.Compatible || c.EffectivePowerKW != 88 {
		t.Errorf("Atto 3 on CCS2 120kW: %+v", c)
	}
	if c := Check(atto3, chademoDC); c.Compatible || c.Reason == "" {
		t.Errorf("Atto 3 must not match CHAdeMO: %+v", c)
	}
	if c := Check(leaf, dualDC); !c.Compatible || !slices.Equal(c.Connectors, []string{"CHADEMO"}) || c.EffectivePowerKW != 50 {
		t.Errorf("Leaf on dual CCS2/CHAdeMO: %+v", c)
	}
	if c := Check(leaf, type2AC); !c.Compatible || c.EffectivePowerKW != 6.6 {
		t.Errorf("Leaf on Type 2 AC: %+v", c)
	}
	if c := Check(acOnly, ccsDC); c.Compatible {
		t.Errorf("AC-only car must not be compatible with DC even with a CCS2 inlet: %+v", c)
	}
	if c := Check(atto3, gbt); c.Compatible {
		t.Errorf("GB/T must not match: %+v", c)
	}
}

func TestSharedConnectorsDeduplicatesAndSorts(t *testing.T) {
	got := SharedConnectors([]string{"TYPE2", "CCS2"}, []string{"CCS2", "TYPE2", "CCS2"})
	if !slices.Equal(got, []string{"CCS2", "TYPE2"}) {
		t.Fatalf("got %v", got)
	}
	if got := SharedConnectors(nil, []string{"CCS2"}); got == nil || len(got) != 0 {
		t.Fatalf("want empty non-nil slice, got %#v", got)
	}
}
