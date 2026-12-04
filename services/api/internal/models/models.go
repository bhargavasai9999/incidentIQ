package models

import (
	"encoding/json"
	"time"

	"github.com/google/uuid"
)

// Service represents a discovered microservice in the platform.
type Service struct {
	ID          uuid.UUID       `json:"id"`
	Name        string          `json:"name"`
	DisplayName string          `json:"display_name"`
	Description string          `json:"description"`
	Team        string          `json:"team"`
	Tier        int             `json:"tier"`
	FirstSeen   time.Time       `json:"first_seen"`
	LastSeen    time.Time       `json:"last_seen"`
	Metadata    json.RawMessage `json:"metadata"`
	CreatedAt   time.Time       `json:"created_at"`
	UpdatedAt   time.Time       `json:"updated_at"`
}

// Incident represents a detected or manually opened production incident.
type Incident struct {
	ID               uuid.UUID  `json:"id"`
	IncidentNumber   int        `json:"incident_number"`
	Title            string     `json:"title"`
	Description      string     `json:"description"`
	Severity         string     `json:"severity"`
	Status           string     `json:"status"`
	AffectedServices []string   `json:"affected_services"`
	Confidence       float64    `json:"confidence"`
	StartedAt        time.Time  `json:"started_at"`
	ResolvedAt       *time.Time `json:"resolved_at,omitempty"`
	CreatedAt        time.Time  `json:"created_at"`
	UpdatedAt        time.Time  `json:"updated_at"`
}

// IncidentEvent stores raw telemetry, deployment, or metric evidence linked to an incident.
type IncidentEvent struct {
	ID         uuid.UUID       `json:"id"`
	IncidentID uuid.UUID       `json:"incident_id"`
	Source     string          `json:"source"`
	EventType  string          `json:"event_type"`
	EventTime  time.Time       `json:"event_time"`
	Severity   string          `json:"severity,omitempty"`
	Payload    json.RawMessage `json:"payload"`
	CreatedAt  time.Time       `json:"created_at"`
}

// TimelineEvent represents a reconstructed chronological entry in an incident timeline.
type TimelineEvent struct {
	ID           uuid.UUID       `json:"id"`
	IncidentID   uuid.UUID       `json:"incident_id"`
	Timestamp    time.Time       `json:"timestamp"`
	Description  string          `json:"description"`
	Source       string          `json:"source"`
	EventType    string          `json:"event_type,omitempty"`
	Significance int             `json:"significance"`
	Metadata     json.RawMessage `json:"metadata"`
	CreatedAt    time.Time       `json:"created_at"`
}

// Hypothesis represents a ranked candidate root cause backed by collected evidence.
type Hypothesis struct {
	ID         uuid.UUID       `json:"id"`
	IncidentID uuid.UUID       `json:"incident_id"`
	Hypothesis string          `json:"hypothesis"`
	Confidence float64         `json:"confidence"`
	Evidence   json.RawMessage `json:"evidence"`
	Reasoning  string          `json:"reasoning"`
	Rank       int             `json:"rank"`
	CreatedAt  time.Time       `json:"created_at"`
}

// Recommendation represents an actionable mitigation step with risk and priority.
type Recommendation struct {
	ID             uuid.UUID `json:"id"`
	IncidentID     uuid.UUID `json:"incident_id"`
	Recommendation string    `json:"recommendation"`
	Reasoning      string    `json:"reasoning"`
	Confidence     float64   `json:"confidence"`
	Risk           string    `json:"risk"`
	Priority       int       `json:"priority"`
	ActionType     string    `json:"action_type"`
	CreatedAt      time.Time `json:"created_at"`
}

// Report represents a generated post-incident report in markdown, html, or pdf format.
type Report struct {
	ID         uuid.UUID `json:"id"`
	IncidentID uuid.UUID `json:"incident_id"`
	ReportType string    `json:"report_type"`
	Format     string    `json:"format"`
	Content    string    `json:"content"`
	FilePath   string    `json:"file_path,omitempty"`
	CreatedAt  time.Time `json:"created_at"`
}

// ServiceDependency represents a directed call edge between two services.
type ServiceDependency struct {
	ID              uuid.UUID `json:"id"`
	SourceServiceID uuid.UUID `json:"source_service_id"`
	TargetServiceID uuid.UUID `json:"target_service_id"`
	SourceName      string    `json:"source_name,omitempty"`
	TargetName      string    `json:"target_name,omitempty"`
	CallCount       int64     `json:"call_count"`
	ErrorCount      int64     `json:"error_count"`
	AvgLatencyMs    float64   `json:"avg_latency_ms"`
	Protocol        string    `json:"protocol"`
	DiscoveredAt    time.Time `json:"discovered_at"`
	LastSeen        time.Time `json:"last_seen"`
}

// ServiceBaseline holds rolling statistical baselines for a service metric.
type ServiceBaseline struct {
	ID          uuid.UUID `json:"id"`
	ServiceID   uuid.UUID `json:"service_id"`
	MetricName  string    `json:"metric_name"`
	P50         float64   `json:"p50"`
	P95         float64   `json:"p95"`
	P99         float64   `json:"p99"`
	Mean        float64   `json:"mean"`
	Stddev      float64   `json:"stddev"`
	MinVal      float64   `json:"min_val"`
	MaxVal      float64   `json:"max_val"`
	SampleCount int64     `json:"sample_count"`
	WindowHours int       `json:"window_hours"`
	ComputedAt  time.Time `json:"computed_at"`
}

// UpsertServiceRequest is used by discovery workers or manual registration.
type UpsertServiceRequest struct {
	Name        string          `json:"name"`
	DisplayName string          `json:"display_name,omitempty"`
	Description string          `json:"description,omitempty"`
	Team        string          `json:"team,omitempty"`
	Tier        int             `json:"tier,omitempty"`
	Metadata    json.RawMessage `json:"metadata,omitempty"`
}

// UpsertDependencyRequest records an observed service-to-service edge.
type UpsertDependencyRequest struct {
	SourceService string  `json:"source_service"`
	TargetService string  `json:"target_service"`
	Protocol      string  `json:"protocol"`
	CallCount     int64   `json:"call_count"`
	ErrorCount    int64   `json:"error_count"`
	AvgLatencyMs  float64 `json:"avg_latency_ms"`
}

// UpsertBaselineRequest persists computed rolling baseline metrics.
type UpsertBaselineRequest struct {
	ServiceName string  `json:"service_name"`
	MetricName  string  `json:"metric_name"`
	P50         float64 `json:"p50"`
	P95         float64 `json:"p95"`
	P99         float64 `json:"p99"`
	Mean        float64 `json:"mean"`
	Stddev      float64 `json:"stddev"`
	MinVal      float64 `json:"min_val"`
	MaxVal      float64 `json:"max_val"`
	SampleCount int64   `json:"sample_count"`
	WindowHours int     `json:"window_hours"`
}

// CreateIncidentRequest is the payload for POST /api/v1/incidents.
type CreateIncidentRequest struct {
	Title            string   `json:"title"`
	Description      string   `json:"description"`
	Severity         string   `json:"severity"`
	AffectedServices []string `json:"affected_services"`
}

// CreateIncidentEventRequest appends raw evidence to an incident.
type CreateIncidentEventRequest struct {
	Source    string          `json:"source"`
	EventType string          `json:"event_type"`
	EventTime *time.Time      `json:"event_time,omitempty"`
	Severity  string          `json:"severity,omitempty"`
	Payload   json.RawMessage `json:"payload"`
}

// CreateTimelineEventRequest appends a reconstructed timeline item.
type CreateTimelineEventRequest struct {
	Timestamp    time.Time       `json:"timestamp"`
	Description  string          `json:"description"`
	Source       string          `json:"source"`
	EventType    string          `json:"event_type,omitempty"`
	Significance int             `json:"significance"`
	Metadata     json.RawMessage `json:"metadata,omitempty"`
}

// UpdateIncidentStatusRequest updates the lifecycle state of an incident.
type UpdateIncidentStatusRequest struct {
	Status string `json:"status"`
}

// RAGResult represents a knowledge base document matched by vector similarity.
type RAGResult struct {
	Collection string                 `json:"collection"`
	Document   string                 `json:"document"`
	Score      float64                `json:"score"`
	Metadata   map[string]interface{} `json:"metadata"`
}

// InvestigationContext aggregates all evidence for AI-assisted explanation.
type InvestigationContext struct {
	Incident         *Incident        `json:"incident"`
	AffectedServices []*Service       `json:"affected_services"`
	Timeline         []*TimelineEvent `json:"timeline"`
	Events           []*IncidentEvent `json:"events"`
	SimilarIncidents []*Incident      `json:"similar_incidents"`
	RAGResults       []RAGResult      `json:"rag_results"`
	ConfidenceScore  *ConfidenceScore `json:"confidence_score"`
}

// BlastRadiusResult summarizes transitive downstream/upstream impact of an incident.
type BlastRadiusResult struct {
	IncidentID       uuid.UUID `json:"incident_id"`
	OriginServices   []string  `json:"origin_services"`
	AffectedServices []string  `json:"affected_services"`
	ImpactScore      float64   `json:"impact_score"`
	CriticalityScore float64   `json:"criticality_score"`
	TotalServices    int       `json:"total_services"`
}

// ConfidenceScore captures weighted investigation evidence coverage (0-100).
type ConfidenceScore struct {
	Overall      float64            `json:"overall"`
	Breakdown    map[string]float64 `json:"breakdown"`
	EvidenceGaps []string           `json:"evidence_gaps"`
}

// DependencyGraph is the serialized service topology returned by /api/v1/topology.
type DependencyGraph struct {
	Nodes []*Service           `json:"nodes"`
	Edges []*ServiceDependency `json:"edges"`
	Stats DependencyGraphStats `json:"stats"`
}

// DependencyGraphStats provides summary counts for the topology graph.
type DependencyGraphStats struct {
	TotalServices     int `json:"total_services"`
	TotalDependencies int `json:"total_dependencies"`
}

// HealthResponse is returned by /health and /ready endpoints.
type HealthResponse struct {
	Status    string            `json:"status"`
	Timestamp time.Time         `json:"timestamp"`
	Version   string            `json:"version"`
	Services  map[string]string `json:"services,omitempty"`
}

// APIError is the uniform JSON error envelope.
type APIError struct {
	Code    string `json:"code"`
	Message string `json:"message"`
	Details string `json:"details,omitempty"`
}
