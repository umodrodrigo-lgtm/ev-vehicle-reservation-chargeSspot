-- Reservation engine. "Active" = blocks the charger: confirmed, checked_in, or a pending hold
-- that has not expired yet. Expired holds are deleted (by the booking transaction and the sweep job).

-- name: LockCharger :one
-- Serializes bookings per charger: every booking transaction takes this row lock first.
SELECT id FROM chargers WHERE id = @id FOR UPDATE;

-- name: LockUser :one
-- Serializes a user's own bookings (overlap + active-count limits).
SELECT * FROM users WHERE id = @id FOR UPDATE;

-- name: DeleteExpiredHolds :execrows
DELETE FROM reservations
WHERE status = 'pending' AND hold_expires_at <= now()
  AND (sqlc.narg(charger_id)::uuid IS NULL OR charger_id = sqlc.narg(charger_id));

-- name: ListBusyIntervals :many
-- Everything that occupies a charger between @from_time and @to_time (reservations + maintenance).
SELECT r.start_time, r.end_time, 'booked'::text AS kind
FROM reservations r
WHERE r.charger_id = @charger_id
  AND (r.status IN ('confirmed', 'checked_in') OR (r.status = 'pending' AND r.hold_expires_at > now()))
  AND r.start_time < @to_time AND r.end_time > @from_time
UNION ALL
SELECT m.start_time, m.end_time, 'maintenance'::text AS kind
FROM maintenance_blocks m
WHERE m.charger_id = @charger_id AND m.start_time < @to_time AND m.end_time > @from_time
ORDER BY 1;

-- name: CountUserOverlaps :one
-- The user's own active bookings overlapping [start, end) on any charger.
SELECT count(*) FROM reservations
WHERE user_id = @user_id
  AND (status IN ('confirmed', 'checked_in') OR (status = 'pending' AND hold_expires_at > now()))
  AND start_time < @end_time AND end_time > @start_time;

-- name: CountUserActive :one
SELECT count(*) FROM reservations
WHERE user_id = @user_id AND end_time > now()
  AND (status IN ('confirmed', 'checked_in') OR (status = 'pending' AND hold_expires_at > now()));

-- name: CreateReservation :one
INSERT INTO reservations (code, user_id, user_vehicle_id, charger_id, connector_type_id, start_time, end_time,
                          start_soc, target_soc, estimated_kwh, effective_power_kw, status, hold_expires_at, qr_token, pin)
VALUES (@code, @user_id, @user_vehicle_id, @charger_id, @connector_type_id, @start_time, @end_time,
        @start_soc, @target_soc, @estimated_kwh, @effective_power_kw, 'pending', @hold_expires_at, @qr_token, @pin)
RETURNING *;

-- name: GetUserReservationForUpdate :one
SELECT * FROM reservations WHERE id = @id AND user_id = @user_id FOR UPDATE;

-- name: ConfirmReservation :one
-- A booking made less than an hour ahead needs no separate reminder.
UPDATE reservations SET
  status = 'confirmed', confirmed_at = now(), hold_expires_at = NULL,
  reminder_sent_at = CASE WHEN start_time <= now() + make_interval(mins => @reminder_lead_minutes::int) THEN now() END
WHERE id = @id AND status = 'pending'
RETURNING *;

-- name: CancelReservation :one
UPDATE reservations SET
  status = 'cancelled', cancelled_at = now(), cancelled_by = sqlc.narg(cancelled_by), cancel_reason = sqlc.narg(cancel_reason)
WHERE id = @id AND status IN ('pending', 'confirmed')
RETURNING *;

-- name: DeleteHold :execrows
DELETE FROM reservations WHERE id = @id AND user_id = @user_id AND status = 'pending';

-- name: AddNoShowStrike :one
-- Adds a strike; reaching @max_strikes blocks booking for @block_days and resets the count.
UPDATE users SET
  no_show_strikes = CASE WHEN no_show_strikes + 1 >= @max_strikes::int THEN 0 ELSE no_show_strikes + 1 END,
  booking_blocked_until = CASE WHEN no_show_strikes + 1 >= @max_strikes::int
                               THEN now() + make_interval(days => @block_days::int)
                               ELSE booking_blocked_until END
WHERE id = @id
RETURNING *;

-- name: GetReservationDetail :one
SELECT r.*,
       c.label AS charger_label, c.power_kw AS charger_power_kw, c.current_type,
       s.id AS station_id, s.name AS station_name, s.address AS station_address, s.city AS station_city,
       ST_Y(s.location::geometry)::float8 AS station_lat, ST_X(s.location::geometry)::float8 AS station_lng,
       s.phone AS station_phone,
       ct.code AS connector_code, ct.name AS connector_name,
       uv.nickname AS vehicle_nickname, uv.plate_no AS vehicle_plate_no,
       v.variant_name, m.name AS model_name, b.name AS brand_name
FROM reservations r
JOIN chargers c ON c.id = r.charger_id
JOIN stations s ON s.id = c.station_id
JOIN connector_types ct ON ct.id = r.connector_type_id
JOIN user_vehicles uv ON uv.id = r.user_vehicle_id
JOIN vehicle_variants v ON v.id = uv.variant_id
JOIN vehicle_models m ON m.id = v.model_id
JOIN vehicle_brands b ON b.id = m.brand_id
WHERE r.id = @id AND r.user_id = @user_id;

-- name: ListUserReservations :many
-- scope 'upcoming': active and not yet over (soonest first). 'past': finished, cancelled or
-- no-show (newest first). Pending holds are never listed.
SELECT r.*,
       c.label AS charger_label, c.power_kw AS charger_power_kw, c.current_type,
       s.id AS station_id, s.name AS station_name, s.address AS station_address, s.city AS station_city,
       ST_Y(s.location::geometry)::float8 AS station_lat, ST_X(s.location::geometry)::float8 AS station_lng,
       s.phone AS station_phone,
       ct.code AS connector_code, ct.name AS connector_name,
       uv.nickname AS vehicle_nickname, uv.plate_no AS vehicle_plate_no,
       v.variant_name, m.name AS model_name, b.name AS brand_name
FROM reservations r
JOIN chargers c ON c.id = r.charger_id
JOIN stations s ON s.id = c.station_id
JOIN connector_types ct ON ct.id = r.connector_type_id
JOIN user_vehicles uv ON uv.id = r.user_vehicle_id
JOIN vehicle_variants v ON v.id = uv.variant_id
JOIN vehicle_models m ON m.id = v.model_id
JOIN vehicle_brands b ON b.id = m.brand_id
WHERE r.user_id = @user_id
  AND CASE WHEN @scope::text = 'upcoming'
           THEN r.status IN ('confirmed', 'checked_in') AND r.end_time > now()
           ELSE r.status IN ('completed', 'cancelled', 'no_show')
                OR (r.status IN ('confirmed', 'checked_in') AND r.end_time <= now()) END
ORDER BY CASE WHEN @scope::text = 'upcoming' THEN r.start_time END ASC,
         CASE WHEN @scope::text <> 'upcoming' THEN r.start_time END DESC
LIMIT @lim OFFSET @off;

-- name: CountUserReservations :one
SELECT count(*) FROM reservations r
WHERE r.user_id = @user_id
  AND CASE WHEN @scope::text = 'upcoming'
           THEN r.status IN ('confirmed', 'checked_in') AND r.end_time > now()
           ELSE r.status IN ('completed', 'cancelled', 'no_show')
                OR (r.status IN ('confirmed', 'checked_in') AND r.end_time <= now()) END;

-- name: ClaimDueReminders :many
-- Marks confirmed bookings starting within @lead_minutes as reminded and returns them, so each
-- reminder is sent once even with several API processes running.
UPDATE reservations r SET reminder_sent_at = now()
FROM (SELECT id FROM reservations
      WHERE status = 'confirmed' AND reminder_sent_at IS NULL
        AND start_time > now() AND start_time <= now() + make_interval(mins => @lead_minutes::int)
      ORDER BY start_time
      LIMIT 100
      FOR UPDATE SKIP LOCKED) due
WHERE r.id = due.id
RETURNING r.id, r.user_id;

-- name: GetConnectorTypeByCode :one
SELECT * FROM connector_types WHERE code = @code;
