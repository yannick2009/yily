package testutil

import (
	"context"
	"encoding/json"
	"strings"
	"sync"
	"time"

	"github.com/yannick2009/yily/internal/authctx"
	"github.com/yannick2009/yily/internal/domain/model"
	"github.com/yannick2009/yily/internal/domain/types"
	"github.com/yannick2009/yily/internal/id"
	"github.com/yannick2009/yily/internal/service"
)

// RecordingAudit is an in-memory service.AuditService that keeps every event
// for assertions instead of writing it to the database. It is safe for
// concurrent use.
type RecordingAudit struct {
	mu     sync.Mutex
	events []model.AuditEvent
}

// RecordingAudit implements the production audit contract, so it can be passed
// to any service constructor that expects a service.AuditService.
var _ service.AuditService = (*RecordingAudit)(nil)

// NewRecordingAudit creates an empty RecordingAudit.
func NewRecordingAudit() *RecordingAudit {
	return &RecordingAudit{}
}

// Record appends an event attributed to the actor found in ctx, mirroring the
// production audit service. Metadata is serialized as JSON.
func (r *RecordingAudit) Record(ctx context.Context, action types.Action, resourceType types.ResourceType, resourceID id.ID, resourceName string, metadata map[string]string) error {
	var metadataJSON string
	if len(metadata) > 0 {
		if raw, err := json.Marshal(metadata); err == nil {
			metadataJSON = string(raw)
		}
	}

	actor := authctx.ActorFromContext(ctx)

	r.mu.Lock()
	defer r.mu.Unlock()
	r.events = append(r.events, model.AuditEvent{
		ID:           id.New(id.PrefixAudit),
		CreatedAt:    time.Now().UTC(),
		ActorType:    string(actor.Type),
		ActorID:      actor.ID,
		ActorName:    actor.Name,
		Action:       string(action),
		ResourceType: string(resourceType),
		ResourceID:   resourceID,
		ResourceName: resourceName,
		Metadata:     metadataJSON,
	})
	return nil
}

// Events returns a copy of the recorded events in insertion (call) order.
// Mutating the returned slice does not affect the recorder.
func (r *RecordingAudit) Events() []model.AuditEvent {
	r.mu.Lock()
	defer r.mu.Unlock()
	out := make([]model.AuditEvent, len(r.events))
	copy(out, r.events)
	return out
}

// Reset forgets every recorded event, keeping the recorder usable.
func (r *RecordingAudit) Reset() {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.events = nil
}

// List returns the matching events newest first, with the total before paging.
func (r *RecordingAudit) List(_ context.Context, filter service.AuditFilter) (*service.AuditList, error) {
	matched := r.filtered(filter)
	total := int64(len(matched))
	for i, j := 0, len(matched)-1; i < j; i, j = i+1, j-1 {
		matched[i], matched[j] = matched[j], matched[i]
	}
	return &service.AuditList{Events: page(matched, filter.Limit, filter.Offset), Total: total}, nil
}

// Export returns the matching events oldest first, mirroring the production
// export path.
func (r *RecordingAudit) Export(_ context.Context, filter service.AuditFilter) ([]model.AuditEvent, error) {
	return r.filtered(filter), nil
}

// filtered returns a copy of the events matching the supported filter fields.
func (r *RecordingAudit) filtered(filter service.AuditFilter) []model.AuditEvent {
	r.mu.Lock()
	defer r.mu.Unlock()

	out := make([]model.AuditEvent, 0, len(r.events))
	for _, event := range r.events {
		if filter.ActorType != "" && event.ActorType != filter.ActorType {
			continue
		}
		if filter.Action != "" && event.Action != filter.Action {
			continue
		}
		if filter.From != nil && event.CreatedAt.Before(*filter.From) {
			continue
		}
		if filter.To != nil && !event.CreatedAt.Before(*filter.To) {
			continue
		}
		if filter.Search != "" &&
			!strings.Contains(strings.ToLower(event.ResourceName), strings.ToLower(filter.Search)) &&
			!strings.Contains(strings.ToLower(event.ActorName), strings.ToLower(filter.Search)) {
			continue
		}
		out = append(out, event)
	}
	return out
}

// page applies limit and offset to a slice.
func page(events []model.AuditEvent, limit, offset int) []model.AuditEvent {
	if offset >= len(events) {
		return nil
	}
	events = events[offset:]
	if limit > 0 && limit < len(events) {
		events = events[:limit]
	}
	return events
}
