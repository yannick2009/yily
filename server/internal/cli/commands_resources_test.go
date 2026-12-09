package cli

import (
	"bytes"
	"io"
	"mime"
	"mime/multipart"
	"net/http"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"
)

func Test_Commands_Projects(t *testing.T) {
	srv := newCommandServer(t)
	setupCommandConfig(t, srv.URL)
	resetCommandGlobals()
	projectID := srv.projectID.String()

	out, err := runCLI(t, ProjectsCmd, "", "create", "Alpha")
	require.NoError(t, err)
	require.Contains(t, out, `Project "Alpha" created (id: `+projectID+`)`)
	last := srv.lastRequest(t)
	require.Equal(t, http.MethodPost, last.method)
	require.Equal(t, "/api/v1/projects", last.path)
	require.JSONEq(t, `{"name":"Alpha"}`, string(last.body))

	out, err = runCLI(t, ProjectsCmd, "", "list")
	require.NoError(t, err)
	require.Contains(t, out, "NAME")
	require.Contains(t, out, "Alpha")
	require.Contains(t, out, projectID)

	out, err = runCLI(t, ProjectsCmd, "", "get", projectID)
	require.NoError(t, err)
	require.Contains(t, out, "Alpha")
	require.Contains(t, out, projectID)

	out, err = runCLI(t, ProjectsCmd, "", "set-name", projectID, "Beta")
	require.NoError(t, err)
	require.Contains(t, out, `Project name set to "Beta".`)
	require.JSONEq(t, `{"name":"Beta"}`, string(srv.lastRequest(t).body))

	// Declining the confirmation makes no request.
	before := srv.requestCount()
	out, err = runCLI(t, ProjectsCmd, "n\n", "delete", projectID)
	require.NoError(t, err)
	require.Contains(t, out, "Cancelled.")
	require.Equal(t, before, srv.requestCount())

	out, err = runCLI(t, ProjectsCmd, "", "delete", projectID, "--yes")
	require.NoError(t, err)
	require.Contains(t, out, "Project deleted.")
	last = srv.lastRequest(t)
	require.Equal(t, http.MethodDelete, last.method)
	require.Equal(t, "/api/v1/projects/"+projectID, last.path)
}

func Test_Commands_Environments(t *testing.T) {
	srv := newCommandServer(t)
	setupCommandConfig(t, srv.URL)
	resetCommandGlobals()
	projectID := srv.projectID.String()
	environmentID := srv.environmentID.String()

	out, err := runCLI(t, EnvironmentsCmd, "", "create", projectID, "staging", "--description", "Staging env")
	require.NoError(t, err)
	require.Contains(t, out, `Environment "staging" created (id: `+environmentID+`)`)
	last := srv.lastRequest(t)
	require.JSONEq(t, `{"name":"staging","description":"Staging env"}`, string(last.body))

	out, err = runCLI(t, EnvironmentsCmd, "", "list", projectID)
	require.NoError(t, err)
	require.Contains(t, out, "staging")
	require.Contains(t, out, environmentID)

	out, err = runCLI(t, EnvironmentsCmd, "", "get", environmentID)
	require.NoError(t, err)
	require.Contains(t, out, "staging")

	out, err = runCLI(t, EnvironmentsCmd, "", "clone", environmentID, "staging-2")
	require.NoError(t, err)
	require.Contains(t, out, `Environment cloned as "staging-2".`)
	require.JSONEq(t, `{"name":"staging-2","copy_tags":false}`, string(srv.lastRequest(t).body))

	out, err = runCLI(t, EnvironmentsCmd, "", "set-name", environmentID, "production")
	require.NoError(t, err)
	require.Contains(t, out, `Environment name set to "production".`)
	require.JSONEq(t, `{"name":"production"}`, string(srv.lastRequest(t).body))

	out, err = runCLI(t, EnvironmentsCmd, "", "set-description", environmentID, "Production")
	require.NoError(t, err)
	require.Contains(t, out, "Environment description updated.")
	require.JSONEq(t, `{"description":"Production"}`, string(srv.lastRequest(t).body))

	out, err = runCLI(t, EnvironmentsCmd, "", "set-description", environmentID, "")
	require.NoError(t, err)
	require.Contains(t, out, "Environment description cleared.")
	require.JSONEq(t, `{"description":""}`, string(srv.lastRequest(t).body))

	before := srv.requestCount()
	out, err = runCLI(t, EnvironmentsCmd, "n\n", "delete", environmentID)
	require.NoError(t, err)
	require.Contains(t, out, "Cancelled.")
	require.Equal(t, before, srv.requestCount())

	out, err = runCLI(t, EnvironmentsCmd, "", "delete", environmentID, "--yes")
	require.NoError(t, err)
	require.Contains(t, out, "Environment deleted.")
	require.Equal(t, http.MethodDelete, srv.lastRequest(t).method)
}

func Test_Commands_EnvironmentExportAndImport(t *testing.T) {
	srv := newCommandServer(t)
	setupCommandConfig(t, srv.URL)
	resetCommandGlobals()
	environmentID := srv.environmentID.String()

	t.Run("export to an explicit file", func(t *testing.T) {
		output := filepath.Join(t.TempDir(), "out.json")
		out, err := runCLI(t, EnvironmentsCmd, "", "export", environmentID, "--format", "json", "--output", output)
		require.NoError(t, err)
		require.Contains(t, out, "Exported to "+output+".")

		content, err := os.ReadFile(output)
		require.NoError(t, err)
		require.JSONEq(t, `{"A":"1"}`, string(content))

		info, err := os.Stat(output)
		require.NoError(t, err)
		require.Equal(t, os.FileMode(0o600), info.Mode().Perm())

		last := srv.lastRequest(t)
		require.Equal(t, "/api/v1/environments/"+environmentID+"/export", last.path)
		require.Equal(t, "json", last.query.Get("format"))
	})

	t.Run("export into a directory creates a unique timestamped file", func(t *testing.T) {
		dir := t.TempDir()
		out, err := runCLI(t, EnvironmentsCmd, "", "export", environmentID, "--format", "env", "--output", dir)
		require.NoError(t, err)
		require.Contains(t, out, "Exported to "+dir)

		matches, err := filepath.Glob(filepath.Join(dir, "export_*.env"))
		require.NoError(t, err)
		require.Len(t, matches, 1)

		content, err := os.ReadFile(matches[0])
		require.NoError(t, err)
		require.Equal(t, "A=1\n", string(content))
	})

	t.Run("output extension infers the format", func(t *testing.T) {
		environmentsExportCmd.Flags().Lookup("format").Changed = false
		environmentExportFormat = "env"

		output := filepath.Join(t.TempDir(), "inferred.yaml")
		_, err := runCLI(t, EnvironmentsCmd, "", "export", environmentID, "--output", output)
		require.NoError(t, err)
		require.Equal(t, "yaml", srv.lastRequest(t).query.Get("format"))

		content, err := os.ReadFile(output)
		require.NoError(t, err)
		require.Equal(t, "A: 1\n", string(content))
	})

	t.Run("unsupported format is rejected before any request", func(t *testing.T) {
		before := srv.requestCount()
		_, err := runCLI(t, EnvironmentsCmd, "", "export", environmentID, "--format", "toml")
		require.ErrorContains(t, err, "unsupported format")
		require.Equal(t, before, srv.requestCount())
	})

	t.Run("import uploads the file as multipart", func(t *testing.T) {
		file := filepath.Join(t.TempDir(), "vars.json")
		require.NoError(t, os.WriteFile(file, []byte(`{"A":"1"}`), 0o600))

		out, err := runCLI(t, EnvironmentsCmd, "", "import", environmentID, file)
		require.NoError(t, err)
		require.Contains(t, out, "Variables imported from "+file+".")

		last := srv.lastRequest(t)
		require.Equal(t, http.MethodPost, last.method)
		require.Equal(t, "/api/v1/environments/"+environmentID+"/imports", last.path)

		mediaType, params, err := mime.ParseMediaType(last.contentType)
		require.NoError(t, err)
		require.Equal(t, "multipart/form-data", mediaType)

		part, err := multipart.NewReader(bytes.NewReader(last.body), params["boundary"]).NextPart()
		require.NoError(t, err)
		require.Equal(t, "file", part.FormName())
		require.Equal(t, "vars.json", part.FileName())
		content, err := io.ReadAll(part)
		require.NoError(t, err)
		require.Equal(t, `{"A":"1"}`, string(content))
	})

	t.Run("unsupported import extension is rejected before any request", func(t *testing.T) {
		file := filepath.Join(t.TempDir(), "vars.txt")
		require.NoError(t, os.WriteFile(file, []byte("A=1"), 0o600))

		before := srv.requestCount()
		_, err := runCLI(t, EnvironmentsCmd, "", "import", environmentID, file)
		require.ErrorContains(t, err, "unsupported file")
		require.Equal(t, before, srv.requestCount())
	})
}

func Test_Commands_Variables(t *testing.T) {
	srv := newCommandServer(t)
	setupCommandConfig(t, srv.URL)
	resetCommandGlobals()
	environmentID := srv.environmentID.String()
	variableID := srv.variableID.String()
	versionID := srv.versionID.String()
	tagID := srv.tagID.String()

	out, err := runCLI(t, VariablesCmd, "", "create", environmentID, "api_key", "--value", "secret")
	require.NoError(t, err)
	require.Contains(t, out, `Variable "API_KEY" created (id: `+variableID+`)`)
	last := srv.lastRequest(t)
	require.JSONEq(t, `{"name":"api_key","value":"secret"}`, string(last.body))

	out, err = runCLI(t, VariablesCmd, "", "list", environmentID)
	require.NoError(t, err)
	require.Contains(t, out, "API_KEY")
	require.Contains(t, out, "yes")
	require.Contains(t, out, "backend")
	last = srv.lastRequest(t)
	require.Equal(t, "name", last.query.Get("sort"))
	require.Equal(t, "asc", last.query.Get("order"))

	out, err = runCLI(t, VariablesCmd, "", "get", variableID)
	require.NoError(t, err)
	require.Contains(t, out, "API_KEY")

	out, err = runCLI(t, VariablesCmd, "", "value", variableID)
	require.NoError(t, err)
	require.Equal(t, "secret\n", out)

	out, err = runCLI(t, VariablesCmd, "", "set-name", variableID, "RENAMED")
	require.NoError(t, err)
	require.Contains(t, out, `Variable name set to "RENAMED".`)
	require.JSONEq(t, `{"name":"RENAMED"}`, string(srv.lastRequest(t).body))

	out, err = runCLI(t, VariablesCmd, "", "set-tags", variableID, tagID)
	require.NoError(t, err)
	require.Contains(t, out, "Variable tags updated.")
	require.JSONEq(t, `{"tag_ids":["`+tagID+`"]}`, string(srv.lastRequest(t).body))

	out, err = runCLI(t, VariablesCmd, "", "set-tags", variableID)
	require.NoError(t, err)
	require.Contains(t, out, "Variable tags cleared.")
	require.JSONEq(t, `{"tag_ids":[]}`, string(srv.lastRequest(t).body))

	// Versions.
	out, err = runCLI(t, VariablesCmd, "", "versions", "list", variableID)
	require.NoError(t, err)
	require.Contains(t, out, versionID)
	require.Contains(t, out, "yes")

	out, err = runCLI(t, VariablesCmd, "", "versions", "current", variableID)
	require.NoError(t, err)
	require.Contains(t, out, "2")

	out, err = runCLI(t, VariablesCmd, "", "versions", "add", variableID, "--value", "v2")
	require.NoError(t, err)
	require.Contains(t, out, "Version 2 created (id: "+versionID+")")
	require.JSONEq(t, `{"value":"v2"}`, string(srv.lastRequest(t).body))

	out, err = runCLI(t, VariablesCmd, "", "versions", "activate", variableID, versionID)
	require.NoError(t, err)
	require.Contains(t, out, "Version activated.")
	require.JSONEq(t, `{"active":true}`, string(srv.lastRequest(t).body))

	out, err = runCLI(t, VariablesCmd, "", "versions", "deactivate", variableID, versionID)
	require.NoError(t, err)
	require.Contains(t, out, "Version deactivated.")
	require.JSONEq(t, `{"active":false}`, string(srv.lastRequest(t).body))

	// Destructive commands honour --yes.
	resetCommandGlobals()
	out, err = runCLI(t, VariablesCmd, "", "clear-value", variableID, "--yes")
	require.NoError(t, err)
	require.Contains(t, out, "Variable value cleared.")
	last = srv.lastRequest(t)
	require.Equal(t, http.MethodDelete, last.method)
	require.Equal(t, "/api/v1/variables/"+variableID+"/value", last.path)

	resetCommandGlobals()
	out, err = runCLI(t, VariablesCmd, "", "delete", variableID, "--yes")
	require.NoError(t, err)
	require.Contains(t, out, "Variable deleted.")
}

func Test_Commands_Tags(t *testing.T) {
	srv := newCommandServer(t)
	setupCommandConfig(t, srv.URL)
	resetCommandGlobals()
	projectID := srv.projectID.String()
	tagID := srv.tagID.String()

	out, err := runCLI(t, TagsCmd, "", "create", projectID, "backend", "api")
	require.NoError(t, err)
	require.Contains(t, out, "Created 2 tag(s): backend, api.")
	require.JSONEq(t, `{"names":["backend","api"]}`, string(srv.lastRequest(t).body))

	out, err = runCLI(t, TagsCmd, "", "list", projectID)
	require.NoError(t, err)
	require.Contains(t, out, "backend")
	require.Contains(t, out, tagID)

	before := srv.requestCount()
	out, err = runCLI(t, TagsCmd, "n\n", "delete", projectID, tagID)
	require.NoError(t, err)
	require.Contains(t, out, "Cancelled.")
	require.Equal(t, before, srv.requestCount())

	out, err = runCLI(t, TagsCmd, "", "delete", projectID, tagID, "--yes")
	require.NoError(t, err)
	require.Contains(t, out, "Tag deleted.")
	last := srv.lastRequest(t)
	require.Equal(t, http.MethodDelete, last.method)
	require.Equal(t, "/api/v1/projects/"+projectID+"/tags/"+tagID, last.path)
}
