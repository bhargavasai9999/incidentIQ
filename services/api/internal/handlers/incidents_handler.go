package handlers

import (
	"encoding/base64"
	"encoding/json"
	"net/http"
	"strconv"

	"github.com/incidentiq/api/internal/models"
)

// NewListIncidentsHandler handles GET /api/v1/incidents.
func NewListIncidentsHandler(deps *Deps) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		status := q.Get("status")
		severity := q.Get("severity")
		limit, _ := strconv.Atoi(q.Get("limit"))
		offset, _ := strconv.Atoi(q.Get("offset"))

		list, err := deps.IncidentRepo.ListIncidents(r.Context(), status, severity, limit, offset)
		if err != nil {
			respondError(w, http.StatusInternalServerError, "db_error", err.Error())
			return
		}
		respondJSON(w, http.StatusOK, list)
	}
}

// NewCreateIncidentHandler handles POST /api/v1/incidents.
func NewCreateIncidentHandler(deps *Deps) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req models.CreateIncidentRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			respondError(w, http.StatusBadRequest, "invalid_json", err.Error())
			return
		}
		if req.Title == "" {
			respondError(w, http.StatusBadRequest, "validation_error", "title is required")
			return
		}

		var inc *models.Incident
		var err error
		if deps.IncidentSvc != nil {
			inc, err = deps.IncidentSvc.CreateIncident(r.Context(), &req)
		} else {
			inc, err = deps.IncidentRepo.CreateIncident(r.Context(), &req)
		}
		if err != nil {
			respondError(w, http.StatusInternalServerError, "db_error", err.Error())
			return
		}
		respondJSON(w, http.StatusCreated, inc)
	}
}

// NewGetIncidentHandler handles GET /api/v1/incidents/{id}.
func NewGetIncidentHandler(deps *Deps) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id, err := parseUUIDParam(r, "id")
		if err != nil {
			respondError(w, http.StatusBadRequest, "invalid_id", "invalid incident UUID")
			return
		}
		inc, err := deps.IncidentRepo.GetIncident(r.Context(), id)
		if err != nil {
			handleRepoError(w, err, "incident not found")
			return
		}
		respondJSON(w, http.StatusOK, inc)
	}
}

// NewUpdateIncidentStatusHandler handles PATCH /api/v1/incidents/{id}.
func NewUpdateIncidentStatusHandler(deps *Deps) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id, err := parseUUIDParam(r, "id")
		if err != nil {
			respondError(w, http.StatusBadRequest, "invalid_id", "invalid incident UUID")
			return
		}
		var req models.UpdateIncidentStatusRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			respondError(w, http.StatusBadRequest, "invalid_json", err.Error())
			return
		}
		if err := deps.IncidentSvc.UpdateStatus(r.Context(), id, req.Status); err != nil {
			handleRepoError(w, err, "incident not found")
			return
		}
		respondJSON(w, http.StatusOK, map[string]string{"status": req.Status})
	}
}

// NewAddIncidentEventHandler handles POST /api/v1/incidents/{id}/events.
func NewAddIncidentEventHandler(deps *Deps) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id, err := parseUUIDParam(r, "id")
		if err != nil {
			respondError(w, http.StatusBadRequest, "invalid_id", "invalid incident UUID")
			return
		}
		var req models.CreateIncidentEventRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			respondError(w, http.StatusBadRequest, "invalid_json", err.Error())
			return
		}
		if req.Source == "" || req.EventType == "" {
			respondError(w, http.StatusBadRequest, "validation_error", "source and event_type are required")
			return
		}
		ev, err := deps.IncidentSvc.AddEvent(r.Context(), id, &req)
		if err != nil {
			respondError(w, http.StatusInternalServerError, "db_error", err.Error())
			return
		}
		respondJSON(w, http.StatusCreated, ev)
	}
}

// NewGetIncidentEventsHandler handles GET /api/v1/incidents/{id}/events.
func NewGetIncidentEventsHandler(deps *Deps) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id, err := parseUUIDParam(r, "id")
		if err != nil {
			respondError(w, http.StatusBadRequest, "invalid_id", "invalid incident UUID")
			return
		}
		events, err := deps.IncidentRepo.GetEvents(r.Context(), id)
		if err != nil {
			respondError(w, http.StatusInternalServerError, "db_error", err.Error())
			return
		}
		respondJSON(w, http.StatusOK, events)
	}
}

// NewGetTimelineHandler handles GET /api/v1/incidents/{id}/timeline.
func NewGetTimelineHandler(deps *Deps) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id, err := parseUUIDParam(r, "id")
		if err != nil {
			respondError(w, http.StatusBadRequest, "invalid_id", "invalid incident UUID")
			return
		}
		tl, err := deps.TimelineRepo.GetTimeline(r.Context(), id)
		if err != nil {
			respondError(w, http.StatusInternalServerError, "db_error", err.Error())
			return
		}
		respondJSON(w, http.StatusOK, tl)
	}
}

// NewCreateTimelineEventHandler handles POST /api/v1/incidents/{id}/timeline.
func NewCreateTimelineEventHandler(deps *Deps) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id, err := parseUUIDParam(r, "id")
		if err != nil {
			respondError(w, http.StatusBadRequest, "invalid_id", "invalid incident UUID")
			return
		}
		var req models.CreateTimelineEventRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			respondError(w, http.StatusBadRequest, "invalid_json", err.Error())
			return
		}
		ev, err := deps.TimelineRepo.CreateEvent(r.Context(), &models.TimelineEvent{
			IncidentID:   id,
			Timestamp:    req.Timestamp,
			Description:  req.Description,
			Source:       req.Source,
			EventType:    req.EventType,
			Significance: req.Significance,
			Metadata:     req.Metadata,
		})
		if err != nil {
			respondError(w, http.StatusInternalServerError, "db_error", err.Error())
			return
		}
		respondJSON(w, http.StatusCreated, ev)
	}
}

// NewGetHypothesesHandler handles GET /api/v1/incidents/{id}/hypotheses.
func NewGetHypothesesHandler(deps *Deps) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id, err := parseUUIDParam(r, "id")
		if err != nil {
			respondError(w, http.StatusBadRequest, "invalid_id", "invalid incident UUID")
			return
		}
		hyps, err := deps.HypothesisRepo.GetHypotheses(r.Context(), id)
		if err != nil {
			respondError(w, http.StatusInternalServerError, "db_error", err.Error())
			return
		}
		respondJSON(w, http.StatusOK, hyps)
	}
}

// NewGetConfidenceHandler handles GET /api/v1/incidents/{id}/confidence.
func NewGetConfidenceHandler(deps *Deps) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id, err := parseUUIDParam(r, "id")
		if err != nil {
			respondError(w, http.StatusBadRequest, "invalid_id", "invalid incident UUID")
			return
		}
		score, err := deps.IncidentSvc.GetConfidenceScore(r.Context(), id)
		if err != nil {
			handleRepoError(w, err, "incident not found")
			return
		}
		respondJSON(w, http.StatusOK, score)
	}
}

// NewGetBlastRadiusHandler handles GET /api/v1/incidents/{id}/blast-radius.
func NewGetBlastRadiusHandler(deps *Deps) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id, err := parseUUIDParam(r, "id")
		if err != nil {
			respondError(w, http.StatusBadRequest, "invalid_id", "invalid incident UUID")
			return
		}
		res, err := deps.IncidentSvc.GetBlastRadius(r.Context(), id)
		if err != nil {
			handleRepoError(w, err, "incident not found")
			return
		}
		respondJSON(w, http.StatusOK, res)
	}
}

// NewGetRecommendationsHandler handles GET /api/v1/incidents/{id}/recommendations.
func NewGetRecommendationsHandler(deps *Deps) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id, err := parseUUIDParam(r, "id")
		if err != nil {
			respondError(w, http.StatusBadRequest, "invalid_id", "invalid incident UUID")
			return
		}
		recs, err := deps.RecommendRepo.GetRecommendations(r.Context(), id)
		if err != nil {
			respondError(w, http.StatusInternalServerError, "db_error", err.Error())
			return
		}
		respondJSON(w, http.StatusOK, recs)
	}
}

// NewTriggerInvestigationHandler handles POST /api/v1/incidents/{id}/investigate.
func NewTriggerInvestigationHandler(deps *Deps) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id, err := parseUUIDParam(r, "id")
		if err != nil {
			respondError(w, http.StatusBadRequest, "invalid_id", "invalid incident UUID")
			return
		}
		if _, err := deps.TimelineSvc.Reconstruct(r.Context(), id); err != nil {
			respondError(w, http.StatusInternalServerError, "timeline_error", err.Error())
			return
		}
		invCtx, err := deps.InvestigationSvc.CollectEvidence(r.Context(), id)
		if err != nil {
			handleRepoError(w, err, "incident not found")
			return
		}
		if err := deps.InvestigationSvc.TriggerAIAnalysis(r.Context(), id, invCtx); err != nil {
			respondError(w, http.StatusBadGateway, "ai_engine_error", err.Error())
			return
		}
		respondJSON(w, http.StatusOK, map[string]string{"status": "investigation_complete"})
	}
}

// NewGetReportHandler handles GET /api/v1/incidents/{id}/report?format=markdown|html|pdf.
func NewGetReportHandler(deps *Deps) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id, err := parseUUIDParam(r, "id")
		if err != nil {
			respondError(w, http.StatusBadRequest, "invalid_id", "invalid incident UUID")
			return
		}
		format := r.URL.Query().Get("format")
		if format == "" {
			format = "markdown"
		}
		rep, err := deps.ReportSvc.GetOrGenerateReport(r.Context(), id, format)
		if err != nil {
			handleRepoError(w, err, "incident not found")
			return
		}

		if format == "pdf" && r.URL.Query().Get("download") == "true" {
			pdfBytes, decErr := base64.StdEncoding.DecodeString(rep.Content)
			if decErr == nil {
				w.Header().Set("Content-Type", "application/pdf")
				w.Header().Set("Content-Disposition", "attachment; filename=incident-report.pdf")
				w.WriteHeader(http.StatusOK)
				_, _ = w.Write(pdfBytes)
				return
			}
		}
		respondJSON(w, http.StatusOK, rep)
	}
}
