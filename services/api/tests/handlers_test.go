package tests

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/incidentiq/api/internal/api"
	"github.com/incidentiq/api/internal/handlers"
	"github.com/incidentiq/api/internal/incidents"
	"github.com/incidentiq/api/internal/models"
	"github.com/incidentiq/api/internal/repositories"
	"github.com/incidentiq/api/internal/topology"
	"go.uber.org/zap"
)

type mockServiceRepo struct {
	items map[uuid.UUID]*models.Service
}

func (m *mockServiceRepo) UpsertService(_ context.Context, req *models.UpsertServiceRequest) (*models.Service, error) {
	s := &models.Service{ID: uuid.New(), Name: req.Name, DisplayName: req.Name, LastSeen: time.Now()}
	m.items[s.ID] = s
	return s, nil
}
func (m *mockServiceRepo) GetService(_ context.Context, id uuid.UUID) (*models.Service, error) {
	if s, ok := m.items[id]; ok {
		return s, nil
	}
	return nil, repositories.ErrNotFound
}
func (m *mockServiceRepo) GetServiceByName(_ context.Context, name string) (*models.Service, error) {
	for _, s := range m.items {
		if s.Name == name {
			return s, nil
		}
	}
	return nil, repositories.ErrNotFound
}
func (m *mockServiceRepo) ListServices(_ context.Context) ([]*models.Service, error) {
	out := make([]*models.Service, 0, len(m.items))
	for _, s := range m.items {
		out = append(out, s)
	}
	return out, nil
}
func (m *mockServiceRepo) UpdateLastSeen(_ context.Context, _ uuid.UUID) error { return nil }
func (m *mockServiceRepo) DeleteService(_ context.Context, _ uuid.UUID) error  { return nil }
func (m *mockServiceRepo) CountServices(_ context.Context) (int64, error)      { return int64(len(m.items)), nil }

type mockIncidentRepo struct {
	items  map[uuid.UUID]*models.Incident
	events map[uuid.UUID][]*models.IncidentEvent
}

func (m *mockIncidentRepo) CreateIncident(_ context.Context, req *models.CreateIncidentRequest) (*models.Incident, error) {
	inc := &models.Incident{
		ID:               uuid.New(),
		IncidentNumber:   len(m.items) + 1,
		Title:            req.Title,
		Description:      req.Description,
		Severity:         req.Severity,
		Status:           "open",
		AffectedServices: req.AffectedServices,
		StartedAt:        time.Now(),
	}
	m.items[inc.ID] = inc
	return inc, nil
}
func (m *mockIncidentRepo) GetIncident(_ context.Context, id uuid.UUID) (*models.Incident, error) {
	if inc, ok := m.items[id]; ok {
		return inc, nil
	}
	return nil, repositories.ErrNotFound
}
func (m *mockIncidentRepo) ListIncidents(_ context.Context, _, _ string, _, _ int) ([]*models.Incident, error) {
	out := make([]*models.Incident, 0, len(m.items))
	for _, inc := range m.items {
		out = append(out, inc)
	}
	return out, nil
}
func (m *mockIncidentRepo) FindSimilarIncidents(_ context.Context, _ []string, _ uuid.UUID, _ int) ([]*models.Incident, error) {
	return nil, nil
}
func (m *mockIncidentRepo) UpdateStatus(_ context.Context, id uuid.UUID, status string) error {
	if inc, ok := m.items[id]; ok {
		inc.Status = status
		return nil
	}
	return repositories.ErrNotFound
}
func (m *mockIncidentRepo) UpdateConfidence(_ context.Context, id uuid.UUID, c float64) error {
	if inc, ok := m.items[id]; ok {
		inc.Confidence = c
		return nil
	}
	return repositories.ErrNotFound
}
func (m *mockIncidentRepo) Resolve(_ context.Context, id uuid.UUID) error {
	return m.UpdateStatus(context.Background(), id, "resolved")
}
func (m *mockIncidentRepo) AddEvent(_ context.Context, ev *models.IncidentEvent) (*models.IncidentEvent, error) {
	ev.ID = uuid.New()
	m.events[ev.IncidentID] = append(m.events[ev.IncidentID], ev)
	return ev, nil
}
func (m *mockIncidentRepo) GetEvents(_ context.Context, id uuid.UUID) ([]*models.IncidentEvent, error) {
	return m.events[id], nil
}
func (m *mockIncidentRepo) CountOpen(_ context.Context) (int64, error) { return int64(len(m.items)), nil }

type mockDepsRepo struct{}

func (m *mockDepsRepo) UpsertDependency(_ context.Context, s, t uuid.UUID, p string, c, e int64, l float64) (*models.ServiceDependency, error) {
	return &models.ServiceDependency{SourceServiceID: s, TargetServiceID: t, Protocol: p}, nil
}
func (m *mockDepsRepo) GetAll(_ context.Context) ([]*models.ServiceDependency, error) {
	return []*models.ServiceDependency{}, nil
}
func (m *mockDepsRepo) GetDownstream(_ context.Context, _ uuid.UUID) ([]*models.ServiceDependency, error) {
	return nil, nil
}
func (m *mockDepsRepo) GetUpstream(_ context.Context, _ uuid.UUID) ([]*models.ServiceDependency, error) {
	return nil, nil
}
func (m *mockDepsRepo) UpsertBaseline(_ context.Context, _ uuid.UUID, _ *models.UpsertBaselineRequest) (*models.ServiceBaseline, error) {
	return nil, nil
}
func (m *mockDepsRepo) GetBaseline(_ context.Context, _ uuid.UUID, _ string) (*models.ServiceBaseline, error) {
	return nil, repositories.ErrNotFound
}

func newTestRouter() (http.Handler, *mockIncidentRepo) {
	svcRepo := &mockServiceRepo{items: map[uuid.UUID]*models.Service{}}
	incRepo := &mockIncidentRepo{items: map[uuid.UUID]*models.Incident{}, events: map[uuid.UUID][]*models.IncidentEvent{}}
	depsRepo := &mockDepsRepo{}
	logger := zap.NewNop()
	topoSvc := topology.NewTopologyService(svcRepo, depsRepo, logger)
	incSvc := incidents.NewIncidentService(incRepo, svcRepo, topoSvc, nil, logger)

	deps := &handlers.Deps{
		Logger:         logger,
		ServiceRepo:    svcRepo,
		IncidentRepo:   incRepo,
		DependencyRepo: depsRepo,
		TopologySvc:    topoSvc,
		IncidentSvc:    incSvc,
	}
	return api.NewRouter(deps, 5*time.Second), incRepo
}

func TestHandlers_HealthAndIncidents(t *testing.T) {
	router, incRepo := newTestRouter()

	t.Run("GET /health returns 200", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/health", nil)
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("expected 200, got %d", rec.Code)
		}
	})

	t.Run("POST /api/v1/incidents validates missing title", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodPost, "/api/v1/incidents", bytes.NewBufferString(`{"severity":"high"}`))
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)
		if rec.Code != http.StatusBadRequest {
			t.Fatalf("expected 400, got %d", rec.Code)
		}
	})

	t.Run("POST /api/v1/incidents creates incident and returns 201", func(t *testing.T) {
		body := `{"title":"Payment DB timeout","severity":"critical","affected_services":["payment-service"]}`
		req := httptest.NewRequest(http.MethodPost, "/api/v1/incidents", bytes.NewBufferString(body))
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)
		if rec.Code != http.StatusCreated {
			t.Fatalf("expected 201, got %d: %s", rec.Code, rec.Body.String())
		}
		var created models.Incident
		if err := json.NewDecoder(rec.Body).Decode(&created); err != nil {
			t.Fatalf("decode response: %v", err)
		}
		if created.Title != "Payment DB timeout" {
			t.Fatalf("unexpected title %q", created.Title)
		}

		// Confidence endpoint returns weighted score for created incident
		incRepo.events[created.ID] = []*models.IncidentEvent{
			{Source: "traces", EventType: "error_spike", Payload: json.RawMessage(`{}`)},
		}
		confReq := httptest.NewRequest(http.MethodGet, "/api/v1/incidents/"+created.ID.String()+"/confidence", nil)
		confRec := httptest.NewRecorder()
		router.ServeHTTP(confRec, confReq)
		if confRec.Code != http.StatusOK {
			t.Fatalf("expected 200 from confidence, got %d", confRec.Code)
		}
		var score models.ConfidenceScore
		_ = json.NewDecoder(confRec.Body).Decode(&score)
		if score.Overall != 30 {
			t.Fatalf("expected confidence 30, got %.1f", score.Overall)
		}
	})

	t.Run("GET /api/v1/incidents/{id} invalid UUID returns 400", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/api/v1/incidents/not-a-uuid", nil)
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)
		if rec.Code != http.StatusBadRequest {
			t.Fatalf("expected 400, got %d", rec.Code)
		}
	})
}
