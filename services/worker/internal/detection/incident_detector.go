package detection

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"math"
	"net/http"
	"net/url"
	"strconv"
	"sync"
	"time"

	"github.com/incidentiq/worker/internal/models"
	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promauto"
	"github.com/redis/go-redis/v9"
	"go.uber.org/zap"
)

const InvestigateQueueKey = "incidentiq:jobs:investigate"

var incidentsDetectedTotal = promauto.NewCounterVec(
	prometheus.CounterOpts{
		Namespace: "incidentiq",
		Subsystem: "worker",
		Name:      "incidents_detected_total",
		Help:      "Total incidents auto-created by rule.",
	},
	[]string{"rule"},
)

// IncidentDetector evaluates latency, error rate, resource saturation, and dependency rules.
type IncidentDetector struct {
	promURL            string
	apiURL             string
	interval           time.Duration
	errorRateThreshold float64
	latencyMultiplier  float64
	resourceThreshold  float64
	redisClient        *redis.Client
	logger             *zap.Logger
	client             *http.Client

	mu            sync.RWMutex
	openIncidents map[string]string // key: service:rule -> incidentID
}

// NewIncidentDetector creates an IncidentDetector with configured thresholds.
func NewIncidentDetector(
	promURL, apiURL string,
	interval time.Duration,
	errorRateThreshold, latencyMultiplier, resourceThreshold float64,
	redisClient *redis.Client,
	logger *zap.Logger,
) *IncidentDetector {
	return &IncidentDetector{
		promURL:            promURL,
		apiURL:             apiURL,
		interval:           interval,
		errorRateThreshold: errorRateThreshold,
		latencyMultiplier:  latencyMultiplier,
		resourceThreshold:  resourceThreshold,
		redisClient:        redisClient,
		logger:             logger,
		client:             &http.Client{Timeout: 10 * time.Second},
		openIncidents:      make(map[string]string),
	}
}

// Run starts the periodic anomaly detection loop.
func (d *IncidentDetector) Run(ctx context.Context) {
	ticker := time.NewTicker(d.interval)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			if err := d.Detect(ctx); err != nil {
				d.logger.Warn("incident detection cycle failed", zap.Error(err))
			}
		}
	}
}

// EvaluateLatencyRule is pure rule evaluation logic used by both runtime detection and unit tests.
func EvaluateLatencyRule(serviceName string, currentP95Ms, baselineP95Ms, multiplier float64) models.DetectionResult {
	threshold := baselineP95Ms * multiplier
	triggered := baselineP95Ms > 0 && currentP95Ms > threshold
	return models.DetectionResult{
		ServiceName:   serviceName,
		RuleTriggered: "latency_anomaly",
		Severity:      "high",
		CurrentValue:  currentP95Ms,
		Threshold:     threshold,
		Triggered:     triggered,
		Message:       fmt.Sprintf("P95 latency %.1fms exceeds %.1fx baseline (%.1fms)", currentP95Ms, multiplier, threshold),
	}
}

// EvaluateErrorSpikeRule checks whether 5xx error ratio exceeds threshold.
func EvaluateErrorSpikeRule(serviceName string, errorRatio, threshold float64) models.DetectionResult {
	return models.DetectionResult{
		ServiceName:   serviceName,
		RuleTriggered: "error_spike",
		Severity:      "critical",
		CurrentValue:  errorRatio,
		Threshold:     threshold,
		Triggered:     errorRatio > threshold,
		Message:       fmt.Sprintf("5xx error rate %.2f%% exceeds threshold %.2f%%", errorRatio*100, threshold*100),
	}
}

// EvaluateResourceRule checks whether CPU or memory utilization exceeds threshold.
func EvaluateResourceRule(serviceName, resource string, utilization, threshold float64) models.DetectionResult {
	return models.DetectionResult{
		ServiceName:   serviceName,
		RuleTriggered: "resource_saturation_" + resource,
		Severity:      "high",
		CurrentValue:  utilization,
		Threshold:     threshold,
		Triggered:     utilization > threshold,
		Message:       fmt.Sprintf("%s utilization %.1f%% exceeds %.1f%%", resource, utilization*100, threshold*100),
	}
}

// EvaluateDependencyFailureRule flags downstream unavailability.
func EvaluateDependencyFailureRule(serviceName string, downstreamErrorRate float64) models.DetectionResult {
	return models.DetectionResult{
		ServiceName:   serviceName,
		RuleTriggered: "dependency_failure",
		Severity:      "critical",
		CurrentValue:  downstreamErrorRate,
		Threshold:     0.50,
		Triggered:     downstreamErrorRate > 0.50,
		Message:       fmt.Sprintf("Downstream dependency error rate %.1f%% (>50%%)", downstreamErrorRate*100),
	}
}

// Detect evaluates all detection rules across discovered services.
func (d *IncidentDetector) Detect(ctx context.Context) error {
	svcs, err := d.listServices(ctx)
	if err != nil {
		return err
	}

	d.refreshOpenIncidents(ctx)

	for _, svc := range svcs {
		// Rule 1: Latency Anomaly
		if currentP95, err := d.queryServiceScalar(ctx, fmt.Sprintf(`histogram_quantile(0.95, sum(rate(http_request_duration_seconds_bucket{job="%s"}[5m])) by (le))`, svc.Name)); err == nil {
			if baselineP95, err := d.fetchBaselineP95(ctx, svc.Name); err == nil {
				res := EvaluateLatencyRule(svc.Name, currentP95*1000.0, baselineP95, d.latencyMultiplier)
				if res.Triggered {
					d.handleTrigger(ctx, res)
				}
			}
		}

		// Rule 2: Error Spike
		if errRate, err := d.queryServiceScalar(ctx, fmt.Sprintf(`sum(rate(http_requests_total{job="%s",status=~"5.."}[5m])) / clamp_min(sum(rate(http_requests_total{job="%s"}[5m])), 0.001)`, svc.Name, svc.Name)); err == nil {
			res := EvaluateErrorSpikeRule(svc.Name, errRate, d.errorRateThreshold)
			if res.Triggered {
				d.handleTrigger(ctx, res)
			}
		}

		// Rule 3: Resource Saturation (CPU & Memory)
		if cpuUtil, err := d.queryServiceScalar(ctx, fmt.Sprintf(`avg(rate(container_cpu_usage_seconds_total{container="%s"}[5m]))`, svc.Name)); err == nil {
			res := EvaluateResourceRule(svc.Name, "cpu", cpuUtil, d.resourceThreshold)
			if res.Triggered {
				d.handleTrigger(ctx, res)
			}
		}
		if memUtil, err := d.queryServiceScalar(ctx, fmt.Sprintf(`avg(container_memory_working_set_bytes{container="%s"} / container_spec_memory_limit_bytes{container="%s"})`, svc.Name, svc.Name)); err == nil {
			res := EvaluateResourceRule(svc.Name, "memory", memUtil, d.resourceThreshold)
			if res.Triggered {
				d.handleTrigger(ctx, res)
			}
		}
	}
	return nil
}

// ShouldCreateIncident returns false if an open incident already exists for the service and rule.
func (d *IncidentDetector) ShouldCreateIncident(serviceName, rule string) bool {
	d.mu.RLock()
	defer d.mu.RUnlock()
	_, exists := d.openIncidents[serviceName+":"+rule]
	return !exists
}

// MarkIncidentOpen records an active incident key to avoid duplicate alerts.
func (d *IncidentDetector) MarkIncidentOpen(serviceName, rule, incidentID string) {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.openIncidents[serviceName+":"+rule] = incidentID
}

func (d *IncidentDetector) handleTrigger(ctx context.Context, res models.DetectionResult) {
	if !d.ShouldCreateIncident(res.ServiceName, res.RuleTriggered) {
		return
	}

	payload, _ := json.Marshal(map[string]any{
		"title":             fmt.Sprintf("%s: %s", res.ServiceName, res.Message),
		"description":       res.Message,
		"severity":          res.Severity,
		"affected_services": []string{res.ServiceName},
	})
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, d.apiURL+"/api/v1/incidents", bytes.NewReader(payload))
	if err != nil {
		return
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := d.client.Do(req)
	if err != nil {
		d.logger.Warn("failed to create auto-detected incident", zap.Error(err))
		return
	}
	defer resp.Body.Close()

	if resp.StatusCode >= 300 {
		return
	}

	var inc models.IncidentSummary
	if err := json.NewDecoder(resp.Body).Decode(&inc); err != nil {
		return
	}

	d.MarkIncidentOpen(res.ServiceName, res.RuleTriggered, inc.ID)
	incidentsDetectedTotal.WithLabelValues(res.RuleTriggered).Inc()

	// Record detection metric as initial evidence event
	evBody, _ := json.Marshal(map[string]any{
		"source":     "metrics",
		"event_type": res.RuleTriggered,
		"severity":   res.Severity,
		"payload": map[string]any{
			"service":       res.ServiceName,
			"message":       res.Message,
			"current_value": res.CurrentValue,
			"threshold":     res.Threshold,
		},
	})
	evReq, _ := http.NewRequestWithContext(ctx, http.MethodPost, d.apiURL+"/api/v1/incidents/"+inc.ID+"/events", bytes.NewReader(evBody))
	if evReq != nil {
		evReq.Header.Set("Content-Type", "application/json")
		if evResp, err := d.client.Do(evReq); err == nil {
			evResp.Body.Close()
		}
	}

	if d.redisClient != nil {
		jobBytes, _ := json.Marshal(models.Job{Type: "investigate", IncidentID: inc.ID})
		_ = d.redisClient.LPush(ctx, InvestigateQueueKey, jobBytes).Err()
	}

	d.logger.Info("auto-created incident",
		zap.String("incident_id", inc.ID),
		zap.String("service", res.ServiceName),
		zap.String("rule", res.RuleTriggered),
	)
}

func (d *IncidentDetector) refreshOpenIncidents(ctx context.Context) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, d.apiURL+"/api/v1/incidents?status=open&limit=100", nil)
	if err != nil {
		return
	}
	resp, err := d.client.Do(req)
	if err != nil {
		return
	}
	defer resp.Body.Close()
	var list []models.IncidentSummary
	if err := json.NewDecoder(resp.Body).Decode(&list); err != nil {
		return
	}

	activeIDs := make(map[string]bool, len(list))
	for _, inc := range list {
		activeIDs[inc.ID] = true
	}

	d.mu.Lock()
	for k, id := range d.openIncidents {
		if !activeIDs[id] {
			delete(d.openIncidents, k)
		}
	}
	d.mu.Unlock()
}

func (d *IncidentDetector) listServices(ctx context.Context) ([]models.ServiceSummary, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, d.apiURL+"/api/v1/services", nil)
	if err != nil {
		return nil, err
	}
	resp, err := d.client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	var svcs []models.ServiceSummary
	if err := json.NewDecoder(resp.Body).Decode(&svcs); err != nil {
		return nil, err
	}
	return svcs, nil
}

func (d *IncidentDetector) fetchBaselineP95(ctx context.Context, serviceName string) (float64, error) {
	endpoint := fmt.Sprintf("%s/api/v1/baselines/%s/latency_ms", d.apiURL, url.PathEscape(serviceName))
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return 0, err
	}
	resp, err := d.client.Do(req)
	if err != nil {
		return 0, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return 0, fmt.Errorf("baseline status %d", resp.StatusCode)
	}
	var b models.BaselineData
	if err := json.NewDecoder(resp.Body).Decode(&b); err != nil {
		return 0, err
	}
	return b.P95, nil
}

type promScalarResponse struct {
	Data struct {
		Result []struct {
			Value []any `json:"value"`
		} `json:"result"`
	} `json:"data"`
}

func (d *IncidentDetector) queryServiceScalar(ctx context.Context, promQL string) (float64, error) {
	endpoint := fmt.Sprintf("%s/api/v1/query?query=%s", d.promURL, url.QueryEscape(promQL))
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return 0, err
	}
	resp, err := d.client.Do(req)
	if err != nil {
		return 0, err
	}
	defer resp.Body.Close()

	var parsed promScalarResponse
	if err := json.NewDecoder(resp.Body).Decode(&parsed); err != nil {
		return 0, err
	}
	if len(parsed.Data.Result) == 0 || len(parsed.Data.Result[0].Value) < 2 {
		return 0, fmt.Errorf("no metric samples")
	}
	valStr, ok := parsed.Data.Result[0].Value[1].(string)
	if !ok {
		return 0, fmt.Errorf("unexpected scalar type")
	}
	v, err := strconv.ParseFloat(valStr, 64)
	if err != nil || math.IsNaN(v) || math.IsInf(v, 0) {
		return 0, fmt.Errorf("invalid float sample")
	}
	return v, nil
}
