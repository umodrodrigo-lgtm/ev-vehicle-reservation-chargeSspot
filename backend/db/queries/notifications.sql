-- name: CreateNotification :one
INSERT INTO notifications (user_id, type, title, body, data)
VALUES (@user_id, @type, @title, @body, @data)
RETURNING *;

-- name: ListNotifications :many
SELECT * FROM notifications
WHERE user_id = @user_id AND (NOT @unread_only::bool OR read_at IS NULL)
ORDER BY created_at DESC
LIMIT @lim OFFSET @off;

-- name: CountNotifications :one
SELECT count(*) FROM notifications
WHERE user_id = @user_id AND (NOT @unread_only::bool OR read_at IS NULL);

-- name: CountUnreadNotifications :one
SELECT count(*) FROM notifications WHERE user_id = @user_id AND read_at IS NULL;

-- name: MarkNotificationRead :execrows
UPDATE notifications SET read_at = COALESCE(read_at, now()) WHERE id = @id AND user_id = @user_id;

-- name: MarkAllNotificationsRead :execrows
UPDATE notifications SET read_at = now() WHERE user_id = @user_id AND read_at IS NULL;
