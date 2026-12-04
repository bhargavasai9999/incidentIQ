package services

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"time"

	"github.com/incidentiq/api/internal/models"
	"github.com/incidentiq/api/internal/repositories"
	"go.uber.org/zap"
)

// ServiceDiscoveryService syncs service names discovered from Jaeger spans into PostgreSQL.
type ServiceDiscoveryService struct {
	repo      repositories.ServiceRepository
	jaegerURL string
	client    *http.Client
	logger    *zap.Logger
}

// NewServiceDiscoveryService creates a ServiceDiscoveryService.
func NewServiceDiscoveryService(repo repositories.ServiceRepository, jaegerURL string, logger *zap.Logger) *ServiceDiscoveryService {
	return &ServiceDiscoveryService{
		repo:      repo,
		jaegerURL: jaegerURL,
		client:    &http.Client{Timeout: 10 * time.Second},
		logger:    logger,
	}
}

type jaegerServicesResponse struct {
	Data []string `json:"data"`
}

// SyncFromJaeger fetches all services known to Jaeger and upserts them in PostgreSQL.
func (s *ServiceDiscoveryService) SyncFromJaeger(ctx context.Context) ([]*models.Service, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, s.jaegerURL+"/api/services", nil)
	if err != nil {
		return nil, err
	}
	resp, err := s.client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("query jaeger services: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("jaeger returned status %d", resp.StatusCode)
	}

	var parsed jaegerServicesResponse
	if err := json.NewDecoder(resp.Body).Decode(&parsed); err != nil {
		return nil, fmt.Errorf("decode jaeger services: %w", err)
	}

	out := make([]*models.Service, 0, len(parsed.Data))
	for _, name := range parsed.Data {
		if name == "" || name == "jaeger-all-in-one" || name == "jaeger-query" {
			continue
		}
		svc, err := s.repo.UpsertService(ctx, &models.UpsertServiceRequest{
			Name:        name,
			DisplayName: name,
			Metadata:    json.RawMessage(`{"discovered_by":"jaeger"}`),
		})
		if err != nil {
			if s.logger != nil {
				s.logger.Warn("failed to upsert discovered service", zap.String("service", name), zap.Error(err))
			}
			continue
		}
		out = append(out, svc)
	}
	return out, nil
}
