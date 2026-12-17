// Package config reads the voice service's settings from environment variables (on the
// server, systemd loads them from /etc/chargespot-voice/voice.env).
package config

import (
	"fmt"
	"net/url"
	"os"
	"regexp"
	"strconv"
	"time"
)

// Config is the voice service's configuration.
type Config struct {
	ListenAddr  string // where ChargeSpot reaches this service, e.g. ":8080"
	TLSCertFile string // optional: serve HTTPS with this certificate...
	TLSKeyFile  string // ...and key

	// ServiceSecret is what ChargeSpot sends in X-Voice-Secret on POST /calls
	// (ChargeSpot's VOICE_SERVICE_SECRET).
	ServiceSecret string
	// EventsURL and EventsSecret: where call statuses go, and the secret sent with them
	// (ChargeSpot's VOICE_EVENTS_SECRET).
	EventsURL    string
	EventsSecret string

	// CallControl is how calls are placed and run: "ami" (Originate into the dialplan, which
	// plays the code) or "ari" (this service runs the call over ARI; no dialplan needed).
	CallControl string

	AMIAddr     string
	AMIUsername string
	AMISecret   string

	ARIURL      string // Asterisk HTTP server, e.g. http://127.0.0.1:8088
	ARIUsername string
	ARIPassword string
	ARIApp      string // Stasis application name
	Sounds      string // sound folder under sounds/en (ARI plays these by name)
	PressAnyKey bool   // ARI: ask for a key first so voicemail never hears the code

	Endpoint      string // PJSIP trunk endpoint
	DialContext   string // dialplan context that plays the code
	MaxConcurrent int
	QueueSize     int
	RingTimeout   time.Duration
	QueueTimeout  time.Duration
	MaxCallTime   time.Duration
}

// Load reads and validates the configuration.
func Load() (*Config, error) {
	c := &Config{
		ListenAddr:    get("LISTEN_ADDR", ":8080"),
		TLSCertFile:   os.Getenv("TLS_CERT_FILE"),
		TLSKeyFile:    os.Getenv("TLS_KEY_FILE"),
		ServiceSecret: os.Getenv("VOICE_SERVICE_SECRET"),
		EventsURL:     os.Getenv("CHARGESPOT_EVENTS_URL"),
		EventsSecret:  os.Getenv("VOICE_EVENTS_SECRET"),
		AMIAddr:       get("AMI_ADDR", "127.0.0.1:5038"),
		AMIUsername:   get("AMI_USERNAME", "chargespot"),
		CallControl:   get("CALL_CONTROL", "ami"),
		AMISecret:     os.Getenv("AMI_SECRET"),
		ARIURL:        get("ARI_URL", "http://127.0.0.1:8088"),
		ARIUsername:   get("ARI_USERNAME", "chargespot"),
		ARIPassword:   os.Getenv("ARI_PASSWORD"),
		ARIApp:        get("ARI_APP", "chargespot-otp"),
		Sounds:        get("SOUNDS", "chargespot"),
		Endpoint:      get("TRUNK_ENDPOINT", "telnyx"),
		DialContext:   get("DIAL_CONTEXT", "chargespot-otp"),
	}
	var err error
	if c.PressAnyKey, err = boolean("PRESS_ANY_KEY", "true"); err != nil {
		return nil, err
	}
	if c.MaxConcurrent, err = positiveInt("MAX_CONCURRENT_CALLS", "2"); err != nil {
		return nil, err
	}
	if c.QueueSize, err = positiveInt("QUEUE_SIZE", "20"); err != nil {
		return nil, err
	}
	if c.RingTimeout, err = duration("RING_TIMEOUT", "30s"); err != nil {
		return nil, err
	}
	if c.QueueTimeout, err = duration("QUEUE_TIMEOUT", "2m"); err != nil {
		return nil, err
	}
	if c.MaxCallTime, err = duration("MAX_CALL_TIME", "4m"); err != nil {
		return nil, err
	}

	if len(c.ServiceSecret) < 32 {
		return nil, fmt.Errorf("VOICE_SERVICE_SECRET must be at least 32 characters")
	}
	if len(c.EventsSecret) < 32 {
		return nil, fmt.Errorf("VOICE_EVENTS_SECRET must be at least 32 characters")
	}
	if c.ServiceSecret == c.EventsSecret {
		return nil, fmt.Errorf("VOICE_SERVICE_SECRET and VOICE_EVENTS_SECRET must be different")
	}
	u, err := url.Parse(c.EventsURL)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return nil, fmt.Errorf("CHARGESPOT_EVENTS_URL must be a full http(s) URL, e.g. https://api.example.com/internal/voice/events")
	}
	switch c.CallControl {
	case "ami":
		if c.AMISecret == "" {
			return nil, fmt.Errorf("AMI_SECRET is required (the secret of the AMI user in manager.conf)")
		}
	case "ari":
		if c.ARIPassword == "" {
			return nil, fmt.Errorf("ARI_PASSWORD is required (the password of the ARI user in ari.conf)")
		}
		if u, err := url.Parse(c.ARIURL); err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
			return nil, fmt.Errorf("ARI_URL must look like http://127.0.0.1:8088")
		}
		if !name.MatchString(c.ARIApp) {
			return nil, fmt.Errorf("ARI_APP may only use letters, digits, - and _")
		}
		if !soundDir.MatchString(c.Sounds) {
			return nil, fmt.Errorf("SOUNDS must be a folder name under sounds/en, such as chargespot")
		}
	default:
		return nil, fmt.Errorf("CALL_CONTROL must be ami or ari")
	}
	if (c.TLSCertFile == "") != (c.TLSKeyFile == "") {
		return nil, fmt.Errorf("set both TLS_CERT_FILE and TLS_KEY_FILE, or neither")
	}
	if c.RingTimeout < 10*time.Second || c.RingTimeout > 90*time.Second {
		return nil, fmt.Errorf("RING_TIMEOUT must be between 10s and 90s")
	}
	if c.MaxCallTime <= c.RingTimeout {
		return nil, fmt.Errorf("MAX_CALL_TIME must be longer than RING_TIMEOUT")
	}
	return c, nil
}

var (
	name     = regexp.MustCompile(`^[A-Za-z0-9_-]+$`)
	soundDir = regexp.MustCompile(`^[A-Za-z0-9_-]+(/[A-Za-z0-9_-]+)*$`)
)

func boolean(key, def string) (bool, error) {
	b, err := strconv.ParseBool(get(key, def))
	if err != nil {
		return false, fmt.Errorf("%s must be true or false", key)
	}
	return b, nil
}

func get(key, def string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return def
}

func positiveInt(key, def string) (int, error) {
	n, err := strconv.Atoi(get(key, def))
	if err != nil || n < 1 {
		return 0, fmt.Errorf("%s must be a positive integer", key)
	}
	return n, nil
}

func duration(key, def string) (time.Duration, error) {
	d, err := time.ParseDuration(get(key, def))
	if err != nil || d <= 0 {
		return 0, fmt.Errorf("%s must be a duration such as 30s or 2m", key)
	}
	return d, nil
}
