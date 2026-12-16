package user

import (
	"context"
	"net/http"
	"strings"

	"github.com/google/uuid"
	"golang.org/x/crypto/bcrypt"

	"github.com/chargespot/backend/internal/audit"
	"github.com/chargespot/backend/internal/db"
	"github.com/chargespot/backend/internal/httpx"
)

type Service struct {
	store *db.Store
	audit *audit.Logger
}

func NewService(store *db.Store, audit *audit.Logger) *Service {
	return &Service{store: store, audit: audit}
}

func (s *Service) Get(ctx context.Context, id uuid.UUID) (db.User, error) {
	u, err := s.store.GetUserByID(ctx, id)
	if db.IsNotFound(err) {
		return u, httpx.NotFound("User")
	}
	return u, err
}

type UpdateProfileInput struct {
	FullName    *string `json:"full_name" validate:"omitempty,min=2,max=120"`
	Phone       *string `json:"phone" validate:"omitempty,max=20"`
	NotifyEmail *bool   `json:"notify_email"`
	NotifyInApp *bool   `json:"notify_in_app"`
}

func (s *Service) UpdateProfile(ctx context.Context, id uuid.UUID, in UpdateProfileInput) (db.User, error) {
	params := db.UpdateUserProfileParams{ID: id, NotifyEmail: in.NotifyEmail, NotifyInApp: in.NotifyInApp}
	if in.FullName != nil {
		n := strings.TrimSpace(*in.FullName)
		params.FullName = &n
	}
	if in.Phone != nil && strings.TrimSpace(*in.Phone) != "" {
		// Only numbers the verification call can reach; changing it means verifying again.
		p, err := NormalizeMobile(*in.Phone)
		if err != nil {
			return db.User{}, httpx.Validation(map[string]any{"phone": "Enter a Sri Lankan mobile number, e.g. 0771234567 or +94771234567."})
		}
		params.Phone = &p
	}
	u, err := s.store.UpdateUserProfile(ctx, params)
	if err != nil {
		if _, ok := db.UniqueViolation(err); ok {
			return u, httpx.Conflict("phone_taken", "This phone number is used by another account.").
				WithDetails(map[string]any{"phone": "This phone number is used by another account."})
		}
		return u, err
	}
	return u, nil
}

type ChangePasswordInput struct {
	CurrentPassword string `json:"current_password" validate:"required,max=72"`
	NewPassword     string `json:"new_password" validate:"required,password,nefield=CurrentPassword"`
}

// ChangePassword verifies the current password, sets the new one and signs out other sessions.
func (s *Service) ChangePassword(ctx context.Context, id uuid.UUID, in ChangePasswordInput, ip string) error {
	u, err := s.Get(ctx, id)
	if err != nil {
		return err
	}
	if bcrypt.CompareHashAndPassword([]byte(u.PasswordHash), []byte(in.CurrentPassword)) != nil {
		return httpx.New(http.StatusUnprocessableEntity, "validation_error", "Some fields are invalid.").
			WithDetails(map[string]any{"current_password": "Current password is incorrect."})
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(in.NewPassword), 12)
	if err != nil {
		return err
	}
	err = s.store.ExecTx(ctx, func(q *db.Queries) error {
		if err := q.UpdateUserPassword(ctx, db.UpdateUserPasswordParams{ID: id, PasswordHash: string(hash)}); err != nil {
			return err
		}
		return q.RevokeAllUserRefreshTokens(ctx, id)
	})
	if err != nil {
		return err
	}
	s.audit.Log(ctx, audit.Entry{ActorID: &id, Action: "user.password_changed", Entity: "user", EntityID: id.String(), IP: ip})
	return nil
}
