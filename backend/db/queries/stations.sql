-- Station search. Charger-level filters (connectors / current / min power / available now)
-- must all be satisfied by the SAME charger. Distance is in metres when lat/lng are given.

-- name: SearchStations :many
SELECT s.id, s.name, s.description, s.address, s.city,
       ST_Y(s.location::geometry)::float8 AS lat,
       ST_X(s.location::geometry)::float8 AS lng,
       s.opening_hours, s.amenities, s.images, s.phone, s.status, s.avg_rating, s.review_count,
       station_is_open(s.opening_hours, @at::timestamptz) AS is_open_now,
       (CASE WHEN sqlc.narg(lat)::float8 IS NULL OR sqlc.narg(lng)::float8 IS NULL THEN NULL
             ELSE ST_Distance(s.location, ST_SetSRID(ST_MakePoint(sqlc.narg(lng)::float8, sqlc.narg(lat)::float8), 4326)::geography)
        END) AS distance_m,
       agg.connectors, agg.max_power_kw, agg.has_ac, agg.has_dc,
       agg.chargers_total, agg.chargers_available, agg.chargers_compatible,
       COALESCE(sqlc.narg(user_id)::uuid IS NOT NULL AND EXISTS (
          SELECT 1 FROM favorites f WHERE f.user_id = sqlc.narg(user_id) AND f.station_id = s.id), false)::bool AS is_favorite
FROM stations s
CROSS JOIN LATERAL (
  SELECT COALESCE(array_agg(DISTINCT ct.code) FILTER (WHERE ct.code IS NOT NULL), '{}')::text[] AS connectors,
         COALESCE(max(c.power_kw), 0)::float8 AS max_power_kw,
         COALESCE(bool_or(c.current_type = 'AC'), false)::bool AS has_ac,
         COALESCE(bool_or(c.current_type = 'DC'), false)::bool AS has_dc,
         count(DISTINCT c.id)::int AS chargers_total,
         count(DISTINCT c.id) FILTER (WHERE charger_live_status(c.id, c.status, @at::timestamptz) = 'available')::int AS chargers_available,
         count(DISTINCT c.id) FILTER (WHERE sqlc.narg(compat_connectors)::text[] IS NULL
                                        OR ct.code = ANY (sqlc.narg(compat_connectors)::text[]))::int AS chargers_compatible
  FROM chargers c
  LEFT JOIN charger_connectors cc ON cc.charger_id = c.id
  LEFT JOIN connector_types ct ON ct.id = cc.connector_type_id
  WHERE c.station_id = s.id
) agg
WHERE s.status = 'active'
  AND (sqlc.narg(city)::text IS NULL OR lower(s.city) = lower(sqlc.narg(city)))
  AND (sqlc.narg(q)::text IS NULL OR s.name ILIKE '%' || sqlc.narg(q) || '%'
       OR s.address ILIKE '%' || sqlc.narg(q) || '%' OR s.city ILIKE '%' || sqlc.narg(q) || '%')
  AND (sqlc.narg(lat)::float8 IS NULL OR sqlc.narg(lng)::float8 IS NULL OR sqlc.narg(radius_m)::float8 IS NULL
       OR ST_DWithin(s.location, ST_SetSRID(ST_MakePoint(sqlc.narg(lng)::float8, sqlc.narg(lat)::float8), 4326)::geography,
                     sqlc.narg(radius_m)::float8))
  AND (NOT @open_now::bool OR station_is_open(s.opening_hours, @at::timestamptz))
  AND (NOT @favorites_only::bool OR EXISTS (
         SELECT 1 FROM favorites f WHERE f.user_id = sqlc.narg(user_id) AND f.station_id = s.id))
  AND (NOT @charger_filter::bool OR EXISTS (
         SELECT 1 FROM chargers c
         WHERE c.station_id = s.id
           AND (sqlc.narg(current_type)::text IS NULL OR c.current_type = sqlc.narg(current_type))
           AND (sqlc.narg(min_power_kw)::float8 IS NULL OR c.power_kw >= sqlc.narg(min_power_kw))
           AND (sqlc.narg(connectors)::text[] IS NULL OR EXISTS (
                  SELECT 1 FROM charger_connectors cc JOIN connector_types ct ON ct.id = cc.connector_type_id
                  WHERE cc.charger_id = c.id AND ct.code = ANY (sqlc.narg(connectors)::text[])))
           AND (NOT @available_now::bool OR charger_live_status(c.id, c.status, @at::timestamptz) = 'available')))
ORDER BY distance_m ASC NULLS LAST, s.name
LIMIT @lim OFFSET @off;

-- name: CountStations :one
SELECT count(*)
FROM stations s
WHERE s.status = 'active'
  AND (sqlc.narg(city)::text IS NULL OR lower(s.city) = lower(sqlc.narg(city)))
  AND (sqlc.narg(q)::text IS NULL OR s.name ILIKE '%' || sqlc.narg(q) || '%'
       OR s.address ILIKE '%' || sqlc.narg(q) || '%' OR s.city ILIKE '%' || sqlc.narg(q) || '%')
  AND (sqlc.narg(lat)::float8 IS NULL OR sqlc.narg(lng)::float8 IS NULL OR sqlc.narg(radius_m)::float8 IS NULL
       OR ST_DWithin(s.location, ST_SetSRID(ST_MakePoint(sqlc.narg(lng)::float8, sqlc.narg(lat)::float8), 4326)::geography,
                     sqlc.narg(radius_m)::float8))
  AND (NOT @open_now::bool OR station_is_open(s.opening_hours, @at::timestamptz))
  AND (NOT @favorites_only::bool OR EXISTS (
         SELECT 1 FROM favorites f WHERE f.user_id = sqlc.narg(user_id) AND f.station_id = s.id))
  AND (NOT @charger_filter::bool OR EXISTS (
         SELECT 1 FROM chargers c
         WHERE c.station_id = s.id
           AND (sqlc.narg(current_type)::text IS NULL OR c.current_type = sqlc.narg(current_type))
           AND (sqlc.narg(min_power_kw)::float8 IS NULL OR c.power_kw >= sqlc.narg(min_power_kw))
           AND (sqlc.narg(connectors)::text[] IS NULL OR EXISTS (
                  SELECT 1 FROM charger_connectors cc JOIN connector_types ct ON ct.id = cc.connector_type_id
                  WHERE cc.charger_id = c.id AND ct.code = ANY (sqlc.narg(connectors)::text[])))
           AND (NOT @available_now::bool OR charger_live_status(c.id, c.status, @at::timestamptz) = 'available')));

-- name: GetStation :one
SELECT s.id, s.name, s.description, s.address, s.city,
       ST_Y(s.location::geometry)::float8 AS lat,
       ST_X(s.location::geometry)::float8 AS lng,
       s.opening_hours, s.amenities, s.images, s.phone, s.status, s.avg_rating, s.review_count,
       s.created_at, s.updated_at,
       station_is_open(s.opening_hours, @at::timestamptz) AS is_open_now,
       COALESCE(sqlc.narg(user_id)::uuid IS NOT NULL AND EXISTS (
          SELECT 1 FROM favorites f WHERE f.user_id = sqlc.narg(user_id) AND f.station_id = s.id), false)::bool AS is_favorite
FROM stations s
WHERE s.id = @id;

-- name: ListStationChargers :many
SELECT c.id, c.station_id, c.label, c.power_kw, c.current_type, c.status,
       charger_live_status(c.id, c.status, @at::timestamptz) AS live_status,
       COALESCE(array_agg(ct.code ORDER BY ct.code) FILTER (WHERE ct.code IS NOT NULL), '{}')::text[] AS connectors,
       -- CASE with a NULL branch makes sqlc generate a nullable (*time.Time) field.
       (CASE WHEN nr.start_time IS NULL THEN NULL ELSE nr.start_time END) AS next_reservation_at
FROM chargers c
LEFT JOIN charger_connectors cc ON cc.charger_id = c.id
LEFT JOIN connector_types ct ON ct.id = cc.connector_type_id
LEFT JOIN LATERAL (
  SELECT r.start_time FROM reservations r
  WHERE r.charger_id = c.id AND r.start_time > @at::timestamptz
    AND (r.status = 'confirmed' OR (r.status = 'pending' AND r.hold_expires_at > @at::timestamptz))
  ORDER BY r.start_time LIMIT 1
) nr ON true
WHERE c.station_id = @station_id
GROUP BY c.id, nr.start_time
ORDER BY c.current_type DESC, c.power_kw DESC, c.label;

-- name: GetCharger :one
SELECT c.id, c.station_id, c.label, c.power_kw, c.current_type, c.status,
       charger_live_status(c.id, c.status, @at::timestamptz) AS live_status,
       COALESCE(array_agg(ct.code ORDER BY ct.code) FILTER (WHERE ct.code IS NOT NULL), '{}')::text[] AS connectors,
       s.name AS station_name, s.status AS station_status, s.opening_hours
FROM chargers c
JOIN stations s ON s.id = c.station_id
LEFT JOIN charger_connectors cc ON cc.charger_id = c.id
LEFT JOIN connector_types ct ON ct.id = cc.connector_type_id
WHERE c.id = @id
GROUP BY c.id, s.id;

-- name: ListCities :many
SELECT city, count(*)::int AS station_count
FROM stations WHERE status = 'active'
GROUP BY city ORDER BY city;

-- ===== Favorites =====

-- name: AddFavorite :exec
INSERT INTO favorites (user_id, station_id) VALUES (@user_id, @station_id)
ON CONFLICT DO NOTHING;

-- name: RemoveFavorite :exec
DELETE FROM favorites WHERE user_id = @user_id AND station_id = @station_id;

-- name: StationExists :one
SELECT EXISTS (SELECT 1 FROM stations WHERE id = @id AND status = 'active');
