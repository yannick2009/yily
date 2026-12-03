package repository_test

import (
	"context"
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/yannick2009/yily/internal/testutil"
)

func Test_EnvironmentRepository_CountByProjectID(t *testing.T) {
	t.Parallel()

	db := testutil.NewDB(t)
	fx := testutil.NewFixtures(t, db)
	ctx := context.Background()

	project := fx.Project() // contains the "default" environment
	fx.Environment(project.ID, "staging")
	otherProject := fx.ProjectNamed("other")

	count, err := fx.Environments.CountByProjectID(ctx, project.ID)
	require.NoError(t, err)
	require.Equal(t, int64(2), count)

	count, err = fx.Environments.CountByProjectID(ctx, otherProject.ID)
	require.NoError(t, err)
	require.Equal(t, int64(1), count)
}
