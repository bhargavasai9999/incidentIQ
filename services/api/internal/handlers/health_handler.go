package handlers

import (
	"net/http"
	"time"

	"github.com/incidentiq/api/internal/models"
)

// NewHealthHandler returns liveness status for load balancers and Docker healthchecks.
func NewHealthHandler() http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		respondJSON(w, http.StatusOK, models.HealthResponse{
			Status:    "ok",
			Timestamp: time.Now().UTC(),
			Version:   "1.0.0",
		})
	}
}

// NewReadyHandler verifies PostgreSQL and Redis connectivity before marking the pod ready.
func NewReadyHandler(deps *Deps) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		statuses := make(map[string]string)
		healthy := true

		if deps.DB != nil {
			if err := deps.DB.Ping(r.Context()); err != nil {
				statuses["postgres"] = "unhealthy: " + err.Error()
				healthy = false
			} else {
				statuses["postgres"] = "ok"
			}
		}

		if deps.Redis != nil {
			if err := deps.Redis.Ping(r.Context()); err != nil {
				statuses["redis"] = "unhealthy: " + err.Error()
				healthy = false
			} else {
				statuses["redis"] = "ok"
			}
		}

		code := http.StatusOK
		overall := "ready"
		if !healthy {
			code = http.StatusServiceUnavailable
			overall = "degraded"
		}

		respondJSON(w, code, models.HealthResponse{
			Status:    overall,
			Timestamp: time.Now().UTC(),
			Version:   "1.0.0",
			Services:  statuses,
		})
	}
}
