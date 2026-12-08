package service_test

import (
	"context"
	"errors"
	"fmt"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	"github.com/yannick2009/yily/internal/authctx"
	"github.com/yannick2009/yily/internal/domain/model"
	"github.com/yannick2009/yily/internal/domain/types"
	"github.com/yannick2009/yily/internal/id"
	"github.com/yannick2009/yily/internal/repository"
	"github.com/yannick2009/yily/internal/service"
	"github.com/yannick2009/yily/internal/testutil"
	"gorm.io/gorm"
)

// newAuditService wires the real audit repository against an isolated database.
func newAuditService(t *testing.T) (*gorm.DB, service.AuditService) {
	t.Helper()

	db := testutil.NewDB(t)
	repo := repository.NewAuditRepository(db)
	return db, service.NewAuditService(repo)
}

// auditEvents returns every audit event in the database, oldest first.
func auditEvents(t *testing.T, db *gorm.DB) []model.AuditEvent {
	t.Helper()

	var events []model.AuditEvent
	require.NoError(t, db.Order("created_at ASC").Find(&events).Error)
	return events
}

// stubAuditRepo is an AuditRepository whose Create always fails, so repository
// error propagation can be exercised.
type stubAuditRepo struct {
	repository.AuditRepository
	createErr error
}

func (s *stubAuditRepo) Create(_ context.Context, _ *model.AuditEvent) error {
	return s.createErr
}

// timePtr returns a pointer to a time, for the optional From/To filters.
func timePtr(t time.Time) *time.Time { return &t }

func Test_AuditService_Record_ActorResolution(t *testing.T) {
	user := &model.User{ID: id.New(id.PrefixUser), Name: "Admin", Email: "admin@example.com"}
	session := &model.Session{ID: id.New(id.PrefixSession)}
	pat := &model.PersonalAccessToken{ID: id.New(id.PrefixPAT), Name: "CI"}

	patPrecedence := authctx.WithAuthenticatedIdentity(context.Background(), user, session)
	patPrecedence = authctx.WithAuthenticatedPAT(patPrecedence, user, pat)

	tests := []struct {
		name     string
		ctx      context.Context
		wantType string
		wantID   id.ID
		wantName string
	}{
		{"system", context.Background(), string(types.ActorTypeSystem), "", ""},
		{"session user", authctx.WithAuthenticatedIdentity(context.Background(), user, session), string(types.ActorTypeUser), user.ID, "Admin"},
		{"pat", authctx.WithAuthenticatedPAT(context.Background(), user, pat), string(types.ActorTypeToken), pat.ID, "CI"},
		{"pat precedence", patPrecedence, string(types.ActorTypeToken), pat.ID, "CI"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			db, svc := newAuditService(t)
			require.NoError(t, svc.Record(tt.ctx, types.ActionCreated, types.ResourceProject, id.New(id.PrefixProject), "P", nil))

			events := auditEvents(t, db)
			require.Len(t, events, 1)
			require.Equal(t, tt.wantType, events[0].ActorType)
			require.Equal(t, tt.wantID, events[0].ActorID)
			require.Equal(t, tt.wantName, events[0].ActorName)
		})
	}
}

func Test_AuditService_Record_Metadata(t *testing.T) {
	ctx := context.Background()
	db, svc := newAuditService(t)

	require.NoError(t, svc.Record(ctx, types.ActionCreated, types.ResourceProject, id.New(id.PrefixProject), "P", nil))
	require.NoError(t, svc.Record(ctx, types.ActionUpdated, types.ResourceProject, id.New(id.PrefixProject), "P", map[string]string{"b": "2", "a": "1"}))

	events := auditEvents(t, db)
	require.Len(t, events, 2)

	for i := range events {
		switch events[i].Action {
		case string(types.ActionCreated):
			require.Empty(t, events[i].Metadata, "nil metadata must serialize to empty")
		case string(types.ActionUpdated):
			require.Equal(t, `{"a":"1","b":"2"}`, events[i].Metadata, "map metadata must be valid JSON with sorted keys")
		}
	}
}

func Test_AuditService_Record_FieldsPersistedVerbatim(t *testing.T) {
	ctx := context.Background()
	db, svc := newAuditService(t)
	resourceID := id.New(id.PrefixVariable)

	require.NoError(t, svc.Record(ctx, types.ActionRevealed, types.ResourceVariable, resourceID, "API_KEY", nil))

	events := auditEvents(t, db)
	require.Len(t, events, 1)
	require.Equal(t, string(types.ActionRevealed), events[0].Action)
	require.Equal(t, string(types.ResourceVariable), events[0].ResourceType)
	require.Equal(t, resourceID, events[0].ResourceID)
	require.Equal(t, "API_KEY", events[0].ResourceName)
}

func Test_AuditService_Record_RepositoryError(t *testing.T) {
	boom := errors.New("boom")
	svc := service.NewAuditService(&stubAuditRepo{createErr: boom})

	err := svc.Record(context.Background(), types.ActionCreated, types.ResourceProject, id.New(id.PrefixProject), "P", nil)
	require.ErrorIs(t, err, boom)
}

func Test_AuditService_List_NewestFirst(t *testing.T) {
	db, svc := newAuditService(t)
	now := time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)

	require.NoError(t, db.Create(&model.AuditEvent{Action: "a", CreatedAt: now}).Error)
	require.NoError(t, db.Create(&model.AuditEvent{Action: "b", CreatedAt: now.Add(time.Hour)}).Error)
	require.NoError(t, db.Create(&model.AuditEvent{Action: "c", CreatedAt: now.Add(2 * time.Hour)}).Error)

	list, err := svc.List(context.Background(), service.AuditFilter{})
	require.NoError(t, err)
	require.Equal(t, int64(3), list.Total)
	require.Equal(t, []string{"c", "b", "a"},
		[]string{list.Events[0].Action, list.Events[1].Action, list.Events[2].Action})
}

func Test_AuditService_List_TieBreakByID(t *testing.T) {
	db, svc := newAuditService(t)
	now := time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)

	require.NoError(t, db.Create(&model.AuditEvent{ID: id.ID("AUDaaaaaaaaaaaa"), Action: "low", CreatedAt: now}).Error)
	require.NoError(t, db.Create(&model.AuditEvent{ID: id.ID("AUDzzzzzzzzzzzz"), Action: "high", CreatedAt: now}).Error)

	list, err := svc.List(context.Background(), service.AuditFilter{})
	require.NoError(t, err)
	require.Equal(t, []string{"high", "low"}, []string{list.Events[0].Action, list.Events[1].Action})
}

func Test_AuditService_List_Pagination(t *testing.T) {
	db, svc := newAuditService(t)
	now := time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)

	for i := 0; i < 5; i++ {
		require.NoError(t, db.Create(&model.AuditEvent{Action: fmt.Sprintf("a%d", i), CreatedAt: now.Add(time.Duration(i) * time.Minute)}).Error)
	}

	list, err := svc.List(context.Background(), service.AuditFilter{Limit: 2, Offset: 1})
	require.NoError(t, err)
	require.Equal(t, int64(5), list.Total, "Total is the filtered total, independent of the page")
	require.Len(t, list.Events, 2)
	require.Equal(t, "a3", list.Events[0].Action)
	require.Equal(t, "a2", list.Events[1].Action)
}

func Test_AuditService_List_Filters(t *testing.T) {
	db, svc := newAuditService(t)
	now := time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)

	seed := func(action, actorType, actorName, resourceName string, at time.Time) {
		require.NoError(t, db.Create(&model.AuditEvent{
			Action:       action,
			ActorType:    actorType,
			ActorName:    actorName,
			ResourceName: resourceName,
			CreatedAt:    at,
		}).Error)
	}
	seed("created", "user", "Admin", "project-a", now)
	seed("updated", "token", "CI", "api-key", now.Add(time.Hour))
	seed("deleted", "user", "Admin", "project-b", now.Add(2*time.Hour))

	tests := []struct {
		name   string
		filter service.AuditFilter
		want   []string
	}{
		{"search resource name", service.AuditFilter{Search: "project"}, []string{"deleted", "created"}},
		{"search actor name", service.AuditFilter{Search: "CI"}, []string{"updated"}},
		{"actor type user", service.AuditFilter{ActorType: "user"}, []string{"deleted", "created"}},
		{"actor type token", service.AuditFilter{ActorType: "token"}, []string{"updated"}},
		{"action", service.AuditFilter{Action: "updated"}, []string{"updated"}},
		{"from inclusive", service.AuditFilter{From: timePtr(now.Add(time.Hour))}, []string{"deleted", "updated"}},
		{"to exclusive", service.AuditFilter{To: timePtr(now.Add(time.Hour))}, []string{"created"}},
		{"combined", service.AuditFilter{ActorType: "user", Action: "deleted"}, []string{"deleted"}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			list, err := svc.List(context.Background(), tt.filter)
			require.NoError(t, err)

			got := make([]string, len(list.Events))
			for i, e := range list.Events {
				got[i] = e.Action
			}
			require.Equal(t, tt.want, got)
		})
	}
}

func Test_AuditService_List_Empty(t *testing.T) {
	_, svc := newAuditService(t)

	list, err := svc.List(context.Background(), service.AuditFilter{})
	require.NoError(t, err)
	require.Empty(t, list.Events)
	require.Zero(t, list.Total)
}

func Test_AuditService_Export(t *testing.T) {
	db, svc := newAuditService(t)
	now := time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)

	require.NoError(t, db.Create(&model.AuditEvent{Action: "created", ActorType: "user", CreatedAt: now}).Error)
	require.NoError(t, db.Create(&model.AuditEvent{Action: "updated", ActorType: "token", CreatedAt: now.Add(time.Hour)}).Error)
	require.NoError(t, db.Create(&model.AuditEvent{Action: "deleted", ActorType: "user", CreatedAt: now.Add(2 * time.Hour)}).Error)

	events, err := svc.Export(context.Background(), service.AuditFilter{})
	require.NoError(t, err)
	require.Len(t, events, 3)
	require.Equal(t, []string{"created", "updated", "deleted"},
		[]string{events[0].Action, events[1].Action, events[2].Action}, "export must be oldest first")

	// Filters apply to the export too.
	events, err = svc.Export(context.Background(), service.AuditFilter{ActorType: "token"})
	require.NoError(t, err)
	require.Len(t, events, 1)
	require.Equal(t, "updated", events[0].Action)
}
