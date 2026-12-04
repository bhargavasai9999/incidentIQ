package api

import (
	"net/http"
	"time"

	"github.com/incidentiq/api/internal/handlers"
	"github.com/incidentiq/api/internal/middleware"
	"github.com/prometheus/client_golang/prometheus/promhttp"
)

// NewRouter builds the net/http ServeMux with all IncidentIQ REST routes and middleware.
func NewRouter(deps *handlers.Deps, requestTimeout time.Duration) http.Handler {
	if requestTimeout <= 0 {
		requestTimeout = 30 * time.Second
	}

	mux := http.NewServeMux()

	// Health & observability
	mux.Handle("GET /health", handlers.NewHealthHandler())
	mux.Handle("GET /ready", handlers.NewReadyHandler(deps))
	mux.Handle("GET /metrics", promhttp.Handler())

	// Services
	mux.Handle("GET /api/v1/services", handlers.NewListServicesHandler(deps))
	mux.Handle("POST /api/v1/services", handlers.NewUpsertServiceHandler(deps))
	mux.Handle("GET /api/v1/services/{id}", handlers.NewGetServiceHandler(deps))

	// Topology & Baselines
	mux.Handle("GET /api/v1/topology", handlers.NewGetTopologyHandler(deps))
	mux.Handle("POST /api/v1/topology", handlers.NewUpsertDependencyHandler(deps))
	mux.Handle("POST /api/v1/baselines", handlers.NewUpsertBaselineHandler(deps))
	mux.Handle("GET /api/v1/baselines/{service}/{metric}", handlers.NewGetBaselineHandler(deps))

	// Incidents & Investigation endpoints
	mux.Handle("GET /api/v1/incidents", handlers.NewListIncidentsHandler(deps))
	mux.Handle("POST /api/v1/incidents", handlers.NewCreateIncidentHandler(deps))
	mux.Handle("GET /api/v1/incidents/{id}", handlers.NewGetIncidentHandler(deps))
	mux.Handle("PATCH /api/v1/incidents/{id}", handlers.NewUpdateIncidentStatusHandler(deps))
	mux.Handle("GET /api/v1/incidents/{id}/events", handlers.NewGetIncidentEventsHandler(deps))
	mux.Handle("POST /api/v1/incidents/{id}/events", handlers.NewAddIncidentEventHandler(deps))
	mux.Handle("GET /api/v1/incidents/{id}/timeline", handlers.NewGetTimelineHandler(deps))
	mux.Handle("POST /api/v1/incidents/{id}/timeline", handlers.NewCreateTimelineEventHandler(deps))
	mux.Handle("GET /api/v1/incidents/{id}/hypotheses", handlers.NewGetHypothesesHandler(deps))
	mux.Handle("GET /api/v1/incidents/{id}/confidence", handlers.NewGetConfidenceHandler(deps))
	mux.Handle("GET /api/v1/incidents/{id}/blast-radius", handlers.NewGetBlastRadiusHandler(deps))
	mux.Handle("GET /api/v1/incidents/{id}/recommendations", handlers.NewGetRecommendationsHandler(deps))
	mux.Handle("GET /api/v1/incidents/{id}/report", handlers.NewGetReportHandler(deps))
	mux.Handle("POST /api/v1/incidents/{id}/investigate", handlers.NewTriggerInvestigationHandler(deps))

	// AI Evaluations
	mux.Handle("POST /api/v1/evaluations/run", handlers.NewRunEvaluationsHandler(deps))
	mux.Handle("GET /api/v1/evaluations/latest", handlers.NewGetLatestEvaluationsHandler(deps))

	return middleware.Chain(
		mux,
		middleware.RequestID(),
		middleware.Recovery(deps.Logger),
		middleware.CORS(),
		middleware.Tracing(),
		middleware.RequestLogger(deps.Logger),
		middleware.Metrics(),
		middleware.Timeout(requestTimeout),
	)
}
