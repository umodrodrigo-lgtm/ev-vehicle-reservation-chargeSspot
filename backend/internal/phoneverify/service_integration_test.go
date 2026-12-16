package phoneverify

// Integration tests: need a migrated database in DATABASE_URL; skipped without it.

import (
	"context"
	"errors"
	"fmt"
	"math/rand/v2"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/chargespot/backend/internal/audit"
	"github.com/chargespot/backend/internal/db"
	"github.com/chargespot/backend/internal/httpx"
	"github.com/chargespot/backend/internal/testutil"
	"github.com/chargespot/backend/internal/ws"
)

// recordingCaller remembers the last call instead of making one.
type recordingCaller struct {
	mu   sync.Mutex
	last CallRequest
	err  error
}

func (r *recordingCaller) Call(_ context.Context, req CallRequest) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.last = req
	return r.err
}

type recordingPub struct {
	mu     sync.Mutex
	events []ws.Event
}

func (p *recordingPub) ToUserAndAdmins(_ uuid.UUID, ev ws.Event) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.events = append(p.events, ev)
}

func setup(t *testing.T, phone string) (*Service, *recordingCaller, *recordingPub, *db.Store, db.User, *time.Time) {
	t.Helper()
	store := testutil.Store(t)
	u := testutil.NewUser(t, store)
	if phone != "" {
		var err error
		if u, err = store.UpdateUserProfile(context.Background(), db.UpdateUserProfileParams{ID: u.ID, Phone: &phone}); err != nil {
			t.Fatal(err)
		}
	}
	caller, pub := &recordingCaller{}, &recordingPub{}
	svc := NewService(store, caller, audit.New(store.Queries), pub, "test-secret-test-secret-test-secret!")
	clock := time.Now()
	svc.now = func() time.Time { return clock }
	return svc, caller, pub, store, u, &clock
}

func randomMobile() string { return fmt.Sprintf("+9477%07d", rand.IntN(10_000_000)) }

func code(t *testing.T, err error) string {
	t.Helper()
	var e *httpx.Error
	if !errors.As(err, &e) {
		t.Fatalf("want an httpx.Error, got %v", err)
	}
	return e.Code
}

func TestCallAndVerify(t *testing.T) {
	svc, caller, pub, _, u, _ := setup(t, randomMobile())
	ctx := context.Background()

	v, err := svc.StartCall(ctx, u.ID, "127.0.0.1")
	if err != nil {
		t.Fatal(err)
	}
	if v.Verification == nil || v.Verification.CallStatus != StatusQueued || v.Verification.AttemptsLeft != MaxAttempts {
		t.Fatalf("unexpected view after call: %+v", v.Verification)
	}
	if len(caller.last.Code) != CodeLength || caller.last.Phone != *u.Phone {
		t.Fatalf("unexpected call request: %+v", caller.last)
	}

	// Call progress from the voice side reaches the user's page.
	if err := svc.HandleEvent(ctx, Event{VerificationID: v.Verification.ID, Status: StatusAnswered, CallID: "c1"}); err != nil {
		t.Fatal(err)
	}
	if len(pub.events) != 2 || pub.events[1].Type != ws.PhoneCall { // queued, answered
		t.Fatalf("want two phone.call events, got %+v", pub.events)
	}

	wrongCode := "0000"
	if caller.last.Code == wrongCode {
		wrongCode = "1111"
	}
	if _, err := svc.Verify(ctx, u.ID, wrongCode, ""); code(t, err) != "code_incorrect" {
		t.Fatalf("wrong code: got %v", err)
	}
	if _, err := svc.Verify(ctx, u.ID, "12a4", ""); code(t, err) != "validation_error" {
		t.Fatalf("bad format: got %v", err)
	}

	got, err := svc.Verify(ctx, u.ID, caller.last.Code, "")
	if err != nil {
		t.Fatal(err)
	}
	if got.PhoneVerifiedAt == nil {
		t.Fatal("phone should be verified")
	}
	// A second submit is harmless; a new call is refused.
	if _, err := svc.Verify(ctx, u.ID, caller.last.Code, ""); err != nil {
		t.Fatalf("repeat verify: %v", err)
	}
	if _, err := svc.StartCall(ctx, u.ID, ""); code(t, err) != "phone_already_verified" {
		t.Fatalf("call after verify: got %v", err)
	}
}

func TestLockedAfterThreeWrongCodes(t *testing.T) {
	svc, caller, _, _, u, _ := setup(t, randomMobile())
	ctx := context.Background()
	if _, err := svc.StartCall(ctx, u.ID, ""); err != nil {
		t.Fatal(err)
	}
	wrong := "0000"
	if caller.last.Code == wrong {
		wrong = "1111"
	}
	for i := 0; i < MaxAttempts-1; i++ {
		if _, err := svc.Verify(ctx, u.ID, wrong, ""); code(t, err) != "code_incorrect" {
			t.Fatalf("attempt %d: got %v", i+1, err)
		}
	}
	if _, err := svc.Verify(ctx, u.ID, wrong, ""); code(t, err) != "code_locked" {
		t.Fatalf("last attempt: got %v", err)
	}
	// Even the right code no longer works.
	if _, err := svc.Verify(ctx, u.ID, caller.last.Code, ""); code(t, err) != "code_locked" {
		t.Fatalf("right code after lock: got %v", err)
	}
}

func TestExpiryCooldownAndHourlyLimit(t *testing.T) {
	svc, caller, _, store, u, clock := setup(t, randomMobile())
	ctx := context.Background()
	if _, err := svc.StartCall(ctx, u.ID, ""); err != nil {
		t.Fatal(err)
	}
	first := caller.last.Code

	if _, err := svc.StartCall(ctx, u.ID, ""); code(t, err) != "rate_limited" {
		t.Fatalf("call within cooldown: got %v", err)
	}

	*clock = clock.Add(CodeTTL + time.Second)
	if _, err := svc.Verify(ctx, u.ID, first, ""); code(t, err) != "code_expired" {
		t.Fatalf("expired code: got %v", err)
	}

	// The clock is fake but created_at is the database's now(), so age the rows instead.
	age := func() {
		if _, err := store.Pool.Exec(ctx, `UPDATE phone_verifications SET created_at = created_at - interval '2 minutes' WHERE user_id = $1`, u.ID); err != nil {
			t.Fatal(err)
		}
	}
	*clock = time.Now()
	for i := 1; i < MaxCallsPerHour; i++ {
		age()
		if _, err := svc.StartCall(ctx, u.ID, ""); err != nil {
			t.Fatalf("call %d: %v", i+1, err)
		}
	}
	// The newest code replaced the older ones.
	if _, err := svc.Verify(ctx, u.ID, first, ""); err == nil && first != caller.last.Code {
		t.Fatal("an older code must not verify")
	}
	age()
	if _, err := svc.StartCall(ctx, u.ID, ""); code(t, err) != "rate_limited" {
		t.Fatalf("call over the hourly limit: got %v", err)
	}
}

func TestPhoneRules(t *testing.T) {
	ctx := context.Background()

	svc, _, _, _, u, _ := setup(t, "")
	if _, err := svc.StartCall(ctx, u.ID, ""); code(t, err) != "phone_required" {
		t.Fatalf("no phone: got %v", err)
	}

	svc, _, _, store, u, _ := setup(t, randomMobile())
	if _, err := store.Pool.Exec(ctx, `UPDATE users SET phone = $2 WHERE id = $1`, u.ID, fmt.Sprintf("+9411%07d", rand.IntN(10_000_000))); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.StartCall(ctx, u.ID, ""); code(t, err) != "phone_not_supported" {
		t.Fatalf("landline: got %v", err)
	}
}

func TestChangingNumberNeedsNewVerification(t *testing.T) {
	svc, caller, _, store, u, _ := setup(t, randomMobile())
	ctx := context.Background()
	if _, err := svc.StartCall(ctx, u.ID, ""); err != nil {
		t.Fatal(err)
	}
	// The user changes the number after the call: the code sent to the old number is void.
	newPhone := randomMobile()
	if _, err := store.UpdateUserProfile(ctx, db.UpdateUserProfileParams{ID: u.ID, Phone: &newPhone}); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Verify(ctx, u.ID, caller.last.Code, ""); code(t, err) != "code_not_requested" {
		t.Fatalf("code for old number: got %v", err)
	}

	// Verified, then changed again: verification is cleared.
	if _, err := store.Pool.Exec(ctx, `UPDATE users SET phone_verified_at = now() WHERE id = $1`, u.ID); err != nil {
		t.Fatal(err)
	}
	other := randomMobile()
	got, err := store.UpdateUserProfile(ctx, db.UpdateUserProfileParams{ID: u.ID, Phone: &other})
	if err != nil {
		t.Fatal(err)
	}
	if got.PhoneVerifiedAt != nil {
		t.Fatal("a new number must clear phone_verified_at")
	}
	// Saving the same number keeps it verified.
	if _, err := store.Pool.Exec(ctx, `UPDATE users SET phone_verified_at = now() WHERE id = $1`, u.ID); err != nil {
		t.Fatal(err)
	}
	if got, err = store.UpdateUserProfile(ctx, db.UpdateUserProfileParams{ID: u.ID, Phone: &other}); err != nil || got.PhoneVerifiedAt == nil {
		t.Fatalf("same number should stay verified: %v %v", got.PhoneVerifiedAt, err)
	}
}

func TestCallerFailureMarksCallFailed(t *testing.T) {
	svc, caller, _, _, u, _ := setup(t, randomMobile())
	ctx := context.Background()
	caller.err = errors.New("voice service down")
	if _, err := svc.StartCall(ctx, u.ID, ""); code(t, err) != "call_failed" {
		t.Fatalf("got %v", err)
	}
	v, err := svc.Status(ctx, u.ID)
	if err != nil {
		t.Fatal(err)
	}
	if v.Verification == nil || v.Verification.CallStatus != StatusFailed {
		t.Fatalf("want failed call, got %+v", v.Verification)
	}
}
