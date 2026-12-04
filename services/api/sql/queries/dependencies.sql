-- name: UpsertDependency :one
INSERT INTO service_dependencies (source_service_id, target_service_id, protocol, call_count, error_count, avg_latency_ms)
VALUES ($1, $2, $3, $4, $5, $6)
ON CONFLICT (source_service_id, target_service_id) DO UPDATE
SET call_count = service_dependencies.call_count + EXCLUDED.call_count,
    error_count = service_dependencies.error_count + EXCLUDED.error_count,
    avg_latency_ms = CASE WHEN EXCLUDED.avg_latency_ms > 0 THEN EXCLUDED.avg_latency_ms ELSE service_dependencies.avg_latency_ms END,
    last_seen = NOW()
RETURNING *;

-- name: GetAllDependencies :many
SELECT * FROM service_dependencies ORDER BY call_count DESC;

-- name: GetDownstreamDependencies :many
SELECT * FROM service_dependencies WHERE source_service_id = $1;

-- name: GetUpstreamDependencies :many
SELECT * FROM service_dependencies WHERE target_service_id = $1;

-- name: GetDependenciesForService :many
SELECT * FROM service_dependencies WHERE source_service_id = $1 OR target_service_id = $1;

-- name: UpsertBaseline :one
INSERT INTO service_baselines (service_id, metric_name, p50, p95, p99, mean_val, stddev_val, min_val, max_val, sample_count, window_hours)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11)
ON CONFLICT (service_id, metric_name, window_hours) DO UPDATE
SET p50 = EXCLUDED.p50,
    p95 = EXCLUDED.p95,
    p99 = EXCLUDED.p99,
    mean_val = EXCLUDED.mean_val,
    stddev_val = EXCLUDED.stddev_val,
    min_val = EXCLUDED.min_val,
    max_val = EXCLUDED.max_val,
    sample_count = EXCLUDED.sample_count,
    computed_at = NOW()
RETURNING *;

-- name: GetBaselinesForService :many
SELECT * FROM service_baselines WHERE service_id = $1 ORDER BY metric_name ASC;
