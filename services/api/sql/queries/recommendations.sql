-- name: CreateRecommendation :one
INSERT INTO recommendations (incident_id, recommendation, reasoning, confidence, risk, priority, action_type)
VALUES ($1, $2, $3, $4, $5, $6, $7)
RETURNING *;

-- name: GetIncidentRecommendations :many
SELECT * FROM recommendations WHERE incident_id = $1 ORDER BY priority ASC, confidence DESC;

-- name: DeleteIncidentRecommendations :exec
DELETE FROM recommendations WHERE incident_id = $1;
