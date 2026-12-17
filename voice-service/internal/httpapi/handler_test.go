package httpapi

import (
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/chargespot/voice-service/internal/calls"
)

type fakeCalls struct {
	err error
	got []calls.Request
}

func (f *fakeCalls) Submit(r calls.Request) error { f.got = append(f.got, r); return f.err }
func (f *fakeCalls) Stats() calls.Stats           { return calls.Stats{Active: 1, Queued: 2} }

const secret = "0123456789abcdef0123456789abcdef"

func do(h http.Handler, method, path, sec, body string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	if sec != "" {
		req.Header.Set(calls.SecretHeader, sec)
	}
	w := httptest.NewRecorder()
	h.ServeHTTP(w, req)
	return w
}

func TestPostCalls(t *testing.T) {
	body := `{"verification_id":"8f3c2a10-4b5e-4c6d-9e7f-0a1b2c3d4e5f","phone":"+94712777453","code":"5731"}`
	cases := []struct {
		name   string
		secret string
		body   string
		err    error
		want   int
	}{
		{"accepted", secret, body, nil, http.StatusAccepted},
		{"no secret", "", body, nil, http.StatusUnauthorized},
		{"wrong secret", "nope", body, nil, http.StatusUnauthorized},
		{"bad json", secret, `{`, nil, http.StatusBadRequest},
		{"unknown field", secret, `{"verification_id":"x","extra":1}`, nil, http.StatusBadRequest},
		{"invalid", secret, body, calls.ErrInvalid, http.StatusBadRequest},
		{"duplicate", secret, body, calls.ErrDuplicate, http.StatusConflict},
		{"queue full", secret, body, calls.ErrQueueFull, http.StatusServiceUnavailable},
		{"asterisk down", secret, body, calls.ErrUnavailable, http.StatusServiceUnavailable},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			f := &fakeCalls{err: c.err}
			h := New(f, func() bool { return true }, secret, slog.New(slog.NewTextHandler(io.Discard, nil)))
			if w := do(h, http.MethodPost, "/calls", c.secret, c.body); w.Code != c.want {
				t.Fatalf("got %d (%s), want %d", w.Code, w.Body, c.want)
			}
		})
	}
}

func TestHealth(t *testing.T) {
	up := true
	h := New(&fakeCalls{}, func() bool { return up }, secret, slog.New(slog.NewTextHandler(io.Discard, nil)))
	if w := do(h, http.MethodGet, "/health", "", ""); w.Code != http.StatusOK || !strings.Contains(w.Body.String(), `"active_calls":1`) {
		t.Fatalf("%d %s", w.Code, w.Body)
	}
	up = false
	if w := do(h, http.MethodGet, "/health", "", ""); w.Code != http.StatusServiceUnavailable {
		t.Fatalf("%d", w.Code)
	}
}
