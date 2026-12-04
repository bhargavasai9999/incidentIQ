package repositories

import (
	"context"
	"errors"

	"github.com/google/uuid"
	"github.com/incidentiq/api/internal/models"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// DependencyRepository stores directed service dependency edges and rolling baselines.
type DependencyRepository interface {
	UpsertDependency(ctx context.Context, sourceID, targetID uuid.UUID, protocol string, callCount, errorCount int64, avgLatencyMs float64) (*models.ServiceDependency, error)
	GetAll(ctx context.Context) ([]*models.ServiceDependency, error)
	GetDownstream(ctx context.Context, serviceID uuid.UUID) ([]*models.ServiceDependency, error)
	GetUpstream(ctx context.Context, serviceID uuid.UUID) ([]*models.ServiceDependency, error)
	UpsertBaseline(ctx context.Context, serviceID uuid.UUID, req *models.UpsertBaselineRequest) (*models.ServiceBaseline, error)
	GetBaseline(ctx context.Context, serviceID uuid.UUID, metricName string) (*models.ServiceBaseline, error)
}

type pgDependencyRepo struct {
	pool *pgxpool.Pool
}

// NewDependencyRepository creates a PostgreSQL-backed DependencyRepository.
func NewDependencyRepository(pool *pgxpool.Pool) DependencyRepository {
	return &pgDependencyRepo{pool: pool}
}

func (r *pgDependencyRepo) UpsertDependency(ctx context.Context, sourceID, targetID uuid.UUID, protocol string, callCount, errorCount int64, avgLatencyMs float64) (*models.ServiceDependency, error) {
	if protocol == "" {
		protocol = "http"
	}
	if callCount <= 0 {
		callCount = 1
	}

	const q = `
		INSERT INTO service_dependencies (source_service_id, target_service_id, protocol, call_count, error_count, avg_latency_ms)
		VALUES ($1, $2, $3, $4, $5, $6)
		ON CONFLICT (source_service_id, target_service_id) DO UPDATE
		SET call_count = service_dependencies.call_count + EXCLUDED.call_count,
		    error_count = service_dependencies.error_count + EXCLUDED.error_count,
		    avg_latency_ms = CASE WHEN EXCLUDED.avg_latency_ms > 0 THEN EXCLUDED.avg_latency_ms ELSE service_dependencies.avg_latency_ms END,
		    last_seen = NOW()
		RETURNING id, source_service_id, target_service_id, call_count, error_count, avg_latency_ms, protocol, discovered_at, last_seen`

	var d models.ServiceDependency
	err := r.pool.QueryRow(ctx, q, sourceID, targetID, protocol, callCount, errorCount, avgLatencyMs).Scan(
		&d.ID, &d.SourceServiceID, &d.TargetServiceID, &d.CallCount, &d.ErrorCount,
		&d.AvgLatencyMs, &d.Protocol, &d.DiscoveredAt, &d.LastSeen,
	)
	if err != nil {
		return nil, err
	}
	return &d, nil
}

func (r *pgDependencyRepo) GetAll(ctx context.Context) ([]*models.ServiceDependency, error) {
	const q = `
		SELECT d.id, d.source_service_id, d.target_service_id,
		       s.name AS source_name, t.name AS target_name,
		       d.call_count, d.error_count, d.avg_latency_ms, d.protocol, d.discovered_at, d.last_seen
		FROM service_dependencies d
		JOIN services s ON s.id = d.source_service_id
		JOIN services t ON t.id = d.target_service_id
		ORDER BY d.call_count DESC`

	rows, err := r.pool.Query(ctx, q)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	deps := make([]*models.ServiceDependency, 0)
	for rows.Next() {
		var d models.ServiceDependency
		if err := rows.Scan(
			&d.ID, &d.SourceServiceID, &d.TargetServiceID, &d.SourceName, &d.TargetName,
			&d.CallCount, &d.ErrorCount, &d.AvgLatencyMs, &d.Protocol, &d.DiscoveredAt, &d.LastSeen,
		); err != nil {
			return nil, err
		}
		deps = append(deps, &d)
	}
	return deps, rows.Err()
}

func (r *pgDependencyRepo) GetDownstream(ctx context.Context, serviceID uuid.UUID) ([]*models.ServiceDependency, error) {
	const q = `
		SELECT id, source_service_id, target_service_id, call_count, error_count, avg_latency_ms, protocol, discovered_at, last_seen
		FROM service_dependencies WHERE source_service_id = $1`
	return r.queryDeps(ctx, q, serviceID)
}

func (r *pgDependencyRepo) GetUpstream(ctx context.Context, serviceID uuid.UUID) ([]*models.ServiceDependency, error) {
	const q = `
		SELECT id, source_service_id, target_service_id, call_count, error_count, avg_latency_ms, protocol, discovered_at, last_seen
		FROM service_dependencies WHERE target_service_id = $1`
	return r.queryDeps(ctx, q, serviceID)
}

func (r *pgDependencyRepo) queryDeps(ctx context.Context, q string, serviceID uuid.UUID) ([]*models.ServiceDependency, error) {
	rows, err := r.pool.Query(ctx, q, serviceID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	deps := make([]*models.ServiceDependency, 0)
	for rows.Next() {
		var d models.ServiceDependency
		if err := rows.Scan(
			&d.ID, &d.SourceServiceID, &d.TargetServiceID, &d.CallCount, &d.ErrorCount,
			&d.AvgLatencyMs, &d.Protocol, &d.DiscoveredAt, &d.LastSeen,
		); err != nil {
			return nil, err
		}
		deps = append(deps, &d)
	}
	return deps, rows.Err()
}

func (r *pgDependencyRepo) UpsertBaseline(ctx context.Context, serviceID uuid.UUID, req *models.UpsertBaselineRequest) (*models.ServiceBaseline, error) {
	win := req.WindowHours
	if win <= 0 {
		win = 24
	}
	const q = `
		INSERT INTO service_baselines (service_id, metric_name, p50, p95, p99, mean_val, stddev_val, min_val, max_val, sample_count, window_hours)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11)
		ON CONFLICT (service_id, metric_name, window_hours) DO UPDATE
		SET p50 = EXCLUDED.p50,
		    p95 = EXCLUDED.p95,
		    p99 = EXCLUDED.p99,
		    mean_val = EXCLUDED.mean_val,
		    stddev_val = EXCLUDED.stddev_val,
		    min_val = EXCLUDED.min_val,
		    max_val = EXCLUDED.max_val,
		    sample_count = EXCLUDED.sample_count,
		    computed_at = NOW()
		RETURNING id, service_id, metric_name, p50, p95, p99, mean_val, stddev_val, min_val, max_val, sample_count, window_hours, computed_at`

	var b models.ServiceBaseline
	err := r.pool.QueryRow(ctx, q,
		serviceID, req.MetricName, req.P50, req.P95, req.P99,
		req.Mean, req.Stddev, req.MinVal, req.MaxVal, req.SampleCount, win,
	).Scan(
		&b.ID, &b.ServiceID, &b.MetricName, &b.P50, &b.P95, &b.P99,
		&b.Mean, &b.Stddev, &b.MinVal, &b.MaxVal, &b.SampleCount, &b.WindowHours, &b.ComputedAt,
	)
	if err != nil {
		return nil, err
	}
	return &b, nil
}

func (r *pgDependencyRepo) GetBaseline(ctx context.Context, serviceID uuid.UUID, metricName string) (*models.ServiceBaseline, error) {
	const q = `
		SELECT id, service_id, metric_name, p50, p95, p99, mean_val, stddev_val, min_val, max_val, sample_count, window_hours, computed_at
		FROM service_baselines
		WHERE service_id = $1 AND metric_name = $2
		ORDER BY computed_at DESC LIMIT 1`

	var b models.ServiceBaseline
	err := r.pool.QueryRow(ctx, q, serviceID, metricName).Scan(
		&b.ID, &b.ServiceID, &b.MetricName, &b.P50, &b.P95, &b.P99,
		&b.Mean, &b.Stddev, &b.MinVal, &b.MaxVal, &b.SampleCount, &b.WindowHours, &b.ComputedAt,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	return &b, err
}
