package repository_test

import (
	"context"
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/yannick2009/yily/internal/domain/model"
	"github.com/yannick2009/yily/internal/domain/types"
	"github.com/yannick2009/yily/internal/id"
	"github.com/yannick2009/yily/internal/repository"
	"github.com/yannick2009/yily/internal/testutil"
	"gorm.io/gorm"
)

func Test_ProjectRepository_Delete_CascadesAndKeepsAuditEvents(t *testing.T) {
	t.Parallel()

	db := testutil.NewDB(t)
	fx := testutil.NewFixtures(t, db)
	ctx := context.Background()

	fx.User()
	project := fx.Project()
	environment := project.Environments[0]
	tag := fx.Tag(project.ID, "backend")
	variable := fx.Variable(environment.ID, "API_KEY", "secret")
	require.NoError(t, fx.Variables.SetTags(ctx, variable.ID, []id.ID{tag.ID}))

	audit := repository.NewAuditRepository(db)
	require.NoError(t, audit.Create(ctx, &model.AuditEvent{
		ActorType:    string(types.ActorTypeUser),
		ActorName:    "Admin",
		Action:       string(types.ActionCreated),
		ResourceType: string(types.ResourceProject),
		ResourceID:   project.ID,
		ResourceName: project.Name,
	}))
	require.Equal(t, int64(1), countRows(t, db, "variable_tags"))

	require.NoError(t, fx.Projects.Delete(ctx, project.ID))

	for _, table := range []string{"environments", "variables", "variable_versions", "tags", "variable_tags"} {
		require.Zero(t, countRows(t, db, table), "table %s must be empty after the project is deleted", table)
	}
	require.Equal(t, int64(1), countRows(t, db, "audit_events"), "audit events must outlive the deleted project")
	require.Equal(t, int64(1), countRows(t, db, "users"), "deleting a project must not delete the user")
}

func Test_EnvironmentRepository_Delete_CascadesToVariablesAndTagLinks(t *testing.T) {
	t.Parallel()

	db := testutil.NewDB(t)
	fx := testutil.NewFixtures(t, db)
	ctx := context.Background()

	project := fx.Project()
	environment := project.Environments[0]
	tag := fx.Tag(project.ID, "backend")
	variable := fx.Variable(environment.ID, "API_KEY", "secret")
	require.NoError(t, fx.Variables.SetTags(ctx, variable.ID, []id.ID{tag.ID}))

	require.NoError(t, fx.Environments.Delete(ctx, environment.ID))

	for _, table := range []string{"environments", "variables", "variable_versions", "variable_tags"} {
		require.Zero(t, countRows(t, db, table), "table %s must be empty after the environment is deleted", table)
	}
	require.Equal(t, int64(1), countRows(t, db, "projects"))
	require.Equal(t, int64(1), countRows(t, db, "tags"), "tags belong to the project, not the environment")
}

func Test_VariableRepository_Delete_CascadesToVersionsAndTagLinks(t *testing.T) {
	t.Parallel()

	db := testutil.NewDB(t)
	fx := testutil.NewFixtures(t, db)
	ctx := context.Background()

	project := fx.Project()
	environment := project.Environments[0]
	tag := fx.Tag(project.ID, "backend")
	variable := fx.Variable(environment.ID, "API_KEY", "secret")
	require.NoError(t, fx.Variables.SetTags(ctx, variable.ID, []id.ID{tag.ID}))

	require.NoError(t, fx.Variables.Delete(ctx, variable.ID))

	for _, table := range []string{"variables", "variable_versions", "variable_tags"} {
		require.Zero(t, countRows(t, db, table), "table %s must be empty after the variable is deleted", table)
	}
	require.Equal(t, int64(1), countRows(t, db, "environments"))
	require.Equal(t, int64(1), countRows(t, db, "tags"))
}

func Test_TagRepository_Delete_CascadesToVariableLinksOnly(t *testing.T) {
	t.Parallel()

	db := testutil.NewDB(t)
	fx := testutil.NewFixtures(t, db)
	ctx := context.Background()

	project := fx.Project()
	environment := project.Environments[0]
	tag := fx.Tag(project.ID, "backend")
	variable := fx.Variable(environment.ID, "API_KEY", "secret")
	require.NoError(t, fx.Variables.SetTags(ctx, variable.ID, []id.ID{tag.ID}))

	require.NoError(t, fx.Tags.Delete(ctx, project.ID, tag.ID))

	for _, table := range []string{"tags", "variable_tags"} {
		require.Zero(t, countRows(t, db, table), "table %s must be empty after the tag is deleted", table)
	}
	require.Equal(t, int64(1), countRows(t, db, "variables"))
	require.Equal(t, int64(1), countRows(t, db, "variable_versions"))
}

// countRows returns the number of rows in table. Callers pass hard-coded table
// names from this test package, never user input.
func countRows(t *testing.T, db *gorm.DB, table string) int64 {
	t.Helper()

	var count int64
	require.NoError(t, db.Table(table).Count(&count).Error)
	return count
}
