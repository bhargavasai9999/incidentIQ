package discovery

import (
	"context"
	"time"

	"github.com/incidentiq/worker/internal/httpx"
	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promauto"
	"go.uber.org/zap"
)

var servicesDiscoveredTotal = promauto.NewCounter(prometheus.CounterOpts{
	Namespace: "incidentiq",
	Subsystem: "worker",
	Name:      "services_discovered_total",
	Help:      "Total number of service discovery upserts performed.",
})

// ServiceDiscovery periodically polls Jaeger for trace-emitting services and registers them via the API.
type ServiceDiscovery struct {
	apiURL    string
	jaegerURL string
	interval  time.Duration
	logger    *zap.Logger
	client    *httpx.Client
}

// NewServiceDiscovery constructs a ServiceDiscovery engine.
func NewServiceDiscovery(apiURL, jaegerURL string, interval time.Duration, logger *zap.Logger) *ServiceDiscovery {
	return &ServiceDiscovery{
		apiURL:    apiURL,
		jaegerURL: jaegerURL,
		interval:  interval,
		logger:    logger,
		client:    httpx.New(10 * time.Second),
	}
}

// Run executes discovery immediately and on every tick until ctx is cancelled.
func (sd *ServiceDiscovery) Run(ctx context.Context) {
	if err := sd.Discover(ctx); err != nil {
		sd.logger.Debug("initial service discovery skipped", zap.Error(err))
	}
	ticker := time.NewTicker(sd.interval)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			if err := sd.Discover(ctx); err != nil {
				sd.logger.Warn("service discovery cycle failed", zap.Error(err))
			}
		}
	}
}

type jaegerServicesResp struct {
	Data []string `json:"data"`
}

// Discover fetches services from Jaeger and upserts each into the IncidentIQ API.
func (sd *ServiceDiscovery) Discover(ctx context.Context) error {
	var parsed jaegerServicesResp
	if err := sd.client.GetJSON(ctx, sd.jaegerURL+"/api/services", &parsed); err != nil {
		return err
	}

	for _, name := range parsed.Data {
		if name == "" || name == "jaeger-all-in-one" || name == "jaeger-query" {
			continue
		}
		err := sd.client.PostJSON(ctx, sd.apiURL+"/api/v1/services", map[string]any{
			"name":         name,
			"display_name": name,
			"metadata":     map[string]string{"source": "jaeger"},
		}, nil)
		if err != nil {
			sd.logger.Warn("failed to upsert service", zap.String("service", name), zap.Error(err))
			continue
		}
		servicesDiscoveredTotal.Inc()
	}
	return nil
}
