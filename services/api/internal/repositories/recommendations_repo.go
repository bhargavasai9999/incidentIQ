package repositories

import (
	"context"

	"github.com/google/uuid"
	"github.com/incidentiq/api/internal/models"
	"github.com/jackc/pgx/v5/pgxpool"
)

// RecommendationRepository manages suggested incident remediation actions.
type RecommendationRepository interface {
	CreateRecommendation(ctx context.Context, rec *models.Recommendation) (*models.Recommendation, error)
	BulkCreate(ctx context.Context, recs []*models.Recommendation) error
	GetRecommendations(ctx context.Context, incidentID uuid.UUID) ([]*models.Recommendation, error)
	DeleteForIncident(ctx context.Context, incidentID uuid.UUID) error
}

type pgRecommendationRepo struct {
	pool *pgxpool.Pool
}

// NewRecommendationRepository creates a PostgreSQL-backed RecommendationRepository.
func NewRecommendationRepository(pool *pgxpool.Pool) RecommendationRepository {
	return &pgRecommendationRepo{pool: pool}
}

func (r *pgRecommendationRepo) CreateRecommendation(ctx context.Context, rec *models.Recommendation) (*models.Recommendation, error) {
	risk := rec.Risk
	if risk == "" {
		risk = "low"
	}
	actionType := rec.ActionType
	if actionType == "" {
		actionType = "mitigation"
	}
	const q = `
		INSERT INTO recommendations (incident_id, recommendation, reasoning, confidence, risk, priority, action_type)
		VALUES ($1, $2, $3, $4, $5, $6, $7)
		RETURNING id, incident_id, recommendation, reasoning, confidence, risk, priority, action_type, created_at`

	var out models.Recommendation
	err := r.pool.QueryRow(ctx, q, rec.IncidentID, rec.Recommendation, rec.Reasoning, rec.Confidence, risk, rec.Priority, actionType).Scan(
		&out.ID, &out.IncidentID, &out.Recommendation, &out.Reasoning, &out.Confidence,
		&out.Risk, &out.Priority, &out.ActionType, &out.CreatedAt,
	)
	if err != nil {
		return nil, err
	}
	return &out, nil
}

func (r *pgRecommendationRepo) BulkCreate(ctx context.Context, recs []*models.Recommendation) error {
	for _, rec := range recs {
		if _, err := r.CreateRecommendation(ctx, rec); err != nil {
			return err
		}
	}
	return nil
}

func (r *pgRecommendationRepo) GetRecommendations(ctx context.Context, incidentID uuid.UUID) ([]*models.Recommendation, error) {
	const q = `
		SELECT id, incident_id, recommendation, reasoning, confidence, risk, priority, action_type, created_at
		FROM recommendations WHERE incident_id = $1 ORDER BY priority ASC, confidence DESC`

	rows, err := r.pool.Query(ctx, q, incidentID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	list := make([]*models.Recommendation, 0)
	for rows.Next() {
		var rec models.Recommendation
		if err := rows.Scan(
			&rec.ID, &rec.IncidentID, &rec.Recommendation, &rec.Reasoning, &rec.Confidence,
			&rec.Risk, &rec.Priority, &rec.ActionType, &rec.CreatedAt,
		); err != nil {
			return nil, err
		}
		list = append(list, &rec)
	}
	return list, rows.Err()
}

func (r *pgRecommendationRepo) DeleteForIncident(ctx context.Context, incidentID uuid.UUID) error {
	_, err := r.pool.Exec(ctx, `DELETE FROM recommendations WHERE incident_id = $1`, incidentID)
	return err
}
