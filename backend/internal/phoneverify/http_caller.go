package phoneverify

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

// HTTPCaller sends the call to the voice service (voice-service/ in this repo), which runs on
// the Asterisk server and places it through AMI. The service answers 202 once the call is
// queued; progress comes back later on POST /internal/voice/events.
type HTTPCaller struct {
	// BaseURL of the voice service, e.g. http://203.0.113.10:8080.
	BaseURL string
	// Secret is sent in X-Voice-Secret (VOICE_SERVICE_SECRET).
	Secret string
	Client *http.Client
}

// NewHTTPCaller returns a caller with a 10 second request timeout.
func NewHTTPCaller(baseURL, secret string) *HTTPCaller {
	return &HTTPCaller{
		BaseURL: strings.TrimRight(baseURL, "/"),
		Secret:  secret,
		Client:  &http.Client{Timeout: 10 * time.Second},
	}
}

func (h *HTTPCaller) Call(ctx context.Context, req CallRequest) error {
	body, err := json.Marshal(map[string]string{
		"verification_id": req.VerificationID.String(),
		"phone":           req.Phone,
		"code":            req.Code,
	})
	if err != nil {
		return err
	}
	r, err := http.NewRequestWithContext(ctx, http.MethodPost, h.BaseURL+"/calls", bytes.NewReader(body))
	if err != nil {
		return err
	}
	r.Header.Set("Content-Type", "application/json")
	r.Header.Set(EventsSecretHeader, h.Secret)
	resp, err := h.Client.Do(r)
	if err != nil {
		// The error names the URL only; the body (with the code) is never part of it.
		return fmt.Errorf("voice service: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusAccepted || resp.StatusCode == http.StatusOK {
		return nil
	}
	var e struct {
		Error string `json:"error"`
	}
	_ = json.NewDecoder(io.LimitReader(resp.Body, 1<<10)).Decode(&e)
	return fmt.Errorf("voice service answered %d %s", resp.StatusCode, e.Error)
}
