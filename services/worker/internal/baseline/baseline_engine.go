package baseline

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"math"
	"net/http"
	"net/url"
	"strconv"
	"time"

	"github.com/incidentiq/worker/internal/models"
	"go.uber.org/zap"
)

// BaselineEngine periodically queries Prometheus to compute rolling P50/P95/P99 baselines per service.
type BaselineEngine struct {
	promURL  string
	apiURL   string
	interval time.Duration
	logger   *zap.Logger
	client   *http.Client
}

// NewBaselineEngine creates a BaselineEngine.
func NewBaselineEngine(promURL, apiURL string, interval time.Duration, logger *zap.Logger) *BaselineEngine {
	return &BaselineEngine{
		promURL:  promURL,
		apiURL:   apiURL,
		interval: interval,
		logger:   logger,
		client:   &http.Client{Timeout: 15 * time.Second},
	}
}

// Run starts the baseline computation loop.
func (be *BaselineEngine) Run(ctx context.Context) {
	ticker := time.NewTicker(be.interval)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			if err := be.Compute(ctx); err != nil {
				be.logger.Warn("baseline computation failed", zap.Error(err))
			}
		}
	}
}

type promQueryResponse struct {
	Status string `json:"status"`
	Data   struct {
		Result []struct {
			Metric map[string]string `json:"metric"`
			Value  []any             `json:"value"`
		} `json:"result"`
	} `json:"data"`
}

// Compute fetches latency percentiles from Prometheus and stores them via the API.
func (be *BaselineEngine) Compute(ctx context.Context) error {
	p50Map, err := be.queryByService(ctx, `histogram_quantile(0.50, sum(rate(http_request_duration_seconds_bucket[1h])) by (le, job))`)
	if err != nil {
		return err
	}
	p95Map, err := be.queryByService(ctx, `histogram_quantile(0.95, sum(rate(http_request_duration_seconds_bucket[1h])) by (le, job))`)
	if err != nil {
		return err
	}
	p99Map, err := be.queryByService(ctx, `histogram_quantile(0.99, sum(rate(http_request_duration_seconds_bucket[1h])) by (le, job))`)
	if err != nil {
		return err
	}

	for svc, p95 := range p95Map {
		if math.IsNaN(p95) || math.IsInf(p95, 0) {
			continue
		}
		data := models.BaselineData{
			ServiceName: svc,
			MetricName:  "latency_ms",
			P50:         p50Map[svc] * 1000.0,
			P95:         p95 * 1000.0,
			P99:         p99Map[svc] * 1000.0,
			Mean:        p50Map[svc] * 1000.0,
			WindowHours: 24,
		}
		be.storeBaseline(ctx, data)
	}
	return nil
}

func (be *BaselineEngine) queryByService(ctx context.Context, promQL string) (map[string]float64, error) {
	endpoint := fmt.Sprintf("%s/api/v1/query?query=%s", be.promURL, url.QueryEscape(promQL))
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return nil, err
	}
	resp, err := be.client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	var parsed promQueryResponse
	if err := json.NewDecoder(resp.Body).Decode(&parsed); err != nil {
		return nil, err
	}

	out := make(map[string]float64)
	for _, r := range parsed.Data.Result {
		svc := r.Metric["service"]
		if svc == "" {
			svc = r.Metric["job"]
		}
		if svc == "" || len(r.Value) < 2 {
			continue
		}
		if valStr, ok := r.Value[1].(string); ok {
			if f, err := strconv.ParseFloat(valStr, 64); err == nil && !math.IsNaN(f) {
				out[svc] = f
			}
		}
	}
	return out, nil
}

func (be *BaselineEngine) storeBaseline(ctx context.Context, data models.BaselineData) {
	body, _ := json.Marshal(data)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, be.apiURL+"/api/v1/baselines", bytes.NewReader(body))
	if err != nil {
		return
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := be.client.Do(req)
	if err == nil {
		resp.Body.Close()
	}
}
