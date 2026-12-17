package calls

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"time"
)

// SecretHeader carries the shared secret on requests between ChargeSpot and this service.
const SecretHeader = "X-Voice-Secret"

// HTTPReporter posts reports to ChargeSpot's POST /internal/voice/events.
type HTTPReporter struct {
	URL    string
	Secret string
	Client *http.Client
	Log    *slog.Logger

	Attempts  int           // default 6
	FirstWait time.Duration // default 500ms, doubled after each failure (max 10s)
}

// Report delivers r, retrying while ChargeSpot is unreachable or answers 5xx/429. Other 4xx
// answers are final: retrying would not change them (404 means ChargeSpot doesn't know the
// verification, 401 a wrong secret).
func (h *HTTPReporter) Report(ctx context.Context, r Report) {
	body, _ := json.Marshal(r)
	attempts := h.Attempts
	if attempts == 0 {
		attempts = 6
	}
	wait := h.FirstWait
	if wait == 0 {
		wait = 500 * time.Millisecond
	}
	var lastErr error
	for i := range attempts {
		if i > 0 {
			select {
			case <-ctx.Done():
				return
			case <-time.After(wait):
			}
			wait = min(wait*2, 10*time.Second)
		}
		code, err := h.post(ctx, body)
		switch {
		case err == nil && code < 300:
			return
		case err == nil && code != http.StatusTooManyRequests && code < 500:
			h.Log.Error("report rejected by ChargeSpot", "verification_id", r.VerificationID, "status", r.Status, "http_status", code)
			return
		case err == nil:
			lastErr = fmt.Errorf("http %d", code)
		default:
			lastErr = err
		}
	}
	h.Log.Error("report not delivered", "verification_id", r.VerificationID, "status", r.Status, "err", lastErr)
}

func (h *HTTPReporter) post(ctx context.Context, body []byte) (int, error) {
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, h.URL, bytes.NewReader(body))
	if err != nil {
		return 0, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set(SecretHeader, h.Secret)
	resp, err := h.Client.Do(req)
	if err != nil {
		return 0, err
	}
	resp.Body.Close()
	return resp.StatusCode, nil
}
