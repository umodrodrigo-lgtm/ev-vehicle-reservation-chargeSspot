-- ===== Catalog (public) =====

-- name: ListBrands :many
SELECT b.id, b.name, b.logo_url,
       count(DISTINCT m.id)::int AS model_count
FROM vehicle_brands b
JOIN vehicle_models m ON m.brand_id = b.id
JOIN vehicle_variants v ON v.model_id = m.id AND v.is_active
GROUP BY b.id
ORDER BY b.name;

-- name: GetBrand :one
SELECT * FROM vehicle_brands WHERE id = @id;

-- name: ListModelsByBrand :many
SELECT m.id, m.brand_id, m.name, m.body_type, m.image_url,
       count(v.id)::int AS variant_count
FROM vehicle_models m
JOIN vehicle_variants v ON v.model_id = m.id AND v.is_active
WHERE m.brand_id = @brand_id
GROUP BY m.id
ORDER BY m.name;

-- name: ListVariantsByModel :many
SELECT v.*,
       COALESCE(array_agg(ct.code ORDER BY ct.code) FILTER (WHERE ct.code IS NOT NULL), '{}')::text[] AS connectors
FROM vehicle_variants v
LEFT JOIN variant_connectors vc ON vc.variant_id = v.id
LEFT JOIN connector_types ct ON ct.id = vc.connector_type_id
WHERE v.model_id = @model_id AND v.is_active
GROUP BY v.id
ORDER BY v.year_from DESC, v.battery_capacity_kwh;

-- name: GetVariantDetail :one
SELECT v.*, m.name AS model_name, m.body_type, m.image_url AS model_image_url,
       b.id AS brand_id, b.name AS brand_name,
       COALESCE(array_agg(ct.code ORDER BY ct.code) FILTER (WHERE ct.code IS NOT NULL), '{}')::text[] AS connectors
FROM vehicle_variants v
JOIN vehicle_models m ON m.id = v.model_id
JOIN vehicle_brands b ON b.id = m.brand_id
LEFT JOIN variant_connectors vc ON vc.variant_id = v.id
LEFT JOIN connector_types ct ON ct.id = vc.connector_type_id
WHERE v.id = @id
GROUP BY v.id, m.id, b.id;

-- ===== My vehicles =====

-- name: ListUserVehicles :many
SELECT uv.id, uv.user_id, uv.variant_id, uv.nickname, uv.plate_no, uv.is_default, uv.created_at, uv.updated_at,
       v.variant_name, v.year_from, v.year_to, v.battery_capacity_kwh, v.usable_battery_kwh,
       v.max_ac_power_kw, v.max_dc_power_kw, v.range_km,
       m.id AS model_id, m.name AS model_name, m.body_type, m.image_url AS model_image_url,
       b.id AS brand_id, b.name AS brand_name,
       COALESCE(array_agg(ct.code ORDER BY ct.code) FILTER (WHERE ct.code IS NOT NULL), '{}')::text[] AS connectors
FROM user_vehicles uv
JOIN vehicle_variants v ON v.id = uv.variant_id
JOIN vehicle_models m ON m.id = v.model_id
JOIN vehicle_brands b ON b.id = m.brand_id
LEFT JOIN variant_connectors vc ON vc.variant_id = v.id
LEFT JOIN connector_types ct ON ct.id = vc.connector_type_id
WHERE uv.user_id = @user_id AND uv.deleted_at IS NULL
  AND (sqlc.narg(id)::uuid IS NULL OR uv.id = sqlc.narg(id))
GROUP BY uv.id, v.id, m.id, b.id
ORDER BY uv.is_default DESC, uv.created_at;

-- name: CountUserVehicles :one
SELECT count(*) FROM user_vehicles WHERE user_id = @user_id AND deleted_at IS NULL;

-- name: CreateUserVehicle :one
INSERT INTO user_vehicles (user_id, variant_id, nickname, plate_no, is_default)
VALUES (@user_id, @variant_id, sqlc.narg(nickname), sqlc.narg(plate_no), @is_default)
RETURNING *;

-- name: UpdateUserVehicle :one
UPDATE user_vehicles SET nickname = sqlc.narg(nickname), plate_no = sqlc.narg(plate_no)
WHERE id = @id AND user_id = @user_id AND deleted_at IS NULL
RETURNING *;

-- name: ClearDefaultVehicle :exec
UPDATE user_vehicles SET is_default = false
WHERE user_id = @user_id AND is_default AND deleted_at IS NULL;

-- name: SetDefaultVehicle :execrows
UPDATE user_vehicles SET is_default = true
WHERE id = @id AND user_id = @user_id AND deleted_at IS NULL;

-- name: SoftDeleteUserVehicle :one
UPDATE user_vehicles SET deleted_at = now(), is_default = false
WHERE id = @id AND user_id = @user_id AND deleted_at IS NULL
RETURNING *;

-- name: PromoteOldestVehicleToDefault :exec
UPDATE user_vehicles SET is_default = true
WHERE id = (SELECT id FROM user_vehicles
            WHERE user_id = @user_id AND deleted_at IS NULL
            ORDER BY created_at LIMIT 1)
  AND NOT EXISTS (SELECT 1 FROM user_vehicles WHERE user_id = @user_id AND is_default AND deleted_at IS NULL);

-- name: CountActiveReservationsForVehicle :one
SELECT count(*) FROM reservations
WHERE user_vehicle_id = @user_vehicle_id AND status IN ('pending', 'confirmed', 'checked_in');

-- ===== "Can't find my car?" =====

-- name: CreateVehicleRequest :one
INSERT INTO vehicle_requests (user_id, brand_name, model_name, variant_name, year, notes)
VALUES (@user_id, @brand_name, @model_name, sqlc.narg(variant_name), sqlc.narg(year), sqlc.narg(notes))
RETURNING *;

-- name: ListUserVehicleRequests :many
SELECT * FROM vehicle_requests WHERE user_id = @user_id ORDER BY created_at DESC;

-- name: CountPendingUserVehicleRequests :one
SELECT count(*) FROM vehicle_requests WHERE user_id = @user_id AND status = 'pending';
