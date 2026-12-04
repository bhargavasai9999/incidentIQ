package topology

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"time"

	"github.com/incidentiq/api/internal/graph"
	"github.com/incidentiq/api/internal/models"
	"github.com/incidentiq/api/internal/repositories"
	"go.uber.org/zap"
)

// TopologyService manages the directed service dependency graph.
type TopologyService struct {
	svcRepo  repositories.ServiceRepository
	depsRepo repositories.DependencyRepository
	client   *http.Client
	logger   *zap.Logger
}

// NewTopologyService creates a TopologyService.
func NewTopologyService(svcRepo repositories.ServiceRepository, depsRepo repositories.DependencyRepository, logger *zap.Logger) *TopologyService {
	return &TopologyService{
		svcRepo:  svcRepo,
		depsRepo: depsRepo,
		client:   &http.Client{Timeout: 15 * time.Second},
		logger:   logger,
	}
}

// BuildGraph loads all services and edges into an in-memory DependencyGraph.
func (s *TopologyService) BuildGraph(ctx context.Context) (*graph.DependencyGraph, error) {
	svcs, err := s.svcRepo.ListServices(ctx)
	if err != nil {
		return nil, fmt.Errorf("list services: %w", err)
	}
	deps, err := s.depsRepo.GetAll(ctx)
	if err != nil {
		return nil, fmt.Errorf("list dependencies: %w", err)
	}
	g := graph.New()
	g.Build(svcs, deps)
	return g, nil
}

// GetTopology returns the serialized dependency graph DTO for the REST API.
func (s *TopologyService) GetTopology(ctx context.Context) (*models.DependencyGraph, error) {
	g, err := s.BuildGraph(ctx)
	if err != nil {
		return nil, err
	}
	return g.ToModel(), nil
}

// RecordDependency upserts both endpoints and the directed edge between them.
func (s *TopologyService) RecordDependency(ctx context.Context, req *models.UpsertDependencyRequest) (*models.ServiceDependency, error) {
	src, err := s.svcRepo.UpsertService(ctx, &models.UpsertServiceRequest{Name: req.SourceService})
	if err != nil {
		return nil, fmt.Errorf("upsert source service: %w", err)
	}
	dst, err := s.svcRepo.UpsertService(ctx, &models.UpsertServiceRequest{Name: req.TargetService})
	if err != nil {
		return nil, fmt.Errorf("upsert target service: %w", err)
	}
	return s.depsRepo.UpsertDependency(ctx, src.ID, dst.ID, req.Protocol, req.CallCount, req.ErrorCount, req.AvgLatencyMs)
}

type jaegerTracesResponse struct {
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
				Key   string      `json:"key"`
				Value interface{} `json:"value"`
			} `json:"tags"`
		} `json:"spans"`
		Processes map[string]struct {
			ServiceName string `json:"serviceName"`
		} `json:"processes"`
	} `json:"data"`
}

// BuildFromJaeger inspects Jaeger traces and extracts parent-child service dependency edges.
func (s *TopologyService) BuildFromJaeger(ctx context.Context, jaegerURL string) error {
	svcs, err := s.svcRepo.ListServices(ctx)
	if err != nil {
		return err
	}
	for _, svc := range svcs {
		endpoint := fmt.Sprintf("%s/api/traces?service=%s&limit=100&lookback=1h", jaegerURL, url.QueryEscape(svc.Name))
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
		if err != nil {
			continue
		}
		resp, err := s.client.Do(req)
		if err != nil {
			continue
		}
		var traces jaegerTracesResponse
		decodeErr := json.NewDecoder(resp.Body).Decode(&traces)
		resp.Body.Close()
		if decodeErr != nil {
			continue
		}

		for _, trace := range traces.Data {
			spanService := make(map[string]string, len(trace.Spans))
			for _, sp := range trace.Spans {
				if proc, ok := trace.Processes[sp.ProcessID]; ok {
					spanService[sp.SpanID] = proc.ServiceName
				}
			}
			for _, sp := range trace.Spans {
				targetSvc := spanService[sp.SpanID]
				if targetSvc == "" {
					continue
				}
				var hasErr int64
				for _, t := range sp.Tags {
					if t.Key == "error" && t.Value == true {
						hasErr = 1
						break
					}
				}
				for _, ref := range sp.References {
					if ref.RefType == "CHILD_OF" {
						sourceSvc := spanService[ref.SpanID]
						if sourceSvc != "" && sourceSvc != targetSvc {
							_, _ = s.RecordDependency(ctx, &models.UpsertDependencyRequest{
								SourceService: sourceSvc,
								TargetService: targetSvc,
								Protocol:      "otel",
								CallCount:     1,
								ErrorCount:    hasErr,
								AvgLatencyMs:  float64(sp.Duration) / 1000.0,
							})
						}
					}
				}
			}
		}
	}
	return nil
}
