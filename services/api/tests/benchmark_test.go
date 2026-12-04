package tests

import (
	"encoding/json"
	"fmt"
	"testing"

	"github.com/google/uuid"
	"github.com/incidentiq/api/internal/graph"
	"github.com/incidentiq/api/internal/incidents"
	"github.com/incidentiq/api/internal/models"
)

func buildChainGraph(n int) (*graph.DependencyGraph, uuid.UUID) {
	svcs := make([]*models.Service, n)
	deps := make([]*models.ServiceDependency, 0, n-1)
	for i := 0; i < n; i++ {
		svcs[i] = &models.Service{ID: uuid.New(), Name: fmt.Sprintf("svc-%d", i)}
		if i > 0 {
			deps = append(deps, &models.ServiceDependency{
				SourceServiceID: svcs[i-1].ID,
				TargetServiceID: svcs[i].ID,
			})
		}
	}
	g := graph.New()
	g.Build(svcs, deps)
	return g, svcs[n-1].ID
}

func BenchmarkDependencyGraph_Build_100Nodes(b *testing.B) {
	svcs := make([]*models.Service, 100)
	deps := make([]*models.ServiceDependency, 0, 99)
	for i := 0; i < 100; i++ {
		svcs[i] = &models.Service{ID: uuid.New(), Name: fmt.Sprintf("svc-%d", i)}
		if i > 0 {
			deps = append(deps, &models.ServiceDependency{
				SourceServiceID: svcs[i-1].ID,
				TargetServiceID: svcs[i].ID,
			})
		}
	}
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		g := graph.New()
		g.Build(svcs, deps)
	}
}

func BenchmarkDependencyGraph_BlastRadius_100Nodes(b *testing.B) {
	g, leafID := buildChainGraph(100)
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_ = g.GetUpstreamImpact(leafID)
	}
}

func BenchmarkComputeConfidenceFromEvents_50Events(b *testing.B) {
	sources := []string{"traces", "metrics", "deployments", "knowledge_base", "historical"}
	events := make([]*models.IncidentEvent, 50)
	for i := 0; i < 50; i++ {
		events[i] = &models.IncidentEvent{
			Source:    sources[i%len(sources)],
			EventType: "signal",
			Payload:   json.RawMessage(`{"latency":420}`),
		}
	}
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_ = incidents.ComputeConfidenceFromEvents(events)
	}
}
