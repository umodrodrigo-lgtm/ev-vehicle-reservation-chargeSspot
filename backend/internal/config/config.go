// Package config loads ChargeSpot API configuration from environment variables.
// A local backend/.env file is loaded automatically (see LoadDotEnv); no secrets are hard-coded.
package config

import (
	"fmt"
	"log/slog"
	"net/url"
	"os"
	"strconv"
	"strings"
	"time"
)

type Config struct {
	Env      string
	Host     string // listen address; empty = all interfaces, 127.0.0.1 behind a proxy
	Port     string
	LogLevel slog.Level

	DatabaseURL string

	JWTAccessSecret  string
	JWTRefreshSecret string
	AccessTokenTTL   time.Duration
	RefreshTokenTTL  time.Duration

	CORSOrigins []string
	Timezone    string // display timezone; all storage is UTC

	WebBaseURL   string // used in emails (reset links, booking links)
	AdminBaseURL string

	AuthRatePerMinute int
	AuthRateBurst     int

	SMTPHost string
	SMTPPort string
	SMTPFrom string
	SMTPUser string
	SMTPPass string

	// ChargingSimSpeed speeds up simulated charging sessions (1 = real time).
	ChargingSimSpeed float64

	// TrustedProxies are the reverse proxies (e.g. nginx on 127.0.0.1) whose X-Forwarded-For
	// header gives the real client IP. Empty = use the socket address (no proxy).
	TrustedProxies []string
	// CookieSecure marks the refresh cookie Secure (HTTPS only). Defaults to true outside development.
	CookieSecure bool

	// VoiceCaller picks who places phone-verification calls: "fake" (logs the call; the code is
	// shown in the log in development only) or "http" (the voice service on the Asterisk server).
	VoiceCaller string
	// VoiceServiceURL and VoiceServiceSecret reach the voice service (VOICE_CALLER=http).
	VoiceServiceURL    string
	VoiceServiceSecret string
	// VoiceEventsSecret protects POST /internal/voice/events (call progress from the voice
	// service). Empty = the endpoint is not mounted.
	VoiceEventsSecret string
}

func Load() (*Config, error) {
	LoadDotEnv()
	c := &Config{
		Env:                get("APP_ENV", "development"),
		Host:               os.Getenv("HOST"),
		Port:               get("PORT", "4000"),
		DatabaseURL:        os.Getenv("DATABASE_URL"),
		JWTAccessSecret:    os.Getenv("JWT_ACCESS_SECRET"),
		JWTRefreshSecret:   os.Getenv("JWT_REFRESH_SECRET"),
		CORSOrigins:        split(get("CORS_ORIGINS", "http://localhost:5173,http://localhost:5174")),
		Timezone:           get("DISPLAY_TIMEZONE", "Asia/Colombo"),
		WebBaseURL:         strings.TrimRight(get("WEB_BASE_URL", "http://localhost:5173"), "/"),
		AdminBaseURL:       strings.TrimRight(get("ADMIN_BASE_URL", "http://localhost:5174"), "/"),
		SMTPHost:           get("SMTP_HOST", "localhost"),
		SMTPPort:           get("SMTP_PORT", "1025"),
		SMTPFrom:           get("SMTP_FROM", "ChargeSpot <no-reply@chargespot.local>"),
		SMTPUser:           os.Getenv("SMTP_USERNAME"),
		SMTPPass:           os.Getenv("SMTP_PASSWORD"),
		TrustedProxies:     split(os.Getenv("TRUSTED_PROXIES")),
		VoiceCaller:        get("VOICE_CALLER", "fake"),
		VoiceEventsSecret:  os.Getenv("VOICE_EVENTS_SECRET"),
		VoiceServiceURL:    strings.TrimRight(os.Getenv("VOICE_SERVICE_URL"), "/"),
		VoiceServiceSecret: os.Getenv("VOICE_SERVICE_SECRET"),
	}

	var err error
	if c.AccessTokenTTL, err = time.ParseDuration(get("ACCESS_TOKEN_TTL", "15m")); err != nil {
		return nil, fmt.Errorf("ACCESS_TOKEN_TTL: %w", err)
	}
	if c.RefreshTokenTTL, err = time.ParseDuration(get("REFRESH_TOKEN_TTL", "720h")); err != nil {
		return nil, fmt.Errorf("REFRESH_TOKEN_TTL: %w", err)
	}
	if err = c.LogLevel.UnmarshalText([]byte(get("LOG_LEVEL", "info"))); err != nil {
		return nil, fmt.Errorf("LOG_LEVEL: %w", err)
	}
	if c.AuthRatePerMinute, err = strconv.Atoi(get("AUTH_RATE_PER_MINUTE", "10")); err != nil || c.AuthRatePerMinute < 1 {
		return nil, fmt.Errorf("AUTH_RATE_PER_MINUTE must be a positive integer")
	}
	if c.AuthRateBurst, err = strconv.Atoi(get("AUTH_RATE_BURST", "5")); err != nil || c.AuthRateBurst < 1 {
		return nil, fmt.Errorf("AUTH_RATE_BURST must be a positive integer")
	}
	if c.ChargingSimSpeed, err = strconv.ParseFloat(get("CHARGING_SIM_SPEED", "1"), 64); err != nil || c.ChargingSimSpeed < 1 || c.ChargingSimSpeed > 600 {
		return nil, fmt.Errorf("CHARGING_SIM_SPEED must be a number from 1 to 600")
	}
	if c.CookieSecure, err = strconv.ParseBool(get("COOKIE_SECURE", strconv.FormatBool(c.Env != "development"))); err != nil {
		return nil, fmt.Errorf("COOKIE_SECURE must be true or false")
	}
	switch c.VoiceCaller {
	case "fake":
	case "http":
		u, err := url.Parse(c.VoiceServiceURL)
		if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
			return nil, fmt.Errorf("VOICE_SERVICE_URL must be the voice service base URL, e.g. http://203.0.113.10:8080")
		}
		if len(c.VoiceServiceSecret) < 32 {
			return nil, fmt.Errorf("VOICE_SERVICE_SECRET must be at least 32 characters")
		}
		if c.VoiceEventsSecret == "" {
			return nil, fmt.Errorf("VOICE_EVENTS_SECRET is required with VOICE_CALLER=http (the voice service reports call progress with it)")
		}
		if c.VoiceServiceSecret == c.VoiceEventsSecret {
			return nil, fmt.Errorf("VOICE_SERVICE_SECRET and VOICE_EVENTS_SECRET must be different")
		}
	default:
		return nil, fmt.Errorf("VOICE_CALLER must be \"fake\" or \"http\"")
	}
	if c.VoiceEventsSecret != "" && len(c.VoiceEventsSecret) < 32 {
		return nil, fmt.Errorf("VOICE_EVENTS_SECRET must be at least 32 characters")
	}
	if _, err = time.LoadLocation(c.Timezone); err != nil {
		return nil, fmt.Errorf("DISPLAY_TIMEZONE: %w", err)
	}
	return c, nil
}

// Validate enforces settings required once the database and auth are wired (Phase 1).
func (c *Config) Validate() error {
	var missing []string
	if c.DatabaseURL == "" {
		missing = append(missing, "DATABASE_URL")
	}
	if len(c.JWTAccessSecret) < 32 {
		missing = append(missing, "JWT_ACCESS_SECRET (>=32 chars)")
	}
	if len(c.JWTRefreshSecret) < 32 {
		missing = append(missing, "JWT_REFRESH_SECRET (>=32 chars)")
	}
	if len(missing) > 0 {
		return fmt.Errorf("missing or invalid config: %s", strings.Join(missing, ", "))
	}
	return nil
}

func get(key, def string) string {
	if v, ok := os.LookupEnv(key); ok && v != "" {
		return v
	}
	return def
}

func split(s string) []string {
	parts := strings.Split(s, ",")
	out := parts[:0]
	for _, p := range parts {
		if p = strings.TrimSpace(p); p != "" {
			out = append(out, p)
		}
	}
	return out
}
