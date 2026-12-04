package repositories

import (
	"context"
	"encoding/json"

	"github.com/google/uuid"
	"github.com/incidentiq/api/internal/models"
	"github.com/jackc/pgx/v5/pgxpool"
)

// HypothesisRepository persists ranked root-cause hypotheses for incidents.
type HypothesisRepository interface {
	CreateHypothesis(ctx context.Context, h *models.Hypothesis) (*models.Hypothesis, error)
	BulkCreate(ctx context.Context, hs []*models.Hypothesis) error
	GetHypotheses(ctx context.Context, incidentID uuid.UUID) ([]*models.Hypothesis, error)
	DeleteForIncident(ctx context.Context, incidentID uuid.UUID) error
}

type pgHypothesisRepo struct {
	pool *pgxpool.Pool
}

// NewHypothesisRepository creates a PostgreSQL-backed HypothesisRepository.
func NewHypothesisRepository(pool *pgxpool.Pool) HypothesisRepository {
	return &pgHypothesisRepo{pool: pool}
}

func (r *pgHypothesisRepo) CreateHypothesis(ctx context.Context, h *models.Hypothesis) (*models.Hypothesis, error) {
	ev := h.Evidence
	if len(ev) == 0 {
		ev = json.RawMessage(`[]`)
	}
	const q = `
		INSERT INTO hypotheses (incident_id, hypothesis, confidence, evidence, reasoning, rank)
		VALUES ($1, $2, $3, $4, $5, $6)
		RETURNING id, incident_id, hypothesis, confidence, evidence, reasoning, rank, created_at`

	var out models.Hypothesis
	err := r.pool.QueryRow(ctx, q, h.IncidentID, h.Hypothesis, h.Confidence, ev, h.Reasoning, h.Rank).Scan(
		&out.ID, &out.IncidentID, &out.Hypothesis, &out.Confidence, &out.Evidence,
		&out.Reasoning, &out.Rank, &out.CreatedAt,
	)
	if err != nil {
		return nil, err
	}
	return &out, nil
}

func (r *pgHypothesisRepo) BulkCreate(ctx context.Context, hs []*models.Hypothesis) error {
	for _, h := range hs {
		if _, err := r.CreateHypothesis(ctx, h); err != nil {
			return err
		}
	}
	return nil
}

func (r *pgHypothesisRepo) GetHypotheses(ctx context.Context, incidentID uuid.UUID) ([]*models.Hypothesis, error) {
	const q = `
		SELECT id, incident_id, hypothesis, confidence, evidence, reasoning, rank, created_at
		FROM hypotheses WHERE incident_id = $1 ORDER BY confidence DESC, rank ASC`

	rows, err := r.pool.Query(ctx, q, incidentID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	list := make([]*models.Hypothesis, 0)
	for rows.Next() {
		var h models.Hypothesis
		if err := rows.Scan(
			&h.ID, &h.IncidentID, &h.Hypothesis, &h.Confidence, &h.Evidence,
			&h.Reasoning, &h.Rank, &h.CreatedAt,
		); err != nil {
			return nil, err
		}
		list = append(list, &h)
	}
	return list, rows.Err()
}

func (r *pgHypothesisRepo) DeleteForIncident(ctx context.Context, incidentID uuid.UUID) error {
	_, err := r.pool.Exec(ctx, `DELETE FROM hypotheses WHERE incident_id = $1`, incidentID)
	return err
}
