CREATE TABLE IF NOT EXISTS service_baselines (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    service_id UUID NOT NULL REFERENCES services(id) ON DELETE CASCADE,
    metric_name VARCHAR(100) NOT NULL,
    p50 DOUBLE PRECISION NOT NULL DEFAULT 0,
    p95 DOUBLE PRECISION NOT NULL DEFAULT 0,
    p99 DOUBLE PRECISION NOT NULL DEFAULT 0,
    mean_val DOUBLE PRECISION NOT NULL DEFAULT 0,
    stddev_val DOUBLE PRECISION NOT NULL DEFAULT 0,
    min_val DOUBLE PRECISION NOT NULL DEFAULT 0,
    max_val DOUBLE PRECISION NOT NULL DEFAULT 0,
    sample_count BIGINT NOT NULL DEFAULT 0,
    window_hours INTEGER NOT NULL DEFAULT 24,
    computed_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT unique_service_baseline UNIQUE(service_id, metric_name, window_hours)
);

CREATE INDEX IF NOT EXISTS idx_baselines_service ON service_baselines(service_id);
