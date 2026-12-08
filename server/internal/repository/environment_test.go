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

func Test_EnvironmentRepository_GetByIDSetNameSetDescription(t *testing.T) {
	t.Parallel()

	db := testutil.NewDB(t)
	fx := testutil.NewFixtures(t, db)
	environment := fx.Project().Environments[0]
	ctx := context.Background()

	got, err := fx.Environments.GetByID(ctx, environment.ID)
	require.NoError(t, err)
	require.Equal(t, "default", got.Name)

	require.NoError(t, fx.Environments.SetName(ctx, environment.ID, "production"))
	require.NoError(t, fx.Environments.SetDescription(ctx, environment.ID, "production environment"))
	got, err = fx.Environments.GetByID(ctx, environment.ID)
	require.NoError(t, err)
	require.Equal(t, "production", got.Name)
	require.Equal(t, "production environment", got.Description)

	unknown := id.New(id.PrefixEnvironment)
	_, err = fx.Environments.GetByID(ctx, unknown)
	require.ErrorIs(t, err, repository.ErrEnvironmentNotFound)
	require.ErrorIs(t, fx.Environments.SetName(ctx, unknown, "ghost"), repository.ErrEnvironmentNotFound)
	require.ErrorIs(t, fx.Environments.SetDescription(ctx, unknown, "ghost"), repository.ErrEnvironmentNotFound)
}

func Test_EnvironmentRepository_GetAll_ScopesPreloadsAndOrders(t *testing.T) {
	t.Parallel()

	db := testutil.NewDB(t)
	fx := testutil.NewFixtures(t, db)
	project := fx.Project()
	defaultEnvironment := project.Environments[0]
	staging := fx.Environment(project.ID, "staging")
	otherProject := fx.ProjectNamed("other")
	otherEnvironment := otherProject.Environments[0]
	ctx := context.Background()

	fx.Variable(defaultEnvironment.ID, "DEFAULT_KEY", "one")
	fx.Variable(staging.ID, "STAGING_KEY", "two")
	fx.Variable(otherEnvironment.ID, "OTHER_KEY", "three")

	base := time.Date(2026, time.January, 1, 12, 0, 0, 0, time.UTC)
	setEnvironmentCreatedAt(t, db, defaultEnvironment.ID, base)
	setEnvironmentCreatedAt(t, db, staging.ID, base.Add(time.Hour))
	setEnvironmentCreatedAt(t, db, otherEnvironment.ID, base.Add(2*time.Hour))

	environments, err := fx.Environments.GetAll(ctx, project.ID)
	require.NoError(t, err)
	require.Equal(t, []string{"staging", "default"}, environmentNames(environments))
	require.Equal(t, []string{"STAGING_KEY"}, variableNames(environmentByName(t, environments, "staging").Variables))
	require.Equal(t, []string{"DEFAULT_KEY"}, variableNames(environmentByName(t, environments, "default").Variables))

	// A project without environments returns an empty slice.
	bare := &model.Project{Name: "bare"}
	require.NoError(t, fx.Projects.Create(ctx, bare))
	environments, err = fx.Environments.GetAll(ctx, bare.ID)
	require.NoError(t, err)
	require.Empty(t, environments)
}

// environmentNames returns the names of the given environments in their current order.
func environmentNames(environments []model.Environment) []string {
	names := make([]string, 0, len(environments))
	for _, environment := range environments {
		names = append(names, environment.Name)
	}
	return names
}

// environmentByName returns the environment with the given name, failing the
// test when it is absent.
func environmentByName(t *testing.T, environments []model.Environment, name string) model.Environment {
	t.Helper()
	for _, environment := range environments {
		if environment.Name == name {
			return environment
		}
	}
	t.Fatalf("environment %q not found", name)
	return model.Environment{}
}

// setEnvironmentCreatedAt overrides the automatic creation timestamp so
// ordering tests do not depend on how fast the fixtures are inserted.
func setEnvironmentCreatedAt(t *testing.T, db *gorm.DB, environmentID id.ID, createdAt time.Time) {
	t.Helper()
	require.NoError(t, db.Model(&model.Environment{}).Where("id = ?", environmentID).Update("created_at", createdAt).Error)
}
