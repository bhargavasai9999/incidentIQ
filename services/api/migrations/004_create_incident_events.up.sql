CREATE TABLE IF NOT EXISTS incident_events (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    incident_id UUID NOT NULL REFERENCES incidents(id) ON DELETE CASCADE,
    source VARCHAR(100) NOT NULL,
    event_type VARCHAR(100) NOT NULL,
    event_time TIMESTAMPTZ NOT NULL,
    severity VARCHAR(50) NOT NULL DEFAULT 'info',
    payload JSONB NOT NULL DEFAULT '{}',
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_events_incident ON incident_events(incident_id);
CREATE INDEX IF NOT EXISTS idx_events_event_time ON incident_events(event_time DESC);
CREATE INDEX IF NOT EXISTS idx_events_source ON incident_events(source);
CREATE INDEX IF NOT EXISTS idx_events_type ON incident_events(event_type);
CREATE INDEX IF NOT EXISTS idx_events_payload ON incident_events USING gin(payload);
