-- Check-in, simulated charging sessions and the no-show sweep (Phase 6).

-- name: GetReservationForCheckIn :one
-- The booking plus what check-in needs (car battery, charger state). Locks the booking row.
SELECT r.*, v.usable_battery_kwh, c.current_type, c.status AS charger_status, c.station_id
FROM reservations r
JOIN chargers c ON c.id = r.charger_id
JOIN user_vehicles uv ON uv.id = r.user_vehicle_id
JOIN vehicle_variants v ON v.id = uv.variant_id
WHERE r.id = @id
FOR UPDATE OF r;

-- name: FindCheckInByPIN :one
-- A confirmed booking on this charger with this PIN, whose check-in window is open at now().
SELECT r.id FROM reservations r
WHERE r.charger_id = @charger_id AND r.pin = @pin AND r.status = 'confirmed'
  AND r.start_time - make_interval(mins => @early_minutes::int) <= now()
  AND now() < LEAST(r.end_time, r.start_time + make_interval(mins => @grace_minutes::int))
ORDER BY r.start_time
LIMIT 1;

-- name: FindReservationByQRToken :one
SELECT id FROM reservations WHERE qr_token = @qr_token;

-- name: CountChargingOnCharger :one
-- Other bookings currently charging on this charger.
SELECT count(*) FROM reservations
WHERE charger_id = @charger_id AND status = 'checked_in' AND id <> @except_id;

-- name: MarkCheckedIn :one
UPDATE reservations SET status = 'checked_in', checked_in_at = now(), checkin_method = @method
WHERE id = @id AND status = 'confirmed'
RETURNING *;

-- name: CreateChargingSession :one
INSERT INTO charging_sessions (reservation_id, power_kw, start_soc, current_soc, target_soc,
                               usable_battery_kwh, current_type)
VALUES (@reservation_id, @power_kw, @start_soc::int, @start_soc::int, @target_soc, @usable_battery_kwh, @current_type)
RETURNING *;

-- name: GetSessionByReservation :one
SELECT * FROM charging_sessions WHERE reservation_id = @reservation_id;

-- name: ListActiveSessions :many
-- Running sessions with what the simulation needs.
SELECT s.*, r.user_id, r.charger_id, r.end_time, r.code, c.station_id
FROM charging_sessions s
JOIN reservations r ON r.id = s.reservation_id
JOIN chargers c ON c.id = r.charger_id
WHERE s.status = 'active'
ORDER BY s.started_at;

-- name: UpdateSessionProgress :exec
UPDATE charging_sessions SET kwh_delivered = @kwh_delivered, current_soc = @current_soc
WHERE id = @id AND status = 'active';

-- name: EndChargingSession :one
-- Ends a running session. Returns no row if it had already ended.
UPDATE charging_sessions SET
  status = @status, ended_at = now(), end_reason = @end_reason,
  kwh_delivered = @kwh_delivered, current_soc = @current_soc, end_soc = round(@current_soc::float8)::int
WHERE id = @id AND status = 'active'
RETURNING *;

-- name: CompleteReservation :exec
UPDATE reservations SET status = 'completed', completed_at = now()
WHERE id = @id AND status = 'checked_in';

-- name: ClaimNoShows :many
-- Confirmed bookings nobody checked in to before the grace period ran out become no-shows.
UPDATE reservations r SET status = 'no_show'
FROM (SELECT id FROM reservations
      WHERE status = 'confirmed'
        AND now() >= LEAST(end_time, start_time + make_interval(mins => @grace_minutes::int))
      ORDER BY start_time
      LIMIT 100
      FOR UPDATE SKIP LOCKED) due
WHERE r.id = due.id
RETURNING r.id, r.user_id, r.charger_id;

-- name: ClaimCheckInWarnings :many
-- Confirmed bookings whose check-in window closes within @lead_minutes: warn once.
UPDATE reservations r SET window_warning_sent_at = now()
FROM (SELECT id FROM reservations
      WHERE status = 'confirmed' AND window_warning_sent_at IS NULL
        AND start_time <= now()
        AND now() >= start_time + make_interval(mins => @grace_minutes::int) - make_interval(mins => @lead_minutes::int)
        AND now() < start_time + make_interval(mins => @grace_minutes::int)
      LIMIT 100
      FOR UPDATE SKIP LOCKED) due
WHERE r.id = due.id
RETURNING r.id, r.user_id, r.start_time;

-- name: GetChargerStation :one
SELECT station_id FROM chargers WHERE id = @id;

-- name: GetReservationOwner :one
SELECT user_id FROM reservations WHERE id = @id;
