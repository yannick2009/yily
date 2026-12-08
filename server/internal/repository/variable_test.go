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

func Test_VariableRepository_List_SearchIsCaseInsensitiveOnUppercaseNames(t *testing.T) {
	t.Parallel()

	db := testutil.NewDB(t)
	fx := testutil.NewFixtures(t, db)
	ctx := context.Background()

	environment := fx.Project().Environments[0]
	fx.Variable(environment.ID, "DATABASE_URL", "postgres://localhost")
	fx.Variable(environment.ID, "API_KEY", "secret")

	variables, err := fx.Variables.List(ctx, environment.ID, repository.VariableListFilter{Search: "database"})
	require.NoError(t, err)
	require.Equal(t, []string{"DATABASE_URL"}, variableNames(variables))

	// A whitespace-only search is treated as no filter.
	variables, err = fx.Variables.List(ctx, environment.ID, repository.VariableListFilter{Search: "   "})
	require.NoError(t, err)
	require.Equal(t, []string{"API_KEY", "DATABASE_URL"}, variableNames(variables))
}

func Test_VariableRepository_List_TagFilterUsesORSemantics(t *testing.T) {
	t.Parallel()

	db := testutil.NewDB(t)
	fx := testutil.NewFixtures(t, db)
	ctx := context.Background()

	project := fx.Project()
	environment := project.Environments[0]
	alphaTag := fx.Tag(project.ID, "alpha")
	bravoTag := fx.Tag(project.ID, "bravo")
	charlieTag := fx.Tag(project.ID, "charlie")

	alpha := fx.Variable(environment.ID, "ALPHA", "a")
	bravo := fx.Variable(environment.ID, "BRAVO", "b")
	charlie := fx.Variable(environment.ID, "CHARLIE", "c")
	delta := fx.Variable(environment.ID, "DELTA", "d")
	fx.Variable(environment.ID, "ECHO", "e")

	require.NoError(t, fx.Variables.SetTags(ctx, alpha.ID, []id.ID{alphaTag.ID}))
	require.NoError(t, fx.Variables.SetTags(ctx, bravo.ID, []id.ID{bravoTag.ID}))
	require.NoError(t, fx.Variables.SetTags(ctx, charlie.ID, []id.ID{alphaTag.ID, bravoTag.ID}))
	require.NoError(t, fx.Variables.SetTags(ctx, delta.ID, []id.ID{charlieTag.ID}))

	// A variable matches when it has at least one of the requested tags.
	variables, err := fx.Variables.List(ctx, environment.ID, repository.VariableListFilter{
		TagIDs: []id.ID{alphaTag.ID, bravoTag.ID},
	})
	require.NoError(t, err)
	require.Equal(t, []string{"ALPHA", "BRAVO", "CHARLIE"}, variableNames(variables))

	variables, err = fx.Variables.List(ctx, environment.ID, repository.VariableListFilter{
		TagIDs: []id.ID{charlieTag.ID},
	})
	require.NoError(t, err)
	require.Equal(t, []string{"DELTA"}, variableNames(variables))
}

func Test_VariableRepository_List_SortsByNameAndCreatedAt(t *testing.T) {
	t.Parallel()

	db := testutil.NewDB(t)
	fx := testutil.NewFixtures(t, db)
	ctx := context.Background()

	environment := fx.Project().Environments[0]
	charlie := fx.Variable(environment.ID, "CHARLIE", "c")
	alpha := fx.Variable(environment.ID, "ALPHA", "a")
	bravo := fx.Variable(environment.ID, "BRAVO", "b")

	base := time.Date(2026, time.January, 1, 12, 0, 0, 0, time.UTC)
	setVariableCreatedAt(t, db, charlie.ID, base)
	setVariableCreatedAt(t, db, alpha.ID, base.Add(time.Hour))
	setVariableCreatedAt(t, db, bravo.ID, base.Add(2*time.Hour))

	tests := []struct {
		name  string
		sort  repository.VariableSortField
		order repository.VariableSortOrder
		want  []string
	}{
		{"name ascending", repository.VariableSortByName, repository.VariableSortAsc, []string{"ALPHA", "BRAVO", "CHARLIE"}},
		{"name descending", repository.VariableSortByName, repository.VariableSortDesc, []string{"CHARLIE", "BRAVO", "ALPHA"}},
		{"created_at ascending", repository.VariableSortByCreatedAt, repository.VariableSortAsc, []string{"CHARLIE", "ALPHA", "BRAVO"}},
		{"created_at descending", repository.VariableSortByCreatedAt, repository.VariableSortDesc, []string{"BRAVO", "ALPHA", "CHARLIE"}},
		{
			"unknown sort and order fall back to name ascending",
			repository.VariableSortField("bogus"),
			repository.VariableSortOrder("sideways"),
			[]string{"ALPHA", "BRAVO", "CHARLIE"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			variables, err := fx.Variables.List(ctx, environment.ID, repository.VariableListFilter{
				Sort:  tt.sort,
				Order: tt.order,
			})
			require.NoError(t, err)
			require.Equal(t, tt.want, variableNames(variables))
		})
	}
}

func Test_VariableRepository_List_PreloadsTagsOrderedCaseInsensitively(t *testing.T) {
	t.Parallel()

	db := testutil.NewDB(t)
	fx := testutil.NewFixtures(t, db)
	ctx := context.Background()

	project := fx.Project()
	environment := project.Environments[0]
	variable := fx.Variable(environment.ID, "API_KEY", "secret")

	zebra := fx.Tag(project.ID, "zebra")
	alpha := fx.Tag(project.ID, "Alpha")
	beta := fx.Tag(project.ID, "beta")
	require.NoError(t, fx.Variables.SetTags(ctx, variable.ID, []id.ID{zebra.ID, alpha.ID, beta.ID}))

	variables, err := fx.Variables.List(ctx, environment.ID, repository.VariableListFilter{})
	require.NoError(t, err)
	require.Len(t, variables, 1)
	require.Equal(t, []string{"Alpha", "beta", "zebra"}, tagNames(variables[0].Tags))
}

func Test_VariableRepository_List_ComputesActiveFromActiveVersions(t *testing.T) {
	t.Parallel()

	db := testutil.NewDB(t)
	fx := testutil.NewFixtures(t, db)
	ctx := context.Background()

	environment := fx.Project().Environments[0]
	fx.Variable(environment.ID, "ACTIVE", "value")
	fx.Variable(environment.ID, "NO_VERSION", "")
	deactivated := fx.Variable(environment.ID, "DEACTIVATED", "value")
	require.NoError(t, fx.Versions.DeactivateAll(ctx, deactivated.ID))

	variables, err := fx.Variables.List(ctx, environment.ID, repository.VariableListFilter{})
	require.NoError(t, err)
	require.Equal(t, map[string]bool{
		"ACTIVE":      true,
		"NO_VERSION":  false,
		"DEACTIVATED": false,
	}, activeByName(variables))
}

func Test_VariableRepository_GetByNames_MatchesExactNames(t *testing.T) {
	t.Parallel()

	db := testutil.NewDB(t)
	fx := testutil.NewFixtures(t, db)
	ctx := context.Background()

	environment := fx.Project().Environments[0]
	fx.Variable(environment.ID, "API_KEY", "a")
	fx.Variable(environment.ID, "DB_URL", "b")

	variables, err := fx.Variables.GetByNames(ctx, environment.ID, []string{"API_KEY", "DB_URL"})
	require.NoError(t, err)
	require.ElementsMatch(t, []string{"API_KEY", "DB_URL"}, variableNames(variables))

	variables, err = fx.Variables.GetByNames(ctx, environment.ID, []string{"API_KEY", "MISSING"})
	require.NoError(t, err)
	require.Equal(t, []string{"API_KEY"}, variableNames(variables))

	// Variable names are stored uppercase, so a lowercase name does not match.
	variables, err = fx.Variables.GetByNames(ctx, environment.ID, []string{"api_key"})
	require.NoError(t, err)
	require.Empty(t, variables)

	variables, err = fx.Variables.GetByNames(ctx, environment.ID, nil)
	require.NoError(t, err)
	require.Empty(t, variables)
}

func Test_VariableRepository_SetTags_ReplacesAndClears(t *testing.T) {
	t.Parallel()

	db := testutil.NewDB(t)
	fx := testutil.NewFixtures(t, db)
	ctx := context.Background()

	project := fx.Project()
	first := fx.Tag(project.ID, "first")
	second := fx.Tag(project.ID, "second")
	variable := fx.Variable(project.Environments[0].ID, "API_KEY", "secret")

	require.NoError(t, fx.Variables.SetTags(ctx, variable.ID, []id.ID{first.ID}))
	require.Equal(t, []string{"first"}, tagNames(variableTags(t, fx.Variables, variable.ID)))

	require.NoError(t, fx.Variables.SetTags(ctx, variable.ID, []id.ID{second.ID}))
	require.Equal(t, []string{"second"}, tagNames(variableTags(t, fx.Variables, variable.ID)))

	require.NoError(t, fx.Variables.SetTags(ctx, variable.ID, nil))
	require.Empty(t, variableTags(t, fx.Variables, variable.ID))
}

func Test_VariableRepository_SetTags_RejectsTagFromAnotherProject(t *testing.T) {
	t.Parallel()

	db := testutil.NewDB(t)
	fx := testutil.NewFixtures(t, db)
	ctx := context.Background()

	project := fx.Project()
	variable := fx.Variable(project.Environments[0].ID, "API_KEY", "secret")
	sameProjectTag := fx.Tag(project.ID, "same")
	otherProjectTag := fx.Tag(fx.ProjectNamed("other").ID, "other")

	require.NoError(t, fx.Variables.SetTags(ctx, variable.ID, []id.ID{sameProjectTag.ID}))

	err := fx.Variables.SetTags(ctx, variable.ID, []id.ID{otherProjectTag.ID})
	require.ErrorIs(t, err, repository.ErrTagNotInProject)
	require.Equal(t, []string{"same"}, tagNames(variableTags(t, fx.Variables, variable.ID)), "a rejected update must leave the tags unchanged")
}

func Test_VariableRepository_SetTags_IgnoresUnknownTagIDs(t *testing.T) {
	t.Parallel()

	db := testutil.NewDB(t)
	fx := testutil.NewFixtures(t, db)
	ctx := context.Background()

	project := fx.Project()
	variable := fx.Variable(project.Environments[0].ID, "API_KEY", "secret")
	known := fx.Tag(project.ID, "known")
	unknown := id.New(id.PrefixTag)

	// Current behavior, documented by issue #105: unknown tag IDs are ignored.
	// SetTags replaces the whole set, so passing only unknown IDs clears it.
	require.NoError(t, fx.Variables.SetTags(ctx, variable.ID, []id.ID{known.ID}))
	require.NoError(t, fx.Variables.SetTags(ctx, variable.ID, []id.ID{unknown}))
	require.Empty(t, variableTags(t, fx.Variables, variable.ID))

	// A mix of known and unknown IDs keeps the known ones.
	require.NoError(t, fx.Variables.SetTags(ctx, variable.ID, []id.ID{known.ID}))
	require.NoError(t, fx.Variables.SetTags(ctx, variable.ID, []id.ID{known.ID, unknown}))
	require.Equal(t, []string{"known"}, tagNames(variableTags(t, fx.Variables, variable.ID)))
}

func Test_VariableRepository_SetTags_MissingVariable(t *testing.T) {
	t.Parallel()

	db := testutil.NewDB(t)
	fx := testutil.NewFixtures(t, db)

	err := fx.Variables.SetTags(context.Background(), id.New(id.PrefixVariable), nil)
	require.ErrorIs(t, err, repository.ErrVariableNotFound)
}

func Test_VariableRepository_CountsByEnvironmentAndProject(t *testing.T) {
	t.Parallel()

	db := testutil.NewDB(t)
	fx := testutil.NewFixtures(t, db)
	ctx := context.Background()

	project := fx.Project()
	environment := project.Environments[0]
	staging := fx.Environment(project.ID, "staging")
	otherProject := fx.ProjectNamed("other")
	otherEnvironment := otherProject.Environments[0]

	fx.Variable(environment.ID, "A", "1")
	fx.Variable(environment.ID, "B", "2")
	fx.Variable(staging.ID, "C", "3")
	fx.Variable(otherEnvironment.ID, "D", "4")

	count, err := fx.Variables.CountByEnvironmentID(ctx, environment.ID)
	require.NoError(t, err)
	require.Equal(t, int64(2), count)

	count, err = fx.Variables.CountByEnvironmentID(ctx, staging.ID)
	require.NoError(t, err)
	require.Equal(t, int64(1), count)

	count, err = fx.Variables.CountByProjectID(ctx, project.ID)
	require.NoError(t, err)
	require.Equal(t, int64(3), count, "the project count must span every environment")

	count, err = fx.Variables.CountByProjectID(ctx, otherProject.ID)
	require.NoError(t, err)
	require.Equal(t, int64(1), count)
}

// variableNames returns the names of the given variables in their current order.
func variableNames(variables []model.Variable) []string {
	names := make([]string, 0, len(variables))
	for _, variable := range variables {
		names = append(names, variable.Name)
	}
	return names
}

// activeByName maps each variable name to its computed Active flag.
func activeByName(variables []model.Variable) map[string]bool {
	active := make(map[string]bool, len(variables))
	for _, variable := range variables {
		active[variable.Name] = variable.Active
	}
	return active
}

// tagNames returns the names of the given tags in their current order.
func tagNames(tags []model.Tag) []string {
	names := make([]string, 0, len(tags))
	for _, tag := range tags {
		names = append(names, tag.Name)
	}
	return names
}

// setVariableCreatedAt overrides the automatic creation timestamp so ordering
// tests do not depend on how fast the fixtures are inserted.
func setVariableCreatedAt(t *testing.T, db *gorm.DB, variableID id.ID, createdAt time.Time) {
	t.Helper()
	require.NoError(t, db.Model(&model.Variable{}).Where("id = ?", variableID).Update("created_at", createdAt).Error)
}

// variableTags reloads a variable through the repository so its tags are
// preloaded in the same order the API exposes them.
func variableTags(t *testing.T, variables repository.VariableRepository, variableID id.ID) []model.Tag {
	t.Helper()
	variable, err := variables.GetByID(context.Background(), variableID)
	require.NoError(t, err)
	return variable.Tags
}
