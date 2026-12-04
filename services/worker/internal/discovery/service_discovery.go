package discovery

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"time"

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
	client    *http.Client
}

// NewServiceDiscovery constructs a ServiceDiscovery engine.
func NewServiceDiscovery(apiURL, jaegerURL string, interval time.Duration, logger *zap.Logger) *ServiceDiscovery {
	return &ServiceDiscovery{
		apiURL:    apiURL,
		jaegerURL: jaegerURL,
		interval:  interval,
		logger:    logger,
		client:    &http.Client{Timeout: 10 * time.Second},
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
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, sd.jaegerURL+"/api/services", nil)
	if err != nil {
		return err
	}
	resp, err := sd.client.Do(req)
	if err != nil {
		return fmt.Errorf("fetch jaeger services: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("jaeger returned status %d", resp.StatusCode)
	}

	var parsed jaegerServicesResp
	if err := json.NewDecoder(resp.Body).Decode(&parsed); err != nil {
		return err
	}

	for _, name := range parsed.Data {
		if name == "" || name == "jaeger-all-in-one" || name == "jaeger-query" {
			continue
		}
		payload, _ := json.Marshal(map[string]any{
			"name":         name,
			"display_name": name,
			"metadata":     map[string]string{"source": "jaeger"},
		})
		upReq, err := http.NewRequestWithContext(ctx, http.MethodPost, sd.apiURL+"/api/v1/services", bytes.NewReader(payload))
		if err != nil {
			continue
		}
		upReq.Header.Set("Content-Type", "application/json")
		upResp, err := sd.client.Do(upReq)
		if err != nil {
			sd.logger.Warn("failed to upsert service", zap.String("service", name), zap.Error(err))
			continue
		}
		upResp.Body.Close()
		if upResp.StatusCode < 300 {
			servicesDiscoveredTotal.Inc()
		}
	}
	return nil
}
