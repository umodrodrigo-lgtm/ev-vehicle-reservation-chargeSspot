package auth

// Integration tests: need a migrated database in DATABASE_URL (make db-up migrate-up).
// They are skipped when DATABASE_URL is not set.

import (
	"context"
	"errors"
	"fmt"
	"math/rand/v2"
	"net/url"
	"os"
	"strings"
	"sync"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/chargespot/backend/internal/audit"
	"github.com/chargespot/backend/internal/db"
	"github.com/chargespot/backend/internal/httpx"
)

type captureMailer struct {
	mu   sync.Mutex
	body string
}

func (m *captureMailer) Send(_ context.Context, _, _, body string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.body = body
	return nil
}

func setup(t *testing.T) (*Service, *db.Store, *captureMailer) {
	t.Helper()
	dsn := os.Getenv("DATABASE_URL")
	if dsn == "" {
		t.Skip("DATABASE_URL not set; skipping integration test")
	}
	pool, err := pgxpool.New(context.Background(), dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	store := db.NewStore(pool)
	mailer := &captureMailer{}
	svc := NewService(store, newTM(), audit.New(store.Queries), mailer, "http://localhost:5173")
	return svc, store, mailer
}

func uniqueEmail() string { return "it-" + uuid.NewString()[:8] + "@example.test" }

func cleanupUser(t *testing.T, store *db.Store, email string) {
	t.Cleanup(func() {
		_, _ = store.Pool.Exec(context.Background(), `DELETE FROM audit_logs WHERE actor_id IN (SELECT id FROM users WHERE email = $1)`, email)
		_, _ = store.Pool.Exec(context.Background(), `DELETE FROM users WHERE email = $1`, email)
	})
}

func code(err error) string {
	var e *httpx.Error
	if errors.As(err, &e) {
		return e.Code
	}
	return ""
}

func TestRegisterLoginRefreshRotationAndReuse(t *testing.T) {
	svc, store, _ := setup(t)
	ctx := context.Background()
	email := uniqueEmail()
	cleanupUser(t, store, email)

	s1, err := svc.Register(ctx, RegisterInput{FullName: "Test Driver", Email: strings.ToUpper(email), Phone: mobile(),
		Password: "Passw0rd!"}, ClientInfo{})
	if err != nil {
		t.Fatal(err)
	}
	if s1.User.Email != email || s1.User.Role != "client" || s1.User.PhoneVerifiedAt != nil {
		t.Fatalf("unexpected user %+v", s1.User)
	}

	if _, err := svc.Register(ctx, RegisterInput{FullName: "Dup", Email: email, Phone: mobile(), Password: "Passw0rd!"}, ClientInfo{}); code(err) != "email_taken" {
		t.Fatalf("duplicate email: want email_taken, got %v", err)
	}
	if _, err := svc.Login(ctx, LoginInput{Identifier: email, Password: "wrong-pass1"}, ScopeWeb, ClientInfo{}); code(err) != "invalid_credentials" {
		t.Fatalf("wrong password: got %v", err)
	}
	if _, err := svc.Login(ctx, LoginInput{Identifier: email, Password: "Passw0rd!"}, ScopeAdmin, ClientInfo{}); err == nil {
		t.Fatal("client must not get an admin session")
	}

	s2, err := svc.Refresh(ctx, s1.RefreshToken, ScopeWeb, ClientInfo{})
	if err != nil {
		t.Fatalf("refresh: %v", err)
	}
	if s2.RefreshToken == s1.RefreshToken {
		t.Fatal("refresh token was not rotated")
	}
	if _, err := svc.Refresh(ctx, s2.RefreshToken, ScopeAdmin, ClientInfo{}); code(err) != "invalid_refresh_token" {
		t.Fatalf("scope mismatch should fail, got %v", err)
	}

	// Re-using the old token revokes the family: s2's token must stop working too.
	if _, err := svc.Refresh(ctx, s1.RefreshToken, ScopeWeb, ClientInfo{}); code(err) != "refresh_token_reused" {
		t.Fatalf("reuse: want refresh_token_reused, got %v", err)
	}
	if _, err := svc.Refresh(ctx, s2.RefreshToken, ScopeWeb, ClientInfo{}); err == nil {
		t.Fatal("token family should be revoked after reuse")
	}

	// Logout revokes.
	s3, err := svc.Login(ctx, LoginInput{Identifier: email, Password: "Passw0rd!"}, ScopeWeb, ClientInfo{})
	if err != nil {
		t.Fatal(err)
	}
	if err := svc.Logout(ctx, s3.RefreshToken); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Refresh(ctx, s3.RefreshToken, ScopeWeb, ClientInfo{}); err == nil {
		t.Fatal("refresh after logout should fail")
	}
}

func TestLoginByPhoneAndBlockedAccount(t *testing.T) {
	svc, store, _ := setup(t)
	ctx := context.Background()
	email := uniqueEmail()
	cleanupUser(t, store, email)
	phone := fmt.Sprintf("077%07d", rand.IntN(10_000_000)) // local Sri Lankan format

	s, err := svc.Register(ctx, RegisterInput{FullName: "Phone User", Email: email, Phone: phone, Password: "Passw0rd!"}, ClientInfo{})
	if err != nil {
		t.Fatal(err)
	}
	if s.User.Phone == nil || !strings.HasPrefix(*s.User.Phone, "+9477") {
		t.Fatalf("phone not normalised: %v", s.User.Phone)
	}
	if _, err := svc.Login(ctx, LoginInput{Identifier: phone, Password: "Passw0rd!"}, ScopeWeb, ClientInfo{}); err != nil {
		t.Fatalf("login by phone: %v", err)
	}
	if _, err := store.SetUserStatus(ctx, db.SetUserStatusParams{ID: s.User.ID, Status: "blocked"}); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Login(ctx, LoginInput{Identifier: email, Password: "Passw0rd!"}, ScopeWeb, ClientInfo{}); code(err) != "account_blocked" {
		t.Fatalf("blocked: got %v", err)
	}
	if _, err := svc.Refresh(ctx, s.RefreshToken, ScopeWeb, ClientInfo{}); code(err) != "account_blocked" {
		t.Fatalf("blocked refresh: got %v", err)
	}
}

func TestPasswordResetFlow(t *testing.T) {
	svc, store, mailer := setup(t)
	ctx := context.Background()
	email := uniqueEmail()
	cleanupUser(t, store, email)

	s, err := svc.Register(ctx, RegisterInput{FullName: "Reset User", Email: email, Phone: mobile(), Password: "Passw0rd!"}, ClientInfo{})
	if err != nil {
		t.Fatal(err)
	}
	if err := svc.ForgotPassword(ctx, ForgotPasswordInput{Email: "nobody-" + email}, ClientInfo{}); err != nil {
		t.Fatalf("unknown email must not error: %v", err)
	}
	if err := svc.ForgotPassword(ctx, ForgotPasswordInput{Email: email}, ClientInfo{}); err != nil {
		t.Fatal(err)
	}
	i := strings.Index(mailer.body, "token=")
	if i < 0 {
		t.Fatalf("no reset link in email: %q", mailer.body)
	}
	tok, _ := url.QueryUnescape(strings.Fields(mailer.body[i+len("token="):])[0])

	if err := svc.ResetPassword(ctx, ResetPasswordInput{Token: tok, Password: "NewPassw0rd"}, ClientInfo{}); err != nil {
		t.Fatalf("reset: %v", err)
	}
	if err := svc.ResetPassword(ctx, ResetPasswordInput{Token: tok, Password: "Another1pw"}, ClientInfo{}); code(err) != "invalid_reset_token" {
		t.Fatalf("token reuse should fail, got %v", err)
	}
	if _, err := svc.Refresh(ctx, s.RefreshToken, ScopeWeb, ClientInfo{}); err == nil {
		t.Fatal("sessions must be revoked after reset")
	}
	if _, err := svc.Login(ctx, LoginInput{Identifier: email, Password: "NewPassw0rd"}, ScopeWeb, ClientInfo{}); err != nil {
		t.Fatalf("login with new password: %v", err)
	}
}

// mobile returns a random Sri Lankan mobile in local format (registration requires one).
func mobile() string { return fmt.Sprintf("077%07d", rand.IntN(10_000_000)) }

func TestRegisterRequiresSriLankanMobile(t *testing.T) {
	svc, store, _ := setup(t)
	ctx := context.Background()
	email := uniqueEmail()
	cleanupUser(t, store, email)
	for _, phone := range []string{"", "0112345678", "+447911123456"} {
		_, err := svc.Register(ctx, RegisterInput{FullName: "No Mobile", Email: email, Phone: phone, Password: "Passw0rd!"}, ClientInfo{})
		if code(err) != "validation_error" {
			t.Errorf("phone %q: want validation_error, got %v", phone, err)
		}
	}
}
