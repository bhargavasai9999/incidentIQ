//go:build integration

package tests

import (
	"context"
	"encoding/json"
	"os"
	"testing"
	"time"

	"github.com/incidentiq/api/internal/database"
	"github.com/incidentiq/api/internal/incidents"
	"github.com/incidentiq/api/internal/models"
	"github.com/incidentiq/api/internal/repositories"
	"github.com/incidentiq/api/internal/timeline"
	"github.com/incidentiq/api/internal/topology"
	"go.uber.org/zap"
)

func TestFullIncidentWorkflow_Integration(t *testing.T) {
	dbURL := os.Getenv("TEST_DATABASE_URL")
	if dbURL == "" {
		t.Skip("TEST_DATABASE_URL not set; skipping PostgreSQL integration test")
	}

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	logger := zap.NewNop()
	db, err := database.Connect(ctx, dbURL, logger)
	if err != nil {
		t.Fatalf("connect db: %v", err)
	}
	defer db.Close()

	if err := db.RunMigrations(ctx, logger); err != nil {
		t.Fatalf("run migrations: %v", err)
	}

	svcRepo := repositories.NewServiceRepository(db.Pool)
	incRepo := repositories.NewIncidentRepository(db.Pool)
	tlRepo := repositories.NewTimelineRepository(db.Pool)
	depsRepo := repositories.NewDependencyRepository(db.Pool)

	topoSvc := topology.NewTopologyService(svcRepo, depsRepo, logger)
	tlSvc := timeline.NewTimelineService(incRepo, tlRepo)
	incSvc := incidents.NewIncidentService(incRepo, svcRepo, topoSvc, nil, logger)

	if _, err := topoSvc.RecordDependency(ctx, &models.UpsertDependencyRequest{
		SourceService: "gateway",
		TargetService: "payment-service",
		Protocol:      "http",
		CallCount:     10,
	}); err != nil {
		t.Fatalf("record dependency: %v", err)
	}

	inc, err := incSvc.CreateIncident(ctx, &models.CreateIncidentRequest{
		Title:            "Integration test payment saturation",
		Severity:         "high",
		AffectedServices: []string{"payment-service"},
	})
	if err != nil {
		t.Fatalf("create incident: %v", err)
	}

	if _, err := incSvc.AddEvent(ctx, inc.ID, &models.CreateIncidentEventRequest{
		Source:    "traces",
		EventType: "error_spike",
		Payload:   json.RawMessage(`{"message":"503 from payment-service"}`),
	}); err != nil {
		t.Fatalf("add event: %v", err)
	}

	reconstructed, err := tlSvc.Reconstruct(ctx, inc.ID)
	if err != nil || len(reconstructed) == 0 {
		t.Fatalf("reconstruct timeline failed: %v (len=%d)", err, len(reconstructed))
	}

	blast, err := incSvc.GetBlastRadius(ctx, inc.ID)
	if err != nil || len(blast.AffectedServices) < 2 {
		t.Fatalf("expected blast radius >= 2 services, got %+v (err=%v)", blast, err)
	}
}
