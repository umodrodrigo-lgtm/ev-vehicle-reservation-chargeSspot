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

func TestAMIDefaults(t *testing.T) {
	base(t)
	if _, err := Load(); err == nil || !strings.Contains(err.Error(), "AMI_SECRET") {
		t.Fatalf("want AMI_SECRET error, got %v", err)
	}
	t.Setenv("AMI_SECRET", "s")
	c, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	if c.AMIAddr != "127.0.0.1:5038" || c.AMIUsername != "chargespot" || c.Endpoint != "telnyx" || c.DialContext != "chargespot-otp" {
		t.Fatalf("defaults: %+v", c)
	}
}

func TestRejectsBadNames(t *testing.T) {
	base(t)
	t.Setenv("AMI_SECRET", "s")
	for k, v := range map[string]string{"TRUNK_ENDPOINT": "telnyx\r\nAction: Logoff", "DIAL_CONTEXT": "bad context"} {
		t.Run(k, func(t *testing.T) {
			t.Setenv(k, v)
			if _, err := Load(); err == nil {
				t.Fatalf("%s=%q accepted", k, v)
			}
		})
	}
}
