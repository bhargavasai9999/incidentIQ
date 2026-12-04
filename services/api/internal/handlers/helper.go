package handlers

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"

	"github.com/google/uuid"
	"github.com/incidentiq/api/internal/incidents"
	"github.com/incidentiq/api/internal/investigations"
	"github.com/incidentiq/api/internal/models"
	"github.com/incidentiq/api/internal/reports"
	"github.com/incidentiq/api/internal/repositories"
	"github.com/incidentiq/api/internal/timeline"
	"github.com/incidentiq/api/internal/topology"
	"go.uber.org/zap"
)

// HealthChecker defines readiness probe behavior for infrastructure dependencies.
type HealthChecker interface {
	Ping(ctx context.Context) error
}

// Deps groups repositories, domain services, and infrastructure handles for HTTP handlers.
type Deps struct {
	Logger           *zap.Logger
	DB               HealthChecker
	Redis            HealthChecker
	ServiceRepo      repositories.ServiceRepository
	IncidentRepo     repositories.IncidentRepository
	TimelineRepo     repositories.TimelineRepository
	HypothesisRepo   repositories.HypothesisRepository
	RecommendRepo    repositories.RecommendationRepository
	ReportRepo       repositories.ReportRepository
	DependencyRepo   repositories.DependencyRepository
	TopologySvc      *topology.TopologyService
	TimelineSvc      *timeline.TimelineService
	IncidentSvc      *incidents.IncidentService
	InvestigationSvc *investigations.InvestigationService
	ReportSvc        *reports.ReportService
	AIEngineURL      string
}

func respondJSON(w http.ResponseWriter, status int, data any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(data)
}

func respondError(w http.ResponseWriter, status int, code, message string) {
	respondJSON(w, status, models.APIError{
		Code:    code,
		Message: message,
	})
}

func handleRepoError(w http.ResponseWriter, err error, notFoundMsg string) {
	if errors.Is(err, repositories.ErrNotFound) {
		respondError(w, http.StatusNotFound, "not_found", notFoundMsg)
		return
	}
	respondError(w, http.StatusInternalServerError, "internal_error", err.Error())
}

func parseUUIDParam(r *http.Request, name string) (uuid.UUID, error) {
	return uuid.Parse(r.PathValue(name))
}
