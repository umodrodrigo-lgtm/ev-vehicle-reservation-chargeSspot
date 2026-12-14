-- name: ListStationReviews :many
SELECT r.id, r.user_id, r.rating, r.comment, r.created_at, r.updated_at, u.full_name
FROM reviews r
JOIN users u ON u.id = r.user_id
WHERE r.station_id = $1 AND r.status = 'published'
ORDER BY r.created_at DESC, r.id
LIMIT sqlc.arg(lim) OFFSET sqlc.arg(off);

-- name: CountStationReviews :one
SELECT count(*) FROM reviews WHERE station_id = $1 AND status = 'published';

-- name: StationRatingBreakdown :many
SELECT rating, count(*)::int AS count
FROM reviews WHERE station_id = $1 AND status = 'published'
GROUP BY rating;

-- name: GetUserReview :one
SELECT id, user_id, station_id, rating, comment, status, created_at, updated_at
FROM reviews WHERE user_id = $1 AND station_id = $2;

-- name: UpsertReview :one
-- Editing keeps the moderation status: a hidden review stays hidden.
INSERT INTO reviews (user_id, station_id, rating, comment)
VALUES ($1, $2, $3, $4)
ON CONFLICT (user_id, station_id) DO UPDATE SET rating = EXCLUDED.rating, comment = EXCLUDED.comment
RETURNING id, user_id, station_id, rating, comment, status, created_at, updated_at;

-- name: DeleteUserReview :execrows
DELETE FROM reviews WHERE user_id = $1 AND station_id = $2;
