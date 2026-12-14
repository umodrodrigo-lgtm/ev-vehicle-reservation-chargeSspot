package auth

import (
	"net/http"
	"time"

	"github.com/gin-gonic/gin"

	"github.com/chargespot/backend/internal/httpx"
	"github.com/chargespot/backend/internal/user"
)

// Refresh tokens travel in an HttpOnly cookie scoped to /api/v1/auth. Web and admin use
// different cookie names because browsers share cookies across localhost ports.
var cookieNames = map[string]string{ScopeWeb: "cs_rt", ScopeAdmin: "cs_admin_rt"}

const cookiePath = "/api/v1/auth"

type Handler struct {
	svc          *Service
	secureCookie bool
}

func NewHandler(svc *Service, secureCookie bool) *Handler {
	return &Handler{svc: svc, secureCookie: secureCookie}
}

// Register mounts the auth routes. `limit` is applied to credential endpoints.
func (h *Handler) Register(rg *gin.RouterGroup, limit, refreshLimit gin.HandlerFunc) {
	g := rg.Group("/auth")
	g.POST("/register", limit, h.register)
	g.POST("/login", limit, h.login)
	g.POST("/refresh", refreshLimit, h.refresh)
	g.POST("/logout", h.logout)
	g.POST("/forgot-password", limit, h.forgotPassword)
	g.POST("/reset-password", limit, h.resetPassword)
}

type sessionResponse struct {
	AccessToken  string      `json:"access_token"`
	TokenType    string      `json:"token_type"`
	ExpiresIn    int64       `json:"expires_in"`
	ExpiresAt    time.Time   `json:"expires_at"`
	RefreshToken string      `json:"refresh_token,omitempty"`
	User         user.Public `json:"user"`
}

// scopeOf reads the requested app scope (?scope=admin or "scope" in body), default web.
func scopeOf(c *gin.Context, bodyScope string) string {
	s := bodyScope
	if s == "" {
		s = c.Query("scope")
	}
	if s == ScopeAdmin {
		return ScopeAdmin
	}
	return ScopeWeb
}

func clientInfo(c *gin.Context) ClientInfo {
	return ClientInfo{UserAgent: c.Request.UserAgent(), IP: c.ClientIP()}
}

// writeSession sets the refresh cookie and returns the access token. Non-browser clients can
// ask for the refresh token in the body with "refresh_in_body": true.
func (h *Handler) writeSession(c *gin.Context, status int, s *Session, inBody bool) {
	http.SetCookie(c.Writer, &http.Cookie{
		Name:     cookieNames[s.Scope],
		Value:    s.RefreshToken,
		Path:     cookiePath,
		Expires:  s.RefreshExpires,
		MaxAge:   int(time.Until(s.RefreshExpires).Seconds()),
		HttpOnly: true,
		Secure:   h.secureCookie,
		SameSite: http.SameSiteStrictMode,
	})
	resp := sessionResponse{
		AccessToken: s.AccessToken,
		TokenType:   "Bearer",
		ExpiresIn:   int64(time.Until(s.AccessExpiresAt).Seconds()),
		ExpiresAt:   s.AccessExpiresAt,
		User:        user.ToPublic(s.User),
	}
	if inBody {
		resp.RefreshToken = s.RefreshToken
	}
	c.Header("Cache-Control", "no-store")
	c.JSON(status, resp)
}

func (h *Handler) clearCookie(c *gin.Context, scope string) {
	http.SetCookie(c.Writer, &http.Cookie{
		Name: cookieNames[scope], Value: "", Path: cookiePath, MaxAge: -1,
		HttpOnly: true, Secure: h.secureCookie, SameSite: http.SameSiteStrictMode,
	})
}

func (h *Handler) register(c *gin.Context) {
	var in struct {
		RegisterInput
		RefreshInBody bool `json:"refresh_in_body"`
	}
	if err := httpx.BindJSON(c, &in); err != nil {
		httpx.Fail(c, err)
		return
	}
	s, err := h.svc.Register(c.Request.Context(), in.RegisterInput, clientInfo(c))
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	h.writeSession(c, http.StatusCreated, s, in.RefreshInBody)
}

func (h *Handler) login(c *gin.Context) {
	var in struct {
		LoginInput
		Scope         string `json:"scope" validate:"omitempty,oneof=web admin"`
		RefreshInBody bool   `json:"refresh_in_body"`
	}
	if err := httpx.BindJSON(c, &in); err != nil {
		httpx.Fail(c, err)
		return
	}
	s, err := h.svc.Login(c.Request.Context(), in.LoginInput, scopeOf(c, in.Scope), clientInfo(c))
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	h.writeSession(c, http.StatusOK, s, in.RefreshInBody)
}

type refreshBody struct {
	Scope         string `json:"scope" validate:"omitempty,oneof=web admin"`
	RefreshToken  string `json:"refresh_token" validate:"omitempty,max=128"`
	RefreshInBody bool   `json:"refresh_in_body"`
}

// readRefresh takes the token from the body (API clients) or the scope's cookie (browsers).
// An empty body is allowed.
func (h *Handler) readRefresh(c *gin.Context) (refreshBody, string, error) {
	var in refreshBody
	if c.Request.ContentLength != 0 {
		if err := httpx.BindJSON(c, &in); err != nil {
			return in, "", err
		}
	}
	scope := scopeOf(c, in.Scope)
	raw := in.RefreshToken
	if raw == "" {
		raw, _ = c.Cookie(cookieNames[scope])
	}
	return in, raw, nil
}

func (h *Handler) refresh(c *gin.Context) {
	in, raw, err := h.readRefresh(c)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	scope := scopeOf(c, in.Scope)
	s, err := h.svc.Refresh(c.Request.Context(), raw, scope, clientInfo(c))
	if err != nil {
		h.clearCookie(c, scope)
		httpx.Fail(c, err)
		return
	}
	h.writeSession(c, http.StatusOK, s, in.RefreshInBody || in.RefreshToken != "")
}

func (h *Handler) logout(c *gin.Context) {
	in, raw, err := h.readRefresh(c)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	if err := h.svc.Logout(c.Request.Context(), raw); err != nil {
		httpx.Fail(c, err)
		return
	}
	h.clearCookie(c, scopeOf(c, in.Scope))
	c.Status(http.StatusNoContent)
}

func (h *Handler) forgotPassword(c *gin.Context) {
	var in ForgotPasswordInput
	if err := httpx.BindJSON(c, &in); err != nil {
		httpx.Fail(c, err)
		return
	}
	if err := h.svc.ForgotPassword(c.Request.Context(), in, clientInfo(c)); err != nil {
		httpx.Fail(c, err)
		return
	}
	c.JSON(http.StatusAccepted, gin.H{"message": "If an account exists for that email, a reset link is on its way."})
}

func (h *Handler) resetPassword(c *gin.Context) {
	var in ResetPasswordInput
	if err := httpx.BindJSON(c, &in); err != nil {
		httpx.Fail(c, err)
		return
	}
	if err := h.svc.ResetPassword(c.Request.Context(), in, clientInfo(c)); err != nil {
		httpx.Fail(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"message": "Password updated. Please sign in with your new password."})
}
