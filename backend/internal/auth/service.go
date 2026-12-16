// Package auth handles registration, login, refresh-token rotation, logout and password reset.
package auth

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"golang.org/x/crypto/bcrypt"

	"github.com/chargespot/backend/internal/audit"
	"github.com/chargespot/backend/internal/db"
	"github.com/chargespot/backend/internal/httpx"
	"github.com/chargespot/backend/internal/notification"
	"github.com/chargespot/backend/internal/user"
)

const (
	ScopeWeb   = "web"
	ScopeAdmin = "admin"

	bcryptCost    = 12
	resetTokenTTL = time.Hour
)

var (
	ErrInvalidCredentials = httpx.New(http.StatusUnauthorized, "invalid_credentials", "Email/phone or password is incorrect.")
	ErrAccountBlocked     = httpx.New(http.StatusForbidden, "account_blocked", "This account has been blocked. Contact support.")
	ErrNotAdmin           = httpx.New(http.StatusForbidden, "forbidden", "This account does not have admin access.")
	ErrRefreshInvalid     = httpx.New(http.StatusUnauthorized, "invalid_refresh_token", "Your session has expired. Please sign in again.")
	ErrRefreshReused      = httpx.New(http.StatusUnauthorized, "refresh_token_reused", "Your session was ended for security reasons. Please sign in again.")
	ErrResetInvalid       = httpx.New(http.StatusBadRequest, "invalid_reset_token", "This reset link is invalid or has expired. Request a new one.")
	ErrEmailTaken         = httpx.Conflict("email_taken", "An account with this email already exists.").
				WithDetails(map[string]any{"email": "An account with this email already exists."})
	ErrPhoneTaken = httpx.Conflict("phone_taken", "An account with this phone number already exists.").
			WithDetails(map[string]any{"phone": "An account with this phone number already exists."})
)

// dummyHash is compared when a user is not found so login timing does not reveal which emails exist.
var dummyHash, _ = bcrypt.GenerateFromPassword([]byte("timing-equaliser-password-1"), bcryptCost)

type Service struct {
	store      *db.Store
	tokens     *TokenManager
	audit      *audit.Logger
	mailer     notification.Mailer
	webBaseURL string
	now        func() time.Time
}

func NewService(store *db.Store, tokens *TokenManager, audit *audit.Logger, mailer notification.Mailer, webBaseURL string) *Service {
	return &Service{store: store, tokens: tokens, audit: audit, mailer: mailer, webBaseURL: webBaseURL, now: time.Now}
}

// ClientInfo is request metadata stored with sessions and audit entries.
type ClientInfo struct {
	UserAgent string
	IP        string
}

// Session is the result of a successful login/refresh.
type Session struct {
	AccessToken     string
	AccessExpiresAt time.Time
	RefreshToken    string
	RefreshExpires  time.Time
	Scope           string
	User            db.User
}

type RegisterInput struct {
	FullName string `json:"full_name" validate:"required,min=2,max=120"`
	Email    string `json:"email" validate:"required,email,max=254"`
	// Required: the account stays limited until this mobile is verified by a voice call.
	Phone    string `json:"phone" validate:"required,max=20"`
	Password string `json:"password" validate:"required,password"`
}

func (s *Service) Register(ctx context.Context, in RegisterInput, ci ClientInfo) (*Session, error) {
	email := strings.ToLower(strings.TrimSpace(in.Email))
	p, err := user.NormalizeMobile(in.Phone)
	if err != nil {
		return nil, httpx.Validation(map[string]any{"phone": "Enter a Sri Lankan mobile number, e.g. 0771234567 or +94771234567."})
	}
	phone := &p
	hash, err := bcrypt.GenerateFromPassword([]byte(in.Password), bcryptCost)
	if err != nil {
		return nil, fmt.Errorf("hash password: %w", err)
	}

	u, err := s.store.CreateUser(ctx, db.CreateUserParams{
		FullName:     strings.TrimSpace(in.FullName),
		Email:        email,
		Phone:        phone,
		PasswordHash: string(hash),
		Role:         "client",
	})
	if err != nil {
		if c, ok := db.UniqueViolation(err); ok {
			if strings.Contains(c, "phone") {
				return nil, ErrPhoneTaken
			}
			return nil, ErrEmailTaken
		}
		return nil, fmt.Errorf("create user: %w", err)
	}

	s.audit.Log(ctx, audit.Entry{ActorID: &u.ID, Action: "auth.register", Entity: "user", EntityID: u.ID.String(), IP: ci.IP})
	return s.startSession(ctx, s.store.Queries, u, ScopeWeb, uuid.New(), ci)
}

type LoginInput struct {
	// Identifier is an email address or a phone number.
	Identifier string `json:"identifier" validate:"required,max=254"`
	Password   string `json:"password" validate:"required,max=72"`
}

func (s *Service) Login(ctx context.Context, in LoginInput, scope string, ci ClientInfo) (*Session, error) {
	u, err := s.findByIdentifier(ctx, in.Identifier)
	if err != nil {
		if db.IsNotFound(err) {
			_ = bcrypt.CompareHashAndPassword(dummyHash, []byte(in.Password))
			return nil, ErrInvalidCredentials
		}
		return nil, err
	}
	if bcrypt.CompareHashAndPassword([]byte(u.PasswordHash), []byte(in.Password)) != nil {
		s.audit.Log(ctx, audit.Entry{ActorID: &u.ID, Action: "auth.login_failed", Entity: "user", EntityID: u.ID.String(), IP: ci.IP,
			Metadata: map[string]any{"scope": scope}})
		return nil, ErrInvalidCredentials
	}
	if u.Status == "blocked" {
		return nil, ErrAccountBlocked
	}
	if scope == ScopeAdmin && u.Role != "admin" {
		return nil, ErrNotAdmin
	}

	if err := s.store.TouchUserLogin(ctx, u.ID); err != nil {
		return nil, err
	}
	s.audit.Log(ctx, audit.Entry{ActorID: &u.ID, Action: "auth.login", Entity: "user", EntityID: u.ID.String(), IP: ci.IP,
		Metadata: map[string]any{"scope": scope}})
	return s.startSession(ctx, s.store.Queries, u, scope, uuid.New(), ci)
}

func (s *Service) findByIdentifier(ctx context.Context, identifier string) (db.User, error) {
	id := strings.TrimSpace(identifier)
	if strings.Contains(id, "@") {
		return s.store.GetUserByEmail(ctx, strings.ToLower(id))
	}
	phone, err := user.NormalizePhone(id)
	if err != nil {
		return db.User{}, pgx.ErrNoRows // treat unparseable phones as "no such user"
	}
	return s.store.GetUserByPhone(ctx, &phone)
}

// startSession issues an access JWT and a new refresh token in the given family.
func (s *Service) startSession(ctx context.Context, q *db.Queries, u db.User, scope string, family uuid.UUID, ci ClientInfo) (*Session, error) {
	access, accessExp, err := s.tokens.IssueAccess(u.ID, u.Role, scope)
	if err != nil {
		return nil, fmt.Errorf("issue access token: %w", err)
	}
	raw, err := NewOpaqueToken()
	if err != nil {
		return nil, err
	}
	refreshExp := s.now().Add(s.tokens.RefreshTTL)
	if _, err := q.CreateRefreshToken(ctx, db.CreateRefreshTokenParams{
		UserID:    u.ID,
		FamilyID:  family,
		TokenHash: s.tokens.HashToken(raw),
		Scope:     scope,
		ExpiresAt: refreshExp,
		UserAgent: truncate(ci.UserAgent, 255),
		Ip:        truncate(ci.IP, 64),
	}); err != nil {
		return nil, fmt.Errorf("store refresh token: %w", err)
	}
	return &Session{AccessToken: access, AccessExpiresAt: accessExp, RefreshToken: raw, RefreshExpires: refreshExp, Scope: scope, User: u}, nil
}

// Refresh rotates a refresh token. Presenting an already-rotated token revokes the whole
// token family (likely theft), forcing every device in that session chain to sign in again.
func (s *Service) Refresh(ctx context.Context, raw, scope string, ci ClientInfo) (*Session, error) {
	if raw == "" {
		return nil, ErrRefreshInvalid
	}
	var (
		sess   *Session
		reused *db.RefreshToken
	)
	err := s.store.ExecTx(ctx, func(q *db.Queries) error {
		rt, err := q.GetRefreshTokenByHashForUpdate(ctx, s.tokens.HashToken(raw))
		if err != nil {
			if db.IsNotFound(err) {
				return ErrRefreshInvalid
			}
			return err
		}
		if rt.RevokedAt != nil {
			if err := q.RevokeRefreshTokenFamily(ctx, rt.FamilyID); err != nil {
				return err
			}
			reused = &rt
			return nil // commit the family revocation, then report the error
		}
		if rt.Scope != scope || !rt.ExpiresAt.After(s.now()) {
			return ErrRefreshInvalid
		}
		u, err := q.GetUserByID(ctx, rt.UserID)
		if err != nil {
			return err
		}
		if u.Status == "blocked" {
			return ErrAccountBlocked
		}
		if scope == ScopeAdmin && u.Role != "admin" {
			return ErrNotAdmin
		}
		sess, err = s.startSession(ctx, q, u, scope, rt.FamilyID, ci)
		if err != nil {
			return err
		}
		next, err := q.GetRefreshTokenByHashForUpdate(ctx, s.tokens.HashToken(sess.RefreshToken))
		if err != nil {
			return err
		}
		return q.RotateRefreshToken(ctx, db.RotateRefreshTokenParams{ID: rt.ID, ReplacedBy: &next.ID})
	})
	if err != nil {
		return nil, err
	}
	if reused != nil {
		s.audit.Log(ctx, audit.Entry{ActorID: &reused.UserID, Action: "auth.refresh_reuse_detected", Entity: "user",
			EntityID: reused.UserID.String(), IP: ci.IP, Metadata: map[string]any{"family_id": reused.FamilyID}})
		return nil, ErrRefreshReused
	}
	return sess, nil
}

// Logout revokes the presented refresh token (idempotent).
func (s *Service) Logout(ctx context.Context, raw string) error {
	if raw == "" {
		return nil
	}
	rt, err := s.store.GetRefreshTokenByHashForUpdate(ctx, s.tokens.HashToken(raw))
	if err != nil {
		if db.IsNotFound(err) {
			return nil
		}
		return err
	}
	return s.store.RevokeRefreshToken(ctx, rt.ID)
}

type ForgotPasswordInput struct {
	Email string `json:"email" validate:"required,email,max=254"`
}

// ForgotPassword emails a reset link if the account exists. It always succeeds from the
// caller's point of view so the endpoint cannot be used to discover registered emails.
func (s *Service) ForgotPassword(ctx context.Context, in ForgotPasswordInput, ci ClientInfo) error {
	u, err := s.store.GetUserByEmail(ctx, strings.ToLower(strings.TrimSpace(in.Email)))
	if err != nil {
		if db.IsNotFound(err) {
			return nil
		}
		return err
	}
	if u.Status == "blocked" {
		return nil
	}
	raw, err := NewOpaqueToken()
	if err != nil {
		return err
	}
	err = s.store.ExecTx(ctx, func(q *db.Queries) error {
		if err := q.InvalidateUserResetTokens(ctx, u.ID); err != nil {
			return err
		}
		_, err := q.CreatePasswordResetToken(ctx, db.CreatePasswordResetTokenParams{
			UserID: u.ID, TokenHash: s.tokens.HashToken(raw), ExpiresAt: s.now().Add(resetTokenTTL),
		})
		return err
	})
	if err != nil {
		return err
	}

	link := s.webBaseURL + "/reset-password?token=" + url.QueryEscape(raw)
	body := fmt.Sprintf("Hi %s,\n\nWe received a request to reset your ChargeSpot password.\n"+
		"Open this link within 1 hour to choose a new password:\n\n%s\n\n"+
		"If you didn't ask for this, you can ignore this email — your password won't change.\n\n— ChargeSpot",
		u.FullName, link)
	_ = s.mailer.Send(ctx, u.Email, "Reset your ChargeSpot password", body)
	s.audit.Log(ctx, audit.Entry{ActorID: &u.ID, Action: "auth.password_reset_requested", Entity: "user", EntityID: u.ID.String(), IP: ci.IP})
	return nil
}

type ResetPasswordInput struct {
	Token    string `json:"token" validate:"required,max=128"`
	Password string `json:"password" validate:"required,password"`
}

func (s *Service) ResetPassword(ctx context.Context, in ResetPasswordInput, ci ClientInfo) error {
	hash, err := bcrypt.GenerateFromPassword([]byte(in.Password), bcryptCost)
	if err != nil {
		return err
	}
	var userID uuid.UUID
	err = s.store.ExecTx(ctx, func(q *db.Queries) error {
		t, err := q.GetPasswordResetTokenForUpdate(ctx, s.tokens.HashToken(in.Token))
		if err != nil {
			if db.IsNotFound(err) {
				return ErrResetInvalid
			}
			return err
		}
		if t.UsedAt != nil || !t.ExpiresAt.After(s.now()) {
			return ErrResetInvalid
		}
		userID = t.UserID
		if err := q.UpdateUserPassword(ctx, db.UpdateUserPasswordParams{ID: t.UserID, PasswordHash: string(hash)}); err != nil {
			return err
		}
		if err := q.MarkPasswordResetTokenUsed(ctx, t.ID); err != nil {
			return err
		}
		// Sign out everywhere after a reset.
		return q.RevokeAllUserRefreshTokens(ctx, t.UserID)
	})
	if err != nil {
		return err
	}
	s.audit.Log(ctx, audit.Entry{ActorID: &userID, Action: "auth.password_reset", Entity: "user", EntityID: userID.String(), IP: ci.IP})
	return nil
}

// HashPassword is exposed for other services (e.g. /me password change).
func HashPassword(pw string) (string, error) {
	h, err := bcrypt.GenerateFromPassword([]byte(pw), bcryptCost)
	return string(h), err
}

// CheckPassword reports whether pw matches hash.
func CheckPassword(hash, pw string) bool {
	return bcrypt.CompareHashAndPassword([]byte(hash), []byte(pw)) == nil
}

func truncate(s string, n int) *string {
	if s == "" {
		return nil
	}
	if len(s) > n {
		s = s[:n]
	}
	return &s
}
