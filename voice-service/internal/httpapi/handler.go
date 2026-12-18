// Package httpapi is the voice service's HTTP API, called by ChargeSpot.
//
//	POST /calls   {"verification_id","phone","code"} + X-Voice-Secret  -> 202 queued
//	GET  /health  -> 200 when Asterisk is connected, 503 otherwise
package httpapi

import (
	"crypto/subtle"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"

	"github.com/chargespot/voice-service/internal/calls"
)

// Calls is the part of the call manager the API uses.
type Calls interface {
	Submit(req calls.Request) error
	Stats() calls.Stats
}

// New returns the API handler. secret is the value ChargeSpot sends in X-Voice-Secret.
func New(c Calls, connected func() bool, secret string, log *slog.Logger) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("POST /calls", func(w http.ResponseWriter, r *http.Request) {
		got := r.Header.Get(calls.SecretHeader)
		if got == "" || subtle.ConstantTimeCompare([]byte(got), []byte(secret)) != 1 {
			log.Warn("call request with a wrong secret", "remote", r.RemoteAddr)
			writeError(w, http.StatusUnauthorized, "unauthorized")
			return
		}
		var req calls.Request
		dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4<<10))
		dec.DisallowUnknownFields()
		if err := dec.Decode(&req); err != nil {
			writeError(w, http.StatusBadRequest, "invalid_json")
			return
		}
		switch err := c.Submit(req); {
		case err == nil:
			writeJSON(w, http.StatusAccepted, map[string]string{"status": "queued"})
		case errors.Is(err, calls.ErrInvalid):
			writeError(w, http.StatusBadRequest, "invalid_request")
		case errors.Is(err, calls.ErrDuplicate):
			writeError(w, http.StatusConflict, "duplicate")
		case errors.Is(err, calls.ErrQueueFull):
			writeError(w, http.StatusServiceUnavailable, "queue_full")
		case errors.Is(err, calls.ErrUnavailable):
			writeError(w, http.StatusServiceUnavailable, "asterisk_unavailable")
		default:
			log.Error("submit call", "err", err)
			writeError(w, http.StatusInternalServerError, "internal")
		}
	})
	mux.HandleFunc("GET /health", func(w http.ResponseWriter, _ *http.Request) {
		up := connected()
		code := http.StatusOK
		if !up {
			code = http.StatusServiceUnavailable
		}
		s := c.Stats()
		writeJSON(w, code, map[string]any{"asterisk": up, "active_calls": s.Active, "queued_calls": s.Queued})
	})
	return mux
}

func writeJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(v)
}

func writeError(w http.ResponseWriter, code int, msg string) {
	writeJSON(w, code, map[string]string{"error": msg})
}
