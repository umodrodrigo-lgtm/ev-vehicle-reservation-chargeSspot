package notification

import (
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"

	"github.com/chargespot/backend/internal/db"
	"github.com/chargespot/backend/internal/httpx"
	"github.com/chargespot/backend/internal/ws"
)

// Message is one event to tell a user about. It is stored in-app when the user has in-app
// notifications on, and emailed when they have email on.
type Message struct {
	Type  string         // booking_confirmed, booking_cancelled, booking_reminder, ...
	Title string         // short, shown in the bell list and as the email subject
	Body  string         // one or two sentences
	Data  map[string]any // e.g. {"reservation_id": "..."} for deep links
	Link  string         // app path for the email, e.g. /app/bookings/<id>
}

// Notifier delivers Messages. Delivery problems are logged, never returned: a failed
// notification must not undo the booking that triggered it.
type Notifier struct {
	q          *db.Queries
	mailer     Mailer
	webBaseURL string
	hub        *ws.Hub // optional: pushes "notification.new" to open tabs
}

func NewNotifier(q *db.Queries, mailer Mailer, webBaseURL string, hub *ws.Hub) *Notifier {
	return &Notifier{q: q, mailer: mailer, webBaseURL: webBaseURL, hub: hub}
}

func (n *Notifier) Send(ctx context.Context, userID uuid.UUID, m Message) {
	u, err := n.q.GetUserByID(ctx, userID)
	if err != nil {
		slog.WarnContext(ctx, "notify: user lookup failed", "err", err, "type", m.Type)
		return
	}
	if u.NotifyInApp {
		data := []byte("{}")
		if m.Data != nil {
			if b, err := json.Marshal(m.Data); err == nil {
				data = b
			}
		}
		if row, err := n.q.CreateNotification(ctx, db.CreateNotificationParams{
			UserID: userID, Type: m.Type, Title: m.Title, Body: m.Body, Data: data,
		}); err != nil {
			slog.WarnContext(ctx, "notify: in-app write failed", "err", err, "type", m.Type)
		} else {
			n.hub.ToUser(userID, ws.Event{Type: ws.NotificationNew, Data: map[string]any{"id": row.ID, "type": m.Type, "title": m.Title}})
		}
	}
	if u.NotifyEmail && n.mailer != nil {
		body := "Hi " + firstName(u.FullName) + ",\n\n" + m.Body + "\n"
		if m.Link != "" {
			body += "\nView it in ChargeSpot: " + n.webBaseURL + m.Link + "\n"
		}
		body += "\n— ChargeSpot\n\nYou can turn these emails off in Profile & settings.\n"
		_ = n.mailer.Send(ctx, u.Email, "ChargeSpot: "+m.Title, body)
	}
}

func firstName(full string) string {
	for i, r := range full {
		if r == ' ' {
			return full[:i]
		}
	}
	return full
}

// ===== /me/notifications =====

type View struct {
	ID        uuid.UUID       `json:"id"`
	Type      string          `json:"type"`
	Title     string          `json:"title"`
	Body      string          `json:"body"`
	Data      json.RawMessage `json:"data"`
	ReadAt    *time.Time      `json:"read_at"`
	CreatedAt time.Time       `json:"created_at"`
}

type ListResponse struct {
	httpx.List[View]
	Unread int64 `json:"unread"`
}

type Handler struct {
	store  *db.Store
	userID func(*gin.Context) uuid.UUID
}

func NewHandler(store *db.Store, userID func(*gin.Context) uuid.UUID) *Handler {
	return &Handler{store: store, userID: userID}
}

func (h *Handler) Register(rg *gin.RouterGroup) {
	rg.GET("/me/notifications", h.list)
	rg.GET("/me/notifications/unread-count", h.unreadCount)
	rg.POST("/me/notifications/:id/read", h.markRead)
	rg.POST("/me/notifications/read-all", h.markAllRead)
}

func (h *Handler) list(c *gin.Context) {
	ctx, uid, p := c.Request.Context(), h.userID(c), httpx.ParsePage(c)
	unreadOnly := c.Query("unread") == "true"
	rows, err := h.store.ListNotifications(ctx, db.ListNotificationsParams{UserID: uid, UnreadOnly: unreadOnly, Lim: p.Limit(), Off: p.Offset()})
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	total, err := h.store.CountNotifications(ctx, db.CountNotificationsParams{UserID: uid, UnreadOnly: unreadOnly})
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	unread, err := h.store.CountUnreadNotifications(ctx, uid)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	out := make([]View, 0, len(rows))
	for _, r := range rows {
		out = append(out, View{ID: r.ID, Type: r.Type, Title: r.Title, Body: r.Body, Data: r.Data, ReadAt: r.ReadAt, CreatedAt: r.CreatedAt})
	}
	c.JSON(http.StatusOK, ListResponse{List: httpx.NewList(out, p, total), Unread: unread})
}

func (h *Handler) unreadCount(c *gin.Context) {
	n, err := h.store.CountUnreadNotifications(c.Request.Context(), h.userID(c))
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"unread": n})
}

func (h *Handler) markRead(c *gin.Context) {
	id, ok := httpx.ParamUUID(c, "id", "Notification")
	if !ok {
		return
	}
	n, err := h.store.MarkNotificationRead(c.Request.Context(), db.MarkNotificationReadParams{ID: id, UserID: h.userID(c)})
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	if n == 0 {
		httpx.Fail(c, httpx.NotFound("Notification"))
		return
	}
	c.Status(http.StatusNoContent)
}

func (h *Handler) markAllRead(c *gin.Context) {
	if _, err := h.store.MarkAllNotificationsRead(c.Request.Context(), h.userID(c)); err != nil {
		httpx.Fail(c, err)
		return
	}
	c.Status(http.StatusNoContent)
}
