package reports

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"time"

	"github.com/google/uuid"
	"github.com/incidentiq/api/internal/incidents"
	"github.com/incidentiq/api/internal/models"
	"github.com/incidentiq/api/internal/repositories"
)

// ReportService coordinates incident report generation in Markdown, HTML, and PDF formats.
type ReportService struct {
	reportRepo   repositories.ReportRepository
	incidentRepo repositories.IncidentRepository
	timelineRepo repositories.TimelineRepository
	hypRepo      repositories.HypothesisRepository
	recRepo      repositories.RecommendationRepository
	incidentSvc  *incidents.IncidentService
	aiEngineURL  string
	client       *http.Client
}

// NewReportService creates a ReportService.
func NewReportService(
	reportRepo repositories.ReportRepository,
	incidentRepo repositories.IncidentRepository,
	timelineRepo repositories.TimelineRepository,
	hypRepo repositories.HypothesisRepository,
	recRepo repositories.RecommendationRepository,
	incidentSvc *incidents.IncidentService,
	aiEngineURL string,
) *ReportService {
	return &ReportService{
		reportRepo:   reportRepo,
		incidentRepo: incidentRepo,
		timelineRepo: timelineRepo,
		hypRepo:      hypRepo,
		recRepo:      recRepo,
		incidentSvc:  incidentSvc,
		aiEngineURL:  aiEngineURL,
		client:       &http.Client{Timeout: 45 * time.Second},
	}
}

type aiReportResponse struct {
	Format        string `json:"format"`
	Content       string `json:"content"`
	ContentBase64 string `json:"content_base64"`
}

// GetOrGenerateReport returns the latest stored report in the requested format, or generates one on demand.
func (s *ReportService) GetOrGenerateReport(ctx context.Context, incidentID uuid.UUID, format string) (*models.Report, error) {
	if format == "" {
		format = "markdown"
	}
	rep, err := s.reportRepo.GetLatestReport(ctx, incidentID, format)
	if err == nil {
		return rep, nil
	}
	if !errors.Is(err, repositories.ErrNotFound) {
		return nil, err
	}
	return s.GenerateReport(ctx, incidentID, format)
}

// GenerateReport gathers all investigation artifacts and calls the Python AI Engine to render a report.
func (s *ReportService) GenerateReport(ctx context.Context, incidentID uuid.UUID, format string) (*models.Report, error) {
	if format == "" {
		format = "markdown"
	}

	inc, err := s.incidentRepo.GetIncident(ctx, incidentID)
	if err != nil {
		return nil, err
	}
	tl, _ := s.timelineRepo.GetTimeline(ctx, incidentID)
	hyps, _ := s.hypRepo.GetHypotheses(ctx, incidentID)
	recs, _ := s.recRepo.GetRecommendations(ctx, incidentID)
	blast, _ := s.incidentSvc.GetBlastRadius(ctx, incidentID)
	conf, _ := s.incidentSvc.GetConfidenceScore(ctx, incidentID)

	reqBody, err := json.Marshal(map[string]any{
		"incident":        inc,
		"timeline":        tl,
		"hypotheses":      hyps,
		"recommendations": recs,
		"blast_radius":    blast,
		"confidence":      conf,
		"format":          format,
	})
	if err != nil {
		return nil, err
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, s.aiEngineURL+"/api/v1/reports", bytes.NewReader(reqBody))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")

	resp, err := s.client.Do(req)
	if err != nil {
		// Fallback to local markdown summary if AI engine is unreachable during early startup
		fallback := fmt.Sprintf("# Incident Report: INC-%d - %s\n\nSeverity: %s\nStatus: %s\n", inc.IncidentNumber, inc.Title, inc.Severity, inc.Status)
		return s.reportRepo.CreateReport(ctx, &models.Report{
			IncidentID: incidentID,
			ReportType: "full",
			Format:     "markdown",
			Content:    fallback,
		})
	}
	defer resp.Body.Close()

	if resp.StatusCode >= 400 {
		return nil, fmt.Errorf("ai-engine report endpoint returned %d", resp.StatusCode)
	}

	var parsed aiReportResponse
	if err := json.NewDecoder(resp.Body).Decode(&parsed); err != nil {
		return nil, err
	}

	content := parsed.Content
	if format == "pdf" && parsed.ContentBase64 != "" {
		// Validate base64 before storing
		if _, err := base64.StdEncoding.DecodeString(parsed.ContentBase64); err == nil {
			content = parsed.ContentBase64
		}
	}

	return s.reportRepo.CreateReport(ctx, &models.Report{
		IncidentID: incidentID,
		ReportType: "full",
		Format:     format,
		Content:    content,
	})
}
