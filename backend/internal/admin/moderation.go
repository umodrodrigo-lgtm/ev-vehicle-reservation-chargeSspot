package admin

import (
	"net/http"
	"strconv"

	"github.com/gin-gonic/gin"

	"github.com/chargespot/backend/internal/db"
	"github.com/chargespot/backend/internal/httpx"
	"github.com/chargespot/backend/internal/notification"
)

// ===== Reviews =====

func (h *Handler) listReviews(c *gin.Context) {
	status, ok := qOneOf(c, "status", "published", "hidden")
	if !ok {
		return
	}
	var maxRating *int32
	if v := q(c, "max_rating"); v != nil {
		n, err := strconv.Atoi(*v)
		if err != nil || n < 1 || n > 5 {
			httpx.Fail(c, httpx.Validation(map[string]any{"max_rating": "Must be 1 to 5."}))
			return
		}
		r := int32(n)
		maxRating = &r
	}
	p := httpx.ParsePage(c)
	ctx := c.Request.Context()
	rows, err := h.store.AdminListReviews(ctx, db.AdminListReviewsParams{Status: status, MaxRating: maxRating, Search: q(c, "q"), Lim: p.Limit(), Off: p.Offset()})
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	total, err := h.store.AdminCountReviews(ctx, db.AdminCountReviewsParams{Status: status, MaxRating: maxRating, Search: q(c, "q")})
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	c.JSON(http.StatusOK, httpx.NewList(rows, p, total))
}

type statusInput struct {
	Status string `json:"status" validate:"required"`
}

func (h *Handler) updateReview(c *gin.Context) {
	id, ok := httpx.ParamUUID(c, "id", "Review")
	if !ok {
		return
	}
	var in statusInput
	if err := httpx.BindJSON(c, &in); err != nil {
		httpx.Fail(c, err)
		return
	}
	if in.Status != "published" && in.Status != "hidden" {
		httpx.Fail(c, httpx.Validation(map[string]any{"status": "Must be published or hidden."}))
		return
	}
	r, err := h.store.AdminSetReviewStatus(c.Request.Context(), db.AdminSetReviewStatusParams{ID: id, Status: in.Status})
	if err != nil {
		if db.IsNotFound(err) {
			httpx.Fail(c, httpx.NotFound("Review"))
			return
		}
		httpx.Fail(c, err)
		return
	}
	h.log(c, "review."+in.Status, "review", id, map[string]any{"station_id": r.StationID, "rating": r.Rating})
	c.JSON(http.StatusOK, r)
}

// ===== Issue reports =====

func (h *Handler) listReports(c *gin.Context) {
	status, ok := qOneOf(c, "status", "open", "in_progress", "resolved", "closed")
	if !ok {
		return
	}
	station, ok := qUUID(c, "station_id")
	if !ok {
		return
	}
	p := httpx.ParsePage(c)
	ctx := c.Request.Context()
	rows, err := h.store.AdminListReports(ctx, db.AdminListReportsParams{Status: status, StationID: station, Lim: p.Limit(), Off: p.Offset()})
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	total, err := h.store.AdminCountReports(ctx, db.AdminCountReportsParams{Status: status, StationID: station})
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	c.JSON(http.StatusOK, httpx.NewList(rows, p, total))
}

type reportPatch struct {
	Status    string  `json:"status" validate:"required,oneof=open in_progress resolved closed"`
	AdminNote *string `json:"admin_note" validate:"omitempty,max=1000"`
	Notify    bool    `json:"notify"` // tell the reporter about the update
}

func (h *Handler) updateReport(c *gin.Context) {
	id, ok := httpx.ParamUUID(c, "id", "Report")
	if !ok {
		return
	}
	var in reportPatch
	if err := httpx.BindJSON(c, &in); err != nil {
		httpx.Fail(c, err)
		return
	}
	ctx := c.Request.Context()
	before, err := h.store.AdminGetReport(ctx, id)
	if err != nil {
		if db.IsNotFound(err) {
			httpx.Fail(c, httpx.NotFound("Report"))
			return
		}
		httpx.Fail(c, err)
		return
	}
	r, err := h.store.AdminUpdateReport(ctx, db.AdminUpdateReportParams{ID: id, Status: in.Status, AdminNote: trimPtr(in.AdminNote)})
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	h.log(c, "report.update", "issue_report", id, map[string]any{"from": before.Status, "to": in.Status})
	if in.Notify {
		label := map[string]string{"open": "reopened", "in_progress": "being worked on", "resolved": "resolved", "closed": "closed"}[in.Status]
		body := "Thanks for reporting a problem. Your report is now " + label + "."
		if r.AdminNote != nil {
			body += " " + *r.AdminNote
		}
		h.notify.Send(ctx, r.UserID, notification.Message{Type: "report_update", Title: "Update on your report", Body: body,
			Data: map[string]any{"report_id": r.ID}})
	}
	c.JSON(http.StatusOK, r)
}

// ===== Contact messages =====

func (h *Handler) listMessages(c *gin.Context) {
	status, ok := qOneOf(c, "status", "new", "read", "archived")
	if !ok {
		return
	}
	p := httpx.ParsePage(c)
	ctx := c.Request.Context()
	rows, err := h.store.AdminListMessages(ctx, db.AdminListMessagesParams{Status: status, Lim: p.Limit(), Off: p.Offset()})
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	total, err := h.store.AdminCountMessages(ctx, status)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	c.JSON(http.StatusOK, httpx.NewList(rows, p, total))
}

func (h *Handler) updateMessage(c *gin.Context) {
	id, ok := httpx.ParamUUID(c, "id", "Message")
	if !ok {
		return
	}
	var in statusInput
	if err := httpx.BindJSON(c, &in); err != nil {
		httpx.Fail(c, err)
		return
	}
	if in.Status != "new" && in.Status != "read" && in.Status != "archived" {
		httpx.Fail(c, httpx.Validation(map[string]any{"status": "Must be new, read or archived."}))
		return
	}
	m, err := h.store.AdminSetMessageStatus(c.Request.Context(), db.AdminSetMessageStatusParams{ID: id, Status: in.Status})
	if err != nil {
		if db.IsNotFound(err) {
			httpx.Fail(c, httpx.NotFound("Message"))
			return
		}
		httpx.Fail(c, err)
		return
	}
	c.JSON(http.StatusOK, m)
}

// ===== Audit log =====

func (h *Handler) listAudit(c *gin.Context) {
	actor, ok := qUUID(c, "actor_id")
	if !ok {
		return
	}
	p := httpx.ParsePage(c)
	ctx := c.Request.Context()
	entity, action := q(c, "entity"), q(c, "action")
	rows, err := h.store.ListAuditLogs(ctx, db.ListAuditLogsParams{Entity: entity, Action: action, ActorID: actor, Lim: p.Limit(), Off: p.Offset()})
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	total, err := h.store.AdminCountAuditLogs(ctx, db.AdminCountAuditLogsParams{Entity: entity, Action: action, ActorID: actor})
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	actions, err := h.store.AdminAuditActions(ctx)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"data": rows, "page": p.Page, "page_size": p.PageSize, "total_items": total,
		"total_pages": (total + int64(p.PageSize) - 1) / int64(p.PageSize), "actions": actions})
}
