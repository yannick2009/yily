package repository_test

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	"github.com/yannick2009/yily/internal/domain/model"
	"github.com/yannick2009/yily/internal/id"
	"github.com/yannick2009/yily/internal/repository"
	"github.com/yannick2009/yily/internal/testutil"
	"gorm.io/gorm"
)

func Test_ProjectRepository_GetByIDAndSetName(t *testing.T) {
	t.Parallel()

	db := testutil.NewDB(t)
	fx := testutil.NewFixtures(t, db)
	project := fx.Project()
	ctx := context.Background()

	got, err := fx.Projects.GetByID(ctx, project.ID)
	require.NoError(t, err)
	require.Equal(t, "project", got.Name)

	require.NoError(t, fx.Projects.SetName(ctx, project.ID, "renamed"))
	got, err = fx.Projects.GetByID(ctx, project.ID)
	require.NoError(t, err)
	require.Equal(t, "renamed", got.Name)

	unknown := id.New(id.PrefixProject)
	_, err = fx.Projects.GetByID(ctx, unknown)
	require.ErrorIs(t, err, repository.ErrProjectNotFound)
	require.ErrorIs(t, fx.Projects.SetName(ctx, unknown, "ghost"), repository.ErrProjectNotFound)
}

func Test_ProjectRepository_GetAll_NewestFirst(t *testing.T) {
	t.Parallel()

	db := testutil.NewDB(t)
	fx := testutil.NewFixtures(t, db)
	oldest := fx.ProjectNamed("oldest")
	middle := fx.ProjectNamed("middle")
	newest := fx.ProjectNamed("newest")
	ctx := context.Background()

	base := time.Date(2026, time.January, 1, 12, 0, 0, 0, time.UTC)
	setProjectCreatedAt(t, db, oldest.ID, base)
	setProjectCreatedAt(t, db, middle.ID, base.Add(time.Hour))
	setProjectCreatedAt(t, db, newest.ID, base.Add(2*time.Hour))

	projects, err := fx.Projects.GetAll(ctx)
	require.NoError(t, err)
	require.Equal(t, []string{"newest", "middle", "oldest"}, projectNames(projects))
}

func Test_ProjectRepository_DeleteAll_Cascades(t *testing.T) {
	t.Parallel()

	db := testutil.NewDB(t)
	fx := testutil.NewFixtures(t, db)
	fx.User()
	audits := repository.NewAuditRepository(db)
	ctx := context.Background()

	first := fx.Project()
	second := fx.ProjectNamed("second")
	for i, project := range []*model.Project{first, second} {
		environment := project.Environments[0]
		tag := fx.Tag(project.ID, []string{"tag-a", "tag-b"}[i])
		variable := fx.Variable(environment.ID, []string{"KEY_A", "KEY_B"}[i], "value")
		require.NoError(t, fx.Variables.SetTags(ctx, variable.ID, []id.ID{tag.ID}))
		require.NoError(t, audits.Create(ctx, &model.AuditEvent{
			ActorType:    "system",
			Action:       "created",
			ResourceType: "project",
			ResourceID:   project.ID,
			ResourceName: project.Name,
		}))
	}

	require.NoError(t, fx.Projects.DeleteAll(ctx))

	for _, table := range []string{"projects", "environments", "variables", "variable_versions", "tags", "variable_tags"} {
		require.Zero(t, countRows(t, db, table), "table %s must be empty after DeleteAll", table)
	}
	require.Equal(t, int64(2), countRows(t, db, "audit_events"), "audit events must outlive their projects")
	require.Equal(t, int64(1), countRows(t, db, "users"))
}

// projectNames returns the names of the given projects in their current order.
func projectNames(projects []model.Project) []string {
	names := make([]string, 0, len(projects))
	for _, project := range projects {
		names = append(names, project.Name)
	}
	return names
}

// setProjectCreatedAt overrides the automatic creation timestamp so ordering
// tests do not depend on how fast the fixtures are inserted.
func setProjectCreatedAt(t *testing.T, db *gorm.DB, projectID id.ID, createdAt time.Time) {
	t.Helper()
	require.NoError(t, db.Model(&model.Project{}).Where("id = ?", projectID).Update("created_at", createdAt).Error)
}
