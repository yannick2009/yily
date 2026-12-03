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

func Test_VariableVersionRepository_GetNextVersion(t *testing.T) {
	t.Parallel()

	db := testutil.NewDB(t)
	fx := testutil.NewFixtures(t, db)
	ctx := context.Background()

	environment := fx.Project().Environments[0]

	withoutVersions := fx.Variable(environment.ID, "NO_VERSIONS", "")
	next, err := fx.Versions.GetNextVersion(ctx, withoutVersions.ID)
	require.NoError(t, err)
	require.Equal(t, 1, next)

	withVersions := fx.Variable(environment.ID, "WITH_VERSIONS", "one") // version 1
	next, err = fx.Versions.GetNextVersion(ctx, withVersions.ID)
	require.NoError(t, err)
	require.Equal(t, 2, next)

	require.NoError(t, fx.Versions.Create(ctx, &model.VariableVersion{
		VariableID: withVersions.ID,
		Version:    5,
		Value:      "five",
		Active:     true,
	}))
	next, err = fx.Versions.GetNextVersion(ctx, withVersions.ID)
	require.NoError(t, err)
	require.Equal(t, 6, next, "the next version must follow the maximum existing version")
}

func Test_VariableVersionRepository_Create_AutoAssignsNextVersion(t *testing.T) {
	t.Parallel()

	db := testutil.NewDB(t)
	fx := testutil.NewFixtures(t, db)
	ctx := context.Background()

	environment := fx.Project().Environments[0]
	variable := fx.Variable(environment.ID, "API_KEY", "one") // version 1

	two := &model.VariableVersion{VariableID: variable.ID, Value: "two", Active: true}
	require.NoError(t, fx.Versions.Create(ctx, two))
	require.Equal(t, 2, two.Version)

	three := &model.VariableVersion{VariableID: variable.ID, Value: "three", Active: true}
	require.NoError(t, fx.Versions.Create(ctx, three))
	require.Equal(t, 3, three.Version)

	duplicate := &model.VariableVersion{VariableID: variable.ID, Version: 2, Value: "duplicate", Active: true}
	require.ErrorIs(t, fx.Versions.Create(ctx, duplicate), repository.ErrDuplicateVersion)
}

func Test_VariableVersionRepository_GetCurrentActive(t *testing.T) {
	t.Parallel()

	db := testutil.NewDB(t)
	fx := testutil.NewFixtures(t, db)
	ctx := context.Background()

	environment := fx.Project().Environments[0]
	variable := fx.Variable(environment.ID, "API_KEY", "one") // version 1, active

	current, err := fx.Versions.GetCurrentActive(ctx, variable.ID)
	require.NoError(t, err)
	require.Equal(t, 1, current.Version)

	// An inactive higher version is not returned. Versions are always created
	// active (the column defaults to true), then deactivated explicitly.
	inactive := &model.VariableVersion{VariableID: variable.ID, Version: 2, Value: "two", Active: true}
	require.NoError(t, fx.Versions.Create(ctx, inactive))
	require.NoError(t, fx.Versions.SetActive(ctx, variable.ID, inactive.ID, false))
	current, err = fx.Versions.GetCurrentActive(ctx, variable.ID)
	require.NoError(t, err)
	require.Equal(t, 1, current.Version)

	// An active higher version wins.
	require.NoError(t, fx.Versions.Create(ctx, &model.VariableVersion{
		VariableID: variable.ID,
		Version:    3,
		Value:      "three",
		Active:     true,
	}))
	current, err = fx.Versions.GetCurrentActive(ctx, variable.ID)
	require.NoError(t, err)
	require.Equal(t, 3, current.Version)

	withoutVersions := fx.Variable(environment.ID, "NO_VERSIONS", "")
	_, err = fx.Versions.GetCurrentActive(ctx, withoutVersions.ID)
	require.ErrorIs(t, err, repository.ErrVariableVersionNotFound)
}

func Test_VariableVersionRepository_DeactivateAll_OnlyTouchesTargetVariable(t *testing.T) {
	t.Parallel()

	db := testutil.NewDB(t)
	fx := testutil.NewFixtures(t, db)
	ctx := context.Background()

	environment := fx.Project().Environments[0]
	deactivated := fx.Variable(environment.ID, "DEACTIVATED", "one") // version 1, active
	untouched := fx.Variable(environment.ID, "UNTOUCHED", "one")     // version 1, active

	require.NoError(t, fx.Versions.DeactivateAll(ctx, deactivated.ID))

	versions, err := fx.Versions.GetAll(ctx, deactivated.ID)
	require.NoError(t, err)
	for _, version := range versions {
		require.False(t, version.Active, "every version of the target variable must be inactive")
	}

	current, err := fx.Versions.GetCurrentActive(ctx, untouched.ID)
	require.NoError(t, err)
	require.Equal(t, 1, current.Version, "another variable's active version must survive")
}

func Test_VariableVersionRepository_GetForVariables(t *testing.T) {
	t.Parallel()

	db := testutil.NewDB(t)
	fx := testutil.NewFixtures(t, db)
	ctx := context.Background()

	environment := fx.Project().Environments[0]
	alpha := fx.Variable(environment.ID, "ALPHA", "one") // version 1, active
	bravo := fx.Variable(environment.ID, "BRAVO", "one") // version 1, active

	alphaTwo := &model.VariableVersion{VariableID: alpha.ID, Version: 2, Value: "two", Active: true}
	require.NoError(t, fx.Versions.Create(ctx, alphaTwo))
	require.NoError(t, fx.Versions.SetActive(ctx, alpha.ID, alphaTwo.ID, false))
	// Production deactivates the previous versions before activating a new one.
	require.NoError(t, fx.Versions.DeactivateAll(ctx, alpha.ID))
	require.NoError(t, fx.Versions.Create(ctx, &model.VariableVersion{VariableID: alpha.ID, Version: 3, Value: "three", Active: true}))
	bravoTwo := &model.VariableVersion{VariableID: bravo.ID, Version: 2, Value: "two", Active: true}
	require.NoError(t, fx.Versions.Create(ctx, bravoTwo))
	require.NoError(t, fx.Versions.SetActive(ctx, bravo.ID, bravoTwo.ID, false))

	// Version zero selects the active versions, newest first.
	versions, err := fx.Versions.GetForVariables(ctx, []id.ID{alpha.ID, bravo.ID}, 0)
	require.NoError(t, err)
	require.Len(t, versions, 2)
	require.Equal(t, 3, versions[0].Version)
	require.Equal(t, alpha.ID, versions[0].VariableID)
	require.Equal(t, 1, versions[1].Version)
	require.Equal(t, bravo.ID, versions[1].VariableID)

	// A positive version selects that exact version, whether active or not.
	versions, err = fx.Versions.GetForVariables(ctx, []id.ID{alpha.ID, bravo.ID}, 2)
	require.NoError(t, err)
	require.Len(t, versions, 2)
	require.ElementsMatch(t, []id.ID{alpha.ID, bravo.ID}, versionVariableIDs(versions))
	for _, version := range versions {
		require.Equal(t, 2, version.Version)
	}

	versions, err = fx.Versions.GetForVariables(ctx, []id.ID{alpha.ID}, 1)
	require.NoError(t, err)
	require.Len(t, versions, 1)
	require.Equal(t, 1, versions[0].Version)

	versions, err = fx.Versions.GetForVariables(ctx, nil, 0)
	require.NoError(t, err)
	require.Empty(t, versions)
}

// versionVariableIDs returns the variable ID of each given version.
func versionVariableIDs(versions []model.VariableVersion) []id.ID {
	variableIDs := make([]id.ID, 0, len(versions))
	for _, version := range versions {
		variableIDs = append(variableIDs, version.VariableID)
	}
	return variableIDs
}
