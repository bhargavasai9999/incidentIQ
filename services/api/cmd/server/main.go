package main

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/incidentiq/api/internal/api"
	"github.com/incidentiq/api/internal/config"
	"github.com/incidentiq/api/internal/database"
	"github.com/incidentiq/api/internal/handlers"
	"github.com/incidentiq/api/internal/incidents"
	"github.com/incidentiq/api/internal/investigations"
	"github.com/incidentiq/api/internal/reports"
	"github.com/incidentiq/api/internal/repositories"
	"github.com/incidentiq/api/internal/timeline"
	"github.com/incidentiq/api/internal/topology"
	"go.uber.org/zap"
)

func main() {
	cfg := config.Load()
	logger := initLogger(cfg.Environment, cfg.LogLevel)
	defer func() { _ = logger.Sync() }()

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	// Initialize OpenTelemetry tracing (non-fatal if collector is still booting)
	if shutdownTracer, err := api.InitTracer(ctx, "incidentiq-api", cfg.JaegerEndpoint); err != nil {
		logger.Warn("otel tracer init failed, continuing without export", zap.Error(err))
	} else {
		defer func() {
			tCtx, tCancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer tCancel()
			_ = shutdownTracer(tCtx)
		}()
	}

	db, err := database.Connect(ctx, cfg.DatabaseURL, logger)
	if err != nil {
		logger.Fatal("failed to connect to postgres", zap.Error(err))
	}
	defer db.Close()

	if err := db.RunMigrations(ctx, logger); err != nil {
		logger.Fatal("failed to run database migrations", zap.Error(err))
	}

	redisClient, err := database.NewRedisClient(cfg.RedisURL)
	if err != nil {
		logger.Warn("redis connection degraded on startup", zap.Error(err))
	}
	if redisClient != nil {
		defer func() { _ = redisClient.Close() }()
	}

	// Repositories
	svcRepo := repositories.NewServiceRepository(db.Pool)
	incidentRepo := repositories.NewIncidentRepository(db.Pool)
	timelineRepo := repositories.NewTimelineRepository(db.Pool)
	hypRepo := repositories.NewHypothesisRepository(db.Pool)
	recRepo := repositories.NewRecommendationRepository(db.Pool)
	reportRepo := repositories.NewReportRepository(db.Pool)
	depsRepo := repositories.NewDependencyRepository(db.Pool)

	// Domain services
	topoSvc := topology.NewTopologyService(svcRepo, depsRepo, logger)
	tlSvc := timeline.NewTimelineService(incidentRepo, timelineRepo)
	incSvc := incidents.NewIncidentService(incidentRepo, svcRepo, topoSvc, redisClient, logger)
	invSvc := investigations.NewInvestigationService(incidentRepo, svcRepo, timelineRepo, hypRepo, recRepo, incSvc, cfg.AIEngineURL, logger)
	repSvc := reports.NewReportService(reportRepo, incidentRepo, timelineRepo, hypRepo, recRepo, incSvc, cfg.AIEngineURL)

	handlerDeps := &handlers.Deps{
		Logger:           logger,
		DB:               db,
		Redis:            redisClient,
		ServiceRepo:      svcRepo,
		IncidentRepo:     incidentRepo,
		TimelineRepo:     timelineRepo,
		HypothesisRepo:   hypRepo,
		RecommendRepo:    recRepo,
		ReportRepo:       reportRepo,
		DependencyRepo:   depsRepo,
		TopologySvc:      topoSvc,
		TimelineSvc:      tlSvc,
		IncidentSvc:      incSvc,
		InvestigationSvc: invSvc,
		ReportSvc:        repSvc,
		AIEngineURL:      cfg.AIEngineURL,
	}

	router := api.NewRouter(handlerDeps, cfg.RequestTimeout)
	srv := &http.Server{
		Addr:              fmt.Sprintf(":%d", cfg.Port),
		Handler:           router,
		ReadHeaderTimeout: 10 * time.Second,
	}

	go func() {
		logger.Info("IncidentIQ API server starting",
			zap.Int("port", cfg.Port),
			zap.String("environment", cfg.Environment),
		)
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			logger.Fatal("http server failed", zap.Error(err))
		}
	}()

	sigCh := make(chan os.Signal, 1)
	signal.Notify(sigCh, syscall.SIGINT, syscall.SIGTERM)
	sig := <-sigCh
	logger.Info("shutdown signal received", zap.String("signal", sig.String()))

	shutdownCtx, shutdownCancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer shutdownCancel()
	if err := srv.Shutdown(shutdownCtx); err != nil {
		logger.Error("graceful shutdown error", zap.Error(err))
	}
	logger.Info("IncidentIQ API server stopped")
}

func initLogger(env, level string) *zap.Logger {
	var cfg zap.Config
	if env == "production" {
		cfg = zap.NewProductionConfig()
	} else {
		cfg = zap.NewDevelopmentConfig()
	}
	if err := cfg.Level.UnmarshalText([]byte(level)); err != nil {
		cfg.Level = zap.NewAtomicLevelAt(zap.InfoLevel)
	}
	logger, err := cfg.Build()
	if err != nil {
		return zap.NewNop()
	}
	return logger
}
