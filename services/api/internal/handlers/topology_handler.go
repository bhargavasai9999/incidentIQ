package handlers

import (
	"encoding/json"
	"net/http"

	"github.com/incidentiq/api/internal/models"
)

// NewGetTopologyHandler handles GET /api/v1/topology.
func NewGetTopologyHandler(deps *Deps) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		graph, err := deps.TopologySvc.GetTopology(r.Context())
		if err != nil {
			respondError(w, http.StatusInternalServerError, "topology_error", err.Error())
			return
		}
		respondJSON(w, http.StatusOK, graph)
	}
}

// NewUpsertDependencyHandler handles POST /api/v1/topology for recording observed service edges.
func NewUpsertDependencyHandler(deps *Deps) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req models.UpsertDependencyRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			respondError(w, http.StatusBadRequest, "invalid_json", err.Error())
			return
		}
		if req.SourceService == "" || req.TargetService == "" {
			respondError(w, http.StatusBadRequest, "validation_error", "source_service and target_service are required")
			return
		}
		dep, err := deps.TopologySvc.RecordDependency(r.Context(), &req)
		if err != nil {
			respondError(w, http.StatusInternalServerError, "topology_error", err.Error())
			return
		}
		respondJSON(w, http.StatusOK, dep)
	}
}

// NewUpsertBaselineHandler handles POST /api/v1/baselines for storing computed rolling baselines.
func NewUpsertBaselineHandler(deps *Deps) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req models.UpsertBaselineRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			respondError(w, http.StatusBadRequest, "invalid_json", err.Error())
			return
		}
		if req.ServiceName == "" || req.MetricName == "" {
			respondError(w, http.StatusBadRequest, "validation_error", "service_name and metric_name are required")
			return
		}
		svc, err := deps.ServiceRepo.UpsertService(r.Context(), &models.UpsertServiceRequest{Name: req.ServiceName})
		if err != nil {
			respondError(w, http.StatusInternalServerError, "db_error", err.Error())
			return
		}
		baseline, err := deps.DependencyRepo.UpsertBaseline(r.Context(), svc.ID, &req)
		if err != nil {
			respondError(w, http.StatusInternalServerError, "db_error", err.Error())
			return
		}
		respondJSON(w, http.StatusOK, baseline)
	}
}

// NewGetBaselineHandler handles GET /api/v1/baselines/{service}/{metric}.
func NewGetBaselineHandler(deps *Deps) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		svcName := r.PathValue("service")
		metricName := r.PathValue("metric")
		svc, err := deps.ServiceRepo.GetServiceByName(r.Context(), svcName)
		if err != nil {
			handleRepoError(w, err, "service not found")
			return
		}
		baseline, err := deps.DependencyRepo.GetBaseline(r.Context(), svc.ID, metricName)
		if err != nil {
			handleRepoError(w, err, "baseline not found")
			return
		}
		respondJSON(w, http.StatusOK, baseline)
	}
}
