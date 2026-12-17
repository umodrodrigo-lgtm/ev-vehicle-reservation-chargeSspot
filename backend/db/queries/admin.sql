-- Admin panel (Phase 7). All of these sit behind /admin (role=admin, scope=admin).

-- ===== Dashboard =====

-- name: AdminDashboardCounts :one
SELECT
  (SELECT count(*) FROM stations)::int                                                   AS stations_total,
  (SELECT count(*) FROM stations WHERE status = 'active')::int                           AS stations_active,
  (SELECT count(*) FROM users WHERE role = 'client' AND deleted_at IS NULL)::int                                AS users_total,
  (SELECT count(*) FROM users WHERE role = 'client' AND deleted_at IS NULL AND created_at > now() - interval '7 days')::int AS users_new_7d,
  (SELECT count(*) FROM charging_sessions WHERE status = 'active')::int                  AS sessions_active,
  (SELECT count(*) FROM issue_reports WHERE status IN ('open', 'in_progress'))::int      AS reports_open,
  (SELECT count(*) FROM vehicle_requests WHERE status = 'pending')::int                  AS vehicle_requests_pending,
  (SELECT count(*) FROM contact_messages WHERE status = 'new')::int                      AS messages_new,
  (SELECT count(*) FROM reviews WHERE created_at > now() - interval '7 days')::int       AS reviews_7d;

-- name: AdminChargerStatusCounts :many
-- Live status of every charger at an active station.
SELECT charger_live_status(c.id, c.status, now()) AS status, count(*)::int AS count
FROM chargers c JOIN stations s ON s.id = c.station_id
WHERE s.status = 'active'
GROUP BY 1;

-- name: AdminBookingStatusCounts :many
-- Bookings starting in [from, to) by status (holds excluded).
SELECT status, count(*)::int AS count
FROM reservations
WHERE start_time >= @from_time AND start_time < @to_time AND status <> 'pending'
GROUP BY status;

-- name: AdminEnergyBetween :one
SELECT COALESCE(sum(kwh_delivered), 0)::float8 AS kwh, count(*)::int AS sessions
FROM charging_sessions
WHERE started_at >= @from_time AND started_at < @to_time;

-- name: AdminBookingsByDay :many
-- Per local day: bookings by outcome, and energy delivered.
SELECT to_char(r.start_time AT TIME ZONE @tz::text, 'YYYY-MM-DD') AS day,
       count(*)::int AS total,
       count(*) FILTER (WHERE r.status = 'completed')::int AS completed,
       count(*) FILTER (WHERE r.status = 'cancelled')::int AS cancelled,
       count(*) FILTER (WHERE r.status = 'no_show')::int AS no_show,
       COALESCE(sum(cs.kwh_delivered), 0)::float8 AS kwh
FROM reservations r
LEFT JOIN charging_sessions cs ON cs.reservation_id = r.id
WHERE r.start_time >= @from_time AND r.start_time < @to_time AND r.status <> 'pending'
GROUP BY 1
ORDER BY 1;

-- name: AdminBookingsByHour :many
-- Demand by local hour of day over [from, to).
SELECT extract(hour FROM r.start_time AT TIME ZONE @tz::text)::int AS hour, count(*)::int AS count
FROM reservations r
WHERE r.start_time >= @from_time AND r.start_time < @to_time AND r.status <> 'pending'
GROUP BY 1
ORDER BY 1;

-- name: AdminTopStations :many
SELECT s.id, s.name, s.city, count(r.id)::int AS bookings,
       COALESCE(sum(cs.kwh_delivered), 0)::float8 AS kwh,
       count(r.id) FILTER (WHERE r.status = 'no_show')::int AS no_shows
FROM stations s
JOIN chargers c ON c.station_id = s.id
JOIN reservations r ON r.charger_id = c.id AND r.status <> 'pending'
                   AND r.start_time >= @from_time AND r.start_time < @to_time
LEFT JOIN charging_sessions cs ON cs.reservation_id = r.id
GROUP BY s.id
ORDER BY bookings DESC, s.name
LIMIT 5;

-- ===== Stations & chargers =====

-- name: AdminListStations :many
SELECT s.id, s.name, s.city, s.address, s.status, s.avg_rating, s.review_count, s.created_at,
       station_is_open(s.opening_hours, now()) AS is_open_now,
       count(c.id)::int AS charger_count,
       count(c.id) FILTER (WHERE charger_live_status(c.id, c.status, now()) = 'available')::int AS available_count,
       count(c.id) FILTER (WHERE charger_live_status(c.id, c.status, now()) = 'charging')::int AS charging_count,
       count(c.id) FILTER (WHERE charger_live_status(c.id, c.status, now()) IN ('maintenance', 'offline'))::int AS down_count,
       (SELECT count(*) FROM issue_reports ir WHERE ir.station_id = s.id AND ir.status IN ('open', 'in_progress'))::int AS open_reports
FROM stations s
LEFT JOIN chargers c ON c.station_id = s.id
WHERE (sqlc.narg(status)::text IS NULL OR s.status = sqlc.narg(status))
  AND (sqlc.narg(city)::text IS NULL OR lower(s.city) = lower(sqlc.narg(city)))
  AND (sqlc.narg(search)::text IS NULL OR s.name ILIKE '%' || sqlc.narg(search) || '%'
       OR s.address ILIKE '%' || sqlc.narg(search) || '%')
GROUP BY s.id
ORDER BY s.name
LIMIT @lim OFFSET @off;

-- name: AdminCountStations :one
SELECT count(*) FROM stations s
WHERE (sqlc.narg(status)::text IS NULL OR s.status = sqlc.narg(status))
  AND (sqlc.narg(city)::text IS NULL OR lower(s.city) = lower(sqlc.narg(city)))
  AND (sqlc.narg(search)::text IS NULL OR s.name ILIKE '%' || sqlc.narg(search) || '%'
       OR s.address ILIKE '%' || sqlc.narg(search) || '%');

-- name: AdminCreateStation :one
INSERT INTO stations (name, description, address, city, location, opening_hours, amenities, phone, status)
VALUES (@name, sqlc.narg(description), @address, @city,
        ST_SetSRID(ST_MakePoint(@lng::float8, @lat::float8), 4326)::geography,
        @opening_hours, @amenities::text[], sqlc.narg(phone), @status)
RETURNING id;

-- name: AdminUpdateStation :one
UPDATE stations SET
  name = @name, description = sqlc.narg(description), address = @address, city = @city,
  location = ST_SetSRID(ST_MakePoint(@lng::float8, @lat::float8), 4326)::geography,
  opening_hours = @opening_hours, amenities = @amenities::text[], phone = sqlc.narg(phone), status = @status
WHERE id = @id
RETURNING id;

-- name: AdminCountStationReservations :one
SELECT count(*) FROM reservations r JOIN chargers c ON c.id = r.charger_id WHERE c.station_id = @station_id;

-- name: AdminDeleteStation :execrows
DELETE FROM stations WHERE id = @id;

-- name: AdminCreateCharger :one
INSERT INTO chargers (station_id, label, power_kw, current_type, status)
VALUES (@station_id, @label, @power_kw, @current_type, @status)
RETURNING *;

-- name: AdminUpdateCharger :one
UPDATE chargers SET label = @label, power_kw = @power_kw, current_type = @current_type, status = @status
WHERE id = @id
RETURNING *;

-- name: AdminGetChargerRow :one
SELECT * FROM chargers WHERE id = @id;

-- name: AdminClearChargerConnectors :exec
DELETE FROM charger_connectors WHERE charger_id = @charger_id;

-- name: AdminAddChargerConnectors :execrows
INSERT INTO charger_connectors (charger_id, connector_type_id)
SELECT @charger_id, id FROM connector_types WHERE code = ANY(@codes::text[]);

-- name: AdminCountChargerReservations :one
SELECT count(*) FROM reservations WHERE charger_id = @charger_id;

-- name: AdminDeleteCharger :execrows
DELETE FROM chargers WHERE id = @id;

-- name: AdminListMaintenance :many
-- Maintenance blocks on a charger that end after @since.
SELECT m.*, u.full_name AS created_by_name
FROM maintenance_blocks m
LEFT JOIN users u ON u.id = m.created_by
WHERE m.charger_id = @charger_id AND m.end_time > @since
ORDER BY m.start_time;

-- name: AdminCreateMaintenance :one
INSERT INTO maintenance_blocks (charger_id, start_time, end_time, reason, created_by)
VALUES (@charger_id, @start_time, @end_time, @reason, @created_by)
RETURNING *;

-- name: AdminDeleteMaintenance :one
DELETE FROM maintenance_blocks WHERE id = @id RETURNING *;

-- name: AdminConflictingReservations :many
-- Active bookings on a charger overlapping [start, end).
SELECT r.id, r.code, r.user_id, r.status, r.start_time, r.end_time, u.full_name
FROM reservations r JOIN users u ON u.id = r.user_id
WHERE r.charger_id = @charger_id
  AND (r.status IN ('confirmed', 'checked_in') OR (r.status = 'pending' AND r.hold_expires_at > now()))
  AND r.start_time < @end_time AND r.end_time > @start_time
ORDER BY r.start_time;

-- name: AdminConnectorTypes :many
SELECT code, current_type FROM connector_types WHERE code = ANY(@codes::text[]);

-- ===== Bookings =====

-- name: AdminListReservations :many
SELECT r.id, r.code, r.status, r.start_time, r.end_time, r.start_soc, r.target_soc, r.estimated_kwh,
       r.effective_power_kw, r.checked_in_at, r.checkin_method, r.cancelled_at, r.created_at,
       u.id AS user_id, u.full_name AS user_name, u.email AS user_email,
       s.id AS station_id, s.name AS station_name, c.id AS charger_id, c.label AS charger_label, c.current_type,
       (CASE WHEN cs.id IS NULL THEN NULL ELSE cs.kwh_delivered END) AS kwh_delivered,
       (CASE WHEN cs.id IS NULL THEN NULL ELSE cs.status END) AS session_status
FROM reservations r
JOIN users u ON u.id = r.user_id
JOIN chargers c ON c.id = r.charger_id
JOIN stations s ON s.id = c.station_id
LEFT JOIN charging_sessions cs ON cs.reservation_id = r.id
WHERE (sqlc.narg(status)::text IS NULL OR r.status = sqlc.narg(status))
  AND (sqlc.narg(station_id)::uuid IS NULL OR s.id = sqlc.narg(station_id))
  AND (sqlc.narg(user_id)::uuid IS NULL OR r.user_id = sqlc.narg(user_id))
  AND (sqlc.narg(from_time)::timestamptz IS NULL OR r.start_time >= sqlc.narg(from_time))
  AND (sqlc.narg(to_time)::timestamptz IS NULL OR r.start_time < sqlc.narg(to_time))
  AND (sqlc.narg(search)::text IS NULL OR r.code ILIKE '%' || sqlc.narg(search) || '%'
       OR u.full_name ILIKE '%' || sqlc.narg(search) || '%' OR u.email::text ILIKE '%' || sqlc.narg(search) || '%')
ORDER BY r.start_time DESC
LIMIT @lim OFFSET @off;

-- name: AdminCountReservations :one
SELECT count(*)
FROM reservations r
JOIN users u ON u.id = r.user_id
JOIN chargers c ON c.id = r.charger_id
JOIN stations s ON s.id = c.station_id
WHERE (sqlc.narg(status)::text IS NULL OR r.status = sqlc.narg(status))
  AND (sqlc.narg(station_id)::uuid IS NULL OR s.id = sqlc.narg(station_id))
  AND (sqlc.narg(user_id)::uuid IS NULL OR r.user_id = sqlc.narg(user_id))
  AND (sqlc.narg(from_time)::timestamptz IS NULL OR r.start_time >= sqlc.narg(from_time))
  AND (sqlc.narg(to_time)::timestamptz IS NULL OR r.start_time < sqlc.narg(to_time))
  AND (sqlc.narg(search)::text IS NULL OR r.code ILIKE '%' || sqlc.narg(search) || '%'
       OR u.full_name ILIKE '%' || sqlc.narg(search) || '%' OR u.email::text ILIKE '%' || sqlc.narg(search) || '%');

-- name: AdminActiveSessions :many
SELECT cs.*, r.code, r.end_time, r.user_id, u.full_name AS user_name,
       s.id AS station_id, s.name AS station_name, c.id AS charger_id, c.label AS charger_label
FROM charging_sessions cs
JOIN reservations r ON r.id = cs.reservation_id
JOIN users u ON u.id = r.user_id
JOIN chargers c ON c.id = r.charger_id
JOIN stations s ON s.id = c.station_id
WHERE cs.status = 'active'
ORDER BY cs.started_at;

-- ===== Users =====

-- name: AdminUserStats :one
SELECT
  count(*)::int AS bookings,
  count(*) FILTER (WHERE r.status = 'completed')::int AS completed,
  count(*) FILTER (WHERE r.status = 'cancelled')::int AS cancelled,
  count(*) FILTER (WHERE r.status = 'no_show')::int AS no_shows,
  COALESCE(sum(cs.kwh_delivered), 0)::float8 AS kwh
FROM reservations r
LEFT JOIN charging_sessions cs ON cs.reservation_id = r.id
WHERE r.user_id = @user_id AND r.status <> 'pending';

-- ===== Vehicle catalog =====

-- name: AdminListVariants :many
SELECT v.*, m.name AS model_name, m.body_type, b.id AS brand_id, b.name AS brand_name,
       COALESCE(array_agg(ct.code ORDER BY ct.code) FILTER (WHERE ct.code IS NOT NULL), '{}')::text[] AS connectors,
       (SELECT count(*) FROM user_vehicles uv WHERE uv.variant_id = v.id AND uv.deleted_at IS NULL)::int AS owners
FROM vehicle_variants v
JOIN vehicle_models m ON m.id = v.model_id
JOIN vehicle_brands b ON b.id = m.brand_id
LEFT JOIN variant_connectors vc ON vc.variant_id = v.id
LEFT JOIN connector_types ct ON ct.id = vc.connector_type_id
WHERE (sqlc.narg(active)::bool IS NULL OR v.is_active = sqlc.narg(active))
  AND (sqlc.narg(search)::text IS NULL
       OR (b.name || ' ' || m.name || ' ' || v.variant_name) ILIKE '%' || sqlc.narg(search) || '%')
GROUP BY v.id, m.id, b.id
ORDER BY b.name, m.name, v.year_from DESC, v.variant_name
LIMIT @lim OFFSET @off;

-- name: AdminCountVariants :one
SELECT count(*)
FROM vehicle_variants v
JOIN vehicle_models m ON m.id = v.model_id
JOIN vehicle_brands b ON b.id = m.brand_id
WHERE (sqlc.narg(active)::bool IS NULL OR v.is_active = sqlc.narg(active))
  AND (sqlc.narg(search)::text IS NULL
       OR (b.name || ' ' || m.name || ' ' || v.variant_name) ILIKE '%' || sqlc.narg(search) || '%');

-- name: AdminUpsertBrand :one
INSERT INTO vehicle_brands (name) VALUES (@name)
ON CONFLICT (name) DO UPDATE SET name = EXCLUDED.name
RETURNING id;

-- name: AdminUpsertModel :one
INSERT INTO vehicle_models (brand_id, name, body_type) VALUES (@brand_id, @name, @body_type)
ON CONFLICT (brand_id, name) DO UPDATE SET body_type = EXCLUDED.body_type
RETURNING id;

-- name: AdminCreateVariant :one
INSERT INTO vehicle_variants (model_id, variant_name, year_from, year_to, battery_capacity_kwh, usable_battery_kwh,
                              max_ac_power_kw, max_dc_power_kw, range_km, is_active)
VALUES (@model_id, @variant_name, @year_from, sqlc.narg(year_to), @battery_capacity_kwh, @usable_battery_kwh,
        @max_ac_power_kw, sqlc.narg(max_dc_power_kw), @range_km, @is_active)
RETURNING id;

-- name: AdminUpdateVariant :one
UPDATE vehicle_variants SET
  model_id = @model_id, variant_name = @variant_name, year_from = @year_from, year_to = sqlc.narg(year_to),
  battery_capacity_kwh = @battery_capacity_kwh, usable_battery_kwh = @usable_battery_kwh,
  max_ac_power_kw = @max_ac_power_kw, max_dc_power_kw = sqlc.narg(max_dc_power_kw), range_km = @range_km,
  is_active = @is_active
WHERE id = @id
RETURNING id;

-- name: AdminClearVariantConnectors :exec
DELETE FROM variant_connectors WHERE variant_id = @variant_id;

-- name: AdminAddVariantConnectors :execrows
INSERT INTO variant_connectors (variant_id, connector_type_id)
SELECT @variant_id, id FROM connector_types WHERE code = ANY(@codes::text[]);

-- name: AdminListVehicleRequests :many
SELECT vr.*, u.full_name AS user_name, u.email AS user_email
FROM vehicle_requests vr JOIN users u ON u.id = vr.user_id
WHERE (sqlc.narg(status)::text IS NULL OR vr.status = sqlc.narg(status))
ORDER BY vr.created_at DESC
LIMIT @lim OFFSET @off;

-- name: AdminCountVehicleRequests :one
SELECT count(*) FROM vehicle_requests
WHERE (sqlc.narg(status)::text IS NULL OR status = sqlc.narg(status));

-- name: AdminResolveVehicleRequest :one
UPDATE vehicle_requests SET
  status = @status, admin_note = sqlc.narg(admin_note), resolved_variant_id = sqlc.narg(resolved_variant_id),
  reviewed_by = @reviewed_by, reviewed_at = now()
WHERE id = @id AND status = 'pending'
RETURNING *;

-- name: AdminVariantExists :one
SELECT EXISTS (SELECT 1 FROM vehicle_variants WHERE id = @id);

-- ===== Reviews =====

-- name: AdminListReviews :many
SELECT r.*, u.full_name AS user_name, u.email AS user_email, s.name AS station_name
FROM reviews r
JOIN users u ON u.id = r.user_id
JOIN stations s ON s.id = r.station_id
WHERE (sqlc.narg(status)::text IS NULL OR r.status = sqlc.narg(status))
  AND (sqlc.narg(max_rating)::int IS NULL OR r.rating <= sqlc.narg(max_rating))
  AND (sqlc.narg(search)::text IS NULL OR r.comment ILIKE '%' || sqlc.narg(search) || '%'
       OR s.name ILIKE '%' || sqlc.narg(search) || '%' OR u.full_name ILIKE '%' || sqlc.narg(search) || '%')
ORDER BY r.created_at DESC
LIMIT @lim OFFSET @off;

-- name: AdminCountReviews :one
SELECT count(*)
FROM reviews r
JOIN users u ON u.id = r.user_id
JOIN stations s ON s.id = r.station_id
WHERE (sqlc.narg(status)::text IS NULL OR r.status = sqlc.narg(status))
  AND (sqlc.narg(max_rating)::int IS NULL OR r.rating <= sqlc.narg(max_rating))
  AND (sqlc.narg(search)::text IS NULL OR r.comment ILIKE '%' || sqlc.narg(search) || '%'
       OR s.name ILIKE '%' || sqlc.narg(search) || '%' OR u.full_name ILIKE '%' || sqlc.narg(search) || '%');

-- name: AdminSetReviewStatus :one
UPDATE reviews SET status = @status WHERE id = @id RETURNING *;

-- ===== Issue reports =====

-- name: AdminListReports :many
SELECT ir.*, u.full_name AS user_name, u.email AS user_email, s.name AS station_name,
       c.label AS charger_label, r.code AS reservation_code
FROM issue_reports ir
JOIN users u ON u.id = ir.user_id
JOIN stations s ON s.id = ir.station_id
LEFT JOIN chargers c ON c.id = ir.charger_id
LEFT JOIN reservations r ON r.id = ir.reservation_id
WHERE (sqlc.narg(status)::text IS NULL OR ir.status = sqlc.narg(status))
  AND (sqlc.narg(station_id)::uuid IS NULL OR ir.station_id = sqlc.narg(station_id))
ORDER BY CASE ir.status WHEN 'open' THEN 0 WHEN 'in_progress' THEN 1 ELSE 2 END, ir.created_at DESC
LIMIT @lim OFFSET @off;

-- name: AdminCountReports :one
SELECT count(*) FROM issue_reports
WHERE (sqlc.narg(status)::text IS NULL OR status = sqlc.narg(status))
  AND (sqlc.narg(station_id)::uuid IS NULL OR station_id = sqlc.narg(station_id));

-- name: AdminUpdateReport :one
UPDATE issue_reports SET
  status = @status, admin_note = sqlc.narg(admin_note),
  resolved_at = CASE WHEN @status IN ('resolved', 'closed') THEN COALESCE(resolved_at, now()) ELSE NULL END
WHERE id = @id
RETURNING *;

-- name: AdminGetReport :one
SELECT * FROM issue_reports WHERE id = @id;

-- ===== Contact messages =====

-- name: AdminListMessages :many
SELECT * FROM contact_messages
WHERE (sqlc.narg(status)::text IS NULL OR status = sqlc.narg(status))
ORDER BY created_at DESC
LIMIT @lim OFFSET @off;

-- name: AdminCountMessages :one
SELECT count(*) FROM contact_messages
WHERE (sqlc.narg(status)::text IS NULL OR status = sqlc.narg(status));

-- name: AdminSetMessageStatus :one
UPDATE contact_messages SET status = @status WHERE id = @id RETURNING *;

-- ===== Audit log =====

-- name: AdminCountAuditLogs :one
SELECT count(*) FROM audit_logs a
WHERE (sqlc.narg(entity)::text IS NULL OR a.entity = sqlc.narg(entity))
  AND (sqlc.narg(action)::text IS NULL OR a.action = sqlc.narg(action))
  AND (sqlc.narg(actor_id)::uuid IS NULL OR a.actor_id = sqlc.narg(actor_id));

-- name: AdminAuditActions :many
SELECT DISTINCT action FROM audit_logs ORDER BY action;
