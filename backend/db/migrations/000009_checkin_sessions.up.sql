-- Phase 6: check-in, simulated charging sessions, no-show detection.

-- How a booking was checked in: in the app, with the PIN on the charger screen, by scanning
-- the booking's QR code, or by an admin.
ALTER TABLE reservations
  ADD COLUMN checkin_method text CHECK (checkin_method IN ('app', 'pin', 'qr', 'admin'));

-- A session's car battery, snapshotted at check-in so the simulation never depends on a
-- vehicle the user later edits or removes.
ALTER TABLE charging_sessions
  ADD COLUMN usable_battery_kwh double precision NOT NULL DEFAULT 50 CHECK (usable_battery_kwh > 0),
  ADD COLUMN current_type text NOT NULL DEFAULT 'AC' CHECK (current_type IN ('AC', 'DC')),
  ADD COLUMN target_soc integer NOT NULL DEFAULT 80 CHECK (target_soc BETWEEN 1 AND 100);
ALTER TABLE charging_sessions
  ALTER COLUMN usable_battery_kwh DROP DEFAULT,
  ALTER COLUMN current_type DROP DEFAULT,
  ALTER COLUMN target_soc DROP DEFAULT;

-- No-show sweep and check-in window warnings: confirmed bookings by start time.
CREATE INDEX reservations_confirmed_start_idx ON reservations (start_time) WHERE status = 'confirmed';

-- Issue reports listed per user.
CREATE INDEX issue_reports_user_idx ON issue_reports (user_id, created_at DESC);
