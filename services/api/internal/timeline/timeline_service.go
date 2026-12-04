package timeline

import (
	"context"
	"encoding/json"
	"fmt"
	"sort"

	"github.com/google/uuid"
	"github.com/incidentiq/api/internal/models"
	"github.com/incidentiq/api/internal/repositories"
)

// TimelineService reconstructs chronological incident timelines from raw evidence events.
type TimelineService struct {
	incidentRepo repositories.IncidentRepository
	timelineRepo repositories.TimelineRepository
}

// NewTimelineService creates a TimelineService.
func NewTimelineService(incidentRepo repositories.IncidentRepository, timelineRepo repositories.TimelineRepository) *TimelineService {
	return &TimelineService{
		incidentRepo: incidentRepo,
		timelineRepo: timelineRepo,
	}
}

// Reconstruct converts raw incident events into an ordered, significance-scored timeline.
func (s *TimelineService) Reconstruct(ctx context.Context, incidentID uuid.UUID) ([]*models.TimelineEvent, error) {
	events, err := s.incidentRepo.GetEvents(ctx, incidentID)
	if err != nil {
		return nil, fmt.Errorf("load incident events: %w", err)
	}

	sort.Slice(events, func(i, j int) bool {
		return events[i].EventTime.Before(events[j].EventTime)
	})

	if err := s.timelineRepo.DeleteForIncident(ctx, incidentID); err != nil {
		return nil, fmt.Errorf("clear prior timeline: %w", err)
	}

	entries := make([]*models.TimelineEvent, 0, len(events))
	for _, ev := range events {
		sig := scoreEventSignificance(ev.EventType, ev.Severity)
		desc := describeEvent(ev)
		entries = append(entries, &models.TimelineEvent{
			IncidentID:   incidentID,
			Timestamp:    ev.EventTime,
			Description:  desc,
			Source:       ev.Source,
			EventType:    ev.EventType,
			Significance: sig,
			Metadata:     ev.Payload,
		})
	}

	if err := s.timelineRepo.BulkCreate(ctx, entries); err != nil {
		return nil, fmt.Errorf("persist timeline events: %w", err)
	}
	return s.timelineRepo.GetTimeline(ctx, incidentID)
}

func scoreEventSignificance(eventType, severity string) int {
	switch eventType {
	case "user_impact", "outage":
		return 10
	case "error_spike", "latency_anomaly":
		return 9
	case "deployment", "config_change":
		return 8
	case "cascade_failure", "dependency_failure", "resource_saturation":
		return 7
	case "recovery":
		return 6
	}
	if severity == "critical" {
		return 9
	}
	if severity == "high" {
		return 7
	}
	return 4
}

func describeEvent(ev *models.IncidentEvent) string {
	var payloadMap map[string]interface{}
	if err := json.Unmarshal(ev.Payload, &payloadMap); err == nil {
		if msg, ok := payloadMap["message"].(string); ok && msg != "" {
			return msg
		}
		if svc, ok := payloadMap["service"].(string); ok && svc != "" {
			return fmt.Sprintf("[%s] %s on %s", ev.Source, ev.EventType, svc)
		}
	}
	return fmt.Sprintf("[%s] %s", ev.Source, ev.EventType)
}
