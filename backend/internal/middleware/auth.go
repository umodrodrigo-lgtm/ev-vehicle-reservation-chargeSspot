// Package middleware contains Gin middleware: authentication, RBAC, CORS, rate limiting,
// request ids, structured logging and body limits.
package middleware

import (
	"context"
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"

	"github.com/chargespot/backend/internal/auth"
	"github.com/chargespot/backend/internal/db"
	"github.com/chargespot/backend/internal/httpx"
)

const (
	ctxUserID = "auth.user_id"
	ctxRole   = "auth.role"
	ctxScope  = "auth.scope"
)

// RequireAuth validates the Bearer access token and stores the caller in the context.
func RequireAuth(tm *auth.TokenManager) gin.HandlerFunc {
	return func(c *gin.Context) {
		h := c.GetHeader("Authorization")
		raw, ok := strings.CutPrefix(h, "Bearer ")
		if !ok || raw == "" {
			c.Header("WWW-Authenticate", `Bearer realm="chargespot"`)
			httpx.Fail(c, httpx.Unauthorized("Sign in to continue."))
			return
		}
		claims, err := tm.ParseAccess(raw)
		if err != nil {
			c.Header("WWW-Authenticate", `Bearer error="invalid_token"`)
			httpx.Fail(c, httpx.New(http.StatusUnauthorized, "invalid_token", "Your session has expired. Please sign in again."))
			return
		}
		id, err := claims.UserID()
		if err != nil {
			httpx.Fail(c, httpx.New(http.StatusUnauthorized, "invalid_token", "Invalid session."))
			return
		}
		c.Set(ctxUserID, id)
		c.Set(ctxRole, claims.Role)
		c.Set(ctxScope, claims.Scope)
		c.Next()
	}
}

// OptionalAuth identifies the caller when a valid Bearer token is present and otherwise
// continues anonymously (an invalid/expired token is ignored, never an error) — for public
// endpoints that personalise results (favorites, "my vehicle" compatibility).
func OptionalAuth(tm *auth.TokenManager) gin.HandlerFunc {
	return func(c *gin.Context) {
		if raw, ok := strings.CutPrefix(c.GetHeader("Authorization"), "Bearer "); ok && raw != "" {
			if claims, err := tm.ParseAccess(raw); err == nil {
				if id, err := claims.UserID(); err == nil {
					c.Set(ctxUserID, id)
					c.Set(ctxRole, claims.Role)
					c.Set(ctxScope, claims.Scope)
				}
			}
		}
		c.Next()
	}
}

// RequireRole allows only callers whose role is one of roles. Admin endpoints additionally
// require a session started from the admin app (scope=admin).
func RequireRole(roles ...string) gin.HandlerFunc {
	return func(c *gin.Context) {
		role := c.GetString(ctxRole)
		for _, r := range roles {
			if role == r {
				if r == "admin" && c.GetString(ctxScope) != auth.ScopeAdmin {
					break
				}
				c.Next()
				return
			}
		}
		httpx.Fail(c, httpx.Forbidden("You don't have permission to do this."))
	}
}

// PhoneGate is the lookup RequirePhoneVerified needs (satisfied by *db.Store).
type PhoneGate interface {
	GetUserPhoneGate(ctx context.Context, id uuid.UUID) (db.GetUserPhoneGateRow, error)
}

// RequirePhoneVerified blocks client accounts whose mobile number is not verified yet
// (403 phone_not_verified). Admins are not affected. Use after RequireAuth.
//
// It reads the database on each request instead of trusting a token claim, so changing the
// number takes effect at once.
func RequirePhoneVerified(store PhoneGate) gin.HandlerFunc {
	return func(c *gin.Context) {
		g, err := store.GetUserPhoneGate(c.Request.Context(), UserID(c))
		if err != nil {
			if db.IsNotFound(err) {
				httpx.Fail(c, httpx.New(http.StatusUnauthorized, "invalid_token", "Invalid session."))
				return
			}
			httpx.Fail(c, err)
			return
		}
		if g.Role != "admin" && g.PhoneVerifiedAt == nil {
			httpx.Fail(c, httpx.New(http.StatusForbidden, "phone_not_verified", "Verify your mobile number to continue."))
			return
		}
		c.Next()
	}
}

// UserID returns the authenticated user's id (zero UUID if unauthenticated).
func UserID(c *gin.Context) uuid.UUID {
	v, _ := c.Get(ctxUserID)
	id, _ := v.(uuid.UUID)
	return id
}

// Role returns the authenticated user's role.
func Role(c *gin.Context) string { return c.GetString(ctxRole) }
