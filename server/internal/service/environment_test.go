package service_test

import (
	"context"
	"encoding/json"
	"strings"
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

// newEnvironmentService wires the real environment and variable repositories
// against an isolated database with a recording audit service.
func newEnvironmentService(t *testing.T) (*testutil.Fixtures, service.EnvironmentService, *testutil.RecordingAudit) {
	t.Helper()

	fx := testutil.NewFixtures(t, testutil.NewDB(t))
	audit := testutil.NewRecordingAudit()
	svc := service.NewEnvironmentService(fx.Environments, fx.Variables, audit)
	return fx, svc, audit
}

// environmentByName returns the environment of the project with the given name,
// failing the test when it does not exist.
func environmentByName(t *testing.T, fx *testutil.Fixtures, ctx context.Context, projectID id.ID, name string) model.Environment {
	t.Helper()

	environments, err := fx.Environments.GetAll(ctx, projectID)
	require.NoError(t, err)
	for _, environment := range environments {
		if environment.Name == name {
			return environment
		}
	}
	t.Fatalf("environment %q not found", name)
	return model.Environment{}
}

func Test_EnvironmentService_Create_ValidatesDescription(t *testing.T) {
	ctx := context.Background()
	fx, svc, _ := newEnvironmentService(t)
	project := fx.Project()

	// Exactly 50 runes are accepted.
	fifty := strings.Repeat("a", 50)
	environment, err := svc.Create(ctx, project.ID, "fifty", fifty)
	require.NoError(t, err)
	require.Equal(t, fifty, environment.Description)

	// 51 runes are rejected.
	_, err = svc.Create(ctx, project.ID, "fifty-one", strings.Repeat("a", 51))
	require.ErrorIs(t, err, service.ErrEnvironmentDescriptionTooLong)

	// Multibyte characters count as one rune: 50 emoji are accepted.
	emojis := strings.Repeat("😀", 50)
	environment, err = svc.Create(ctx, project.ID, "emoji", emojis)
	require.NoError(t, err)
	require.Equal(t, emojis, environment.Description)

	// …and 51 emoji are rejected for the same reason.
	_, err = svc.Create(ctx, project.ID, "emoji-51", strings.Repeat("😀", 51))
	require.ErrorIs(t, err, service.ErrEnvironmentDescriptionTooLong)
}

func Test_EnvironmentService_GetAll_CountsAndOrders(t *testing.T) {
	ctx := context.Background()
	fx, svc, _ := newEnvironmentService(t)
	project := fx.Project()
	defaultEnvironment := project.Environments[0]
	staging := fx.Environment(project.ID, "staging")
	prod := fx.Environment(project.ID, "prod")

	fx.Variable(defaultEnvironment.ID, "A", "1")
	fx.Variable(staging.ID, "B", "")
	fx.Variable(staging.ID, "C", "2")
	fx.Variable(prod.ID, "D", "3")

	base := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	require.NoError(t, fx.DB.Model(&model.Environment{}).Where("id = ?", defaultEnvironment.ID).Update("created_at", base).Error)
	require.NoError(t, fx.DB.Model(&model.Environment{}).Where("id = ?", staging.ID).Update("created_at", base.Add(time.Hour)).Error)
	require.NoError(t, fx.DB.Model(&model.Environment{}).Where("id = ?", prod.ID).Update("created_at", base.Add(2*time.Hour)).Error)

	environments, err := svc.GetAll(ctx, project.ID)
	require.NoError(t, err)
	require.Len(t, environments, 3)

	require.Equal(t, prod.ID, environments[0].ID, "newest environment first")
	require.Equal(t, 1, environments[0].VariableCount)
	require.Equal(t, staging.ID, environments[1].ID)
	require.Equal(t, 2, environments[1].VariableCount)
	require.Equal(t, defaultEnvironment.ID, environments[2].ID)
	require.Equal(t, 1, environments[2].VariableCount)

	// An empty project (no environments) yields an empty list.
	empty := &model.Project{Name: "empty"}
	require.NoError(t, fx.Projects.Create(ctx, empty))
	environments, err = svc.GetAll(ctx, empty.ID)
	require.NoError(t, err)
	require.Empty(t, environments)
}

func Test_EnvironmentService_SetName_ValidatesAndAudits(t *testing.T) {
	ctx := context.Background()
	fx, svc, audit := newEnvironmentService(t)
	environment := fx.Project().Environments[0]

	audit.Reset()
	require.NoError(t, svc.SetName(ctx, environment.ID, "production"))

	got, err := fx.Environments.GetByID(ctx, environment.ID)
	require.NoError(t, err)
	require.Equal(t, "production", got.Name)

	events := audit.Events()
	require.Len(t, events, 1)
	require.Equal(t, string(types.ActionUpdated), events[0].Action)
	require.Equal(t, string(types.ResourceEnvironment), events[0].ResourceType)
	require.Equal(t, environment.ID, events[0].ResourceID)
	require.Equal(t, "production", events[0].ResourceName)

	var meta map[string]string
	require.NoError(t, json.Unmarshal([]byte(events[0].Metadata), &meta))
	require.Equal(t, "default", meta["old_name"])
	require.Equal(t, "production", meta["new_name"])

	// A name longer than the maximum is rejected without a rename.
	require.ErrorIs(t, svc.SetName(ctx, environment.ID, strings.Repeat("a", 256)), service.ErrNameTooLong)
}

func Test_EnvironmentService_SetDescription_ValidatesAndAudits(t *testing.T) {
	ctx := context.Background()
	fx, svc, audit := newEnvironmentService(t)
	environment := fx.Project().Environments[0]

	audit.Reset()
	require.NoError(t, svc.SetDescription(ctx, environment.ID, "production environment"))

	got, err := fx.Environments.GetByID(ctx, environment.ID)
	require.NoError(t, err)
	require.Equal(t, "production environment", got.Description)

	events := audit.Events()
	require.Len(t, events, 1)
	require.Equal(t, string(types.ActionUpdated), events[0].Action)
	require.Equal(t, string(types.ResourceEnvironment), events[0].ResourceType)
	require.Equal(t, environment.ID, events[0].ResourceID)
	require.Empty(t, events[0].Metadata)

	// 51 runes are rejected.
	require.ErrorIs(t, svc.SetDescription(ctx, environment.ID, strings.Repeat("x", 51)), service.ErrEnvironmentDescriptionTooLong)
}

func Test_EnvironmentService_Clone_CopiesVariablesWithoutValues(t *testing.T) {
	ctx := context.Background()
	fx, svc, audit := newEnvironmentService(t)
	project := fx.Project()
	source := fx.Environment(project.ID, "staging")

	apiKey := fx.Variable(source.ID, "API_KEY", "secret-value")
	dbURL := fx.Variable(source.ID, "DB_URL", "postgres://host/db")
	require.Equal(t, int64(1), versionCount(t, fx.DB, apiKey.ID))
	require.Equal(t, int64(1), versionCount(t, fx.DB, dbURL.ID))

	audit.Reset()
	require.NoError(t, svc.Clone(ctx, source.ID, "staging-copy", false))

	target := environmentByName(t, fx, ctx, project.ID, "staging-copy")
	require.Equal(t, project.ID, target.ProjectID, "the clone must live in the source's project")

	clones, err := fx.Variables.List(ctx, target.ID, repository.VariableListFilter{})
	require.NoError(t, err)
	require.Equal(t, []string{"API_KEY", "DB_URL"}, variableNames(clones), "every variable name must be copied")
	for _, clone := range clones {
		require.Zero(t, versionCount(t, fx.DB, clone.ID), "cloned variables must carry no versions/values")
	}

	// One audit event per cloned variable plus one for the environment.
	events := audit.Events()
	require.Len(t, events, 3)
	require.Equal(t, string(types.ActionCreated), events[0].Action)
	require.Equal(t, string(types.ResourceEnvironment), events[0].ResourceType)
	require.Equal(t, target.ID, events[0].ResourceID)
	require.Equal(t, "staging-copy", events[0].ResourceName)
	require.Equal(t, string(types.ActionCreated), events[1].Action)
	require.Equal(t, string(types.ResourceVariable), events[1].ResourceType)
	require.Equal(t, "API_KEY", events[1].ResourceName)
	require.Equal(t, string(types.ActionCreated), events[2].Action)
	require.Equal(t, string(types.ResourceVariable), events[2].ResourceType)
	require.Equal(t, "DB_URL", events[2].ResourceName)
}

func Test_EnvironmentService_Clone_CopyTags(t *testing.T) {
	ctx := context.Background()
	fx, svc, _ := newEnvironmentService(t)
	project := fx.Project()
	source := fx.Environment(project.ID, "staging")

	variable := fx.Variable(source.ID, "API_KEY", "secret")
	tag := fx.Tag(project.ID, "backend")
	require.NoError(t, fx.Variables.SetTags(ctx, variable.ID, []id.ID{tag.ID}))

	// copyTags=false leaves the cloned variable untagged.
	require.NoError(t, svc.Clone(ctx, source.ID, "no-tags", false))
	noTags := environmentByName(t, fx, ctx, project.ID, "no-tags")
	noTagsVars, err := fx.Variables.List(ctx, noTags.ID, repository.VariableListFilter{})
	require.NoError(t, err)
	require.Len(t, noTagsVars, 1)
	require.Empty(t, noTagsVars[0].Tags)

	// copyTags=true copies the tag onto the cloned variable.
	require.NoError(t, svc.Clone(ctx, source.ID, "with-tags", true))
	withTags := environmentByName(t, fx, ctx, project.ID, "with-tags")
	withTagsVars, err := fx.Variables.List(ctx, withTags.ID, repository.VariableListFilter{})
	require.NoError(t, err)
	require.Len(t, withTagsVars, 1)
	require.Len(t, withTagsVars[0].Tags, 1)
	require.Equal(t, "backend", withTagsVars[0].Tags[0].Name)
}

func Test_EnvironmentService_Clone_SourceNotFound(t *testing.T) {
	ctx := context.Background()
	fx, svc, audit := newEnvironmentService(t)
	_ = fx.Project()

	audit.Reset()
	err := svc.Clone(ctx, id.New(id.PrefixEnvironment), "copy", true)
	require.ErrorIs(t, err, repository.ErrEnvironmentNotFound)
	require.Empty(t, audit.Events(), "a failed clone must not record any audit events")
}

func Test_EnvironmentService_Delete_Cascades(t *testing.T) {
	ctx := context.Background()
	fx, svc, audit := newEnvironmentService(t)
	project := fx.Project()
	environment := project.Environments[0]

	tag := fx.Tag(project.ID, "backend")
	apiKey := fx.Variable(environment.ID, "API_KEY", "secret")
	require.NoError(t, fx.Variables.SetTags(ctx, apiKey.ID, []id.ID{tag.ID}))
	dbURL := fx.Variable(environment.ID, "DB_URL", "postgres://host/db")

	audit.Reset()
	require.NoError(t, svc.Delete(ctx, environment.ID))

	_, err := fx.Environments.GetByID(ctx, environment.ID)
	require.ErrorIs(t, err, repository.ErrEnvironmentNotFound)

	// Cascade assertions query the database directly, not the service API.
	var variableCount int64
	require.NoError(t, fx.DB.Model(&model.Variable{}).Where("environment_id = ?", environment.ID).Count(&variableCount).Error)
	require.Zero(t, variableCount, "variables must cascade away")

	require.Zero(t, versionCount(t, fx.DB, apiKey.ID), "versions must cascade away")
	require.Zero(t, versionCount(t, fx.DB, dbURL.ID), "versions must cascade away")

	var tagLinkCount int64
	require.NoError(t, fx.DB.Table("variable_tags").Where("variable_id IN ?", []id.ID{apiKey.ID, dbURL.ID}).Count(&tagLinkCount).Error)
	require.Zero(t, tagLinkCount, "variable_tags links must cascade away")

	// Tags belong to the project, not the environment, so they survive.
	var tagCount int64
	require.NoError(t, fx.DB.Model(&model.Tag{}).Where("project_id = ?", project.ID).Count(&tagCount).Error)
	require.Equal(t, int64(1), tagCount)

	events := audit.Events()
	require.Len(t, events, 1)
	require.Equal(t, string(types.ActionDeleted), events[0].Action)
	require.Equal(t, string(types.ResourceEnvironment), events[0].ResourceType)
	require.Equal(t, environment.ID, events[0].ResourceID)
	require.Equal(t, "default", events[0].ResourceName)
}
