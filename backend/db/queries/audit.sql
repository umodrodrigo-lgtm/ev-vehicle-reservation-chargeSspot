-- name: InsertAuditLog :exec
INSERT INTO audit_logs (actor_id, action, entity, entity_id, metadata, ip)
VALUES (sqlc.narg(actor_id), @action, @entity, sqlc.narg(entity_id), @metadata, sqlc.narg(ip));

-- name: ListAuditLogs :many
SELECT a.*, u.full_name AS actor_name, u.email AS actor_email
FROM audit_logs a
LEFT JOIN users u ON u.id = a.actor_id
WHERE (sqlc.narg(entity)::text IS NULL OR a.entity = sqlc.narg(entity))
  AND (sqlc.narg(action)::text IS NULL OR a.action = sqlc.narg(action))
  AND (sqlc.narg(actor_id)::uuid IS NULL OR a.actor_id = sqlc.narg(actor_id))
ORDER BY a.created_at DESC
LIMIT @lim OFFSET @off;
