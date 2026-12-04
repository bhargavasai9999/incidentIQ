package handlers

import (
	"encoding/json"
	"net/http"

	"github.com/incidentiq/api/internal/models"
)

// NewListServicesHandler handles GET /api/v1/services.
func NewListServicesHandler(deps *Deps) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		svcs, err := deps.ServiceRepo.ListServices(r.Context())
		if err != nil {
			respondError(w, http.StatusInternalServerError, "db_error", err.Error())
			return
		}
		respondJSON(w, http.StatusOK, svcs)
	}
}

// NewGetServiceHandler handles GET /api/v1/services/{id}.
func NewGetServiceHandler(deps *Deps) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id, err := parseUUIDParam(r, "id")
		if err != nil {
			// Also support lookup by service name for convenience
			svc, nameErr := deps.ServiceRepo.GetServiceByName(r.Context(), r.PathValue("id"))
			if nameErr != nil {
				handleRepoError(w, nameErr, "service not found")
				return
			}
			respondJSON(w, http.StatusOK, svc)
			return
		}
		svc, err := deps.ServiceRepo.GetService(r.Context(), id)
		if err != nil {
			handleRepoError(w, err, "service not found")
			return
		}
		respondJSON(w, http.StatusOK, svc)
	}
}

// NewUpsertServiceHandler handles POST /api/v1/services for discovery workers.
func NewUpsertServiceHandler(deps *Deps) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req models.UpsertServiceRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			respondError(w, http.StatusBadRequest, "invalid_json", err.Error())
			return
		}
		if req.Name == "" {
			respondError(w, http.StatusBadRequest, "validation_error", "service name is required")
			return
		}
		svc, err := deps.ServiceRepo.UpsertService(r.Context(), &req)
		if err != nil {
			respondError(w, http.StatusInternalServerError, "db_error", err.Error())
			return
		}
		respondJSON(w, http.StatusOK, svc)
	}
}
