package calls

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"
)

func TestReporterRetriesThenDelivers(t *testing.T) {
	var hits atomic.Int32
	var got Report
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get(SecretHeader) != "events-secret" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		if hits.Add(1) < 3 {
			w.WriteHeader(http.StatusBadGateway) // ChargeSpot restarting
			return
		}
		_ = json.NewDecoder(r.Body).Decode(&got)
		w.WriteHeader(http.StatusNoContent)
	}))
	defer srv.Close()

	rep := &HTTPReporter{URL: srv.URL, Secret: "events-secret", Client: srv.Client(),
		Log: slog.New(slog.NewTextHandler(io.Discard, nil)), FirstWait: time.Millisecond}
	want := Report{VerificationID: vid, Status: StatusCompleted, CallID: "PJSIP/telnyx-1", HangupCause: "NORMAL_CLEARING"}
	rep.Report(context.Background(), want)
	if hits.Load() != 3 || got != want {
		t.Fatalf("hits=%d got=%+v", hits.Load(), got)
	}
}

func TestReporterStopsOnClientError(t *testing.T) {
	var hits atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		hits.Add(1)
		w.WriteHeader(http.StatusNotFound)
	}))
	defer srv.Close()
	rep := &HTTPReporter{URL: srv.URL, Secret: "x", Client: srv.Client(),
		Log: slog.New(slog.NewTextHandler(io.Discard, nil)), FirstWait: time.Millisecond}
	rep.Report(context.Background(), Report{VerificationID: vid, Status: StatusRinging})
	if hits.Load() != 1 {
		t.Fatalf("retried a 404: %d attempts", hits.Load())
	}
}
