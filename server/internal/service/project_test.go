package service_test

import (
	"context"
	"encoding/json"
	"errors"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	"github.com/yannick2009/yily/internal/domain/model"
	"github.com/yannick2009/yily/internal/domain/types"
	"github.com/yannick2009/yily/internal/id"
	"github.com/yannick2009/yily/internal/repository"
	"github.com/yannick2009/yily/internal/service"
	"github.com/yannick2009/yily/internal/testutil"
)

// newProjectService wires the real project, environment and tag repositories
// against an isolated database with a recording audit service.
func newProjectService(t *testing.T) (*testutil.Fixtures, service.ProjectService, *testutil.RecordingAudit) {
	t.Helper()

	fx := testutil.NewFixtures(t, testutil.NewDB(t))
	audit := testutil.NewRecordingAudit()
	svc := service.NewProjectService(fx.Projects, fx.Environments, fx.Tags, audit)
	return fx, svc, audit
}

// stubEnvRepo is an EnvironmentRepository whose Create always fails, so the
// project's compensating cleanup path can be exercised. Other methods are never
// called in these tests.
type stubEnvRepo struct {
	repository.EnvironmentRepository
	createErr error
}

func (s *stubEnvRepo) Create(_ context.Context, _ *model.Environment) error {
	return s.createErr
}

func Test_ProjectService_Create_CreatesProjectAndDefaultEnvironment(t *testing.T) {
	ctx := context.Background()
	fx, svc, audit := newProjectService(t)

	project, err := svc.Create(ctx, "My Project")
	require.NoError(t, err)
	require.True(t, id.Match(id.PrefixProject, project.ID.String()))
	require.Equal(t, "My Project", project.Name)

	environments, err := fx.Environments.GetAll(ctx, project.ID)
	require.NoError(t, err)
	require.Len(t, environments, 1, "a project must be created with exactly one default environment")
	require.Equal(t, "default", environments[0].Name)

	events := audit.Events()
	require.Len(t, events, 1)
	require.Equal(t, string(types.ActionCreated), events[0].Action)
	require.Equal(t, string(types.ResourceProject), events[0].ResourceType)
	require.Equal(t, project.ID, events[0].ResourceID)
}

func Test_ProjectService_Create_CompensatingCleanup(t *testing.T) {
	ctx := context.Background()

	db := testutil.NewDB(t)
	projects := repository.NewProjectRepository(db)
	envErr := errors.New("environment create failed")
	svc := service.NewProjectService(projects, &stubEnvRepo{createErr: envErr}, repository.NewTagRepository(db), testutil.NewRecordingAudit())

	_, err := svc.Create(ctx, "P")
	require.ErrorIs(t, err, envErr)

	// The half-created project is rolled back so no orphan remains.
	var count int64
	require.NoError(t, db.Model(&model.Project{}).Count(&count).Error)
	require.Zero(t, count, "a failed default-environment creation must delete the project")
}

func Test_ProjectService_GetAll_Empty(t *testing.T) {
	ctx := context.Background()
	_, svc, _ := newProjectService(t)

	projects, err := svc.GetAll(ctx)
	require.NoError(t, err)
	require.Empty(t, projects)
}

func Test_ProjectService_GetAll_CountsAndOrder(t *testing.T) {
	ctx := context.Background()
	fx, svc, _ := newProjectService(t)

	first, err := svc.Create(ctx, "First")
	require.NoError(t, err)
	second, err := svc.Create(ctx, "Second")
	require.NoError(t, err)

	// Give the second project an extra environment and two tags.
	require.NoError(t, fx.Environments.Create(ctx, &model.Environment{ProjectID: second.ID, Name: "staging"}))
	require.NoError(t, fx.Tags.Create(ctx, &model.Tag{Name: "t1", ProjectID: second.ID}))
	require.NoError(t, fx.Tags.Create(ctx, &model.Tag{Name: "t2", ProjectID: second.ID}))

	// Force a deterministic created_at ordering: "Second" is the newest.
	require.NoError(t, fx.DB.Model(&model.Project{}).Where("id = ?", first.ID).
		Update("created_at", time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)).Error)
	require.NoError(t, fx.DB.Model(&model.Project{}).Where("id = ?", second.ID).
		Update("created_at", time.Date(2026, 1, 2, 0, 0, 0, 0, time.UTC)).Error)

	projects, err := svc.GetAll(ctx)
	require.NoError(t, err)
	require.Len(t, projects, 2)

	require.Equal(t, second.ID, projects[0].ID, "newest project first")
	require.Equal(t, 2, projects[0].EnvironmentCount, "default + staging")
	require.Equal(t, 2, projects[0].TagCount)

	require.Equal(t, first.ID, projects[1].ID)
	require.Equal(t, 1, projects[1].EnvironmentCount, "default only")
	require.Zero(t, projects[1].TagCount)
}

func Test_ProjectService_SetName(t *testing.T) {
	ctx := context.Background()
	fx, svc, audit := newProjectService(t)

	project, err := svc.Create(ctx, "Old Name")
	require.NoError(t, err)

	audit.Reset()
	require.NoError(t, svc.SetName(ctx, project.ID, "New Name"))

	got, err := fx.Projects.GetByID(ctx, project.ID)
	require.NoError(t, err)
	require.Equal(t, "New Name", got.Name)

	events := audit.Events()
	require.Len(t, events, 1)
	require.Equal(t, string(types.ActionUpdated), events[0].Action)

	var meta map[string]string
	require.NoError(t, json.Unmarshal([]byte(events[0].Metadata), &meta))
	require.Equal(t, "Old Name", meta["old_name"])
	require.Equal(t, "New Name", meta["new_name"])

	// A same-name update still records the event but omits the rename metadata.
	audit.Reset()
	require.NoError(t, svc.SetName(ctx, project.ID, "New Name"))
	events = audit.Events()
	require.Len(t, events, 1)
	require.Empty(t, events[0].Metadata)
}

func Test_ProjectService_Delete_Cascades(t *testing.T) {
	ctx := context.Background()
	fx, svc, audit := newProjectService(t)

	project, err := svc.Create(ctx, "P")
	require.NoError(t, err)
	extraEnv := fx.Environment(project.ID, "staging")
	fx.Tag(project.ID, "t1")
	fx.Variable(extraEnv.ID, "API_KEY", "secret")

	audit.Reset()
	require.NoError(t, svc.Delete(ctx, project.ID))

	// The project is gone…
	var projectCount int64
	require.NoError(t, fx.DB.Model(&model.Project{}).Where("id = ?", project.ID).Count(&projectCount).Error)
	require.Zero(t, projectCount)

	// …and its environments, tags and variables cascade away.
	var environmentCount int64
	require.NoError(t, fx.DB.Model(&model.Environment{}).Where("project_id = ?", project.ID).Count(&environmentCount).Error)
	require.Zero(t, environmentCount)

	var tagCount int64
	require.NoError(t, fx.DB.Model(&model.Tag{}).Where("project_id = ?", project.ID).Count(&tagCount).Error)
	require.Zero(t, tagCount)

	varCount, err := fx.Variables.CountByProjectID(ctx, project.ID)
	require.NoError(t, err)
	require.Zero(t, varCount)

	events := audit.Events()
	require.Len(t, events, 1)
	require.Equal(t, string(types.ActionDeleted), events[0].Action)
	require.Equal(t, project.ID, events[0].ResourceID)
	require.Equal(t, "P", events[0].ResourceName)
}

func Test_ProjectService_Clear(t *testing.T) {
	ctx := context.Background()
	fx, svc, audit := newProjectService(t)

	first, err := svc.Create(ctx, "A")
	require.NoError(t, err)
	second, err := svc.Create(ctx, "B")
	require.NoError(t, err)
	fx.Tag(first.ID, "t1")
	fx.Environment(second.ID, "staging")

	audit.Reset()
	require.NoError(t, svc.Clear(ctx))

	var projectCount, environmentCount, tagCount int64
	require.NoError(t, fx.DB.Model(&model.Project{}).Count(&projectCount).Error)
	require.NoError(t, fx.DB.Model(&model.Environment{}).Count(&environmentCount).Error)
	require.NoError(t, fx.DB.Model(&model.Tag{}).Count(&tagCount).Error)
	require.Zero(t, projectCount)
	require.Zero(t, environmentCount)
	require.Zero(t, tagCount)

	events := audit.Events()
	require.Len(t, events, 1)
	require.Equal(t, string(types.ActionDeleted), events[0].Action)
	require.Equal(t, string(types.ResourceProject), events[0].ResourceType)
	require.Empty(t, events[0].ResourceID)
	require.Equal(t, "all projects", events[0].ResourceName)
}
