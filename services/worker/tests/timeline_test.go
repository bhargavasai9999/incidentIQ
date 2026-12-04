package tests

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/incidentiq/worker/internal/models"
	"github.com/incidentiq/worker/internal/timeline"
)

func TestTimelineReconstruction_OrderingCascadeAndSignificance(t *testing.T) {
	t0 := time.Date(2024, 1, 15, 10, 1, 0, 0, time.UTC)
	events := []models.IncidentEvent{
		{
			Source:    "traces",
			EventType: "error_spike",
			EventTime: t0.Add(4 * time.Minute),
			Payload:   json.RawMessage(`{"message":"Payment timeout on gateway"}`),
		},
		{
			Source:    "deployments",
			EventType: "deployment",
			EventTime: t0,
			Payload:   json.RawMessage(`{"message":"Deploy payment-service v2.4.1"}`),
		},
		{
			Source:    "metrics",
			EventType: "latency_anomaly",
			EventTime: t0.Add(2 * time.Minute),
			Payload:   json.RawMessage(`{"message":"P95 latency jumped 4x"}`),
		},
	}

	entries := timeline.BuildTimeline(events)
	if len(entries) != 3 {
		t.Fatalf("expected 3 timeline entries, got %d", len(entries))
	}

	if !entries[0].Timestamp.Equal(t0) || entries[0].EventType != "deployment" {
		t.Fatalf("expected deployment first, got %+v", entries[0])
	}
	if entries[1].EventType != "latency_anomaly" || entries[1].Significance != 9 {
		t.Fatalf("expected latency_anomaly significance 9 second, got %+v", entries[1])
	}
	if entries[2].EventType != "cascade_failure" {
		t.Fatalf("expected subsequent error_spike to be classified as cascade_failure, got %s", entries[2].EventType)
	}
}
