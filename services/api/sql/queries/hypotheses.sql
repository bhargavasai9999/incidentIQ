-- name: CreateHypothesis :one
INSERT INTO hypotheses (incident_id, hypothesis, confidence, evidence, reasoning, rank)
VALUES ($1, $2, $3, $4, $5, $6)
RETURNING *;

-- name: GetIncidentHypotheses :many
SELECT * FROM hypotheses WHERE incident_id = $1 ORDER BY confidence DESC, rank ASC;

-- name: DeleteIncidentHypotheses :exec
DELETE FROM hypotheses WHERE incident_id = $1;
