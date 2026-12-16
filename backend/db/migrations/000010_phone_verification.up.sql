-- Phone verification by voice call (IVR reads a 4-digit code).
-- Client accounts must verify their mobile before they can use the app.

ALTER TABLE users ADD COLUMN phone_verified_at timestamptz;

-- Accounts that existed before this feature keep working (grandfathered).
UPDATE users SET phone_verified_at = now();

-- One row per call attempt. The code is never stored, only an HMAC of it.
CREATE TABLE phone_verifications (
  id            uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  user_id       uuid NOT NULL REFERENCES users (id) ON DELETE CASCADE,
  phone         text NOT NULL CHECK (phone ~ '^\+947[0-9]{8}$'),  -- Sri Lankan mobile, E.164
  code_hash     text NOT NULL,
  attempts      integer NOT NULL DEFAULT 0 CHECK (attempts >= 0),
  max_attempts  integer NOT NULL DEFAULT 3 CHECK (max_attempts > 0),
  expires_at    timestamptz NOT NULL,
  call_status   text NOT NULL DEFAULT 'queued'
                CHECK (call_status IN ('queued', 'ringing', 'answered', 'completed', 'no_answer', 'busy', 'failed')),
  call_id       text,          -- id given by the voice service (Asterisk channel / call uuid)
  hangup_cause  text,          -- e.g. NORMAL_CLEARING, USER_BUSY, NO_ANSWER
  verified_at   timestamptz,
  cancelled_at  timestamptz,   -- replaced by a newer call
  ip            text,
  created_at    timestamptz NOT NULL DEFAULT now(),
  updated_at    timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX phone_verifications_user_idx ON phone_verifications (user_id, created_at DESC);
CREATE INDEX phone_verifications_phone_idx ON phone_verifications (phone, created_at DESC);
CREATE TRIGGER phone_verifications_updated_at BEFORE UPDATE ON phone_verifications
  FOR EACH ROW EXECUTE FUNCTION set_updated_at();
