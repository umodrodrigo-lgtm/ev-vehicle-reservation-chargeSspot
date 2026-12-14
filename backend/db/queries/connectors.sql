-- name: ListConnectorTypes :many
SELECT * FROM connector_types ORDER BY current_type, code;
