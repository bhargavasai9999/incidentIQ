package tests

import (
	"encoding/json"
	"testing"

	"github.com/incidentiq/api/internal/incidents"
	"github.com/incidentiq/api/internal/models"
)

func TestConfidenceScore_Weights(t *testing.T) {
	cases := []struct {
		name     string
		sources  []string
		expected float64
		gaps     int
	}{
		{
			name:     "no evidence",
			sources:  nil,
			expected: 0,
			gaps:     5,
		},
		{
			name:     "traces only",
			sources:  []string{"traces"},
			expected: 30,
			gaps:     4,
		},
		{
			name:     "traces and metrics",
			sources:  []string{"jaeger", "prometheus"},
			expected: 55,
			gaps:     3,
		},
		{
			name:     "traces metrics deployments kb",
			sources:  []string{"traces", "metrics", "deployments", "knowledge_base"},
			expected: 90,
			gaps:     1,
		},
		{
			name:     "all five sources",
			sources:  []string{"traces", "metrics", "deployments", "knowledge_base", "historical"},
			expected: 100,
			gaps:     0,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var events []*models.IncidentEvent
			for _, src := range tc.sources {
				events = append(events, &models.IncidentEvent{
					Source:    src,
					EventType: "signal",
					Payload:   json.RawMessage(`{"ok":true}`),
				})
			}
			score := incidents.ComputeConfidenceFromEvents(events)
			if score.Overall != tc.expected {
				t.Fatalf("expected overall=%.1f, got %.1f", tc.expected, score.Overall)
			}
			if len(score.EvidenceGaps) != tc.gaps {
				t.Fatalf("expected %d evidence gaps, got %d (%v)", tc.gaps, len(score.EvidenceGaps), score.EvidenceGaps)
			}
		})
	}
}
