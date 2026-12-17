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
WHERE deleted_at IS NULL
  AND (sqlc.narg(role)::text IS NULL OR role = sqlc.narg(role))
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
WHERE deleted_at IS NULL
  AND (sqlc.narg(role)::text IS NULL OR role = sqlc.narg(role))
  AND (sqlc.narg(status)::text IS NULL OR status = sqlc.narg(status))
  AND (sqlc.narg(phone_verified)::bool IS NULL OR (phone_verified_at IS NOT NULL) = sqlc.narg(phone_verified))
  AND (sqlc.narg(search)::text IS NULL
       OR full_name ILIKE '%' || sqlc.narg(search) || '%'
       OR email::text ILIKE '%' || sqlc.narg(search) || '%'
       OR phone ILIKE '%' || sqlc.narg(search) || '%');

-- name: CountAllUserReservations :one
SELECT count(*) FROM reservations WHERE user_id = @id;

-- name: DeleteUser :execrows
-- Removes the account; refresh tokens, cars, favourites, reviews, notifications, reports and
-- phone verifications go with it (ON DELETE CASCADE). Only for accounts without bookings.
DELETE FROM users WHERE id = @id::uuid AND NOT EXISTS (SELECT 1 FROM reservations WHERE user_id = @id::uuid);

-- name: AnonymizeUser :one
-- For accounts with booking history: wipe the personal data and lock the account for good.
UPDATE users SET
  full_name = 'Deleted user',
  email = @email,
  phone = NULL,
  phone_verified_at = NULL,
  password_hash = @password_hash,
  status = 'blocked',
  no_show_strikes = 0,
  booking_blocked_until = NULL,
  notify_email = false,
  notify_in_app = false,
  deleted_at = now()
WHERE id = @id AND deleted_at IS NULL
RETURNING *;

-- name: DeleteUserPersonalData :exec
-- The parts of an anonymised account that are personal and not needed for booking records
-- (its cars stay, without plate or nickname, because past bookings point at them).
WITH t AS (DELETE FROM refresh_tokens WHERE user_id = @id::uuid),
     p AS (DELETE FROM password_reset_tokens WHERE user_id = @id::uuid),
     f AS (DELETE FROM favorites WHERE user_id = @id::uuid),
     r AS (DELETE FROM reviews WHERE user_id = @id::uuid),
     n AS (DELETE FROM notifications WHERE user_id = @id::uuid),
     v AS (DELETE FROM phone_verifications WHERE user_id = @id::uuid),
     c AS (UPDATE user_vehicles SET plate_no = NULL, nickname = NULL, is_default = false,
                  deleted_at = coalesce(deleted_at, now()) WHERE user_id = @id::uuid)
DELETE FROM vehicle_requests WHERE user_id = @id::uuid;
