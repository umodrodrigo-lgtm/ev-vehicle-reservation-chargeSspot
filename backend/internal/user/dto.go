// Package user owns user profiles: the public user representation, profile updates and
// password changes for the signed-in user (/me).
package user

import (
	"time"

	"github.com/google/uuid"

	"github.com/chargespot/backend/internal/db"
)

// Public is the user representation returned by the API (never includes the password hash).
type Public struct {
	ID              uuid.UUID  `json:"id"`
	FullName        string     `json:"full_name"`
	Email           string     `json:"email"`
	Phone           *string    `json:"phone"`
	PhoneVerifiedAt *time.Time `json:"phone_verified_at"`
	// DeletedAt is set on accounts an admin deleted that were kept (anonymised) for booking records.
	DeletedAt           *time.Time `json:"deleted_at,omitempty"`
	Role                string     `json:"role"`
	Status              string     `json:"status"`
	NoShowStrikes       int32      `json:"no_show_strikes"`
	BookingBlockedUntil *time.Time `json:"booking_blocked_until"`
	NotifyEmail         bool       `json:"notify_email"`
	NotifyInApp         bool       `json:"notify_in_app"`
	LastLoginAt         *time.Time `json:"last_login_at"`
	CreatedAt           time.Time  `json:"created_at"`
}

func ToPublic(u db.User) Public {
	return Public{
		ID:                  u.ID,
		FullName:            u.FullName,
		Email:               u.Email,
		Phone:               u.Phone,
		PhoneVerifiedAt:     u.PhoneVerifiedAt,
		DeletedAt:           u.DeletedAt,
		Role:                u.Role,
		Status:              u.Status,
		NoShowStrikes:       u.NoShowStrikes,
		BookingBlockedUntil: u.BookingBlockedUntil,
		NotifyEmail:         u.NotifyEmail,
		NotifyInApp:         u.NotifyInApp,
		LastLoginAt:         u.LastLoginAt,
		CreatedAt:           u.CreatedAt,
	}
}
