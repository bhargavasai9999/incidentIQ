-- name: CreateReport :one
INSERT INTO reports (incident_id, report_type, format, content, file_path)
VALUES ($1, $2, $3, $4, $5)
RETURNING *;

-- name: GetIncidentReports :many
SELECT * FROM reports WHERE incident_id = $1 ORDER BY created_at DESC;

-- name: GetLatestReport :one
SELECT * FROM reports WHERE incident_id = $1 AND format = $2 ORDER BY created_at DESC LIMIT 1;
