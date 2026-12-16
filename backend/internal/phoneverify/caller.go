package phoneverify

import (
	"context"
	"log/slog"
	"time"

	"github.com/google/uuid"
)

// CallRequest asks the voice side to call Phone and read Code to whoever answers.
type CallRequest struct {
	VerificationID uuid.UUID
	Phone          string // E.164, Sri Lankan mobile
	Code           string // 4 digits
}

// Caller places the verification call. It returns once the call is accepted (queued), not
// when it ends: progress comes back later through Service.HandleEvent.
//
// Phase 1 ships FakeCaller. Phase 2 adds a caller that sends the request to the voice
// service, which drives Asterisk (AMI or ARI).
type Caller interface {
	Call(ctx context.Context, req CallRequest) error
}

// FakeCaller stands in for the voice service during development. It logs the call and plays
// out a normal call (ringing, answered, completed) so the verify page can be tested end to end
// without Asterisk.
type FakeCaller struct {
	Log *slog.Logger
	// ShowCode writes the code to the log. Only ever true in development.
	ShowCode bool
	// Report receives the simulated call events (set to Service.HandleEvent).
	Report func(ctx context.Context, ev Event) error
	// Step is the delay between simulated events; 0 means 2 seconds.
	Step time.Duration
}

func (f *FakeCaller) Call(_ context.Context, req CallRequest) error {
	attrs := []any{"verification_id", req.VerificationID, "phone", req.Phone}
	if f.ShowCode {
		attrs = append(attrs, "code", req.Code)
	}
	f.Log.Warn("fake voice call (no real call is made)", attrs...)
	if f.Report == nil {
		return nil
	}
	step := f.Step
	if step == 0 {
		step = 2 * time.Second
	}
	go func() {
		callID := "fake-" + req.VerificationID.String()[:8]
		for _, st := range []string{StatusRinging, StatusAnswered, StatusCompleted} {
			time.Sleep(step)
			ev := Event{VerificationID: req.VerificationID, Status: st, CallID: callID}
			if st == StatusCompleted {
				ev.HangupCause = "NORMAL_CLEARING"
			}
			if err := f.Report(context.Background(), ev); err != nil {
				f.Log.Error("fake voice call: report event", "err", err)
				return
			}
		}
	}()
	return nil
}
