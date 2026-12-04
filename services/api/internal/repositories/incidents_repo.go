package repositories

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"github.com/google/uuid"
	"github.com/incidentiq/api/internal/models"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// IncidentRepository defines persistence operations for incidents and raw events.
type IncidentRepository interface {
	CreateIncident(ctx context.Context, req *models.CreateIncidentRequest) (*models.Incident, error)
	GetIncident(ctx context.Context, id uuid.UUID) (*models.Incident, error)
	ListIncidents(ctx context.Context, status, severity string, limit, offset int) ([]*models.Incident, error)
	FindSimilarIncidents(ctx context.Context, affectedServices []string, excludeID uuid.UUID, limit int) ([]*models.Incident, error)
	UpdateStatus(ctx context.Context, id uuid.UUID, status string) error
	UpdateConfidence(ctx context.Context, id uuid.UUID, confidence float64) error
	Resolve(ctx context.Context, id uuid.UUID) error
	AddEvent(ctx context.Context, event *models.IncidentEvent) (*models.IncidentEvent, error)
	GetEvents(ctx context.Context, incidentID uuid.UUID) ([]*models.IncidentEvent, error)
	CountOpen(ctx context.Context) (int64, error)
}

type pgIncidentRepo struct {
	pool *pgxpool.Pool
}

// NewIncidentRepository creates a PostgreSQL-backed IncidentRepository.
func NewIncidentRepository(pool *pgxpool.Pool) IncidentRepository {
	return &pgIncidentRepo{pool: pool}
}

func (r *pgIncidentRepo) CreateIncident(ctx context.Context, req *models.CreateIncidentRequest) (*models.Incident, error) {
	severity := req.Severity
	if severity == "" {
		severity = "medium"
	}
	affected := req.AffectedServices
	if affected == nil {
		affected = []string{}
	}

	const q = `
		INSERT INTO incidents (title, description, severity, status, affected_services)
		VALUES ($1, $2, $3::incident_severity, 'open', $4)
		RETURNING id, incident_number, title, description, severity::text, status::text, affected_services, confidence, started_at, resolved_at, created_at, updated_at`

	var inc models.Incident
	err := r.pool.QueryRow(ctx, q, req.Title, req.Description, severity, affected).Scan(
		&inc.ID, &inc.IncidentNumber, &inc.Title, &inc.Description, &inc.Severity,
		&inc.Status, &inc.AffectedServices, &inc.Confidence, &inc.StartedAt,
		&inc.ResolvedAt, &inc.CreatedAt, &inc.UpdatedAt,
	)
	if err != nil {
		return nil, err
	}
	return &inc, nil
}

func (r *pgIncidentRepo) GetIncident(ctx context.Context, id uuid.UUID) (*models.Incident, error) {
	const q = `
		SELECT id, incident_number, title, description, severity::text, status::text, affected_services, confidence, started_at, resolved_at, created_at, updated_at
		FROM incidents WHERE id = $1`
	var inc models.Incident
	err := r.pool.QueryRow(ctx, q, id).Scan(
		&inc.ID, &inc.IncidentNumber, &inc.Title, &inc.Description, &inc.Severity,
		&inc.Status, &inc.AffectedServices, &inc.Confidence, &inc.StartedAt,
		&inc.ResolvedAt, &inc.CreatedAt, &inc.UpdatedAt,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	return &inc, err
}

func (r *pgIncidentRepo) ListIncidents(ctx context.Context, status, severity string, limit, offset int) ([]*models.Incident, error) {
	if limit <= 0 || limit > 100 {
		limit = 20
	}
	if offset < 0 {
		offset = 0
	}

	const q = `
		SELECT id, incident_number, title, description, severity::text, status::text, affected_services, confidence, started_at, resolved_at, created_at, updated_at
		FROM incidents
		WHERE ($1::text = '' OR status::text = $1)
		  AND ($2::text = '' OR severity::text = $2)
		ORDER BY started_at DESC
		LIMIT $3 OFFSET $4`

	rows, err := r.pool.Query(ctx, q, status, severity, limit, offset)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	list := make([]*models.Incident, 0)
	for rows.Next() {
		var inc models.Incident
		if err := rows.Scan(
			&inc.ID, &inc.IncidentNumber, &inc.Title, &inc.Description, &inc.Severity,
			&inc.Status, &inc.AffectedServices, &inc.Confidence, &inc.StartedAt,
			&inc.ResolvedAt, &inc.CreatedAt, &inc.UpdatedAt,
		); err != nil {
			return nil, err
		}
		list = append(list, &inc)
	}
	return list, rows.Err()
}

func (r *pgIncidentRepo) FindSimilarIncidents(ctx context.Context, affectedServices []string, excludeID uuid.UUID, limit int) ([]*models.Incident, error) {
	if limit <= 0 {
		limit = 5
	}
	if affectedServices == nil {
		affectedServices = []string{}
	}
	const q = `
		SELECT id, incident_number, title, description, severity::text, status::text, affected_services, confidence, started_at, resolved_at, created_at, updated_at
		FROM incidents
		WHERE id <> $1
		  AND started_at > NOW() - INTERVAL '90 days'
		  AND (cardinality($2::text[]) = 0 OR affected_services && $2::text[])
		ORDER BY started_at DESC
		LIMIT $3`

	rows, err := r.pool.Query(ctx, q, excludeID, affectedServices, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	list := make([]*models.Incident, 0)
	for rows.Next() {
		var inc models.Incident
		if err := rows.Scan(
			&inc.ID, &inc.IncidentNumber, &inc.Title, &inc.Description, &inc.Severity,
			&inc.Status, &inc.AffectedServices, &inc.Confidence, &inc.StartedAt,
			&inc.ResolvedAt, &inc.CreatedAt, &inc.UpdatedAt,
		); err != nil {
			return nil, err
		}
		list = append(list, &inc)
	}
	return list, rows.Err()
}

func (r *pgIncidentRepo) UpdateStatus(ctx context.Context, id uuid.UUID, status string) error {
	tag, err := r.pool.Exec(ctx, `UPDATE incidents SET status = $2::incident_status, updated_at = NOW() WHERE id = $1`, id, status)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

func (r *pgIncidentRepo) UpdateConfidence(ctx context.Context, id uuid.UUID, confidence float64) error {
	tag, err := r.pool.Exec(ctx, `UPDATE incidents SET confidence = $2, updated_at = NOW() WHERE id = $1`, id, confidence)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

func (r *pgIncidentRepo) Resolve(ctx context.Context, id uuid.UUID) error {
	tag, err := r.pool.Exec(ctx, `UPDATE incidents SET status = 'resolved', resolved_at = NOW(), updated_at = NOW() WHERE id = $1`, id)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

func (r *pgIncidentRepo) AddEvent(ctx context.Context, event *models.IncidentEvent) (*models.IncidentEvent, error) {
	if event.EventTime.IsZero() {
		event.EventTime = time.Now().UTC()
	}
	if event.Severity == "" {
		event.Severity = "info"
	}
	if len(event.Payload) == 0 {
		event.Payload = json.RawMessage(`{}`)
	}

	const q = `
		INSERT INTO incident_events (incident_id, source, event_type, event_time, severity, payload)
		VALUES ($1, $2, $3, $4, $5, $6)
		RETURNING id, incident_id, source, event_type, event_time, severity, payload, created_at`

	var out models.IncidentEvent
	err := r.pool.QueryRow(ctx, q, event.IncidentID, event.Source, event.EventType, event.EventTime, event.Severity, event.Payload).Scan(
		&out.ID, &out.IncidentID, &out.Source, &out.EventType, &out.EventTime, &out.Severity, &out.Payload, &out.CreatedAt,
	)
	if err != nil {
		return nil, err
	}
	return &out, nil
}

func (r *pgIncidentRepo) GetEvents(ctx context.Context, incidentID uuid.UUID) ([]*models.IncidentEvent, error) {
	const q = `
		SELECT id, incident_id, source, event_type, event_time, severity, payload, created_at
		FROM incident_events WHERE incident_id = $1 ORDER BY event_time ASC`
	rows, err := r.pool.Query(ctx, q, incidentID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	events := make([]*models.IncidentEvent, 0)
	for rows.Next() {
		var ev models.IncidentEvent
		if err := rows.Scan(
			&ev.ID, &ev.IncidentID, &ev.Source, &ev.EventType, &ev.EventTime,
			&ev.Severity, &ev.Payload, &ev.CreatedAt,
		); err != nil {
			return nil, err
		}
		events = append(events, &ev)
	}
	return events, rows.Err()
}

func (r *pgIncidentRepo) CountOpen(ctx context.Context) (int64, error) {
	var count int64
	err := r.pool.QueryRow(ctx, `SELECT COUNT(*) FROM incidents WHERE status IN ('open', 'investigating')`).Scan(&count)
	return count, err
}
