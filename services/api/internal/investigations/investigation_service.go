package investigations

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"time"

	"github.com/google/uuid"
	"github.com/incidentiq/api/internal/incidents"
	"github.com/incidentiq/api/internal/models"
	"github.com/incidentiq/api/internal/repositories"
	"go.uber.org/zap"
)

// InvestigationService aggregates evidence context and delegates explanation/ranking to the Python AI engine.
type InvestigationService struct {
	incidentRepo repositories.IncidentRepository
	svcRepo      repositories.ServiceRepository
	timelineRepo repositories.TimelineRepository
	hypRepo      repositories.HypothesisRepository
	recRepo      repositories.RecommendationRepository
	incidentSvc  *incidents.IncidentService
	aiEngineURL  string
	client       *http.Client
	logger       *zap.Logger
}

// NewInvestigationService constructs an InvestigationService.
func NewInvestigationService(
	incidentRepo repositories.IncidentRepository,
	svcRepo repositories.ServiceRepository,
	timelineRepo repositories.TimelineRepository,
	hypRepo repositories.HypothesisRepository,
	recRepo repositories.RecommendationRepository,
	incidentSvc *incidents.IncidentService,
	aiEngineURL string,
	logger *zap.Logger,
) *InvestigationService {
	return &InvestigationService{
		incidentRepo: incidentRepo,
		svcRepo:      svcRepo,
		timelineRepo: timelineRepo,
		hypRepo:      hypRepo,
		recRepo:      recRepo,
		incidentSvc:  incidentSvc,
		aiEngineURL:  aiEngineURL,
		client:       &http.Client{Timeout: 45 * time.Second},
		logger:       logger,
	}
}

// CollectEvidence builds a full InvestigationContext from traces, metrics, timeline, and similar incidents.
func (s *InvestigationService) CollectEvidence(ctx context.Context, incidentID uuid.UUID) (*models.InvestigationContext, error) {
	inc, err := s.incidentRepo.GetIncident(ctx, incidentID)
	if err != nil {
		return nil, fmt.Errorf("get incident: %w", err)
	}
	events, err := s.incidentRepo.GetEvents(ctx, incidentID)
	if err != nil {
		return nil, fmt.Errorf("get events: %w", err)
	}
	tl, err := s.timelineRepo.GetTimeline(ctx, incidentID)
	if err != nil {
		return nil, fmt.Errorf("get timeline: %w", err)
	}
	similar, err := s.incidentRepo.FindSimilarIncidents(ctx, inc.AffectedServices, incidentID, 5)
	if err != nil && s.logger != nil {
		s.logger.Warn("failed to fetch similar incidents", zap.Error(err))
	}

	affected := make([]*models.Service, 0, len(inc.AffectedServices))
	for _, name := range inc.AffectedServices {
		if svc, err := s.svcRepo.GetServiceByName(ctx, name); err == nil {
			affected = append(affected, svc)
		}
	}

	conf, err := s.incidentSvc.GetConfidenceScore(ctx, incidentID)
	if err != nil {
		conf = incidents.ComputeConfidenceFromEvents(events)
	}

	return &models.InvestigationContext{
		Incident:         inc,
		AffectedServices: affected,
		Timeline:         tl,
		Events:           events,
		SimilarIncidents: similar,
		RAGResults:       []models.RAGResult{},
		ConfidenceScore:  conf,
	}, nil
}

type aiAnalyzeResponse struct {
	IncidentID string `json:"incident_id"`
	Hypotheses []struct {
		Hypothesis string   `json:"hypothesis"`
		Confidence float64  `json:"confidence"`
		Evidence   []string `json:"evidence"`
		Reasoning  string   `json:"reasoning"`
		Rank       int      `json:"rank"`
	} `json:"hypotheses"`
	Recommendations []struct {
		Recommendation string  `json:"recommendation"`
		Reasoning      string  `json:"reasoning"`
		Confidence     float64 `json:"confidence"`
		Risk           string  `json:"risk"`
		Priority       int     `json:"priority"`
		ActionType     string  `json:"action_type"`
	} `json:"recommendations"`
	Confidence float64 `json:"confidence"`
}

// TriggerAIAnalysis sends collected evidence to the Python AI engine and persists returned hypotheses & recommendations.
func (s *InvestigationService) TriggerAIAnalysis(ctx context.Context, incidentID uuid.UUID, invCtx *models.InvestigationContext) error {
	if invCtx == nil {
		var err error
		invCtx, err = s.CollectEvidence(ctx, incidentID)
		if err != nil {
			return err
		}
	}

	payload := map[string]any{
		"incident_id": incidentID.String(),
		"incident":    invCtx.Incident,
		"events":      invCtx.Events,
		"timeline":    invCtx.Timeline,
	}
	body, err := json.Marshal(payload)
	if err != nil {
		return err
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, s.aiEngineURL+"/api/v1/analyze", bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")

	resp, err := s.client.Do(req)
	if err != nil {
		return fmt.Errorf("call ai-engine: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode >= 400 {
		return fmt.Errorf("ai-engine returned status %d", resp.StatusCode)
	}

	var parsed aiAnalyzeResponse
	if err := json.NewDecoder(resp.Body).Decode(&parsed); err != nil {
		return fmt.Errorf("decode ai-engine response: %w", err)
	}

	if err := s.hypRepo.DeleteForIncident(ctx, incidentID); err != nil {
		return err
	}
	hyps := make([]*models.Hypothesis, 0, len(parsed.Hypotheses))
	for _, h := range parsed.Hypotheses {
		evBytes, _ := json.Marshal(h.Evidence)
		hyps = append(hyps, &models.Hypothesis{
			IncidentID: incidentID,
			Hypothesis: h.Hypothesis,
			Confidence: h.Confidence,
			Evidence:   evBytes,
			Reasoning:  h.Reasoning,
			Rank:       h.Rank,
		})
	}
	if err := s.hypRepo.BulkCreate(ctx, hyps); err != nil {
		return err
	}

	if err := s.recRepo.DeleteForIncident(ctx, incidentID); err != nil {
		return err
	}
	recs := make([]*models.Recommendation, 0, len(parsed.Recommendations))
	for _, r := range parsed.Recommendations {
		recs = append(recs, &models.Recommendation{
			IncidentID:     incidentID,
			Recommendation: r.Recommendation,
			Reasoning:      r.Reasoning,
			Confidence:     r.Confidence,
			Risk:           r.Risk,
			Priority:       r.Priority,
			ActionType:     r.ActionType,
		})
	}
	if err := s.recRepo.BulkCreate(ctx, recs); err != nil {
		return err
	}

	if parsed.Confidence > 0 {
		_ = s.incidentRepo.UpdateConfidence(ctx, incidentID, parsed.Confidence)
	}
	return nil
}
