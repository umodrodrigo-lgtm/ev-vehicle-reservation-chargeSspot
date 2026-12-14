-- name: CreateContactMessage :one
INSERT INTO contact_messages (name, email, subject, message)
VALUES ($1, $2, $3, $4)
RETURNING id, created_at;

-- name: PublicStats :one
SELECT
  (SELECT count(*) FROM stations s WHERE s.status = 'active')::int AS stations,
  (SELECT count(DISTINCT s.city) FROM stations s WHERE s.status = 'active')::int AS cities,
  count(c.id)::int AS chargers,
  (count(c.id) FILTER (WHERE c.current_type = 'DC'))::int AS dc_chargers,
  (count(c.id) FILTER (WHERE charger_live_status(c.id, c.status, sqlc.arg(at)::timestamptz) = 'available'))::int AS available_now,
  COALESCE(max(c.power_kw), 0)::float8 AS max_power_kw
FROM chargers c
JOIN stations s ON s.id = c.station_id AND s.status = 'active';
