package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"os/signal"
	"sync"
	"syscall"
	"time"

	"github.com/incidentiq/worker/internal/baseline"
	"github.com/incidentiq/worker/internal/blast"
	"github.com/incidentiq/worker/internal/config"
	"github.com/incidentiq/worker/internal/detection"
	"github.com/incidentiq/worker/internal/discovery"
	"github.com/incidentiq/worker/internal/evidence"
	"github.com/incidentiq/worker/internal/models"
	"github.com/incidentiq/worker/internal/timeline"
	"github.com/incidentiq/worker/internal/topology"
	"github.com/prometheus/client_golang/prometheus/promhttp"
	"github.com/redis/go-redis/v9"
	"go.uber.org/zap"
)

func main() {
	cfg := config.Load()
	logger := initLogger(cfg.LogLevel)
	defer func() { _ = logger.Sync() }()

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	var rdb *redis.Client
	if opts, err := redis.ParseURL(cfg.RedisURL); err != nil {
		logger.Warn("invalid redis url, job queue disabled", zap.Error(err))
	} else {
		rdb = redis.NewClient(opts)
		defer func() { _ = rdb.Close() }()
	}

	discoveryEng := discovery.NewServiceDiscovery(cfg.APIURL, cfg.JaegerURL, cfg.ServiceDiscoveryInterval, logger)
	topoUpdater := topology.NewTopologyUpdater(cfg.APIURL, cfg.JaegerURL, cfg.TopologyUpdateInterval, logger)
	baselineEng := baseline.NewBaselineEngine(cfg.PrometheusURL, cfg.APIURL, cfg.BaselineComputeInterval, logger)
	detectorEng := detection.NewIncidentDetector(
		cfg.PrometheusURL, cfg.APIURL, cfg.IncidentDetectionInterval,
		cfg.ErrorRateThreshold, cfg.LatencyMultiplier, cfg.ResourceThreshold,
		rdb, logger,
	)
	evidenceEng := evidence.NewEvidenceCollector(cfg.APIURL, cfg.JaegerURL, cfg.PrometheusURL, logger)
	timelineEng := timeline.NewTimelineReconstructor(cfg.APIURL, logger)
	blastEng := blast.NewBlastRadiusCalculator(cfg.APIURL, logger)

	var wg sync.WaitGroup
	startLoop := func(name string, fn func(context.Context)) {
		wg.Add(1)
		go func() {
			defer wg.Done()
			logger.Info("worker loop started", zap.String("engine", name))
			fn(ctx)
		}()
	}

	startLoop("service_discovery", discoveryEng.Run)
	startLoop("topology_updater", topoUpdater.Run)
	startLoop("baseline_engine", baselineEng.Run)
	startLoop("incident_detector", detectorEng.Run)

	if rdb != nil {
		startLoop("investigation_queue", func(c context.Context) {
			consumeInvestigations(c, rdb, cfg.APIURL, evidenceEng, timelineEng, blastEng, logger)
		})
	}

	mux := http.NewServeMux()
	mux.HandleFunc("GET /health", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"status":"ok","service":"worker"}`))
	})
	mux.Handle("GET /metrics", promhttp.Handler())

	srv := &http.Server{
		Addr:              fmt.Sprintf(":%d", cfg.Port),
		Handler:           mux,
		ReadHeaderTimeout: 5 * time.Second,
	}

	go func() {
		logger.Info("worker metrics server listening", zap.Int("port", cfg.Port))
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			logger.Fatal("worker http server failed", zap.Error(err))
		}
	}()

	sigCh := make(chan os.Signal, 1)
	signal.Notify(sigCh, syscall.SIGINT, syscall.SIGTERM)
	<-sigCh
	logger.Info("worker shutting down")
	cancel()

	shutCtx, shutCancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer shutCancel()
	_ = srv.Shutdown(shutCtx)
	wg.Wait()
	logger.Info("worker exited cleanly")
}

func consumeInvestigations(
	ctx context.Context,
	rdb *redis.Client,
	apiURL string,
	ev *evidence.EvidenceCollector,
	tl *timeline.TimelineReconstructor,
	bl *blast.BlastRadiusCalculator,
	logger *zap.Logger,
) {
	httpClient := &http.Client{Timeout: 45 * time.Second}
	for {
		if ctx.Err() != nil {
			return
		}
		res, err := rdb.BRPop(ctx, 5*time.Second, detection.InvestigateQueueKey).Result()
		if err != nil {
			if errors.Is(err, redis.Nil) || ctx.Err() != nil {
				continue
			}
			logger.Warn("redis queue pop error", zap.Error(err))
			time.Sleep(2 * time.Second)
			continue
		}
		if len(res) < 2 {
			continue
		}

		var job models.Job
		if err := json.Unmarshal([]byte(res[1]), &job); err != nil {
			logger.Warn("invalid investigation job payload", zap.Error(err))
			continue
		}
		if job.IncidentID == "" {
			continue
		}

		processInvestigation(ctx, httpClient, apiURL, job.IncidentID, ev, tl, bl, logger)
	}
}

func processInvestigation(
	ctx context.Context,
	httpClient *http.Client,
	apiURL, incidentID string,
	ev *evidence.EvidenceCollector,
	tl *timeline.TimelineReconstructor,
	bl *blast.BlastRadiusCalculator,
	logger *zap.Logger,
) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, apiURL+"/api/v1/incidents/"+incidentID, nil)
	if err != nil {
		return
	}
	resp, err := httpClient.Do(req)
	if err != nil {
		logger.Warn("failed to fetch incident for investigation", zap.String("incident_id", incidentID), zap.Error(err))
		return
	}
	var inc models.IncidentSummary
	decErr := json.NewDecoder(resp.Body).Decode(&inc)
	resp.Body.Close()
	if decErr != nil {
		return
	}

	if err := ev.CollectAll(ctx, &inc); err != nil {
		logger.Warn("evidence collection error", zap.String("incident_id", incidentID), zap.Error(err))
	}
	if _, err := bl.Calculate(ctx, &inc); err != nil {
		logger.Warn("blast radius calculation error", zap.String("incident_id", incidentID), zap.Error(err))
	}
	if err := tl.Reconstruct(ctx, incidentID); err != nil {
		logger.Warn("timeline reconstruction error", zap.String("incident_id", incidentID), zap.Error(err))
	}

	invReq, err := http.NewRequestWithContext(ctx, http.MethodPost, apiURL+"/api/v1/incidents/"+incidentID+"/investigate", nil)
	if err == nil {
		if invResp, err := httpClient.Do(invReq); err == nil {
			invResp.Body.Close()
		}
	}
	logger.Info("completed investigation pipeline", zap.String("incident_id", incidentID))
}

func initLogger(level string) *zap.Logger {
	cfg := zap.NewProductionConfig()
	if err := cfg.Level.UnmarshalText([]byte(level)); err != nil {
		cfg.Level = zap.NewAtomicLevelAt(zap.InfoLevel)
	}
	l, err := cfg.Build()
	if err != nil {
		return zap.NewNop()
	}
	return l
}
