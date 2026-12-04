package graph

import (
	"github.com/google/uuid"
	"github.com/incidentiq/api/internal/models"
)

// DependencyGraph is an in-memory directed graph representing caller -> callee service edges.
type DependencyGraph struct {
	nodes      map[uuid.UUID]*models.Service
	byName     map[string]uuid.UUID
	edges      []*models.ServiceDependency
	downstream map[uuid.UUID][]uuid.UUID // source -> targets (callees)
	upstream   map[uuid.UUID][]uuid.UUID // target -> sources (callers)
}

// New initializes an empty DependencyGraph.
func New() *DependencyGraph {
	return &DependencyGraph{
		nodes:      make(map[uuid.UUID]*models.Service),
		byName:     make(map[string]uuid.UUID),
		edges:      make([]*models.ServiceDependency, 0),
		downstream: make(map[uuid.UUID][]uuid.UUID),
		upstream:   make(map[uuid.UUID][]uuid.UUID),
	}
}

// Build populates nodes and adjacency lists from database records.
func (g *DependencyGraph) Build(services []*models.Service, deps []*models.ServiceDependency) {
	g.nodes = make(map[uuid.UUID]*models.Service, len(services))
	g.byName = make(map[string]uuid.UUID, len(services))
	g.downstream = make(map[uuid.UUID][]uuid.UUID)
	g.upstream = make(map[uuid.UUID][]uuid.UUID)
	g.edges = make([]*models.ServiceDependency, 0, len(deps))

	for _, svc := range services {
		g.nodes[svc.ID] = svc
		g.byName[svc.Name] = svc.ID
	}

	for _, dep := range deps {
		g.edges = append(g.edges, dep)
		g.downstream[dep.SourceServiceID] = append(g.downstream[dep.SourceServiceID], dep.TargetServiceID)
		g.upstream[dep.TargetServiceID] = append(g.upstream[dep.TargetServiceID], dep.SourceServiceID)
	}
}

// LookupByName returns the service UUID for a given service name.
func (g *DependencyGraph) LookupByName(name string) (uuid.UUID, bool) {
	id, ok := g.byName[name]
	return id, ok
}

// GetDownstream returns direct callees of serviceID.
func (g *DependencyGraph) GetDownstream(serviceID uuid.UUID) []*models.Service {
	ids := g.downstream[serviceID]
	out := make([]*models.Service, 0, len(ids))
	for _, id := range ids {
		if svc, ok := g.nodes[id]; ok {
			out = append(out, svc)
		}
	}
	return out
}

// GetUpstream returns direct callers of serviceID.
func (g *DependencyGraph) GetUpstream(serviceID uuid.UUID) []*models.Service {
	ids := g.upstream[serviceID]
	out := make([]*models.Service, 0, len(ids))
	for _, id := range ids {
		if svc, ok := g.nodes[id]; ok {
			out = append(out, svc)
		}
	}
	return out
}

// GetBlastRadius performs BFS along downstream edges (callees) to find all transitively reachable services.
func (g *DependencyGraph) GetBlastRadius(serviceID uuid.UUID) []uuid.UUID {
	return g.bfs(serviceID, g.downstream)
}

// GetUpstreamImpact performs BFS along upstream edges (callers) to find all services that depend on serviceID.
// For example, if postgres fails, payment -> orders -> gateway are all impacted callers.
func (g *DependencyGraph) GetUpstreamImpact(serviceID uuid.UUID) []uuid.UUID {
	return g.bfs(serviceID, g.upstream)
}

func (g *DependencyGraph) bfs(start uuid.UUID, adj map[uuid.UUID][]uuid.UUID) []uuid.UUID {
	visited := map[uuid.UUID]bool{start: true}
	queue := append([]uuid.UUID(nil), adj[start]...)
	result := make([]uuid.UUID, 0)

	for len(queue) > 0 {
		curr := queue[0]
		queue = queue[1:]
		if visited[curr] {
			continue
		}
		visited[curr] = true
		result = append(result, curr)
		for _, next := range adj[curr] {
			if !visited[next] {
				queue = append(queue, next)
			}
		}
	}
	return result
}

// GetCriticality returns the fraction of other services in the graph that transitively depend on serviceID (0.0 - 1.0).
func (g *DependencyGraph) GetCriticality(serviceID uuid.UUID) float64 {
	total := len(g.nodes)
	if total <= 1 {
		return 0
	}
	dependents := g.GetUpstreamImpact(serviceID)
	return float64(len(dependents)) / float64(total-1)
}

// GetNodes returns all services in the graph.
func (g *DependencyGraph) GetNodes() []*models.Service {
	out := make([]*models.Service, 0, len(g.nodes))
	for _, s := range g.nodes {
		out = append(out, s)
	}
	return out
}

// GetEdges returns all dependency edges in the graph.
func (g *DependencyGraph) GetEdges() []*models.ServiceDependency {
	return g.edges
}

// NodeCount returns the number of services.
func (g *DependencyGraph) NodeCount() int {
	return len(g.nodes)
}

// EdgeCount returns the number of dependency edges.
func (g *DependencyGraph) EdgeCount() int {
	return len(g.edges)
}

// ToModel converts the graph into the API response DTO.
func (g *DependencyGraph) ToModel() *models.DependencyGraph {
	return &models.DependencyGraph{
		Nodes: g.GetNodes(),
		Edges: g.GetEdges(),
		Stats: models.DependencyGraphStats{
			TotalServices:     g.NodeCount(),
			TotalDependencies: g.EdgeCount(),
		},
	}
}
