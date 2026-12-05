package topology

import (
	"context"
	"fmt"
	"net/url"
	"time"

	"github.com/incidentiq/worker/internal/httpx"
	"github.com/incidentiq/worker/internal/models"
	"go.uber.org/zap"
)

// TopologyUpdater inspects Jaeger traces to keep the directed service dependency graph up to date.
type TopologyUpdater struct {
	apiURL    string
	jaegerURL string
	interval  time.Duration
	logger    *zap.Logger
	client    *httpx.Client
}

// NewTopologyUpdater constructs a TopologyUpdater.
func NewTopologyUpdater(apiURL, jaegerURL string, interval time.Duration, logger *zap.Logger) *TopologyUpdater {
	return &TopologyUpdater{
		apiURL:    apiURL,
		jaegerURL: jaegerURL,
		interval:  interval,
		logger:    logger,
		client:    httpx.New(15 * time.Second),
	}
}

// Run starts the periodic topology extraction loop.
func (tu *TopologyUpdater) Run(ctx context.Context) {
	ticker := time.NewTicker(tu.interval)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			if err := tu.Update(ctx); err != nil {
				tu.logger.Warn("topology update cycle failed", zap.Error(err))
			}
		}
	}
}

type jaegerTracesResp struct {
	Data []struct {
		Spans []struct {
			SpanID     string `json:"spanID"`
			ProcessID  string `json:"processID"`
			Duration   int64  `json:"duration"`
			References []struct {
				RefType string `json:"refType"`
				SpanID  string `json:"spanID"`
			} `json:"references"`
			Tags []struct {
				Key   string `json:"key"`
				Value any    `json:"value"`
			} `json:"tags"`
		} `json:"spans"`
		Processes map[string]struct {
			ServiceName string `json:"serviceName"`
		} `json:"processes"`
	} `json:"data"`
}

// Update queries Jaeger traces for each registered service and pushes parent->child edges to the API.
func (tu *TopologyUpdater) Update(ctx context.Context) error {
	svcs, err := tu.fetchServices(ctx)
	if err != nil {
		return err
	}
	for _, svc := range svcs {
		endpoint := fmt.Sprintf("%s/api/traces?service=%s&limit=100&lookback=1h", tu.jaegerURL, url.QueryEscape(svc.Name))
		var traces jaegerTracesResp
		if err := tu.client.GetJSON(ctx, endpoint, &traces); err != nil {
			continue
		}

		for _, tr := range traces.Data {
			spanToSvc := make(map[string]string, len(tr.Spans))
			for _, sp := range tr.Spans {
				if p, ok := tr.Processes[sp.ProcessID]; ok {
					spanToSvc[sp.SpanID] = p.ServiceName
				}
			}
			for _, sp := range tr.Spans {
				dst := spanToSvc[sp.SpanID]
				if dst == "" {
					continue
				}
				var errs int64
				for _, t := range sp.Tags {
					if t.Key == "error" && t.Value == true {
						errs = 1
						break
					}
				}
				for _, ref := range sp.References {
					if ref.RefType == "CHILD_OF" {
						src := spanToSvc[ref.SpanID]
						if src != "" && src != dst {
							tu.postDependency(ctx, src, dst, errs, float64(sp.Duration)/1000.0)
						}
					}
				}
			}
		}
	}
	return nil
}

func (tu *TopologyUpdater) fetchServices(ctx context.Context) ([]models.ServiceSummary, error) {
	var svcs []models.ServiceSummary
	if err := tu.client.GetJSON(ctx, tu.apiURL+"/api/v1/services", &svcs); err != nil {
		return nil, err
	}
	return svcs, nil
}

func (tu *TopologyUpdater) postDependency(ctx context.Context, src, dst string, errCount int64, latencyMs float64) {
	_ = tu.client.PostJSON(ctx, tu.apiURL+"/api/v1/topology", map[string]any{
		"source_service": src,
		"target_service": dst,
		"protocol":       "otel",
		"call_count":     1,
		"error_count":    errCount,
		"avg_latency_ms": latencyMs,
	}, nil)
}
