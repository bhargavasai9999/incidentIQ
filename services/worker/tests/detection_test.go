package tests

import (
	"testing"

	"github.com/incidentiq/worker/internal/detection"
	"go.uber.org/zap"
)

func TestDetectionRules(t *testing.T) {
	t.Run("LatencyAnomaly triggered above 3x baseline", func(t *testing.T) {
		res := detection.EvaluateLatencyRule("payment-service", 660, 200, 3.0)
		if !res.Triggered {
			t.Fatalf("expected latency rule to trigger (660 > 600)")
		}
	})

	t.Run("LatencyAnomaly not triggered below 3x baseline", func(t *testing.T) {
		res := detection.EvaluateLatencyRule("payment-service", 250, 200, 3.0)
		if res.Triggered {
			t.Fatalf("expected latency rule not to trigger (250 <= 600)")
		}
	})

	t.Run("ErrorSpike triggered above threshold", func(t *testing.T) {
		res := detection.EvaluateErrorSpikeRule("order-service", 0.08, 0.05)
		if !res.Triggered {
			t.Fatalf("expected error spike rule to trigger (0.08 > 0.05)")
		}
	})

	t.Run("ErrorSpike not triggered below threshold", func(t *testing.T) {
		res := detection.EvaluateErrorSpikeRule("order-service", 0.02, 0.05)
		if res.Triggered {
			t.Fatalf("expected error spike rule not to trigger")
		}
	})

	t.Run("ResourceSaturation triggered above 90%", func(t *testing.T) {
		res := detection.EvaluateResourceRule("inventory-service", "cpu", 0.94, 0.90)
		if !res.Triggered {
			t.Fatalf("expected cpu saturation rule to trigger")
		}
	})

	t.Run("DependencyFailure triggered above 50%", func(t *testing.T) {
		res := detection.EvaluateDependencyFailureRule("postgres", 0.75)
		if !res.Triggered {
			t.Fatalf("expected dependency failure rule to trigger")
		}
	})
}

func TestDuplicateIncidentPrevention(t *testing.T) {
	det := detection.NewIncidentDetector("http://prom", "http://api", 15, 0.05, 3.0, 0.90, nil, zap.NewNop())

	if !det.ShouldCreateIncident("payment-service", "latency_anomaly") {
		t.Fatalf("expected first alert to allow incident creation")
	}

	det.MarkIncidentOpen("payment-service", "latency_anomaly", "inc-123")
	if det.ShouldCreateIncident("payment-service", "latency_anomaly") {
		t.Fatalf("expected duplicate alert for open incident to be suppressed")
	}

	if !det.ShouldCreateIncident("order-service", "latency_anomaly") {
		t.Fatalf("expected different service to still be allowed")
	}
}
