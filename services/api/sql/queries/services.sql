-- name: GetService :one
SELECT * FROM services WHERE id = $1;

-- name: GetServiceByName :one
SELECT * FROM services WHERE name = $1;

-- name: ListServices :many
SELECT * FROM services ORDER BY last_seen DESC;

-- name: UpsertService :one
INSERT INTO services (name, display_name, description, team, tier, metadata)
VALUES ($1, $2, $3, $4, $5, $6)
ON CONFLICT (name) DO UPDATE
SET last_seen = NOW(),
    display_name = CASE WHEN EXCLUDED.display_name <> '' THEN EXCLUDED.display_name ELSE services.display_name END,
    metadata = CASE WHEN EXCLUDED.metadata <> '{}'::jsonb THEN EXCLUDED.metadata ELSE services.metadata END,
    updated_at = NOW()
RETURNING *;

-- name: UpdateServiceLastSeen :exec
UPDATE services SET last_seen = NOW(), updated_at = NOW() WHERE id = $1;

-- name: DeleteService :exec
DELETE FROM services WHERE id = $1;

-- name: CountServices :one
SELECT COUNT(*) FROM services;
