-- name: CreatePhoneVerification :one
INSERT INTO phone_verifications (user_id, phone, code_hash, expires_at, max_attempts, ip)
VALUES (@user_id, @phone, @code_hash, @expires_at, @max_attempts, sqlc.narg(ip))
RETURNING *;

-- name: GetPhoneVerification :one
SELECT * FROM phone_verifications WHERE id = @id;

-- name: GetLatestPhoneVerification :one
SELECT * FROM phone_verifications
WHERE user_id = @user_id
ORDER BY created_at DESC
LIMIT 1;

-- name: GetLatestPhoneVerificationForUpdate :one
SELECT * FROM phone_verifications
WHERE user_id = @user_id
ORDER BY created_at DESC
LIMIT 1
FOR UPDATE;

-- Older open codes stop working as soon as a new call is placed.
-- name: CancelOpenPhoneVerifications :exec
UPDATE phone_verifications SET cancelled_at = now()
WHERE user_id = @user_id AND verified_at IS NULL AND cancelled_at IS NULL;

-- name: CountPhoneVerificationsByUserSince :one
SELECT count(*) FROM phone_verifications WHERE user_id = @user_id AND created_at >= @since;

-- name: CountPhoneVerificationsByPhoneSince :one
SELECT count(*) FROM phone_verifications WHERE phone = @phone AND created_at >= @since;

-- name: IncrementPhoneVerificationAttempts :one
UPDATE phone_verifications SET attempts = attempts + 1 WHERE id = @id RETURNING *;

-- name: MarkPhoneVerificationVerified :exec
UPDATE phone_verifications SET verified_at = now() WHERE id = @id;

-- Call progress reported by the voice service. A finished call is never moved back
-- (events can arrive out of order).
-- name: UpdatePhoneVerificationCall :one
UPDATE phone_verifications SET
  call_status  = @call_status,
  call_id      = COALESCE(sqlc.narg(call_id), call_id),
  hangup_cause = COALESCE(sqlc.narg(hangup_cause), hangup_cause)
WHERE id = @id AND call_status NOT IN ('completed', 'no_answer', 'busy', 'failed')
RETURNING *;

-- Only verifies if the account still has the number the call went to.
-- name: SetUserPhoneVerified :one
UPDATE users SET phone_verified_at = now()
WHERE id = @id AND phone = @phone
RETURNING *;

-- name: GetUserPhoneGate :one
SELECT role, phone_verified_at FROM users WHERE id = @id;

-- ===== Admin =====

-- result: verified | pending (usable now) | expired | locked (too many wrong codes) | replaced (a newer call)
-- name: AdminListPhoneVerifications :many
SELECT pv.id, pv.user_id, u.full_name AS user_name, u.email AS user_email, pv.phone,
       pv.call_status, pv.call_id, pv.hangup_cause, pv.attempts, pv.max_attempts,
       pv.expires_at, pv.verified_at, pv.cancelled_at, pv.created_at, pv.updated_at,
       (CASE
          WHEN pv.verified_at IS NOT NULL THEN 'verified'
          WHEN pv.cancelled_at IS NOT NULL THEN 'replaced'
          WHEN pv.attempts >= pv.max_attempts THEN 'locked'
          WHEN pv.expires_at <= now() THEN 'expired'
          ELSE 'pending'
        END)::text AS result
FROM phone_verifications pv
JOIN users u ON u.id = pv.user_id
WHERE (sqlc.narg(user_id)::uuid IS NULL OR pv.user_id = sqlc.narg(user_id))
  AND (sqlc.narg(call_status)::text IS NULL OR pv.call_status = sqlc.narg(call_status))
  AND (sqlc.narg(search)::text IS NULL
       OR u.full_name ILIKE '%' || sqlc.narg(search) || '%'
       OR u.email::text ILIKE '%' || sqlc.narg(search) || '%'
       OR pv.phone ILIKE '%' || sqlc.narg(search) || '%')
ORDER BY pv.created_at DESC
LIMIT @lim OFFSET @off;

-- name: AdminCountPhoneVerifications :one
SELECT count(*)
FROM phone_verifications pv
JOIN users u ON u.id = pv.user_id
WHERE (sqlc.narg(user_id)::uuid IS NULL OR pv.user_id = sqlc.narg(user_id))
  AND (sqlc.narg(call_status)::text IS NULL OR pv.call_status = sqlc.narg(call_status))
  AND (sqlc.narg(search)::text IS NULL
       OR u.full_name ILIKE '%' || sqlc.narg(search) || '%'
       OR u.email::text ILIKE '%' || sqlc.narg(search) || '%'
       OR pv.phone ILIKE '%' || sqlc.narg(search) || '%');

-- name: AdminPhoneVerificationSummary :one
SELECT
  (SELECT count(*) FROM users WHERE role = 'client' AND deleted_at IS NULL AND phone_verified_at IS NULL)::int AS unverified_clients,
  (SELECT count(*) FROM users WHERE role = 'client' AND deleted_at IS NULL AND phone_verified_at IS NOT NULL)::int AS verified_clients,
  (SELECT count(*) FROM phone_verifications WHERE verified_at >= @since)::int AS verified_since,
  (SELECT count(*) FROM phone_verifications WHERE created_at >= @since)::int AS calls_since,
  (SELECT count(*) FROM phone_verifications WHERE created_at >= @since
     AND call_status IN ('answered', 'completed'))::int AS answered_since,
  (SELECT count(*) FROM phone_verifications WHERE created_at >= @since
     AND call_status IN ('no_answer', 'busy', 'failed'))::int AS unreached_since;
