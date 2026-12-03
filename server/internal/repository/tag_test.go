package repository_test

import (
	"context"
	"testing"

	"github.com/stretchr/testify/require"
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
