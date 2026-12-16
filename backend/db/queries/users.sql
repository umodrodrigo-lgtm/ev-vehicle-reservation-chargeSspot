-- name: CreateUser :one
INSERT INTO users (full_name, email, phone, password_hash, role)
VALUES (@full_name, @email, sqlc.narg(phone), @password_hash, @role)
RETURNING *;

-- name: GetUserByID :one
SELECT * FROM users WHERE id = @id;

-- name: GetUserByEmail :one
SELECT * FROM users WHERE email = @email::citext;

-- name: GetUserByPhone :one
SELECT * FROM users WHERE phone = @phone;

-- name: UpdateUserProfile :one
UPDATE users SET
  full_name     = COALESCE(sqlc.narg(full_name), full_name),
  phone         = COALESCE(sqlc.narg(phone), phone),
  -- A new number has to be verified again.
  phone_verified_at = CASE WHEN sqlc.narg(phone)::text IS NOT NULL AND sqlc.narg(phone)::text IS DISTINCT FROM phone
                           THEN NULL ELSE phone_verified_at END,
  notify_email  = COALESCE(sqlc.narg(notify_email), notify_email),
  notify_in_app = COALESCE(sqlc.narg(notify_in_app), notify_in_app)
WHERE id = @id
RETURNING *;

-- name: UpdateUserPassword :exec
UPDATE users SET password_hash = @password_hash WHERE id = @id;

-- name: TouchUserLogin :exec
UPDATE users SET last_login_at = now() WHERE id = @id;

-- name: SetUserStatus :one
UPDATE users SET status = @status WHERE id = @id RETURNING *;

-- name: ResetUserStrikes :one
UPDATE users SET no_show_strikes = 0, booking_blocked_until = NULL WHERE id = @id RETURNING *;

-- name: ListUsers :many
SELECT * FROM users
WHERE (sqlc.narg(role)::text IS NULL OR role = sqlc.narg(role))
  AND (sqlc.narg(status)::text IS NULL OR status = sqlc.narg(status))
  AND (sqlc.narg(phone_verified)::bool IS NULL OR (phone_verified_at IS NOT NULL) = sqlc.narg(phone_verified))
  AND (sqlc.narg(search)::text IS NULL
       OR full_name ILIKE '%' || sqlc.narg(search) || '%'
       OR email::text ILIKE '%' || sqlc.narg(search) || '%'
       OR phone ILIKE '%' || sqlc.narg(search) || '%')
ORDER BY created_at DESC
LIMIT @lim OFFSET @off;

-- name: CountUsers :one
SELECT count(*) FROM users
WHERE (sqlc.narg(role)::text IS NULL OR role = sqlc.narg(role))
  AND (sqlc.narg(status)::text IS NULL OR status = sqlc.narg(status))
  AND (sqlc.narg(phone_verified)::bool IS NULL OR (phone_verified_at IS NOT NULL) = sqlc.narg(phone_verified))
  AND (sqlc.narg(search)::text IS NULL
       OR full_name ILIKE '%' || sqlc.narg(search) || '%'
       OR email::text ILIKE '%' || sqlc.narg(search) || '%'
       OR phone ILIKE '%' || sqlc.narg(search) || '%');
