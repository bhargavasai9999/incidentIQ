package blast

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"sort"
	"time"

	"github.com/incidentiq/worker/internal/models"
	"go.uber.org/zap"
)

// BlastRadiusCalculator determines transitive impact using the service topology graph.
type BlastRadiusCalculator struct {
	apiURL string
	logger *zap.Logger
	client *http.Client
}

// NewBlastRadiusCalculator constructs a BlastRadiusCalculator.
func NewBlastRadiusCalculator(apiURL string, logger *zap.Logger) *BlastRadiusCalculator {
	return &BlastRadiusCalculator{
		apiURL: apiURL,
		logger: logger,
		client: &http.Client{Timeout: 10 * time.Second},
	}
}

// Calculate computes affected services and records a blast_radius event on the incident.
func (b *BlastRadiusCalculator) Calculate(ctx context.Context, incident *models.IncidentSummary) (*models.BlastRadiusResult, error) {
	topo, err := b.fetchTopology(ctx)
	if err != nil {
		return nil, err
	}

	idToName := make(map[string]string, len(topo.Nodes))
	nameToID := make(map[string]string, len(topo.Nodes))
	for _, n := range topo.Nodes {
		idToName[n.ID] = n.Name
		nameToID[n.Name] = n.ID
	}

	adj := make(map[string][]string)
	for _, e := range topo.Edges {
		adj[e.SourceServiceID] = append(adj[e.SourceServiceID], e.TargetServiceID)
		adj[e.TargetServiceID] = append(adj[e.TargetServiceID], e.SourceServiceID)
	}

	visited := make(map[string]bool)
	var queue []string
	for _, origin := range incident.AffectedServices {
		if id, ok := nameToID[origin]; ok {
			visited[id] = true
			queue = append(queue, id)
		}
	}

	for len(queue) > 0 {
		curr := queue[0]
		queue = queue[1:]
		for _, next := range adj[curr] {
			if !visited[next] {
				visited[next] = true
				queue = append(queue, next)
			}
		}
	}

	affectedSet := make(map[string]bool)
	for _, origin := range incident.AffectedServices {
		affectedSet[origin] = true
	}
	for id := range visited {
		if name, ok := idToName[id]; ok {
			affectedSet[name] = true
		}
	}

	affected := make([]string, 0, len(affectedSet))
	for name := range affectedSet {
		affected = append(affected, name)
	}
	sort.Strings(affected)

	total := len(topo.Nodes)
	if total == 0 {
		total = len(affected)
	}
	var score float64
	if total > 0 {
		score = (float64(len(affected)) / float64(total)) * 100.0
	}

	res := &models.BlastRadiusResult{
		IncidentID:       incident.ID,
		OriginServices:   incident.AffectedServices,
		AffectedServices: affected,
		ImpactScore:      score,
		TotalServices:    total,
	}

	b.recordBlastEvent(ctx, res)
	return res, nil
}

func (b *BlastRadiusCalculator) fetchTopology(ctx context.Context) (*models.TopologyGraph, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, b.apiURL+"/api/v1/topology", nil)
	if err != nil {
		return nil, err
	}
	resp, err := b.client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	var g models.TopologyGraph
	if err := json.NewDecoder(resp.Body).Decode(&g); err != nil {
		return nil, err
	}
	return &g, nil
}

func (b *BlastRadiusCalculator) recordBlastEvent(ctx context.Context, res *models.BlastRadiusResult) {
	body, _ := json.Marshal(map[string]any{
		"source":     "topology",
		"event_type": "blast_radius",
		"severity":   "info",
		"payload": map[string]any{
			"affected_services": res.AffectedServices,
			"impact_score":      res.ImpactScore,
			"message":           fmt.Sprintf("Blast radius affects %d service(s) (impact %.1f%%)", len(res.AffectedServices), res.ImpactScore),
		},
	})
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, b.apiURL+"/api/v1/incidents/"+res.IncidentID+"/events", bytes.NewReader(body))
	if err != nil {
		return
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := b.client.Do(req)
	if err == nil {
		resp.Body.Close()
	}
}
