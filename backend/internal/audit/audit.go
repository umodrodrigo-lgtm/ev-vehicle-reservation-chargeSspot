// Package audit records security- and admin-relevant actions in audit_logs.
package audit

import (
	"context"
	"encoding/json"
	"log/slog"

	"github.com/google/uuid"

	"github.com/chargespot/backend/internal/db"
)

type Logger struct{ q *db.Queries }

func New(q *db.Queries) *Logger { return &Logger{q: q} }

type Entry struct {
	ActorID  *uuid.UUID
	Action   string // e.g. auth.login, auth.refresh_reuse, settings.booking_rules.update
	Entity   string // e.g. user, station
	EntityID string
	Metadata map[string]any
	IP       string
}

// Log writes an entry. Failures are logged, never returned: auditing must not break requests.
func (l *Logger) Log(ctx context.Context, e Entry) {
	meta := []byte("{}")
	if e.Metadata != nil {
		if b, err := json.Marshal(e.Metadata); err == nil {
			meta = b
		}
	}
	err := l.q.InsertAuditLog(ctx, db.InsertAuditLogParams{
		ActorID:  e.ActorID,
		Action:   e.Action,
		Entity:   e.Entity,
		EntityID: nilIfEmpty(e.EntityID),
		Metadata: meta,
		Ip:       nilIfEmpty(e.IP),
	})
	if err != nil {
		slog.WarnContext(ctx, "audit log write failed", "err", err, "action", e.Action)
	}
}

func nilIfEmpty(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}
