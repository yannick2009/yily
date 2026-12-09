package cli

import (
	"bytes"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	"github.com/yannick2009/yily/internal/api"
	"github.com/yannick2009/yily/internal/domain/model"
	"github.com/yannick2009/yily/internal/id"
)

func Test_orDash(t *testing.T) {
	t.Parallel()

	require.Equal(t, "—", orDash(""))
	require.Equal(t, "value", orDash("value"))
}

func Test_formatTime(t *testing.T) {
	t.Parallel()

	require.Equal(t, "—", formatTime(time.Time{}))

	local := time.Date(2026, 1, 2, 3, 4, 5, 0, time.Local)
	require.Equal(t, "2026-01-02 03:04", formatTime(local))
}

func Test_yesNo(t *testing.T) {
	t.Parallel()

	require.Equal(t, "yes", yesNo(true))
	require.Equal(t, "no", yesNo(false))
}

func Test_tagNames(t *testing.T) {
	t.Parallel()

	require.Equal(t, "—", tagNames(nil))
	require.Equal(t, "backend, api", tagNames([]model.Tag{{Name: "backend"}, {Name: "api"}}))
}

func Test_printRecap(t *testing.T) {
	t.Parallel()

	var buf bytes.Buffer
	require.NoError(t, printRecap(&buf, api.DashboardStats{Projects: 1, Environments: 2, Variables: 3, Tokens: 4}))

	lines := strings.Split(strings.TrimSpace(buf.String()), "\n")
	require.Len(t, lines, 4)
	rows := []struct{ label, value string }{
		{"Projects", "1"},
		{"Environments", "2"},
		{"Variables", "3"},
		{"Tokens", "4"},
	}
	for i, row := range rows {
		require.Contains(t, lines[i], row.label)
		require.True(t, strings.HasSuffix(lines[i], row.value), "line %q must end with %q", lines[i], row.value)
	}
}

func Test_PrintHelpers(t *testing.T) {
	t.Parallel()

	projectID := id.New(id.PrefixProject)
	environmentID := id.New(id.PrefixEnvironment)
	variableID := id.New(id.PrefixVariable)
	versionID := id.New(id.PrefixVersion)
	tagID := id.New(id.PrefixTag)
	created := time.Date(2026, 1, 2, 3, 4, 5, 0, time.Local)

	t.Run("projects table", func(t *testing.T) {
		t.Parallel()

		var buf bytes.Buffer
		printProjectsTable(&buf, []api.ProjectSummaryResponse{{
			ID:               projectID,
			Name:             "Alpha",
			EnvironmentCount: 2,
			TagCount:         3,
			CreatedAt:        created,
		}})
		out := buf.String()
		for _, want := range []string{"ID", "NAME", "ENVIRONMENTS", "TAGS", "CREATED", string(projectID), "Alpha", "2026-01-02 03:04"} {
			require.Contains(t, out, want)
		}
	})

	t.Run("single project table", func(t *testing.T) {
		t.Parallel()

		var buf bytes.Buffer
		printProjectTable(&buf, model.Project{ID: projectID, Name: "Alpha", CreatedAt: created, UpdatedAt: created})
		out := buf.String()
		for _, want := range []string{"FIELD", "VALUE", string(projectID), "Alpha"} {
			require.Contains(t, out, want)
		}
	})

	t.Run("environments table", func(t *testing.T) {
		t.Parallel()

		var buf bytes.Buffer
		printEnvironmentsTable(&buf, []api.EnvironmentSummaryResponse{
			{ID: environmentID, Name: "staging", Description: "", VariableCount: 4, CreatedAt: created},
			{ID: id.New(id.PrefixEnvironment), Name: "prod", Description: "Production", VariableCount: 0, CreatedAt: created},
		})
		out := buf.String()
		for _, want := range []string{"DESCRIPTION", "VARIABLES", string(environmentID), "staging", "Production", "—"} {
			require.Contains(t, out, want)
		}
	})

	t.Run("single environment table", func(t *testing.T) {
		t.Parallel()

		var buf bytes.Buffer
		printEnvironmentTable(&buf, model.Environment{
			ID: environmentID, Name: "staging", ProjectID: projectID, CreatedAt: created, UpdatedAt: created,
		})
		out := buf.String()
		for _, want := range []string{"Project", string(projectID), "staging"} {
			require.Contains(t, out, want)
		}
	})

	t.Run("variables table", func(t *testing.T) {
		t.Parallel()

		var buf bytes.Buffer
		printVariablesTable(&buf, []model.Variable{
			{ID: variableID, Name: "API_KEY", Active: true, CreatedAt: created, Tags: []model.Tag{{ID: tagID, Name: "backend"}}},
			{ID: id.New(id.PrefixVariable), Name: "DB_URL", Active: false, CreatedAt: created},
		})
		out := buf.String()
		for _, want := range []string{"ACTIVE", "TAGS", "API_KEY", "DB_URL", "yes", "no", "backend"} {
			require.Contains(t, out, want)
		}
	})

	t.Run("single variable table", func(t *testing.T) {
		t.Parallel()

		var buf bytes.Buffer
		printVariableTable(&buf, model.Variable{
			ID: variableID, Name: "API_KEY", EnvironmentID: environmentID, CreatedAt: created, UpdatedAt: created,
		})
		out := buf.String()
		for _, want := range []string{"Environment", string(environmentID), "API_KEY"} {
			require.Contains(t, out, want)
		}
	})

	t.Run("versions table", func(t *testing.T) {
		t.Parallel()

		var buf bytes.Buffer
		printVariableVersionsTable(&buf, []model.VariableVersion{
			{ID: versionID, VariableID: variableID, Version: 2, Active: true, CreatedAt: created, UpdatedAt: created},
		})
		out := buf.String()
		for _, want := range []string{"VERSION", string(versionID), "2", "yes"} {
			require.Contains(t, out, want)
		}
	})

	t.Run("single version table", func(t *testing.T) {
		t.Parallel()

		var buf bytes.Buffer
		printVariableVersionTable(&buf, model.VariableVersion{
			ID: versionID, VariableID: variableID, Version: 2, Active: true, CreatedAt: created, UpdatedAt: created,
		})
		out := buf.String()
		for _, want := range []string{"Variable", string(variableID), "Version", "2"} {
			require.Contains(t, out, want)
		}
	})

	t.Run("tags table", func(t *testing.T) {
		t.Parallel()

		var buf bytes.Buffer
		printTagsTable(&buf, []model.Tag{{ID: tagID, Name: "backend", CreatedAt: created, UpdatedAt: created}})
		out := buf.String()
		for _, want := range []string{"ID", "NAME", string(tagID), "backend"} {
			require.Contains(t, out, want)
		}
	})
}
