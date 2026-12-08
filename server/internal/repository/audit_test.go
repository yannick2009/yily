package repository_test

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	"github.com/yannick2009/yily/internal/domain/model"
	"github.com/yannick2009/yily/internal/domain/types"
	"github.com/yannick2009/yily/internal/id"
	"github.com/yannick2009/yily/internal/repository"
	"github.com/yannick2009/yily/internal/testutil"
)

func Test_AuditRepository_List_ReturnsNewestFirstWithIDTieBreak(t *testing.T) {
	t.Parallel()

	db := testutil.NewDB(t)
	audits := repository.NewAuditRepository(db)
	ctx := context.Background()

	base := time.Date(2026, time.January, 1, 12, 0, 0, 0, time.UTC)
	older := createAuditEvent(t, audits, base, types.ActorTypeUser, types.ActionCreated, "Alice", "Production API")
	tieA := createAuditEvent(t, audits, base.Add(time.Hour), types.ActorTypeToken, types.ActionDeleted, "Bob", "staging api")
	tieB := createAuditEvent(t, audits, base.Add(time.Hour), types.ActorTypeSystem, types.ActionUpdated, "", "sandbox")
	newer := createAuditEvent(t, audits, base.Add(2*time.Hour), types.ActorTypeUser, types.ActionDeleted, "Alice", "prod")

	events, total, err := audits.List(ctx, repository.AuditListFilter{Limit: 10})
	require.NoError(t, err)
	require.Equal(t, int64(4), total)

	high, low := tieA.ID, tieB.ID
	if low > high {
		low, high = high, low
	}
	require.Equal(t, []id.ID{newer.ID, high, low, older.ID}, auditIDs(events),
		"events must be newest first, with equal timestamps ordered by descending ID")
}

func Test_AuditRepository_List_AppliesFilters(t *testing.T) {
	t.Parallel()

	db := testutil.NewDB(t)
	audits := repository.NewAuditRepository(db)
	ctx := context.Background()

	base := time.Date(2026, time.January, 1, 12, 0, 0, 0, time.UTC)
	first := createAuditEvent(t, audits, base, types.ActorTypeUser, types.ActionCreated, "Alice", "Production API")
	second := createAuditEvent(t, audits, base.Add(time.Hour), types.ActorTypeToken, types.ActionDeleted, "Bob", "staging api")
	third := createAuditEvent(t, audits, base.Add(2*time.Hour), types.ActorTypeUser, types.ActionDeleted, "Alice", "prod")

	from := second.CreatedAt
	to := second.CreatedAt

	tests := []struct {
		name   string
		filter repository.AuditListFilter
		want   []id.ID
	}{
		{
			"search matches resource names case-insensitively",
			repository.AuditListFilter{Search: "api", Limit: 10},
			[]id.ID{second.ID, first.ID},
		},
		{
			"search matches actor names",
			repository.AuditListFilter{Search: "alice", Limit: 10},
			[]id.ID{third.ID, first.ID},
		},
		{
			"actor type",
			repository.AuditListFilter{ActorType: string(types.ActorTypeUser), Limit: 10},
			[]id.ID{third.ID, first.ID},
		},
		{
			"action",
			repository.AuditListFilter{Action: string(types.ActionDeleted), Limit: 10},
			[]id.ID{third.ID, second.ID},
		},
		{
			"from is inclusive",
			repository.AuditListFilter{From: &from, Limit: 10},
			[]id.ID{third.ID, second.ID},
		},
		{
			"to is exclusive",
			repository.AuditListFilter{To: &to, Limit: 10},
			[]id.ID{first.ID},
		},
		{
			"filters combine",
			repository.AuditListFilter{ActorType: string(types.ActorTypeUser), Action: string(types.ActionDeleted), Limit: 10},
			[]id.ID{third.ID},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			events, total, err := audits.List(ctx, tt.filter)
			require.NoError(t, err)
			require.Equal(t, tt.want, auditIDs(events))
			require.Equal(t, int64(len(tt.want)), total)
		})
	}
}

func Test_AuditRepository_List_PaginatesAndReportsTotal(t *testing.T) {
	t.Parallel()

	db := testutil.NewDB(t)
	audits := repository.NewAuditRepository(db)
	ctx := context.Background()

	base := time.Date(2026, time.January, 1, 12, 0, 0, 0, time.UTC)
	oldest := createAuditEvent(t, audits, base, types.ActorTypeUser, types.ActionCreated, "Alice", "first")
	middle := createAuditEvent(t, audits, base.Add(time.Hour), types.ActorTypeUser, types.ActionCreated, "Alice", "second")
	createAuditEvent(t, audits, base.Add(2*time.Hour), types.ActorTypeUser, types.ActionCreated, "Alice", "third")

	events, total, err := audits.List(ctx, repository.AuditListFilter{Limit: 1, Offset: 1})
	require.NoError(t, err)
	require.Equal(t, int64(3), total, "the total must count every matching event, not just the page")
	require.Equal(t, []id.ID{middle.ID}, auditIDs(events))

	events, total, err = audits.List(ctx, repository.AuditListFilter{Limit: 2, Offset: 1})
	require.NoError(t, err)
	require.Equal(t, int64(3), total)
	require.Equal(t, []id.ID{middle.ID, oldest.ID}, auditIDs(events), "offset pages follow the newest-first order")
}

func Test_AuditRepository_ListAll_ReturnsOldestFirstWithoutPagination(t *testing.T) {
	t.Parallel()

	db := testutil.NewDB(t)
	audits := repository.NewAuditRepository(db)
	ctx := context.Background()

	base := time.Date(2026, time.January, 1, 12, 0, 0, 0, time.UTC)
	first := createAuditEvent(t, audits, base, types.ActorTypeUser, types.ActionCreated, "Alice", "Production API")
	tieA := createAuditEvent(t, audits, base.Add(time.Hour), types.ActorTypeUser, types.ActionCreated, "Alice", "staging api")
	tieB := createAuditEvent(t, audits, base.Add(time.Hour), types.ActorTypeUser, types.ActionCreated, "Alice", "sandbox")
	last := createAuditEvent(t, audits, base.Add(2*time.Hour), types.ActorTypeUser, types.ActionCreated, "Alice", "prod")

	high, low := tieA.ID, tieB.ID
	if low > high {
		low, high = high, low
	}

	// Limit and Offset are ignored by ListAll: every event is returned, oldest
	// first, with equal timestamps ordered by ascending ID.
	events, err := audits.ListAll(ctx, repository.AuditListFilter{Limit: 1, Offset: 1})
	require.NoError(t, err)
	require.Equal(t, []id.ID{first.ID, low, high, last.ID}, auditIDs(events))

	events, err = audits.ListAll(ctx, repository.AuditListFilter{Search: "api"})
	require.NoError(t, err)
	require.Equal(t, []id.ID{first.ID, tieA.ID}, auditIDs(events), "filters still apply to ListAll")
}

// createAuditEvent persists an audit event with an explicit creation timestamp.
func createAuditEvent(
	t *testing.T,
	audits repository.AuditRepository,
	createdAt time.Time,
	actorType types.ActorType,
	action types.Action,
	actorName string,
	resourceName string,
) *model.AuditEvent {
	t.Helper()

	event := &model.AuditEvent{
		CreatedAt:    createdAt,
		ActorType:    string(actorType),
		ActorName:    actorName,
		Action:       string(action),
		ResourceType: string(types.ResourceVariable),
		ResourceName: resourceName,
	}
	require.NoError(t, audits.Create(context.Background(), event))
	return event
}

// auditIDs returns the ID of each given event in its current order.
func auditIDs(events []model.AuditEvent) []id.ID {
	eventIDs := make([]id.ID, 0, len(events))
	for _, event := range events {
		eventIDs = append(eventIDs, event.ID)
	}
	return eventIDs
}
