package service_test

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/yannick2009/yily/internal/domain/model"
	"github.com/yannick2009/yily/internal/domain/types"
	"github.com/yannick2009/yily/internal/id"
	"github.com/yannick2009/yily/internal/repository"
	"github.com/yannick2009/yily/internal/service"
	"github.com/yannick2009/yily/internal/testutil"
)

// newTagService wires the real tag repository with a recording audit service.
func newTagService(t *testing.T) (*testutil.Fixtures, service.TagService, *testutil.RecordingAudit) {
	t.Helper()

	fx := testutil.NewFixtures(t, testutil.NewDB(t))
	audit := testutil.NewRecordingAudit()
	svc := service.NewTagService(fx.Tags, audit)
	return fx, svc, audit
}

// stubTagRepo is a TagRepository that returns a scripted sequence of errors
// from Create, so the batch abort path can be exercised deterministically.
type stubTagRepo struct {
	repository.TagRepository
	createResults []error
	calls         int
}

func (s *stubTagRepo) Create(_ context.Context, _ *model.Tag) error {
	i := s.calls
	s.calls++
	if i < len(s.createResults) {
		return s.createResults[i]
	}
	return nil
}

func Test_TagService_Create(t *testing.T) {
	ctx := context.Background()
	fx, svc, audit := newTagService(t)
	project := fx.Project()

	tag, err := svc.Create(ctx, project.ID, "backend")
	require.NoError(t, err)
	require.True(t, id.Match(id.PrefixTag, tag.ID.String()))
	require.Equal(t, "backend", tag.Name)
	require.Equal(t, project.ID, tag.ProjectID)

	events := audit.Events()
	require.Len(t, events, 1)
	require.Equal(t, string(types.ActionCreated), events[0].Action)
	require.Equal(t, string(types.ResourceTag), events[0].ResourceType)
	require.Equal(t, tag.ID, events[0].ResourceID)

	// Duplicate name in the same project is rejected.
	_, err = svc.Create(ctx, project.ID, "backend")
	require.ErrorIs(t, err, repository.ErrTagNameAlreadyExists)

	// The same name in another project is allowed.
	other := fx.ProjectNamed("other")
	tag, err = svc.Create(ctx, other.ID, "backend")
	require.NoError(t, err)
	require.Equal(t, other.ID, tag.ProjectID)
}

func Test_TagService_CreateBatch(t *testing.T) {
	ctx := context.Background()
	fx, svc, _ := newTagService(t)
	project := fx.Project()

	// Trims, drops empties and deduplicates case-sensitively, preserving order.
	result, err := svc.CreateBatch(ctx, project.ID, []string{"  alpha  ", "", "beta", "ALPHA", "  beta  ", "gamma"})
	require.NoError(t, err)

	require.Len(t, result.Created, 4)
	require.Equal(t, []string{"alpha", "beta", "ALPHA", "gamma"},
		[]string{result.Created[0].Name, result.Created[1].Name, result.Created[2].Name, result.Created[3].Name})
	require.Empty(t, result.Skipped)

	// Existing names are skipped, new ones are created, without error.
	result, err = svc.CreateBatch(ctx, project.ID, []string{"alpha", "delta"})
	require.NoError(t, err)
	require.Len(t, result.Created, 1)
	require.Equal(t, "delta", result.Created[0].Name)
	require.Equal(t, []string{"alpha"}, result.Skipped)
}

func Test_TagService_CreateBatch_AbortsOnError(t *testing.T) {
	ctx := context.Background()

	boom := errors.New("persistence failure")
	repo := &stubTagRepo{createResults: []error{nil, boom}}
	svc := service.NewTagService(repo, testutil.NewRecordingAudit())

	result, err := svc.CreateBatch(ctx, id.New(id.PrefixProject), []string{"first", "second"})
	require.ErrorIs(t, err, boom)
	require.NotNil(t, result, "the batch must return the tags created before the failure")

	require.Len(t, result.Created, 1, "the tag created before the failure is returned")
	require.Equal(t, "first", result.Created[0].Name)
	require.Empty(t, result.Skipped)
}

func Test_TagService_GetAll_CaseInsensitiveOrder(t *testing.T) {
	ctx := context.Background()
	fx, svc, _ := newTagService(t)
	project := fx.Project()

	_, err := svc.Create(ctx, project.ID, "beta")
	require.NoError(t, err)
	_, err = svc.Create(ctx, project.ID, "Alpha")
	require.NoError(t, err)
	_, err = svc.Create(ctx, project.ID, "gamma")
	require.NoError(t, err)

	tags, err := svc.GetAll(ctx, project.ID)
	require.NoError(t, err)
	require.Equal(t, []string{"Alpha", "beta", "gamma"}, []string{tags[0].Name, tags[1].Name, tags[2].Name})

	// An empty project yields an empty list.
	empty := fx.ProjectNamed("empty")
	tags, err = svc.GetAll(ctx, empty.ID)
	require.NoError(t, err)
	require.Empty(t, tags)
}

func Test_TagService_Delete(t *testing.T) {
	ctx := context.Background()
	fx, svc, audit := newTagService(t)
	project := fx.Project()

	tag, err := svc.Create(ctx, project.ID, "t")
	require.NoError(t, err)

	other := fx.ProjectNamed("other")
	foreign, err := svc.Create(ctx, other.ID, "foreign")
	require.NoError(t, err)

	audit.Reset()

	// A tag from another project cannot be deleted through this project.
	require.ErrorIs(t, svc.Delete(ctx, project.ID, foreign.ID), repository.ErrTagNotFound)

	require.NoError(t, svc.Delete(ctx, project.ID, tag.ID))
	_, err = fx.Tags.GetByID(ctx, tag.ID)
	require.ErrorIs(t, err, repository.ErrTagNotFound)

	// Only the successful delete is audited (the foreign attempt failed).
	events := audit.Events()
	require.Len(t, events, 1)
	require.Equal(t, string(types.ActionDeleted), events[0].Action)
	require.Equal(t, tag.ID, events[0].ResourceID)
	require.Equal(t, "t", events[0].ResourceName)
}
