package repository_test

import (
	"context"
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/yannick2009/yily/internal/domain/model"
	"github.com/yannick2009/yily/internal/id"
	"github.com/yannick2009/yily/internal/repository"
	"github.com/yannick2009/yily/internal/testutil"
)

func Test_TagRepository_CountByProjectID(t *testing.T) {
	t.Parallel()

	db := testutil.NewDB(t)
	fx := testutil.NewFixtures(t, db)
	ctx := context.Background()

	project := fx.Project()
	fx.Tag(project.ID, "backend")
	fx.Tag(project.ID, "frontend")
	otherProject := fx.ProjectNamed("other")
	fx.Tag(otherProject.ID, "backend")

	count, err := fx.Tags.CountByProjectID(ctx, project.ID)
	require.NoError(t, err)
	require.Equal(t, int64(2), count)

	count, err = fx.Tags.CountByProjectID(ctx, otherProject.ID)
	require.NoError(t, err)
	require.Equal(t, int64(1), count)
}

func Test_TagRepository_GetByID(t *testing.T) {
	t.Parallel()

	db := testutil.NewDB(t)
	fx := testutil.NewFixtures(t, db)
	tag := fx.Tag(fx.Project().ID, "backend")
	ctx := context.Background()

	got, err := fx.Tags.GetByID(ctx, tag.ID)
	require.NoError(t, err)
	require.Equal(t, "backend", got.Name)

	_, err = fx.Tags.GetByID(ctx, id.New(id.PrefixTag))
	require.ErrorIs(t, err, repository.ErrTagNotFound)
}

func Test_TagRepository_GetAll_ScopesAndOrdersCaseInsensitively(t *testing.T) {
	t.Parallel()

	db := testutil.NewDB(t)
	fx := testutil.NewFixtures(t, db)
	project := fx.Project()
	fx.Tag(project.ID, "zebra")
	fx.Tag(project.ID, "Alpha")
	fx.Tag(project.ID, "beta")
	otherProject := fx.ProjectNamed("other")
	fx.Tag(otherProject.ID, "charlie")
	ctx := context.Background()

	tags, err := fx.Tags.GetAll(ctx, project.ID)
	require.NoError(t, err)
	require.Equal(t, []string{"Alpha", "beta", "zebra"}, tagNames(tags))

	// Names that are equal ignoring case fall back to the ID tie-break.
	tieProject := fx.ProjectNamed("tie")
	first := fx.Tag(tieProject.ID, "alpha")
	second := fx.Tag(tieProject.ID, "Alpha")
	low, high := first.ID, second.ID
	if low > high {
		low, high = high, low
	}
	tags, err = fx.Tags.GetAll(ctx, tieProject.ID)
	require.NoError(t, err)
	require.Equal(t, []id.ID{low, high}, tagIDs(tags))

	// A project without tags returns an empty slice.
	bare := &model.Project{Name: "bare"}
	require.NoError(t, fx.Projects.Create(ctx, bare))
	tags, err = fx.Tags.GetAll(ctx, bare.ID)
	require.NoError(t, err)
	require.Empty(t, tags)
}

// tagIDs returns the ID of each given tag in its current order.
func tagIDs(tags []model.Tag) []id.ID {
	tagIdentifiers := make([]id.ID, 0, len(tags))
	for _, tag := range tags {
		tagIdentifiers = append(tagIdentifiers, tag.ID)
	}
	return tagIdentifiers
}
