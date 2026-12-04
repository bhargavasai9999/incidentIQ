package tests

import (
	"testing"

	"github.com/google/uuid"
	"github.com/incidentiq/api/internal/graph"
	"github.com/incidentiq/api/internal/models"
)

func makeServices(names ...string) ([]*models.Service, map[string]uuid.UUID) {
	svcs := make([]*models.Service, 0, len(names))
	ids := make(map[string]uuid.UUID, len(names))
	for _, n := range names {
		id := uuid.New()
		ids[n] = id
		svcs = append(svcs, &models.Service{ID: id, Name: n})
	}
	return svcs, ids
}

func TestDependencyGraph_Empty(t *testing.T) {
	g := graph.New()
	g.Build(nil, nil)
	if g.NodeCount() != 0 || g.EdgeCount() != 0 {
		t.Fatalf("expected empty graph, got nodes=%d edges=%d", g.NodeCount(), g.EdgeCount())
	}
}

func TestDependencyGraph_UpstreamAndDownstream(t *testing.T) {
	svcs, ids := makeServices("gateway", "orders", "payment", "postgres")
	deps := []*models.ServiceDependency{
		{SourceServiceID: ids["gateway"], TargetServiceID: ids["orders"]},
		{SourceServiceID: ids["orders"], TargetServiceID: ids["payment"]},
		{SourceServiceID: ids["payment"], TargetServiceID: ids["postgres"]},
	}

	g := graph.New()
	g.Build(svcs, deps)

	if g.NodeCount() != 4 || g.EdgeCount() != 3 {
		t.Fatalf("unexpected counts: nodes=%d edges=%d", g.NodeCount(), g.EdgeCount())
	}

	down := g.GetDownstream(ids["orders"])
	if len(down) != 1 || down[0].Name != "payment" {
		t.Fatalf("expected downstream [payment], got %+v", down)
	}

	up := g.GetUpstream(ids["payment"])
	if len(up) != 1 || up[0].Name != "orders" {
		t.Fatalf("expected upstream [orders], got %+v", up)
	}
}

func TestDependencyGraph_BlastRadiusTransitiveAndCycleSafe(t *testing.T) {
	svcs, ids := makeServices("gateway", "orders", "payment", "postgres")
	deps := []*models.ServiceDependency{
		{SourceServiceID: ids["gateway"], TargetServiceID: ids["orders"]},
		{SourceServiceID: ids["orders"], TargetServiceID: ids["payment"]},
		{SourceServiceID: ids["payment"], TargetServiceID: ids["postgres"]},
		// Intentional cycle back edge to verify BFS termination
		{SourceServiceID: ids["postgres"], TargetServiceID: ids["gateway"]},
	}

	g := graph.New()
	g.Build(svcs, deps)

	downstream := g.GetBlastRadius(ids["gateway"])
	if len(downstream) != 3 {
		t.Fatalf("expected 3 transitive downstream services, got %d", len(downstream))
	}

	upstreamImpact := g.GetUpstreamImpact(ids["postgres"])
	if len(upstreamImpact) != 3 {
		t.Fatalf("expected 3 impacted callers when postgres fails, got %d", len(upstreamImpact))
	}
}

func TestDependencyGraph_Criticality(t *testing.T) {
	svcs, ids := makeServices("gateway", "orders", "payment", "postgres")
	deps := []*models.ServiceDependency{
		{SourceServiceID: ids["gateway"], TargetServiceID: ids["orders"]},
		{SourceServiceID: ids["orders"], TargetServiceID: ids["payment"]},
		{SourceServiceID: ids["payment"], TargetServiceID: ids["postgres"]},
	}

	g := graph.New()
	g.Build(svcs, deps)

	pgCrit := g.GetCriticality(ids["postgres"])
	gwCrit := g.GetCriticality(ids["gateway"])
	if pgCrit <= gwCrit {
		t.Fatalf("expected postgres criticality (%.2f) > gateway criticality (%.2f)", pgCrit, gwCrit)
	}
	if pgCrit != 1.0 {
		t.Fatalf("expected postgres criticality 1.0, got %.2f", pgCrit)
	}
}
