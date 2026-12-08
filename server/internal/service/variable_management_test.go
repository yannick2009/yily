package service_test

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	"github.com/yannick2009/yily/internal/domain/model"
	"github.com/yannick2009/yily/internal/domain/types"
	"github.com/yannick2009/yily/internal/id"
	"github.com/yannick2009/yily/internal/repository"
	"github.com/yannick2009/yily/internal/service"
)

// variableNames returns the names of a variable list, in order.
func variableNames(list []model.Variable) []string {
	names := make([]string, len(list))
	for i, v := range list {
		names[i] = v.Name
	}
	return names
}

func Test_VariableService_SetName(t *testing.T) {
	ctx := context.Background()
	fx, variables, audit := newVariableService(t)
	env := fx.Project().Environments[0]

	v, err := variables.Create(ctx, env.ID, "old name", "v")
	require.NoError(t, err)

	audit.Reset()
	require.NoError(t, variables.SetName(ctx, v.ID, "new name"))

	got, err := fx.Variables.GetByID(ctx, v.ID)
	require.NoError(t, err)
	require.Equal(t, "NEW_NAME", got.Name, "the name must be normalized")

	events := audit.Events()
	require.Len(t, events, 1)
	require.Equal(t, string(types.ActionUpdated), events[0].Action)

	var meta map[string]string
	require.NoError(t, json.Unmarshal([]byte(events[0].Metadata), &meta))
	require.Equal(t, "OLD_NAME", meta["old_name"])
	require.Equal(t, "NEW_NAME", meta["new_name"])

	// A same-name update omits the rename metadata.
	audit.Reset()
	require.NoError(t, variables.SetName(ctx, v.ID, "NEW_NAME"))
	events = audit.Events()
	require.Len(t, events, 1)
	require.Empty(t, events[0].Metadata)

	// A conflicting name is rejected.
	other, err := variables.Create(ctx, env.ID, "other", "v2")
	require.NoError(t, err)
	require.ErrorIs(t, variables.SetName(ctx, other.ID, "NEW_NAME"), repository.ErrVariableNameAlreadyExists)
}

func Test_VariableService_Delete_Cascades(t *testing.T) {
	ctx := context.Background()
	fx, variables, audit := newVariableService(t)
	env := fx.Project().Environments[0]

	v, err := variables.Create(ctx, env.ID, "API_KEY", "secret")
	require.NoError(t, err)
	_, err = variables.AddVersion(ctx, v.ID, "secret-v2")
	require.NoError(t, err)

	tag := fx.Tag(env.ProjectID, "backend")
	require.NoError(t, variables.SetTags(ctx, v.ID, []id.ID{tag.ID}))

	audit.Reset()
	require.NoError(t, variables.Delete(ctx, v.ID))

	_, err = fx.Variables.GetByID(ctx, v.ID)
	require.ErrorIs(t, err, repository.ErrVariableNotFound)

	var versionCount int64
	require.NoError(t, fx.DB.Model(&model.VariableVersion{}).Where("variable_id = ?", v.ID).Count(&versionCount).Error)
	require.Zero(t, versionCount, "versions must cascade")

	var tagLinkCount int64
	require.NoError(t, fx.DB.Table("variable_tags").Where("variable_id = ?", v.ID).Count(&tagLinkCount).Error)
	require.Zero(t, tagLinkCount, "variable_tags rows must cascade")

	events := audit.Events()
	require.Len(t, events, 1)
	require.Equal(t, string(types.ActionDeleted), events[0].Action)
	require.Equal(t, v.ID, events[0].ResourceID)
	require.Equal(t, "API_KEY", events[0].ResourceName)
}

func Test_VariableService_SetTags(t *testing.T) {
	ctx := context.Background()
	fx, variables, _ := newVariableService(t)
	project := fx.Project()
	env := project.Environments[0]

	v, err := variables.Create(ctx, env.ID, "VAR", "v")
	require.NoError(t, err)

	tagAlpha := fx.Tag(project.ID, "alpha")
	tagBeta := fx.Tag(project.ID, "Beta")
	tagGamma := fx.Tag(project.ID, "gamma")

	// Replace, and return tags ordered case-insensitively.
	require.NoError(t, variables.SetTags(ctx, v.ID, []id.ID{tagBeta.ID, tagAlpha.ID}))
	got, err := fx.Variables.GetByID(ctx, v.ID)
	require.NoError(t, err)
	require.Equal(t, []string{"alpha", "Beta"}, []string{got.Tags[0].Name, got.Tags[1].Name})

	// An empty slice clears every tag.
	require.NoError(t, variables.SetTags(ctx, v.ID, nil))
	got, err = fx.Variables.GetByID(ctx, v.ID)
	require.NoError(t, err)
	require.Empty(t, got.Tags)

	// A tag from another project is rejected.
	other := fx.ProjectNamed("other")
	foreign := fx.Tag(other.ID, "foreign")
	require.ErrorIs(t, variables.SetTags(ctx, v.ID, []id.ID{foreign.ID}), repository.ErrTagNotInProject)

	// Unknown tag IDs are silently ignored (pinned behavior).
	require.NoError(t, variables.SetTags(ctx, v.ID, []id.ID{tagGamma.ID, id.New(id.PrefixTag)}))
	got, err = fx.Variables.GetByID(ctx, v.ID)
	require.NoError(t, err)
	require.Len(t, got.Tags, 1)
	require.Equal(t, "gamma", got.Tags[0].Name)
}

func Test_VariableService_List_SearchCaseInsensitive(t *testing.T) {
	ctx := context.Background()
	fx, variables, _ := newVariableService(t)
	env := fx.Project().Environments[0]

	_, err := variables.Create(ctx, env.ID, "alpha", "1")
	require.NoError(t, err)
	_, err = variables.Create(ctx, env.ID, "BETA", "2")
	require.NoError(t, err)
	_, err = variables.Create(ctx, env.ID, "gamma", "3")
	require.NoError(t, err)

	list, err := variables.List(ctx, env.ID, service.VariableListFilter{Search: "bet"})
	require.NoError(t, err)
	require.Equal(t, []string{"BETA"}, variableNames(list))
}

func Test_VariableService_List_Sort(t *testing.T) {
	ctx := context.Background()
	fx, variables, _ := newVariableService(t)
	env := fx.Project().Environments[0]

	base := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	for i, name := range []string{"alpha", "BETA", "gamma"} {
		v, err := variables.Create(ctx, env.ID, name, "v")
		require.NoError(t, err)
		require.NoError(t, fx.DB.Model(&model.Variable{}).Where("id = ?", v.ID).
			Update("created_at", base.Add(time.Duration(i)*time.Minute)).Error)
	}

	tests := []struct {
		name   string
		filter service.VariableListFilter
		want   []string
	}{
		{"default name asc", service.VariableListFilter{}, []string{"ALPHA", "BETA", "GAMMA"}},
		{"name desc", service.VariableListFilter{Sort: repository.VariableSortByName, Order: repository.VariableSortDesc}, []string{"GAMMA", "BETA", "ALPHA"}},
		{"created_at asc", service.VariableListFilter{Sort: repository.VariableSortByCreatedAt, Order: repository.VariableSortAsc}, []string{"ALPHA", "BETA", "GAMMA"}},
		{"created_at desc", service.VariableListFilter{Sort: repository.VariableSortByCreatedAt, Order: repository.VariableSortDesc}, []string{"GAMMA", "BETA", "ALPHA"}},
		{"unknown values fall back", service.VariableListFilter{Sort: repository.VariableSortField("bogus"), Order: repository.VariableSortOrder("bogus")}, []string{"ALPHA", "BETA", "GAMMA"}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			list, err := variables.List(ctx, env.ID, tt.filter)
			require.NoError(t, err)
			require.Equal(t, tt.want, variableNames(list))
		})
	}
}

func Test_VariableService_List_TagFilterOR(t *testing.T) {
	ctx := context.Background()
	fx, variables, _ := newVariableService(t)
	project := fx.Project()
	env := project.Environments[0]

	v1, err := variables.Create(ctx, env.ID, "AAA", "1")
	require.NoError(t, err)
	v2, err := variables.Create(ctx, env.ID, "BBB", "2")
	require.NoError(t, err)
	v3, err := variables.Create(ctx, env.ID, "CCC", "3")
	require.NoError(t, err)

	tagA := fx.Tag(project.ID, "a")
	tagB := fx.Tag(project.ID, "b")
	tagC := fx.Tag(project.ID, "c")
	require.NoError(t, variables.SetTags(ctx, v1.ID, []id.ID{tagA.ID}))
	require.NoError(t, variables.SetTags(ctx, v2.ID, []id.ID{tagB.ID}))
	require.NoError(t, variables.SetTags(ctx, v3.ID, []id.ID{tagC.ID}))

	list, err := variables.List(ctx, env.ID, service.VariableListFilter{TagIDs: []id.ID{tagA.ID, tagB.ID}})
	require.NoError(t, err)
	// OR semantics: a variable matches if it has any of the requested tags.
	require.Equal(t, []string{"AAA", "BBB"}, variableNames(list))
}

func Test_VariableService_List_Active(t *testing.T) {
	ctx := context.Background()
	fx, variables, _ := newVariableService(t)
	env := fx.Project().Environments[0]

	_, err := variables.Create(ctx, env.ID, "AAA", "secret")
	require.NoError(t, err)
	_, err = variables.Create(ctx, env.ID, "BBB", "")
	require.NoError(t, err)

	list, err := variables.List(ctx, env.ID, service.VariableListFilter{})
	require.NoError(t, err)
	require.Len(t, list, 2)
	require.Equal(t, []string{"AAA", "BBB"}, variableNames(list))
	require.True(t, list[0].Active, "AAA has an active version")
	require.False(t, list[1].Active, "BBB has no active version")
}

func Test_VariableService_GetValues_Validation(t *testing.T) {
	ctx := context.Background()
	fx, variables, _ := newVariableService(t)
	env := fx.Project().Environments[0]

	_, err := variables.Create(ctx, env.ID, "A", "1")
	require.NoError(t, err)

	_, err = variables.GetValues(ctx, env.ID, []service.VariableSelection{{Name: "a", Version: 0}, {Name: "A", Version: 0}})
	require.ErrorIs(t, err, service.ErrDuplicateVariableSelection)

	_, err = variables.GetValues(ctx, env.ID, []service.VariableSelection{{Name: "A", Version: -1}})
	require.ErrorIs(t, err, service.ErrInvalidVariableVersion)

	// Blank names are skipped.
	values, err := variables.GetValues(ctx, env.ID, []service.VariableSelection{{Name: "  ", Version: 0}, {Name: "A", Version: 0}})
	require.NoError(t, err)
	require.Equal(t, map[string]string{"A": "1"}, values)

	// An empty selection returns an empty map.
	values, err = variables.GetValues(ctx, env.ID, nil)
	require.NoError(t, err)
	require.Empty(t, values)

	// An unknown environment is rejected.
	_, err = variables.GetValues(ctx, id.New(id.PrefixEnvironment), []service.VariableSelection{{Name: "A", Version: 0}})
	require.ErrorIs(t, err, repository.ErrEnvironmentNotFound)
}

func Test_VariableService_GetValues_VersionSelection(t *testing.T) {
	ctx := context.Background()
	fx, variables, _ := newVariableService(t)
	env := fx.Project().Environments[0]

	v, err := variables.Create(ctx, env.ID, "VAR", "v1")
	require.NoError(t, err)
	_, err = variables.AddVersion(ctx, v.ID, "v2")
	require.NoError(t, err)

	// Version 0 selects the active version.
	values, err := variables.GetValues(ctx, env.ID, []service.VariableSelection{{Name: "VAR", Version: 0}})
	require.NoError(t, err)
	require.Equal(t, "v2", values["VAR"])

	// A positive version selects that exact version.
	values, err = variables.GetValues(ctx, env.ID, []service.VariableSelection{{Name: "VAR", Version: 1}})
	require.NoError(t, err)
	require.Equal(t, "v1", values["VAR"])

	// Mixed versions in one request are grouped correctly.
	other, err := variables.Create(ctx, env.ID, "OTHER", "o1")
	require.NoError(t, err)
	_, err = variables.AddVersion(ctx, other.ID, "o2")
	require.NoError(t, err)

	values, err = variables.GetValues(ctx, env.ID, []service.VariableSelection{
		{Name: "VAR", Version: 1},
		{Name: "OTHER", Version: 0},
	})
	require.NoError(t, err)
	require.Equal(t, "v1", values["VAR"])
	require.Equal(t, "o2", values["OTHER"])
}

func Test_VariableService_GetValues_Missing(t *testing.T) {
	ctx := context.Background()
	fx, variables, _ := newVariableService(t)
	env := fx.Project().Environments[0]

	_, err := variables.Create(ctx, env.ID, "VAR", "v1")
	require.NoError(t, err)

	// A missing variable is silently omitted (no error).
	values, err := variables.GetValues(ctx, env.ID, []service.VariableSelection{{Name: "MISSING", Version: 0}})
	require.NoError(t, err)
	require.Empty(t, values)

	// A variable that exists but has no active version yields an empty string.
	_, err = variables.Create(ctx, env.ID, "EMPTY", "")
	require.NoError(t, err)
	values, err = variables.GetValues(ctx, env.ID, []service.VariableSelection{{Name: "EMPTY", Version: 0}})
	require.NoError(t, err)
	require.Equal(t, "", values["EMPTY"])

	// A missing requested version for an existing variable is an error.
	_, err = variables.GetValues(ctx, env.ID, []service.VariableSelection{{Name: "VAR", Version: 99}})
	require.ErrorIs(t, err, repository.ErrVariableVersionNotFound)
}

func Test_VariableService_GetValues_RevealedAudit(t *testing.T) {
	ctx := context.Background()
	fx, variables, audit := newVariableService(t)
	env := fx.Project().Environments[0]

	_, err := variables.Create(ctx, env.ID, "A", "secret-a")
	require.NoError(t, err)
	_, err = variables.Create(ctx, env.ID, "B", "")
	require.NoError(t, err)

	audit.Reset()
	values, err := variables.GetValues(ctx, env.ID, []service.VariableSelection{
		{Name: "A", Version: 0},
		{Name: "B", Version: 0}, // no active version → empty string
		{Name: "C", Version: 0}, // missing → omitted
	})
	require.NoError(t, err)
	require.Equal(t, "secret-a", values["A"])
	require.Equal(t, "", values["B"])
	require.NotContains(t, values, "C")

	// Exactly one revealed event, for the variable with a value.
	events := audit.Events()
	require.Len(t, events, 1)
	require.Equal(t, string(types.ActionRevealed), events[0].Action)
	require.Equal(t, "A", events[0].ResourceName)
}
