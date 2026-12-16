// Package phoneverify verifies a client's mobile number with a voice call: the call reads a
// 4-digit code (press 1 to repeat) and the user types it on the verify page.
//
// ChargeSpot owns the code: it creates it, stores only an HMAC of it and checks it. The voice
// side (FakeCaller now, the voice service + Asterisk later) only delivers it and reports how
// the call went.
package phoneverify

import (
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"math/big"
	"net/http"
	"regexp"
	"time"

	"github.com/google/uuid"

	"github.com/chargespot/backend/internal/audit"
	"github.com/chargespot/backend/internal/db"
	"github.com/chargespot/backend/internal/httpx"
	"github.com/chargespot/backend/internal/user"
	"github.com/chargespot/backend/internal/ws"
)

const (
	CodeLength      = 4
	CodeTTL         = 5 * time.Minute
	MaxAttempts     = 3
	ResendCooldown  = 60 * time.Second
	MaxCallsPerHour = 3 // per account and per phone number
)

// Call statuses (phone_verifications.call_status).
const (
	StatusQueued    = "queued"
	StatusRinging   = "ringing"
	StatusAnswered  = "answered"
	StatusCompleted = "completed"
	StatusNoAnswer  = "no_answer"
	StatusBusy      = "busy"
	StatusFailed    = "failed"
)

var codeFormat = regexp.MustCompile(`^[0-9]{4}$`)

var (
	ErrAlreadyVerified = httpx.Conflict("phone_already_verified", "Your mobile number is already verified.")
	ErrNoPhone         = httpx.New(http.StatusUnprocessableEntity, "phone_required", "Add your mobile number first.")
	ErrPhoneNotMobile  = httpx.New(http.StatusUnprocessableEntity, "phone_not_supported",
		"We can only call Sri Lankan mobile numbers (07X XXX XXXX). Change your number to continue.")
	ErrNoActiveCode = httpx.New(http.StatusBadRequest, "code_not_requested", "Request a call to get a code first.")
	ErrCodeExpired  = httpx.New(http.StatusBadRequest, "code_expired", "This code has expired. Request a new call.")
	ErrCodeLocked   = httpx.New(http.StatusBadRequest, "code_locked", "Too many wrong attempts. Request a new call for a new code.")
	ErrCallFailed   = httpx.New(http.StatusBadGateway, "call_failed", "We couldn’t place the call right now. Please try again in a moment.")
)

// Event is a call progress report from the voice side.
type Event struct {
	VerificationID uuid.UUID `json:"verification_id" validate:"required"`
	Status         string    `json:"status" validate:"required,oneof=ringing answered completed no_answer busy failed"`
	CallID         string    `json:"call_id" validate:"omitempty,max=128"`
	HangupCause    string    `json:"hangup_cause" validate:"omitempty,max=64"`
}

// Publisher pushes live events to the user's open pages and the admin panel (the WebSocket hub).
type Publisher interface {
	ToUserAndAdmins(id uuid.UUID, ev ws.Event)
}

type Service struct {
	store  *db.Store
	caller Caller
	audit  *audit.Logger
	pub    Publisher
	key    []byte
	now    func() time.Time
}

// NewService takes secret to key the code HMAC (a database leak alone must not reveal codes:
// 4 digits are trivial to brute-force from a plain hash).
func NewService(store *db.Store, caller Caller, audit *audit.Logger, pub Publisher, secret string) *Service {
	k := hmac.New(sha256.New, []byte(secret))
	k.Write([]byte("chargespot/phone-otp"))
	return &Service{store: store, caller: caller, audit: audit, pub: pub, key: k.Sum(nil), now: time.Now}
}

// View is what the verify page shows.
type View struct {
	Phone         *string           `json:"phone"`
	Verified      bool              `json:"verified"`
	Verification  *VerificationView `json:"verification"`
	ResendAfter   int               `json:"resend_after_seconds"` // 0 = a new call can be requested now
	CodeLength    int               `json:"code_length"`
	MaxCallsPerHr int               `json:"max_calls_per_hour"`
}

type VerificationView struct {
	ID           uuid.UUID `json:"id"`
	Phone        string    `json:"phone"`
	CallStatus   string    `json:"call_status"`
	HangupCause  *string   `json:"hangup_cause"`
	AttemptsLeft int       `json:"attempts_left"`
	ExpiresAt    time.Time `json:"expires_at"`
	Expired      bool      `json:"expired"`
	CreatedAt    time.Time `json:"created_at"`
}

// Status returns the account's phone and the latest call, if it is still usable.
func (s *Service) Status(ctx context.Context, userID uuid.UUID) (View, error) {
	u, err := s.store.GetUserByID(ctx, userID)
	if err != nil {
		return View{}, err
	}
	v := View{Phone: u.Phone, Verified: u.PhoneVerifiedAt != nil, CodeLength: CodeLength, MaxCallsPerHr: MaxCallsPerHour}
	if v.Verified {
		return v, nil
	}
	pv, err := s.store.GetLatestPhoneVerification(ctx, userID)
	if err != nil {
		if db.IsNotFound(err) {
			return v, nil
		}
		return View{}, err
	}
	v.ResendAfter = s.resendAfter(pv)
	// A code for another number (the user changed it) or one already replaced is not shown.
	if pv.CancelledAt == nil && pv.VerifiedAt == nil && u.Phone != nil && *u.Phone == pv.Phone {
		vv := s.view(pv)
		v.Verification = &vv
	}
	return v, nil
}

func (s *Service) view(pv db.PhoneVerification) VerificationView {
	left := int(pv.MaxAttempts - pv.Attempts)
	if left < 0 {
		left = 0
	}
	return VerificationView{
		ID: pv.ID, Phone: pv.Phone, CallStatus: pv.CallStatus, HangupCause: pv.HangupCause,
		AttemptsLeft: left, ExpiresAt: pv.ExpiresAt, Expired: !pv.ExpiresAt.After(s.now()), CreatedAt: pv.CreatedAt,
	}
}

func (s *Service) resendAfter(pv db.PhoneVerification) int {
	wait := pv.CreatedAt.Add(ResendCooldown).Sub(s.now())
	if wait <= 0 {
		return 0
	}
	return int(wait.Round(time.Second) / time.Second)
}

// StartCall creates a new code (the previous one stops working) and asks the caller to
// deliver it. Limits: one call per minute, MaxCallsPerHour per account and per number.
func (s *Service) StartCall(ctx context.Context, userID uuid.UUID, ip string) (View, error) {
	var (
		pv   db.PhoneVerification
		code string
	)
	err := s.store.ExecTx(ctx, func(q *db.Queries) error {
		u, err := q.LockUser(ctx, userID) // serialises concurrent "call me" clicks
		if err != nil {
			return err
		}
		if u.PhoneVerifiedAt != nil {
			return ErrAlreadyVerified
		}
		if u.Phone == nil {
			return ErrNoPhone
		}
		if !user.IsSriLankanMobile(*u.Phone) {
			return ErrPhoneNotMobile
		}
		now := s.now()
		if last, err := q.GetLatestPhoneVerification(ctx, userID); err == nil {
			if wait := s.resendAfter(last); wait > 0 {
				return tooSoon(wait, "Please wait a moment before requesting another call.")
			}
		} else if !db.IsNotFound(err) {
			return err
		}
		hourAgo := now.Add(-time.Hour)
		nUser, err := q.CountPhoneVerificationsByUserSince(ctx, db.CountPhoneVerificationsByUserSinceParams{UserID: userID, Since: hourAgo})
		if err != nil {
			return err
		}
		nPhone, err := q.CountPhoneVerificationsByPhoneSince(ctx, db.CountPhoneVerificationsByPhoneSinceParams{Phone: *u.Phone, Since: hourAgo})
		if err != nil {
			return err
		}
		if nUser >= MaxCallsPerHour || nPhone >= MaxCallsPerHour {
			return tooSoon(int(time.Hour/time.Second), "You’ve reached the limit of calls for now. Please try again in an hour.")
		}

		if code, err = newCode(); err != nil {
			return err
		}
		if err := q.CancelOpenPhoneVerifications(ctx, userID); err != nil {
			return err
		}
		pv, err = q.CreatePhoneVerification(ctx, db.CreatePhoneVerificationParams{
			UserID: userID, Phone: *u.Phone, CodeHash: s.hash(userID, *u.Phone, code),
			ExpiresAt: now.Add(CodeTTL), MaxAttempts: MaxAttempts, Ip: nonEmpty(ip),
		})
		return err
	})
	if err != nil {
		return View{}, err
	}

	callCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 10*time.Second)
	defer cancel()
	if err := s.caller.Call(callCtx, CallRequest{VerificationID: pv.ID, Phone: pv.Phone, Code: code}); err != nil {
		_, _ = s.store.UpdatePhoneVerificationCall(ctx, db.UpdatePhoneVerificationCallParams{
			ID: pv.ID, CallStatus: StatusFailed, HangupCause: nonEmpty("CALLER_ERROR"),
		})
		return View{}, httpx.Wrap(fmt.Errorf("place verification call: %w", err), ErrCallFailed.Status, ErrCallFailed.Code, ErrCallFailed.Message)
	}
	s.publish(pv)
	s.audit.Log(ctx, audit.Entry{ActorID: &userID, Action: "auth.phone_call_requested", Entity: "user", EntityID: userID.String(), IP: ip,
		Metadata: map[string]any{"verification_id": pv.ID}})
	return s.Status(ctx, userID)
}

// Verify checks the code typed on the verify page against the latest call.
func (s *Service) Verify(ctx context.Context, userID uuid.UUID, code, ip string) (db.User, error) {
	if !codeFormat.MatchString(code) {
		return db.User{}, httpx.Validation(map[string]any{"code": fmt.Sprintf("Enter the %d-digit code from the call.", CodeLength)})
	}
	var (
		u        db.User
		wrong    *httpx.Error // committed (attempt counted), then returned
		verified bool
	)
	err := s.store.ExecTx(ctx, func(q *db.Queries) error {
		var err error
		if u, err = q.LockUser(ctx, userID); err != nil {
			return err
		}
		if u.PhoneVerifiedAt != nil {
			return nil // already verified (double submit): success
		}
		pv, err := q.GetLatestPhoneVerificationForUpdate(ctx, userID)
		if err != nil {
			if db.IsNotFound(err) {
				return ErrNoActiveCode
			}
			return err
		}
		if pv.CancelledAt != nil || pv.VerifiedAt != nil || u.Phone == nil || *u.Phone != pv.Phone {
			return ErrNoActiveCode
		}
		if pv.Attempts >= pv.MaxAttempts {
			return ErrCodeLocked
		}
		if !pv.ExpiresAt.After(s.now()) {
			return ErrCodeExpired
		}
		if !hmac.Equal([]byte(s.hash(userID, pv.Phone, code)), []byte(pv.CodeHash)) {
			pv, err = q.IncrementPhoneVerificationAttempts(ctx, pv.ID)
			if err != nil {
				return err
			}
			left := pv.MaxAttempts - pv.Attempts
			if left <= 0 {
				wrong = ErrCodeLocked
			} else {
				wrong = httpx.New(http.StatusBadRequest, "code_incorrect", "That code isn’t right. Check the code from the call and try again.").
					WithDetails(map[string]any{"code": "Incorrect code.", "attempts_left": left})
			}
			return nil
		}
		if err := q.MarkPhoneVerificationVerified(ctx, pv.ID); err != nil {
			return err
		}
		u, err = q.SetUserPhoneVerified(ctx, db.SetUserPhoneVerifiedParams{ID: userID, Phone: &pv.Phone})
		verified = err == nil
		return err
	})
	if err != nil {
		return db.User{}, err
	}
	if wrong != nil {
		s.audit.Log(ctx, audit.Entry{ActorID: &userID, Action: "auth.phone_verify_failed", Entity: "user", EntityID: userID.String(), IP: ip})
		return db.User{}, wrong
	}
	if verified {
		if pv, err := s.store.GetLatestPhoneVerification(ctx, userID); err == nil {
			s.publish(pv) // admin list shows the result
		}
		s.audit.Log(ctx, audit.Entry{ActorID: &userID, Action: "auth.phone_verified", Entity: "user", EntityID: userID.String(), IP: ip,
			Metadata: map[string]any{"phone": u.Phone}})
	}
	return u, nil
}

// HandleEvent records call progress from the voice side and tells the user's open pages.
func (s *Service) HandleEvent(ctx context.Context, ev Event) error {
	pv, err := s.store.UpdatePhoneVerificationCall(ctx, db.UpdatePhoneVerificationCallParams{
		ID: ev.VerificationID, CallStatus: ev.Status, CallID: nonEmpty(ev.CallID), HangupCause: nonEmpty(ev.HangupCause),
	})
	if err != nil {
		if !db.IsNotFound(err) {
			return err
		}
		// Either unknown, or the call already finished (late/out-of-order event): ignore the latter.
		if _, err := s.store.GetPhoneVerification(ctx, ev.VerificationID); err != nil {
			if db.IsNotFound(err) {
				return httpx.NotFound("Verification")
			}
			return err
		}
		return nil
	}
	s.publish(pv)
	return nil
}

func (s *Service) publish(pv db.PhoneVerification) {
	if s.pub == nil {
		return
	}
	s.pub.ToUserAndAdmins(pv.UserID, ws.Event{Type: ws.PhoneCall, Data: map[string]any{
		"verification_id": pv.ID, "call_status": pv.CallStatus, "hangup_cause": pv.HangupCause,
	}})
}

// hash binds the code to the account and number it was sent to.
func (s *Service) hash(userID uuid.UUID, phone, code string) string {
	h := hmac.New(sha256.New, s.key)
	h.Write([]byte(userID.String() + "|" + phone + "|" + code))
	return hex.EncodeToString(h.Sum(nil))
}

func newCode() (string, error) {
	n, err := rand.Int(rand.Reader, big.NewInt(10000))
	if err != nil {
		return "", fmt.Errorf("generate code: %w", err)
	}
	return fmt.Sprintf("%04d", n.Int64()), nil
}

func tooSoon(seconds int, msg string) error {
	return httpx.New(http.StatusTooManyRequests, "rate_limited", msg).
		WithDetails(map[string]any{"retry_after_seconds": seconds})
}

func nonEmpty(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}
