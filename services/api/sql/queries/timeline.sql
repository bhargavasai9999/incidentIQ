-- name: CreateTimelineEvent :one
INSERT INTO timeline_events (incident_id, timestamp, description, source, event_type, significance, metadata)
VALUES ($1, $2, $3, $4, $5, $6, $7)
RETURNING *;

-- name: GetIncidentTimeline :many
SELECT * FROM timeline_events WHERE incident_id = $1 ORDER BY timestamp ASC;

-- name: DeleteIncidentTimeline :exec
DELETE FROM timeline_events WHERE incident_id = $1;
