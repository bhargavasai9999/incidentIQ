package repositories

import (
	"context"
	"encoding/json"
	"errors"

	"github.com/google/uuid"
	"github.com/incidentiq/api/internal/models"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

var ErrNotFound = errors.New("record not found")

// ServiceRepository defines persistence operations for discovered services.
type ServiceRepository interface {
	UpsertService(ctx context.Context, req *models.UpsertServiceRequest) (*models.Service, error)
	GetService(ctx context.Context, id uuid.UUID) (*models.Service, error)
	GetServiceByName(ctx context.Context, name string) (*models.Service, error)
	ListServices(ctx context.Context) ([]*models.Service, error)
	UpdateLastSeen(ctx context.Context, id uuid.UUID) error
	DeleteService(ctx context.Context, id uuid.UUID) error
	CountServices(ctx context.Context) (int64, error)
}

type pgServiceRepo struct {
	pool *pgxpool.Pool
}

// NewServiceRepository creates a PostgreSQL-backed ServiceRepository.
func NewServiceRepository(pool *pgxpool.Pool) ServiceRepository {
	return &pgServiceRepo{pool: pool}
}

func (r *pgServiceRepo) UpsertService(ctx context.Context, req *models.UpsertServiceRequest) (*models.Service, error) {
	displayName := req.DisplayName
	if displayName == "" {
		displayName = req.Name
	}
	tier := req.Tier
	if tier <= 0 {
		tier = 2
	}
	meta := req.Metadata
	if len(meta) == 0 {
		meta = json.RawMessage(`{}`)
	}

	const q = `
		INSERT INTO services (name, display_name, description, team, tier, metadata)
		VALUES ($1, $2, $3, $4, $5, $6)
		ON CONFLICT (name) DO UPDATE
		SET last_seen = NOW(),
		    display_name = CASE WHEN EXCLUDED.display_name <> '' THEN EXCLUDED.display_name ELSE services.display_name END,
		    description = CASE WHEN EXCLUDED.description <> '' THEN EXCLUDED.description ELSE services.description END,
		    team = CASE WHEN EXCLUDED.team <> '' THEN EXCLUDED.team ELSE services.team END,
		    metadata = CASE WHEN EXCLUDED.metadata <> '{}'::jsonb THEN EXCLUDED.metadata ELSE services.metadata END,
		    updated_at = NOW()
		RETURNING id, name, display_name, description, team, tier, first_seen, last_seen, metadata, created_at, updated_at`

	var s models.Service
	err := r.pool.QueryRow(ctx, q, req.Name, displayName, req.Description, req.Team, tier, meta).Scan(
		&s.ID, &s.Name, &s.DisplayName, &s.Description, &s.Team, &s.Tier,
		&s.FirstSeen, &s.LastSeen, &s.Metadata, &s.CreatedAt, &s.UpdatedAt,
	)
	if err != nil {
		return nil, err
	}
	return &s, nil
}

func (r *pgServiceRepo) GetService(ctx context.Context, id uuid.UUID) (*models.Service, error) {
	const q = `SELECT id, name, display_name, description, team, tier, first_seen, last_seen, metadata, created_at, updated_at FROM services WHERE id = $1`
	var s models.Service
	err := r.pool.QueryRow(ctx, q, id).Scan(
		&s.ID, &s.Name, &s.DisplayName, &s.Description, &s.Team, &s.Tier,
		&s.FirstSeen, &s.LastSeen, &s.Metadata, &s.CreatedAt, &s.UpdatedAt,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	return &s, err
}

func (r *pgServiceRepo) GetServiceByName(ctx context.Context, name string) (*models.Service, error) {
	const q = `SELECT id, name, display_name, description, team, tier, first_seen, last_seen, metadata, created_at, updated_at FROM services WHERE name = $1`
	var s models.Service
	err := r.pool.QueryRow(ctx, q, name).Scan(
		&s.ID, &s.Name, &s.DisplayName, &s.Description, &s.Team, &s.Tier,
		&s.FirstSeen, &s.LastSeen, &s.Metadata, &s.CreatedAt, &s.UpdatedAt,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	return &s, err
}

func (r *pgServiceRepo) ListServices(ctx context.Context) ([]*models.Service, error) {
	const q = `SELECT id, name, display_name, description, team, tier, first_seen, last_seen, metadata, created_at, updated_at FROM services ORDER BY last_seen DESC`
	rows, err := r.pool.Query(ctx, q)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	services := make([]*models.Service, 0)
	for rows.Next() {
		var s models.Service
		if err := rows.Scan(
			&s.ID, &s.Name, &s.DisplayName, &s.Description, &s.Team, &s.Tier,
			&s.FirstSeen, &s.LastSeen, &s.Metadata, &s.CreatedAt, &s.UpdatedAt,
		); err != nil {
			return nil, err
		}
		services = append(services, &s)
	}
	return services, rows.Err()
}

func (r *pgServiceRepo) UpdateLastSeen(ctx context.Context, id uuid.UUID) error {
	_, err := r.pool.Exec(ctx, `UPDATE services SET last_seen = NOW(), updated_at = NOW() WHERE id = $1`, id)
	return err
}

func (r *pgServiceRepo) DeleteService(ctx context.Context, id uuid.UUID) error {
	_, err := r.pool.Exec(ctx, `DELETE FROM services WHERE id = $1`, id)
	return err
}

func (r *pgServiceRepo) CountServices(ctx context.Context) (int64, error) {
	var count int64
	err := r.pool.QueryRow(ctx, `SELECT COUNT(*) FROM services`).Scan(&count)
	return count, err
}
