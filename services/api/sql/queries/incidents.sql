-- name: CreateIncident :one
INSERT INTO incidents (title, description, severity, status, affected_services)
VALUES ($1, $2, $3::incident_severity, 'open', $4)
RETURNING *;

-- name: GetIncident :one
SELECT * FROM incidents WHERE id = $1;

-- name: GetIncidentByNumber :one
SELECT * FROM incidents WHERE incident_number = $1;

-- name: ListIncidents :many
SELECT * FROM incidents
WHERE ($1::text = '' OR status = $1::incident_status)
  AND ($2::text = '' OR severity = $2::incident_severity)
ORDER BY started_at DESC
LIMIT $3 OFFSET $4;

-- name: UpdateIncidentStatus :exec
UPDATE incidents SET status = $2::incident_status, updated_at = NOW() WHERE id = $1;

-- name: UpdateIncidentConfidence :exec
UPDATE incidents SET confidence = $2, updated_at = NOW() WHERE id = $1;

-- name: ResolveIncident :exec
UPDATE incidents
SET status = 'resolved', resolved_at = NOW(), updated_at = NOW()
WHERE id = $1;

-- name: AddAffectedService :exec
UPDATE incidents
SET affected_services = array_append(affected_services, $2), updated_at = NOW()
WHERE id = $1 AND NOT ($2 = ANY(affected_services));

-- name: CountOpenIncidents :one
SELECT COUNT(*) FROM incidents WHERE status IN ('open', 'investigating');
