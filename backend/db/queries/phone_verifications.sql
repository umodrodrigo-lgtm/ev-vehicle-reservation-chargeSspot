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
