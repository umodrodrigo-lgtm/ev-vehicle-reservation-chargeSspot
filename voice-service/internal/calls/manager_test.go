package calls

import (
	"context"
	"io"
	"log/slog"
	"sync"
	"testing"
	"time"

	"github.com/chargespot/voice-service/internal/ami"
)

const vid = "8f3c2a10-4b5e-4c6d-9e7f-0a1b2c3d4e5f"

type fakeAMI struct {
	mu        sync.Mutex
	connected bool
	refuse    bool
	actions   []struct {
		name    string
		headers []ami.Header
	}
}

func (f *fakeAMI) Connected() bool { f.mu.Lock(); defer f.mu.Unlock(); return f.connected }

func (f *fakeAMI) Action(_ context.Context, name string, h []ami.Header) (ami.Message, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.actions = append(f.actions, struct {
		name    string
		headers []ami.Header
	}{name, h})
	if f.refuse {
		return ami.Message{"Response": "Error", "Message": "Originate failed"}, nil
	}
	return ami.Message{"Response": "Success"}, nil
}

func (f *fakeAMI) originates() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	n := 0
	for _, a := range f.actions {
		if a.name == "Originate" {
			n++
		}
	}
	return n
}

type fakeReporter struct{ ch chan Report }

func (f *fakeReporter) Report(_ context.Context, r Report) { f.ch <- r }

func (f *fakeReporter) next(t *testing.T) Report {
	t.Helper()
	select {
	case r := <-f.ch:
		return r
	case <-time.After(3 * time.Second):
		t.Fatal("no report")
		return Report{}
	}
}

func setup(t *testing.T, cfg Config) (*Manager, *fakeAMI, *fakeReporter) {
	t.Helper()
	if cfg.MaxConcurrent == 0 {
		cfg = Config{Endpoint: "telnyx", Context: "chargespot-otp", MaxConcurrent: 2, QueueSize: 5,
			RingTimeout: 30 * time.Second, QueueTimeout: time.Minute, MaxCallTime: time.Minute, RememberFor: time.Hour}
	}
	a := &fakeAMI{connected: true}
	rep := &fakeReporter{ch: make(chan Report, 16)}
	m := NewManager(cfg, a, rep, slog.New(slog.NewTextHandler(io.Discard, nil)))
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	go m.Run(ctx)
	return m, a, rep
}

func req(id string) Request { return Request{VerificationID: id, Phone: "+94712777453", Code: "5731"} }

func waitFor(t *testing.T, what string, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(3 * time.Second)
	for !cond() {
		if time.Now().After(deadline) {
			t.Fatalf("timed out waiting for %s", what)
		}
		time.Sleep(5 * time.Millisecond)
	}
}

func TestAnsweredCall(t *testing.T) {
	m, a, rep := setup(t, Config{})
	if err := m.Submit(req(vid)); err != nil {
		t.Fatal(err)
	}
	waitFor(t, "originate", func() bool { return a.originates() == 1 })

	a.mu.Lock()
	h := a.actions[0].headers
	a.mu.Unlock()
	want := map[string]bool{
		"ActionID=" + vid: true, "ChannelId=" + vid: true, "Channel=PJSIP/+94712777453@telnyx": true,
		"Context=chargespot-otp": true, "Exten=s": true, "Timeout=30000": true, "Async=true": true,
		"Variable=OTP=5731": true, "Variable=VERIFICATION_ID=" + vid: true,
	}
	for _, x := range h {
		delete(want, x.Key+"="+x.Value)
	}
	if len(want) != 0 {
		t.Fatalf("originate is missing %v (sent %v)", want, h)
	}

	ch := "PJSIP/telnyx-00000007"
	m.HandleEvent(ami.Message{"Event": "Newstate", "Uniqueid": vid, "Channel": ch, "ChannelStateDesc": "Ringing"})
	m.HandleEvent(ami.Message{"Event": "Newstate", "Uniqueid": vid, "Channel": ch, "ChannelStateDesc": "Ringing"})
	m.HandleEvent(ami.Message{"Event": "Newstate", "Uniqueid": vid, "Channel": ch, "ChannelStateDesc": "Up"})
	m.HandleEvent(ami.Message{"Event": "OriginateResponse", "ActionID": vid, "Response": "Success", "Reason": "4"})
	m.HandleEvent(ami.Message{"Event": "Hangup", "Uniqueid": vid, "Channel": ch, "Cause": "16"})
	m.HandleEvent(ami.Message{"Event": "Hangup", "Uniqueid": vid, "Channel": ch, "Cause": "16"}) // ignored

	for _, want := range []Report{
		{VerificationID: vid, Status: StatusRinging, CallID: ch},
		{VerificationID: vid, Status: StatusAnswered, CallID: ch},
		{VerificationID: vid, Status: StatusCompleted, CallID: ch, HangupCause: "NORMAL_CLEARING"},
	} {
		if got := rep.next(t); got != want {
			t.Fatalf("got %+v, want %+v", got, want)
		}
	}
	select {
	case r := <-rep.ch:
		t.Fatalf("unexpected extra report %+v", r)
	case <-time.After(50 * time.Millisecond):
	}
	waitFor(t, "slot freed", func() bool { return m.Stats().Active == 0 })
}

func TestBusyAndNoAnswer(t *testing.T) {
	m, a, rep := setup(t, Config{})
	busy, missed := vid, "00000000-0000-4000-8000-000000000002"
	for _, id := range []string{busy, missed} {
		if err := m.Submit(req(id)); err != nil {
			t.Fatal(err)
		}
	}
	waitFor(t, "two originates", func() bool { return a.originates() == 2 })
	m.HandleEvent(ami.Message{"Event": "Hangup", "Uniqueid": busy, "Cause": "17"})
	m.HandleEvent(ami.Message{"Event": "Newstate", "Uniqueid": missed, "ChannelStateDesc": "Ringing"})
	m.HandleEvent(ami.Message{"Event": "Hangup", "Uniqueid": missed, "Cause": "19"})

	got := map[string][]string{}
	for range 3 {
		r := rep.next(t)
		got[r.VerificationID] = append(got[r.VerificationID], r.Status+"/"+r.HangupCause)
	}
	if g := got[busy]; len(g) != 1 || g[0] != "busy/USER_BUSY" {
		t.Fatalf("busy call: %v", g)
	}
	if g := got[missed]; len(g) != 2 || g[0] != "ringing/" || g[1] != "no_answer/NO_ANSWER" {
		t.Fatalf("missed call: %v", g)
	}
}

func TestOriginateFailureWithoutHangup(t *testing.T) {
	m, a, rep := setup(t, Config{})
	_ = m.Submit(req(vid))
	waitFor(t, "originate", func() bool { return a.originates() == 1 })
	m.HandleEvent(ami.Message{"Event": "OriginateResponse", "ActionID": vid, "Response": "Failure", "Reason": "0", "Uniqueid": "<null>"})
	if r := rep.next(t); r.Status != StatusFailed || r.HangupCause != "ORIGINATE_FAILED" {
		t.Fatalf("got %+v", r)
	}
}

func TestOriginateRefused(t *testing.T) {
	m, a, rep := setup(t, Config{})
	a.refuse = true
	_ = m.Submit(req(vid))
	if r := rep.next(t); r.Status != StatusFailed || r.HangupCause != "ORIGINATE_ERROR" {
		t.Fatalf("got %+v", r)
	}
}

func TestSubmitRules(t *testing.T) {
	m, a, _ := setup(t, Config{})
	bad := []Request{
		{VerificationID: "not-a-uuid", Phone: "+94712777453", Code: "1234"},
		{VerificationID: vid, Phone: "+94112345678", Code: "1234"},  // landline
		{VerificationID: vid, Phone: "+94712777453", Code: "12345"}, // 5 digits
		{VerificationID: vid, Phone: "+94712777453", Code: "12\r\n"},
	}
	for _, r := range bad {
		if err := m.Submit(r); err != ErrInvalid {
			t.Fatalf("%+v: want ErrInvalid, got %v", r, err)
		}
	}
	if err := m.Submit(req(vid)); err != nil {
		t.Fatal(err)
	}
	if err := m.Submit(req(vid)); err != ErrDuplicate {
		t.Fatalf("want ErrDuplicate, got %v", err)
	}
	a.mu.Lock()
	a.connected = false
	a.mu.Unlock()
	if err := m.Submit(req("00000000-0000-4000-8000-000000000003")); err != ErrUnavailable {
		t.Fatalf("want ErrUnavailable, got %v", err)
	}
}

func TestConcurrencyLimitAndQueue(t *testing.T) {
	cfg := Config{Endpoint: "telnyx", Context: "chargespot-otp", MaxConcurrent: 1, QueueSize: 1,
		RingTimeout: 30 * time.Second, QueueTimeout: time.Minute, MaxCallTime: time.Minute, RememberFor: time.Hour}
	m, a, rep := setup(t, cfg)
	first, second, third := vid, "00000000-0000-4000-8000-000000000002", "00000000-0000-4000-8000-000000000003"
	_ = m.Submit(req(first))
	waitFor(t, "first call placed", func() bool { return a.originates() == 1 })
	if err := m.Submit(req(second)); err != nil {
		t.Fatal(err)
	}
	if err := m.Submit(req(third)); err != ErrQueueFull {
		t.Fatalf("want ErrQueueFull, got %v", err)
	}
	time.Sleep(50 * time.Millisecond)
	if a.originates() != 1 {
		t.Fatal("second call placed while the first was still active")
	}
	m.HandleEvent(ami.Message{"Event": "Hangup", "Uniqueid": first, "Cause": "17"})
	rep.next(t)
	waitFor(t, "second call placed", func() bool { return a.originates() == 2 })
}

func TestCallWithoutHangupIsClosed(t *testing.T) {
	cfg := Config{Endpoint: "telnyx", Context: "chargespot-otp", MaxConcurrent: 1, QueueSize: 1,
		RingTimeout: 30 * time.Second, QueueTimeout: time.Minute, MaxCallTime: 100 * time.Millisecond, RememberFor: time.Hour}
	m, a, rep := setup(t, cfg)
	_ = m.Submit(req(vid))
	waitFor(t, "originate", func() bool { return a.originates() == 1 })
	m.HandleEvent(ami.Message{"Event": "Newstate", "Uniqueid": vid, "Channel": "PJSIP/telnyx-1", "ChannelStateDesc": "Up"})
	rep.next(t) // answered
	r := rep.next(t)
	if r.Status != StatusCompleted || r.HangupCause != "MAX_CALL_TIME" {
		t.Fatalf("got %+v", r)
	}
	a.mu.Lock()
	last := a.actions[len(a.actions)-1]
	a.mu.Unlock()
	if last.name != "Hangup" {
		t.Fatalf("expected a Hangup action, got %s", last.name)
	}
}

func TestHangupStatus(t *testing.T) {
	cases := []struct {
		answered bool
		cause    string
		want     string
	}{
		{true, "16", StatusCompleted}, {true, "17", StatusCompleted},
		{false, "17", StatusBusy}, {false, "19", StatusNoAnswer}, {false, "21", StatusNoAnswer},
		{false, "16", StatusNoAnswer}, {false, "1", StatusFailed}, {false, "34", StatusFailed}, {false, "", StatusFailed},
	}
	for _, c := range cases {
		if got := HangupStatus(c.answered, c.cause); got != c.want {
			t.Errorf("HangupStatus(%v, %q) = %s, want %s", c.answered, c.cause, got, c.want)
		}
	}
	if CauseName("16") != "NORMAL_CLEARING" || CauseName("99") != "CAUSE_99" || CauseName("x") != "UNKNOWN" {
		t.Error("CauseName")
	}
	if MaskPhone("+94712777453") != "+9471*****53" {
		t.Error(MaskPhone("+94712777453"))
	}
}
