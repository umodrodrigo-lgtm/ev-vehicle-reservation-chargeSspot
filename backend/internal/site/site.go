// Package site serves the public marketing website: contact form submissions and
// headline network stats for the home page.
package site

import (
	"context"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/gin-gonic/gin"

	"github.com/chargespot/backend/internal/db"
	"github.com/chargespot/backend/internal/httpx"
)

// Service holds the site's business logic; handlers never touch SQL directly.
type Service struct {
	store *db.Store
	now   func() time.Time
}

func NewService(store *db.Store) *Service {
	return &Service{store: store, now: time.Now}
}

type ContactInput struct {
	Name    string `json:"name" validate:"required,min=2,max=120"`
	Email   string `json:"email" validate:"required,email,max=254"`
	Subject string `json:"subject" validate:"required,min=2,max=200"`
	Message string `json:"message" validate:"required,min=10,max=5000"`
	// Website is a honeypot: humans never see the field, simple bots fill it in.
	Website string `json:"website" validate:"max=200"`
}

// SubmitContact stores a contact message. Honeypot submissions are silently accepted
// and dropped so bots get no signal.
func (s *Service) SubmitContact(ctx context.Context, in ContactInput) error {
	in.Name = strings.TrimSpace(in.Name)
	in.Subject = strings.TrimSpace(in.Subject)
	in.Message = strings.TrimSpace(in.Message)
	in.Email = strings.TrimSpace(in.Email)
	if err := httpx.Validate(in); err != nil {
		return err
	}
	if in.Website != "" {
		slog.InfoContext(ctx, "contact honeypot triggered")
		return nil
	}
	_, err := s.store.CreateContactMessage(ctx, db.CreateContactMessageParams{
		Name: in.Name, Email: in.Email, Subject: in.Subject, Message: in.Message,
	})
	return err
}

func (s *Service) Stats(ctx context.Context) (db.PublicStatsRow, error) {
	return s.store.PublicStats(ctx, s.now().UTC())
}

type Handler struct{ svc *Service }

func NewHandler(svc *Service) *Handler { return &Handler{svc: svc} }

// Register mounts the public routes; contactLimit rate-limits the form per IP.
func (h *Handler) Register(rg *gin.RouterGroup, contactLimit gin.HandlerFunc) {
	rg.POST("/contact", contactLimit, h.contact)
	rg.GET("/stats", h.stats)
}

func (h *Handler) contact(c *gin.Context) {
	var in ContactInput
	if err := httpx.BindJSON(c, &in); err != nil {
		httpx.Fail(c, err)
		return
	}
	if err := h.svc.SubmitContact(c.Request.Context(), in); err != nil {
		httpx.Fail(c, err)
		return
	}
	c.JSON(http.StatusCreated, gin.H{"message": "Thanks — we'll get back to you within 2 business days."})
}

func (h *Handler) stats(c *gin.Context) {
	st, err := h.svc.Stats(c.Request.Context())
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	c.Header("Cache-Control", "public, max-age=60")
	c.JSON(http.StatusOK, st)
}
