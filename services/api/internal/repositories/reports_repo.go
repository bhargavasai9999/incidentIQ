package repositories

import (
	"context"
	"errors"

	"github.com/google/uuid"
	"github.com/incidentiq/api/internal/models"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// ReportRepository stores and retrieves generated incident reports.
type ReportRepository interface {
	CreateReport(ctx context.Context, rep *models.Report) (*models.Report, error)
	GetReports(ctx context.Context, incidentID uuid.UUID) ([]*models.Report, error)
	GetLatestReport(ctx context.Context, incidentID uuid.UUID, format string) (*models.Report, error)
}

type pgReportRepo struct {
	pool *pgxpool.Pool
}

// NewReportRepository creates a PostgreSQL-backed ReportRepository.
func NewReportRepository(pool *pgxpool.Pool) ReportRepository {
	return &pgReportRepo{pool: pool}
}

func (r *pgReportRepo) CreateReport(ctx context.Context, rep *models.Report) (*models.Report, error) {
	repType := rep.ReportType
	if repType == "" {
		repType = "full"
	}
	format := rep.Format
	if format == "" {
		format = "markdown"
	}
	const q = `
		INSERT INTO reports (incident_id, report_type, format, content, file_path)
		VALUES ($1, $2, $3, $4, $5)
		RETURNING id, incident_id, report_type, format, content, file_path, created_at`

	var out models.Report
	err := r.pool.QueryRow(ctx, q, rep.IncidentID, repType, format, rep.Content, rep.FilePath).Scan(
		&out.ID, &out.IncidentID, &out.ReportType, &out.Format, &out.Content, &out.FilePath, &out.CreatedAt,
	)
	if err != nil {
		return nil, err
	}
	return &out, nil
}

func (r *pgReportRepo) GetReports(ctx context.Context, incidentID uuid.UUID) ([]*models.Report, error) {
	const q = `
		SELECT id, incident_id, report_type, format, content, file_path, created_at
		FROM reports WHERE incident_id = $1 ORDER BY created_at DESC`

	rows, err := r.pool.Query(ctx, q, incidentID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	list := make([]*models.Report, 0)
	for rows.Next() {
		var rep models.Report
		if err := rows.Scan(
			&rep.ID, &rep.IncidentID, &rep.ReportType, &rep.Format, &rep.Content, &rep.FilePath, &rep.CreatedAt,
		); err != nil {
			return nil, err
		}
		list = append(list, &rep)
	}
	return list, rows.Err()
}

func (r *pgReportRepo) GetLatestReport(ctx context.Context, incidentID uuid.UUID, format string) (*models.Report, error) {
	if format == "" {
		format = "markdown"
	}
	const q = `
		SELECT id, incident_id, report_type, format, content, file_path, created_at
		FROM reports WHERE incident_id = $1 AND format = $2 ORDER BY created_at DESC LIMIT 1`

	var rep models.Report
	err := r.pool.QueryRow(ctx, q, incidentID, format).Scan(
		&rep.ID, &rep.IncidentID, &rep.ReportType, &rep.Format, &rep.Content, &rep.FilePath, &rep.CreatedAt,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	return &rep, err
}
