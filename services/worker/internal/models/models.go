package models

import (
	"encoding/json"
	"time"
)

// Job represents an asynchronous work item consumed from Redis.
type Job struct {
	Type       string          `json:"type"`
	IncidentID string          `json:"incident_id"`
	Payload    json.RawMessage `json:"payload,omitempty"`
}

// ServiceSummary mirrors a service record returned by the API.
type ServiceSummary struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

// IncidentSummary mirrors an incident returned by the API.
type IncidentSummary struct {
	ID               string   `json:"id"`
	IncidentNumber   int      `json:"incident_number"`
	Title            string   `json:"title"`
	Severity         string   `json:"severity"`
	Status           string   `json:"status"`
	AffectedServices []string `json:"affected_services"`
	StartedAt        time.Time `json:"started_at"`
}

// IncidentEvent mirrors raw evidence returned by GET /api/v1/incidents/{id}/events.
type IncidentEvent struct {
	ID         string          `json:"id"`
	IncidentID string          `json:"incident_id"`
	Source     string          `json:"source"`
	EventType  string          `json:"event_type"`
	EventTime  time.Time       `json:"event_time"`
	Severity   string          `json:"severity"`
	Payload    json.RawMessage `json:"payload"`
}

// TraceEvidence captures anomalous trace spans fetched from Jaeger.
type TraceEvidence struct {
	TraceID     string            `json:"trace_id"`
	ServiceName string            `json:"service_name"`
	Operation   string            `json:"operation"`
	DurationMs  float64           `json:"duration_ms"`
	HasError    bool              `json:"has_error"`
	Timestamp   time.Time         `json:"timestamp"`
	Tags        map[string]string `json:"tags,omitempty"`
}

// MetricEvidence captures Prometheus metric samples for an incident window.
type MetricEvidence struct {
	MetricName  string    `json:"metric_name"`
	ServiceName string    `json:"service_name"`
	Value       float64   `json:"value"`
	Timestamp   time.Time `json:"timestamp"`
}

// DeploymentEvidence captures recent release metadata correlating with an incident.
type DeploymentEvidence struct {
	ServiceName string    `json:"service_name"`
	Version     string    `json:"version"`
	DeployedAt  time.Time `json:"deployed_at"`
	Author      string    `json:"author"`
}

// DetectionResult describes the evaluation of a single anomaly detection rule.
type DetectionResult struct {
	ServiceName   string  `json:"service_name"`
	RuleTriggered string  `json:"rule_triggered"`
	Severity      string  `json:"severity"`
	CurrentValue  float64 `json:"current_value"`
	Threshold     float64 `json:"threshold"`
	Triggered     bool    `json:"triggered"`
	Message       string  `json:"message"`
}

// BaselineData mirrors rolling percentile baselines persisted by the API.
type BaselineData struct {
	ServiceName string  `json:"service_name"`
	MetricName  string  `json:"metric_name"`
	P50         float64 `json:"p50"`
	P95         float64 `json:"p95"`
	P99         float64 `json:"p99"`
	Mean        float64 `json:"mean"`
	SampleCount int64   `json:"sample_count"`
	WindowHours int     `json:"window_hours"`
}

// TopologyGraph mirrors GET /api/v1/topology.
type TopologyGraph struct {
	Nodes []struct {
		ID   string `json:"id"`
		Name string `json:"name"`
	} `json:"nodes"`
	Edges []struct {
		SourceServiceID string `json:"source_service_id"`
		TargetServiceID string `json:"target_service_id"`
		SourceName      string `json:"source_name"`
		TargetName      string `json:"target_name"`
	} `json:"edges"`
}

// BlastRadiusResult holds transitive downstream/upstream impact calculated for an incident.
type BlastRadiusResult struct {
	IncidentID       string   `json:"incident_id"`
	OriginServices   []string `json:"origin_services"`
	AffectedServices []string `json:"affected_services"`
	ImpactScore      float64  `json:"impact_score"`
	TotalServices    int      `json:"total_services"`
}
