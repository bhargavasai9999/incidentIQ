-- name: CreateIncidentEvent :one
INSERT INTO incident_events (incident_id, source, event_type, event_time, severity, payload)
VALUES ($1, $2, $3, $4, $5, $6)
RETURNING *;

-- name: GetIncidentEvents :many
SELECT * FROM incident_events WHERE incident_id = $1 ORDER BY event_time ASC;

-- name: GetIncidentEventsBySource :many
SELECT * FROM incident_events WHERE incident_id = $1 AND source = $2 ORDER BY event_time ASC;
