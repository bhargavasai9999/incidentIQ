package repositories

import (
	"context"
	"encoding/json"

	"github.com/google/uuid"
	"github.com/incidentiq/api/internal/models"
	"github.com/jackc/pgx/v5/pgxpool"
)

// TimelineRepository manages reconstructed chronological timeline entries.
type TimelineRepository interface {
	CreateEvent(ctx context.Context, event *models.TimelineEvent) (*models.TimelineEvent, error)
	GetTimeline(ctx context.Context, incidentID uuid.UUID) ([]*models.TimelineEvent, error)
	BulkCreate(ctx context.Context, events []*models.TimelineEvent) error
	DeleteForIncident(ctx context.Context, incidentID uuid.UUID) error
}

type pgTimelineRepo struct {
	pool *pgxpool.Pool
}

// NewTimelineRepository creates a PostgreSQL-backed TimelineRepository.
func NewTimelineRepository(pool *pgxpool.Pool) TimelineRepository {
	return &pgTimelineRepo{pool: pool}
}

func (r *pgTimelineRepo) CreateEvent(ctx context.Context, event *models.TimelineEvent) (*models.TimelineEvent, error) {
	sig := event.Significance
	if sig < 1 {
		sig = 1
	} else if sig > 10 {
		sig = 10
	}
	meta := event.Metadata
	if len(meta) == 0 {
		meta = json.RawMessage(`{}`)
	}

	const q = `
		INSERT INTO timeline_events (incident_id, timestamp, description, source, event_type, significance, metadata)
		VALUES ($1, $2, $3, $4, $5, $6, $7)
		RETURNING id, incident_id, timestamp, description, source, event_type, significance, metadata, created_at`

	var out models.TimelineEvent
	err := r.pool.QueryRow(ctx, q, event.IncidentID, event.Timestamp, event.Description, event.Source, event.EventType, sig, meta).Scan(
		&out.ID, &out.IncidentID, &out.Timestamp, &out.Description, &out.Source,
		&out.EventType, &out.Significance, &out.Metadata, &out.CreatedAt,
	)
	if err != nil {
		return nil, err
	}
	return &out, nil
}

func (r *pgTimelineRepo) GetTimeline(ctx context.Context, incidentID uuid.UUID) ([]*models.TimelineEvent, error) {
	const q = `
		SELECT id, incident_id, timestamp, description, source, event_type, significance, metadata, created_at
		FROM timeline_events WHERE incident_id = $1 ORDER BY timestamp ASC`

	rows, err := r.pool.Query(ctx, q, incidentID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	events := make([]*models.TimelineEvent, 0)
	for rows.Next() {
		var ev models.TimelineEvent
		if err := rows.Scan(
			&ev.ID, &ev.IncidentID, &ev.Timestamp, &ev.Description, &ev.Source,
			&ev.EventType, &ev.Significance, &ev.Metadata, &ev.CreatedAt,
		); err != nil {
			return nil, err
		}
		events = append(events, &ev)
	}
	return events, rows.Err()
}

func (r *pgTimelineRepo) BulkCreate(ctx context.Context, events []*models.TimelineEvent) error {
	for _, ev := range events {
		if _, err := r.CreateEvent(ctx, ev); err != nil {
			return err
		}
	}
	return nil
}

func (r *pgTimelineRepo) DeleteForIncident(ctx context.Context, incidentID uuid.UUID) error {
	_, err := r.pool.Exec(ctx, `DELETE FROM timeline_events WHERE incident_id = $1`, incidentID)
	return err
}
