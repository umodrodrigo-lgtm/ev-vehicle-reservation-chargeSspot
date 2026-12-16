package admin

import (
	"net/http"
	"time"

	"github.com/gin-gonic/gin"

	"github.com/chargespot/backend/internal/db"
	"github.com/chargespot/backend/internal/httpx"
)

var callStatuses = []string{"queued", "ringing", "answered", "completed", "no_answer", "busy", "failed"}

// listPhoneVerifications lists verification calls, newest first. The code itself is never
// stored, so it can't be shown.
func (h *Handler) listPhoneVerifications(c *gin.Context) {
	status, ok := qOneOf(c, "call_status", callStatuses...)
	if !ok {
		return
	}
	userID, ok := qUUID(c, "user_id")
	if !ok {
		return
	}
	p := httpx.ParsePage(c)
	ctx := c.Request.Context()
	rows, err := h.store.AdminListPhoneVerifications(ctx, db.AdminListPhoneVerificationsParams{
		UserID: userID, CallStatus: status, Search: q(c, "q"), Lim: p.Limit(), Off: p.Offset(),
	})
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	total, err := h.store.AdminCountPhoneVerifications(ctx, db.AdminCountPhoneVerificationsParams{
		UserID: userID, CallStatus: status, Search: q(c, "q"),
	})
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	c.JSON(http.StatusOK, httpx.NewList(rows, p, total))
}

// phoneVerificationSummary: verified/unverified clients and call results over the last 7 days.
func (h *Handler) phoneVerificationSummary(c *gin.Context) {
	const days = 7
	since := time.Now().Add(-days * 24 * time.Hour)
	s, err := h.store.AdminPhoneVerificationSummary(c.Request.Context(), &since)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{
		"unverified_clients": s.UnverifiedClients,
		"verified_clients":   s.VerifiedClients,
		"period_days":        days,
		"calls":              s.CallsSince,
		"answered":           s.AnsweredSince,
		"unreached":          s.UnreachedSince,
		"verified":           s.VerifiedSince,
	})
}
