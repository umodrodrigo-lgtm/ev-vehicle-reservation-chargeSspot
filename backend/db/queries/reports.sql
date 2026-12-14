-- Issue reports ("report a problem").

-- name: CreateIssueReport :one
INSERT INTO issue_reports (user_id, station_id, charger_id, reservation_id, type, description)
VALUES (@user_id, @station_id, sqlc.narg(charger_id), sqlc.narg(reservation_id), @type, @description)
RETURNING *;

-- name: ListUserIssueReports :many
SELECT ir.*, s.name AS station_name, c.label AS charger_label
FROM issue_reports ir
JOIN stations s ON s.id = ir.station_id
LEFT JOIN chargers c ON c.id = ir.charger_id
WHERE ir.user_id = @user_id
ORDER BY ir.created_at DESC
LIMIT 50;

-- name: CountUserOpenReportsToday :one
SELECT count(*) FROM issue_reports WHERE user_id = @user_id AND created_at > now() - interval '1 day';

-- name: ChargerBelongsToStation :one
SELECT EXISTS (SELECT 1 FROM chargers WHERE id = @charger_id AND station_id = @station_id);

-- name: UserReservationAtStation :one
SELECT EXISTS (SELECT 1 FROM reservations r JOIN chargers c ON c.id = r.charger_id
               WHERE r.id = @reservation_id AND r.user_id = @user_id AND c.station_id = @station_id);
