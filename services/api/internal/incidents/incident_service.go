package incidents

import (
	"context"
	"encoding/json"
	"fmt"
	"sort"

	"github.com/google/uuid"
	"github.com/incidentiq/api/internal/database"
	"github.com/incidentiq/api/internal/models"
	"github.com/incidentiq/api/internal/repositories"
	"github.com/incidentiq/api/internal/topology"
	"go.uber.org/zap"
)

const InvestigateQueueKey = "incidentiq:jobs:investigate"

// Evidence source weights summing to 1.0 (100%).
var confidenceWeights = map[string]float64{
	"traces":         0.30,
	"metrics":        0.25,
	"deployments":    0.20,
	"knowledge_base": 0.15,
	"historical":     0.10,
}

// IncidentService orchestrates incident lifecycle, confidence scoring, blast radius, and job queuing.
type IncidentService struct {
	incidentRepo repositories.IncidentRepository
	svcRepo      repositories.ServiceRepository
	topoSvc      *topology.TopologyService
	redis        *database.RedisClient
	logger       *zap.Logger
}

// NewIncidentService constructs an IncidentService.
func NewIncidentService(
	incidentRepo repositories.IncidentRepository,
	svcRepo repositories.ServiceRepository,
	topoSvc *topology.TopologyService,
	redis *database.RedisClient,
	logger *zap.Logger,
) *IncidentService {
	return &IncidentService{
		incidentRepo: incidentRepo,
		svcRepo:      svcRepo,
		topoSvc:      topoSvc,
		redis:        redis,
		logger:       logger,
	}
}

// CreateIncident persists a new incident and queues it for asynchronous investigation.
func (s *IncidentService) CreateIncident(ctx context.Context, req *models.CreateIncidentRequest) (*models.Incident, error) {
	inc, err := s.incidentRepo.CreateIncident(ctx, req)
	if err != nil {
		return nil, err
	}
	if err := s.TriggerInvestigation(ctx, inc.ID); err != nil && s.logger != nil {
		s.logger.Warn("failed to queue investigation job", zap.String("incident_id", inc.ID.String()), zap.Error(err))
	}
	return inc, nil
}

// GetIncident fetches a single incident by UUID.
func (s *IncidentService) GetIncident(ctx context.Context, id uuid.UUID) (*models.Incident, error) {
	return s.incidentRepo.GetIncident(ctx, id)
}

// ListIncidents returns paginated incidents filtered by status and severity.
func (s *IncidentService) ListIncidents(ctx context.Context, status, severity string, limit, offset int) ([]*models.Incident, error) {
	return s.incidentRepo.ListIncidents(ctx, status, severity, limit, offset)
}

// UpdateStatus transitions an incident status (resolving sets resolved_at).
func (s *IncidentService) UpdateStatus(ctx context.Context, id uuid.UUID, status string) error {
	if status == "resolved" {
		return s.incidentRepo.Resolve(ctx, id)
	}
	return s.incidentRepo.UpdateStatus(ctx, id, status)
}

// AddEvent appends evidence to an incident.
func (s *IncidentService) AddEvent(ctx context.Context, incidentID uuid.UUID, req *models.CreateIncidentEventRequest) (*models.IncidentEvent, error) {
	ev := &models.IncidentEvent{
		IncidentID: incidentID,
		Source:     req.Source,
		EventType:  req.EventType,
		Severity:   req.Severity,
		Payload:    req.Payload,
	}
	if req.EventTime != nil {
		ev.EventTime = *req.EventTime
	}
	return s.incidentRepo.AddEvent(ctx, ev)
}

// TriggerInvestigation publishes an investigation job to the Redis worker queue.
func (s *IncidentService) TriggerInvestigation(ctx context.Context, incidentID uuid.UUID) error {
	if s.redis == nil {
		return nil
	}
	job := map[string]string{
		"type":        "investigate",
		"incident_id": incidentID.String(),
	}
	return s.redis.PublishJob(ctx, InvestigateQueueKey, job)
}

// GetBlastRadius computes transitive impact across the service dependency graph.
func (s *IncidentService) GetBlastRadius(ctx context.Context, incidentID uuid.UUID) (*models.BlastRadiusResult, error) {
	inc, err := s.incidentRepo.GetIncident(ctx, incidentID)
	if err != nil {
		return nil, err
	}

	g, err := s.topoSvc.BuildGraph(ctx)
	if err != nil {
		return nil, err
	}

	affectedSet := make(map[string]struct{})
	var maxCrit float64
	for _, svcName := range inc.AffectedServices {
		affectedSet[svcName] = struct{}{}
		id, ok := g.LookupByName(svcName)
		if !ok {
			continue
		}
		if crit := g.GetCriticality(id); crit > maxCrit {
			maxCrit = crit
		}
		// Both callers (upstream impact when a dependency fails) and callees (downstream cascade)
		for _, depID := range g.GetUpstreamImpact(id) {
			for _, node := range g.GetNodes() {
				if node.ID == depID {
					affectedSet[node.Name] = struct{}{}
				}
			}
		}
		for _, depID := range g.GetBlastRadius(id) {
			for _, node := range g.GetNodes() {
				if node.ID == depID {
					affectedSet[node.Name] = struct{}{}
				}
			}
		}
	}

	affectedList := make([]string, 0, len(affectedSet))
	for name := range affectedSet {
		affectedList = append(affectedList, name)
	}
	sort.Strings(affectedList)

	total := g.NodeCount()
	if total == 0 {
		total = len(affectedList)
	}
	var impactScore float64
	if total > 0 {
		impactScore = (float64(len(affectedList)) / float64(total)) * 100.0
	}

	return &models.BlastRadiusResult{
		IncidentID:       incidentID,
		OriginServices:   inc.AffectedServices,
		AffectedServices: affectedList,
		ImpactScore:      impactScore,
		CriticalityScore: maxCrit * 100.0,
		TotalServices:    total,
	}, nil
}

// GetConfidenceScore evaluates evidence completeness using the deterministic weighted rubric.
func (s *IncidentService) GetConfidenceScore(ctx context.Context, incidentID uuid.UUID) (*models.ConfidenceScore, error) {
	inc, err := s.incidentRepo.GetIncident(ctx, incidentID)
	if err != nil {
		return nil, err
	}
	events, err := s.incidentRepo.GetEvents(ctx, incidentID)
	if err != nil {
		return nil, err
	}

	score := ComputeConfidenceFromEvents(events)
	if inc.Confidence != score.Overall {
		_ = s.incidentRepo.UpdateConfidence(ctx, incidentID, score.Overall)
	}
	return score, nil
}

// ComputeConfidenceFromEvents calculates weighted investigation confidence (0-100) from raw events.
func ComputeConfidenceFromEvents(events []*models.IncidentEvent) *models.ConfidenceScore {
	present := make(map[string]bool)
	for _, ev := range events {
		norm := normalizeSource(ev.Source, ev.EventType, ev.Payload)
		if norm != "" {
			present[norm] = true
		}
	}

	breakdown := make(map[string]float64, len(confidenceWeights))
	gaps := make([]string, 0)
	var total float64

	keys := []string{"traces", "metrics", "deployments", "knowledge_base", "historical"}
	for _, k := range keys {
		w := confidenceWeights[k]
		if present[k] {
			pts := w * 100.0
			breakdown[k] = pts
			total += pts
		} else {
			breakdown[k] = 0
			gaps = append(gaps, fmt.Sprintf("missing %s evidence", k))
		}
	}

	return &models.ConfidenceScore{
		Overall:      total,
		Breakdown:    breakdown,
		EvidenceGaps: gaps,
	}
}

func normalizeSource(source, eventType string, payload json.RawMessage) string {
	switch source {
	case "traces", "jaeger", "otel":
		return "traces"
	case "metrics", "prometheus":
		return "metrics"
	case "deployments", "deploy", "ci", "cd":
		return "deployments"
	case "knowledge_base", "rag", "qdrant", "runbooks":
		return "knowledge_base"
	case "historical", "history", "incidents":
		return "historical"
	}
	if eventType == "deployment" {
		return "deployments"
	}
	if len(payload) > 0 {
		return "metrics"
	}
	return ""
}
