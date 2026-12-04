package evidence

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"time"

	"github.com/incidentiq/worker/internal/models"
	"go.uber.org/zap"
)

// EvidenceCollector gathers trace, metric, and deployment evidence for an active incident.
type EvidenceCollector struct {
	apiURL    string
	jaegerURL string
	promURL   string
	logger    *zap.Logger
	client    *http.Client
}

// NewEvidenceCollector constructs an EvidenceCollector.
func NewEvidenceCollector(apiURL, jaegerURL, promURL string, logger *zap.Logger) *EvidenceCollector {
	return &EvidenceCollector{
		apiURL:    apiURL,
		jaegerURL: jaegerURL,
		promURL:   promURL,
		logger:    logger,
		client:    &http.Client{Timeout: 15 * time.Second},
	}
}

// CollectAll fetches trace and metric evidence for affected services and persists them as incident events.
func (ec *EvidenceCollector) CollectAll(ctx context.Context, incident *models.IncidentSummary) error {
	for _, svc := range incident.AffectedServices {
		traces, err := ec.CollectTraceEvidence(ctx, svc, incident.StartedAt)
		if err == nil {
			for _, tr := range traces {
				if tr.HasError || tr.DurationMs > 500 {
					ec.appendEvent(ctx, incident.ID, "traces", "anomalous_trace", tr.Timestamp, "high", map[string]any{
						"service":     tr.ServiceName,
						"trace_id":    tr.TraceID,
						"operation":   tr.Operation,
						"duration_ms": tr.DurationMs,
						"has_error":   tr.HasError,
						"message":     fmt.Sprintf("Trace %s on %s took %.1fms (error=%v)", tr.TraceID, tr.ServiceName, tr.DurationMs, tr.HasError),
					})
				}
			}
		}

		metrics, err := ec.CollectMetricEvidence(ctx, svc)
		if err == nil {
			for _, m := range metrics {
				ec.appendEvent(ctx, incident.ID, "metrics", m.MetricName, m.Timestamp, "medium", map[string]any{
					"service": m.ServiceName,
					"metric":  m.MetricName,
					"value":   m.Value,
					"message": fmt.Sprintf("Metric %s for %s recorded value %.4f", m.MetricName, m.ServiceName, m.Value),
				})
			}
		}
	}
	return nil
}

type jaegerTraceList struct {
	Data []struct {
		TraceID string `json:"traceID"`
		Spans   []struct {
			OperationName string `json:"operationName"`
			StartTime     int64  `json:"startTime"`
			Duration      int64  `json:"duration"`
			Tags          []struct {
				Key   string `json:"key"`
				Value any    `json:"value"`
			} `json:"tags"`
		} `json:"spans"`
	} `json:"data"`
}

// CollectTraceEvidence queries Jaeger for recent traces of serviceName around the incident window.
func (ec *EvidenceCollector) CollectTraceEvidence(ctx context.Context, serviceName string, startTime time.Time) ([]models.TraceEvidence, error) {
	endpoint := fmt.Sprintf("%s/api/traces?service=%s&limit=25&lookback=1h", ec.jaegerURL, url.QueryEscape(serviceName))
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return nil, err
	}
	resp, err := ec.client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	var parsed jaegerTraceList
	if err := json.NewDecoder(resp.Body).Decode(&parsed); err != nil {
		return nil, err
	}

	out := make([]models.TraceEvidence, 0, len(parsed.Data))
	for _, tr := range parsed.Data {
		if len(tr.Spans) == 0 {
			continue
		}
		root := tr.Spans[0]
		hasErr := false
		for _, sp := range tr.Spans {
			for _, t := range sp.Tags {
				if t.Key == "error" && t.Value == true {
					hasErr = true
					break
				}
			}
		}
		ts := startTime
		if root.StartTime > 0 {
			ts = time.UnixMicro(root.StartTime).UTC()
		}
		out = append(out, models.TraceEvidence{
			TraceID:     tr.TraceID,
			ServiceName: serviceName,
			Operation:   root.OperationName,
			DurationMs:  float64(root.Duration) / 1000.0,
			HasError:    hasErr,
			Timestamp:   ts,
		})
	}
	return out, nil
}

// CollectMetricEvidence queries Prometheus for error rates and latency samples.
func (ec *EvidenceCollector) CollectMetricEvidence(ctx context.Context, serviceName string) ([]models.MetricEvidence, error) {
	queries := map[string]string{
		"http_5xx_rate": fmt.Sprintf(`sum(rate(http_requests_total{job="%s",status=~"5.."}[5m]))`, serviceName),
		"p95_latency_s": fmt.Sprintf(`histogram_quantile(0.95, sum(rate(http_request_duration_seconds_bucket{job="%s"}[5m])) by (le))`, serviceName),
	}
	out := make([]models.MetricEvidence, 0)
	for name, q := range queries {
		endpoint := fmt.Sprintf("%s/api/v1/query?query=%s", ec.promURL, url.QueryEscape(q))
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
		if err != nil {
			continue
		}
		resp, err := ec.client.Do(req)
		if err != nil {
			continue
		}
		var body struct {
			Data struct {
				Result []struct {
					Value []any `json:"value"`
				} `json:"result"`
			} `json:"data"`
		}
		_ = json.NewDecoder(resp.Body).Decode(&body)
		resp.Body.Close()

		if len(body.Data.Result) > 0 && len(body.Data.Result[0].Value) >= 2 {
			var val float64
			if s, ok := body.Data.Result[0].Value[1].(string); ok {
				_, _ = fmt.Sscanf(s, "%f", &val)
			}
			out = append(out, models.MetricEvidence{
				MetricName:  name,
				ServiceName: serviceName,
				Value:       val,
				Timestamp:   time.Now().UTC(),
			})
		}
	}
	return out, nil
}

func (ec *EvidenceCollector) appendEvent(ctx context.Context, incidentID, source, eventType string, ts time.Time, severity string, payload map[string]any) {
	body, _ := json.Marshal(map[string]any{
		"source":     source,
		"event_type": eventType,
		"event_time": ts,
		"severity":   severity,
		"payload":    payload,
	})
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, ec.apiURL+"/api/v1/incidents/"+incidentID+"/events", bytes.NewReader(body))
	if err != nil {
		return
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := ec.client.Do(req)
	if err == nil {
		resp.Body.Close()
	}
}
