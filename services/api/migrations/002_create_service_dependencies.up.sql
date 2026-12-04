CREATE TABLE IF NOT EXISTS service_dependencies (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    source_service_id UUID NOT NULL REFERENCES services(id) ON DELETE CASCADE,
    target_service_id UUID NOT NULL REFERENCES services(id) ON DELETE CASCADE,
    call_count BIGINT NOT NULL DEFAULT 0,
    error_count BIGINT NOT NULL DEFAULT 0,
    avg_latency_ms DOUBLE PRECISION NOT NULL DEFAULT 0,
    protocol VARCHAR(50) NOT NULL DEFAULT 'http',
    discovered_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    last_seen TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT unique_service_dependency UNIQUE(source_service_id, target_service_id)
);

CREATE INDEX IF NOT EXISTS idx_deps_source ON service_dependencies(source_service_id);
CREATE INDEX IF NOT EXISTS idx_deps_target ON service_dependencies(target_service_id);
