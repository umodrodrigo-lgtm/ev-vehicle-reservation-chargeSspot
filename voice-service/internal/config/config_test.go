package config

import (
	"strings"
	"testing"
)

func base(t *testing.T) {
	t.Setenv("VOICE_SERVICE_SECRET", strings.Repeat("a", 32))
	t.Setenv("VOICE_EVENTS_SECRET", strings.Repeat("b", 32))
	t.Setenv("CHARGESPOT_EVENTS_URL", "https://chargespot.example/internal/voice/events")
}

func TestAMIIsTheDefault(t *testing.T) {
	base(t)
	t.Setenv("AMI_SECRET", "s")
	c, err := Load()
	if err != nil || c.CallControl != "ami" {
		t.Fatalf("%+v %v", c, err)
	}
}

func TestARISettings(t *testing.T) {
	base(t)
	t.Setenv("CALL_CONTROL", "ari")
	if _, err := Load(); err == nil || !strings.Contains(err.Error(), "ARI_PASSWORD") {
		t.Fatalf("want ARI_PASSWORD error, got %v", err)
	}
	t.Setenv("ARI_PASSWORD", "p")
	c, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	if c.ARIURL != "http://127.0.0.1:8088" || c.ARIApp != "chargespot-otp" || c.Sounds != "chargespot" || !c.PressAnyKey {
		t.Fatalf("defaults: %+v", c)
	}
	for k, v := range map[string]string{"ARI_APP": "bad app", "SOUNDS": "../etc", "PRESS_ANY_KEY": "maybe", "ARI_URL": "127.0.0.1:8088"} {
		t.Run(k, func(t *testing.T) {
			t.Setenv(k, v)
			if _, err := Load(); err == nil {
				t.Fatalf("%s=%q accepted", k, v)
			}
		})
	}
	t.Setenv("CALL_CONTROL", "sip")
	if _, err := Load(); err == nil {
		t.Fatal("CALL_CONTROL=sip accepted")
	}
}
