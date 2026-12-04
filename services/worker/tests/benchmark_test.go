package tests

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/incidentiq/worker/internal/detection"
	"github.com/incidentiq/worker/internal/models"
	"github.com/incidentiq/worker/internal/timeline"
)

func BenchmarkBuildTimeline_500Events(b *testing.B) {
	t0 := time.Date(2026, 11, 1, 10, 0, 0, 0, time.UTC)
	events := make([]models.IncidentEvent, 500)
	types := []string{"deployment", "latency_anomaly", "error_spike", "user_impact", "recovery"}
	for i := 0; i < 500; i++ {
		events[i] = models.IncidentEvent{
			Source:    "metrics",
			EventType: types[i%len(types)],
			EventTime: t0.Add(time.Duration(500-i) * time.Second),
			Payload:   json.RawMessage(`{"message":"sample telemetry event"}`),
		}
	}
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_ = timeline.BuildTimeline(events)
	}
}

func BenchmarkEvaluateLatencyRule(b *testing.B) {
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_ = detection.EvaluateLatencyRule("payment-service", 680.0, 200.0, 3.0)
	}
}
