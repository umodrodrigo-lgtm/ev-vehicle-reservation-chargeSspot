package auth

import (
	"errors"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
)

func newTM() *TokenManager {
	return NewTokenManager("access-secret-access-secret-access-secret", "refresh-secret-refresh-secret-refresh", 15*time.Minute, 24*time.Hour)
}

func TestAccessTokenRoundTrip(t *testing.T) {
	tm := newTM()
	id := uuid.New()
	raw, exp, err := tm.IssueAccess(id, "admin", ScopeAdmin)
	if err != nil {
		t.Fatal(err)
	}
	if time.Until(exp) <= 14*time.Minute {
		t.Fatalf("unexpected expiry %v", exp)
	}
	c, err := tm.ParseAccess(raw)
	if err != nil {
		t.Fatal(err)
	}
	got, _ := c.UserID()
	if got != id || c.Role != "admin" || c.Scope != ScopeAdmin {
		t.Fatalf("claims mismatch: %+v", c)
	}
}

func TestAccessTokenRejectsExpiredTamperedAndOtherKeys(t *testing.T) {
	tm := newTM()
	raw, _, _ := tm.IssueAccess(uuid.New(), "client", ScopeWeb)

	// Expired: parse 1 hour later.
	later := newTM()
	later.now = func() time.Time { return time.Now().Add(time.Hour) }
	if _, err := later.ParseAccess(raw); !errors.Is(err, ErrInvalidToken) {
		t.Errorf("expired token accepted: %v", err)
	}

	// Signed with a different secret.
	other := NewTokenManager("another-secret-another-secret-another", "x", time.Minute, time.Hour)
	if _, err := other.ParseAccess(raw); err == nil {
		t.Error("token signed with another key accepted")
	}

	// alg=none must be rejected.
	none := jwt.NewWithClaims(jwt.SigningMethodNone, Claims{Role: "admin", RegisteredClaims: jwt.RegisteredClaims{
		Issuer: issuer, Subject: uuid.NewString(), ExpiresAt: jwt.NewNumericDate(time.Now().Add(time.Hour)),
	}})
	s, _ := none.SignedString(jwt.UnsafeAllowNoneSignatureType)
	if _, err := tm.ParseAccess(s); err == nil {
		t.Error("alg=none token accepted")
	}
}

func TestHashTokenIsKeyedAndStable(t *testing.T) {
	a, b := newTM(), NewTokenManager("a", "different-refresh-secret-different!!", time.Minute, time.Hour)
	raw, err := NewOpaqueToken()
	if err != nil || len(raw) < 40 {
		t.Fatalf("bad opaque token %q %v", raw, err)
	}
	if a.HashToken(raw) != a.HashToken(raw) {
		t.Error("hash not stable")
	}
	if a.HashToken(raw) == b.HashToken(raw) {
		t.Error("hash not keyed by refresh secret")
	}
}
