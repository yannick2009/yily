package router_test

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/yannick2009/yily/internal/domain/model"
	"github.com/yannick2009/yily/internal/domain/types"
	"github.com/yannick2009/yily/internal/id"
)

func TestRouter_Variables_CRUDAndReveal(t *testing.T) {
	s := newTestServer(t)
	s.fx.User()
	token := s.pat(types.PATScopeWrite)
	environmentID := s.fx.Project().Environments[0].ID
	base := "/api/v1/environments/" + string(environmentID) + "/variables"

	// Create: the name is normalized to uppercase and the value is trimmed.
	rec := s.doBearer(http.MethodPost, base, `{"name":"api_key","value":"  s3cr3t  "}`, token)
	require.Equal(t, http.StatusCreated, rec.Code, rec.Body.String())
	created := decodeData[model.Variable](t, rec)
	require.Equal(t, "API_KEY", created.Name)
	require.True(t, id.Match(id.PrefixVariable, created.ID.String()))

	// List reports the variable as active.
	rec = s.doBearer(http.MethodGet, base, "", token)
	require.Equal(t, http.StatusOK, rec.Code)
	variables := decodeData[[]model.Variable](t, rec)
	require.Len(t, variables, 1)
	require.Equal(t, "API_KEY", variables[0].Name)
	require.True(t, variables[0].Active)

	// Get by ID.
	rec = s.doBearer(http.MethodGet, "/api/v1/variables/"+string(created.ID), "", token)
	require.Equal(t, http.StatusOK, rec.Code)
	require.Equal(t, "API_KEY", decodeData[model.Variable](t, rec).Name)

	// Reveal the exact plaintext.
	rec = s.doBearer(http.MethodGet, "/api/v1/variables/"+string(created.ID)+"/value", "", token)
	require.Equal(t, http.StatusOK, rec.Code)
	require.Equal(t, "s3cr3t", decodeData[struct {
		Value string `json:"value"`
	}](t, rec).Value)

	// Rename.
	rec = s.doBearer(http.MethodPatch, "/api/v1/variables/"+string(created.ID), `{"name":"renamed"}`, token)
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	rec = s.doBearer(http.MethodGet, "/api/v1/variables/"+string(created.ID), "", token)
	require.Equal(t, http.StatusOK, rec.Code)
	require.Equal(t, "RENAMED", decodeData[model.Variable](t, rec).Name)

	// Delete, then it is gone.
	rec = s.doBearer(http.MethodDelete, "/api/v1/variables/"+string(created.ID), "", token)
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	rec = s.doBearer(http.MethodGet, "/api/v1/variables/"+string(created.ID), "", token)
	requireErrorCode(t, rec, http.StatusNotFound, "VARIABLE_NOT_FOUND")
}

func TestRouter_Variables_ValidationAndErrors(t *testing.T) {
	s := newTestServer(t)
	s.fx.User()
	token := s.pat(types.PATScopeWrite)
	environmentID := s.fx.Project().Environments[0].ID
	base := "/api/v1/environments/" + string(environmentID) + "/variables"
	variableID := string(id.New(id.PrefixVariable))

	tests := []struct {
		name   string
		method string
		path   string
		body   string
		status int
		code   string
	}{
		{
			name:   "invalid environment identifier",
			method: http.MethodPost,
			path:   "/api/v1/environments/not-an-id/variables",
			body:   `{"name":"API_KEY"}`,
			status: http.StatusBadRequest,
			code:   "INVALID_ID",
		},
		{
			name:   "missing name",
			method: http.MethodPost,
			path:   base,
			body:   `{"value":"x"}`,
			status: http.StatusBadRequest,
			code:   "VALIDATION_FAILED",
		},
		{
			name:   "name with invalid characters",
			method: http.MethodPost,
			path:   base,
			body:   `{"name":"API-KEY","value":"x"}`,
			status: http.StatusBadRequest,
			code:   "NAME_INVALID_CHARS",
		},
		{
			name:   "unknown variable",
			method: http.MethodGet,
			path:   "/api/v1/variables/" + variableID,
			status: http.StatusNotFound,
			code:   "VARIABLE_NOT_FOUND",
		},
		{
			name:   "invalid variable identifier",
			method: http.MethodGet,
			path:   "/api/v1/variables/not-an-id",
			status: http.StatusBadRequest,
			code:   "INVALID_ID",
		},
		{
			name:   "add version without value",
			method: http.MethodPost,
			path:   "/api/v1/variables/" + variableID + "/versions",
			body:   `{}`,
			status: http.StatusBadRequest,
			code:   "VALIDATION_FAILED",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rec := s.doBearer(tt.method, tt.path, tt.body, token)
			requireErrorCode(t, rec, tt.status, tt.code)
		})
	}
}

func TestRouter_Variables_ListFilters(t *testing.T) {
	s := newTestServer(t)
	s.fx.User()
	token := s.pat(types.PATScopeRead)
	project := s.fx.Project()
	environmentID := project.Environments[0].ID
	base := "/api/v1/environments/" + string(environmentID) + "/variables"

	tagA := s.fx.Tag(project.ID, "team-a")
	tagB := s.fx.Tag(project.ID, "team-b")
	apiKey := s.fx.Variable(environmentID, "API_KEY", "api")
	dbURL := s.fx.Variable(environmentID, "DB_URL", "db")
	s.fx.Variable(environmentID, "CACHE", "")
	require.NoError(t, s.fx.Variables.SetTags(context.Background(), apiKey.ID, []id.ID{tagA.ID}))
	require.NoError(t, s.fx.Variables.SetTags(context.Background(), dbURL.ID, []id.ID{tagB.ID}))

	names := func(path string) []string {
		t.Helper()
		rec := s.doBearer(http.MethodGet, path, "", token)
		require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
		variables := decodeData[[]model.Variable](t, rec)
		out := make([]string, 0, len(variables))
		for _, v := range variables {
			out = append(out, v.Name)
		}
		return out
	}

	require.Equal(t, []string{"API_KEY", "CACHE", "DB_URL"}, names(base))
	require.Equal(t, []string{"DB_URL", "CACHE", "API_KEY"}, names(base+"?order=desc"))
	require.Equal(t, []string{"DB_URL"}, names(base+"?search=db"))
	require.Equal(t, []string{"API_KEY"}, names(base+"?search=api"))
	require.Equal(t, []string{"API_KEY"}, names(base+"?tag_ids="+string(tagA.ID)))
	require.Equal(t, []string{"API_KEY"}, names(base+"?tag_ids=,,"+string(tagA.ID)+",,"))
	require.Equal(t, []string{"API_KEY", "DB_URL"}, names(base+"?tag_ids="+string(tagA.ID)+","+string(tagB.ID)))
	require.Len(t, names(base+"?sort=created_at&order=desc"), 3)
	require.Equal(t, []string{"API_KEY", "CACHE", "DB_URL"}, names(base+"?sort=bogus&order=bogus"))

	rec := s.doBearer(http.MethodGet, base+"?tag_ids=not-an-id", "", token)
	requireErrorCode(t, rec, http.StatusBadRequest, "INVALID_ID")
}

func TestRouter_Variables_VersionsBatchAndClear(t *testing.T) {
	s := newTestServer(t)
	s.fx.User()
	token := s.pat(types.PATScopeWrite)
	environmentID := s.fx.Project().Environments[0].ID
	base := "/api/v1/environments/" + string(environmentID) + "/variables"

	create := func(name, value string) string {
		t.Helper()
		rec := s.doBearer(http.MethodPost, base, fmt.Sprintf(`{"name":%q,"value":%q}`, name, value), token)
		require.Equal(t, http.StatusCreated, rec.Code, rec.Body.String())
		return string(decodeData[model.Variable](t, rec).ID)
	}
	apiKeyID := create("api_key", "v1")
	dbURLID := create("db_url", "db1")

	addVersion := func(variableID, value string) {
		t.Helper()
		rec := s.doBearer(http.MethodPost, "/api/v1/variables/"+variableID+"/versions", fmt.Sprintf(`{"value":%q}`, value), token)
		require.Equal(t, http.StatusCreated, rec.Code, rec.Body.String())
	}
	addVersion(apiKeyID, "v2")
	addVersion(dbURLID, "db2")

	// All versions are listed newest first and never expose their values.
	rec := s.doBearer(http.MethodGet, "/api/v1/variables/"+apiKeyID+"/versions", "", token)
	require.Equal(t, http.StatusOK, rec.Code)
	versions := decodeData[[]model.VariableVersion](t, rec)
	require.Len(t, versions, 2)
	require.Equal(t, 2, versions[0].Version)
	require.Equal(t, 1, versions[1].Version)
	for _, version := range versions {
		require.Empty(t, version.Value, "version listings must redact values")
	}
	version1ID := string(versions[1].ID)

	rec = s.doBearer(http.MethodGet, "/api/v1/variables/"+apiKeyID+"/versions/current", "", token)
	require.Equal(t, http.StatusOK, rec.Code)
	current := decodeData[model.VariableVersion](t, rec)
	require.Equal(t, 2, current.Version)
	require.Empty(t, current.Value)

	// One batch request mixes the active version and a historical one.
	rec = s.doBearer(http.MethodPost, base+"/values",
		`{"variables":[{"name":"api_key"},{"name":"DB_URL","version":1}]}`, token)
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	values := decodeData[map[string]string](t, rec)
	require.Equal(t, map[string]string{"API_KEY": "v2", "DB_URL": "db1"}, values)

	// Invalid batch selections.
	rec = s.doBearer(http.MethodPost, base+"/values", `{"variables":[{"name":"   "}]}`, token)
	requireErrorCode(t, rec, http.StatusBadRequest, "BAD_REQUEST")

	rec = s.doBearer(http.MethodPost, base+"/values", `{"variables":[]}`, token)
	requireErrorCode(t, rec, http.StatusBadRequest, "VALIDATION_FAILED")

	rec = s.doBearer(http.MethodPost, base+"/values", `{"variables":[{"name":"API_KEY","version":-1}]}`, token)
	requireErrorCode(t, rec, http.StatusBadRequest, "VALIDATION_FAILED")

	rec = s.doBearer(http.MethodPost, base+"/values",
		`{"variables":[{"name":"api_key"},{"name":"API_KEY"}]}`, token)
	requireErrorCode(t, rec, http.StatusBadRequest, "VARIABLE_SELECTION_DUPLICATE")

	rec = s.doBearer(http.MethodPost, base+"/values", `{"variables":[{"name":"API_KEY","version":99}]}`, token)
	requireErrorCode(t, rec, http.StatusNotFound, "VARIABLE_VERSION_NOT_FOUND")

	var tooMany strings.Builder
	tooMany.WriteString(`{"variables":[`)
	for i := range 1001 {
		if i > 0 {
			tooMany.WriteString(",")
		}
		tooMany.WriteString(`{"name":"API_KEY"}`)
	}
	tooMany.WriteString(`]}`)
	rec = s.doBearer(http.MethodPost, base+"/values", tooMany.String(), token)
	requireErrorCode(t, rec, http.StatusBadRequest, "VALIDATION_FAILED")

	// Clear the value: every active version is deactivated.
	rec = s.doBearer(http.MethodDelete, "/api/v1/variables/"+apiKeyID+"/value", "", token)
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	rec = s.doBearer(http.MethodGet, "/api/v1/variables/"+apiKeyID+"/value", "", token)
	requireErrorCode(t, rec, http.StatusNotFound, "VARIABLE_VERSION_NOT_FOUND")
	rec = s.doBearer(http.MethodGet, "/api/v1/variables/"+apiKeyID+"/versions/current", "", token)
	requireErrorCode(t, rec, http.StatusNotFound, "VARIABLE_VERSION_NOT_FOUND")

	// The batch path reports an empty value for a cleared variable.
	rec = s.doBearer(http.MethodPost, base+"/values", `{"variables":[{"name":"API_KEY"}]}`, token)
	require.Equal(t, http.StatusOK, rec.Code)
	require.Equal(t, map[string]string{"API_KEY": ""}, decodeData[map[string]string](t, rec))

	// Reactivate the historical version and make it current again.
	rec = s.doBearer(http.MethodPatch, "/api/v1/variables/"+apiKeyID+"/versions/"+version1ID, `{"active":true}`, token)
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	rec = s.doBearer(http.MethodGet, "/api/v1/variables/"+apiKeyID+"/versions/current", "", token)
	require.Equal(t, http.StatusOK, rec.Code)
	require.Equal(t, 1, decodeData[model.VariableVersion](t, rec).Version)

	rec = s.doBearer(http.MethodPatch, "/api/v1/variables/"+apiKeyID+"/versions/"+version1ID, `{"active":false}`, token)
	require.Equal(t, http.StatusOK, rec.Code)
	rec = s.doBearer(http.MethodGet, "/api/v1/variables/"+apiKeyID+"/versions/current", "", token)
	requireErrorCode(t, rec, http.StatusNotFound, "VARIABLE_VERSION_NOT_FOUND")

	// A version cannot be toggled through another variable's ID.
	rec = s.doBearer(http.MethodPatch, "/api/v1/variables/"+dbURLID+"/versions/"+version1ID, `{"active":true}`, token)
	requireErrorCode(t, rec, http.StatusNotFound, "VARIABLE_VERSION_NOT_FOUND")

	rec = s.doBearer(http.MethodPatch, "/api/v1/variables/"+apiKeyID+"/versions/not-an-id", `{"active":true}`, token)
	requireErrorCode(t, rec, http.StatusBadRequest, "INVALID_ID")
}

func TestRouter_Variables_SetTags(t *testing.T) {
	s := newTestServer(t)
	s.fx.User()
	token := s.pat(types.PATScopeWrite)
	project := s.fx.Project()
	environmentID := project.Environments[0].ID
	variable := s.fx.Variable(environmentID, "API_KEY", "secret")
	tag := s.fx.Tag(project.ID, "team-a")
	foreignTag := s.fx.Tag(s.fx.ProjectNamed("other").ID, "team-a")
	path := "/api/v1/variables/" + string(variable.ID) + "/tags"

	// Assign a tag from the variable's project.
	rec := s.doBearer(http.MethodPut, path, `{"tag_ids":["`+string(tag.ID)+`"]}`, token)
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	rec = s.doBearer(http.MethodGet, "/api/v1/variables/"+string(variable.ID), "", token)
	require.Equal(t, http.StatusOK, rec.Code)
	tags := decodeData[model.Variable](t, rec).Tags
	require.Len(t, tags, 1)
	require.Equal(t, tag.ID, tags[0].ID)

	// Malformed and wrong-prefix identifiers are rejected before the service.
	rec = s.doBearer(http.MethodPut, path, `{"tag_ids":["not-an-id"]}`, token)
	requireErrorCode(t, rec, http.StatusBadRequest, "INVALID_ID")
	rec = s.doBearer(http.MethodPut, path, `{"tag_ids":["`+string(environmentID)+`"]}`, token)
	requireErrorCode(t, rec, http.StatusBadRequest, "INVALID_ID")

	// A tag from another project is rejected.
	rec = s.doBearer(http.MethodPut, path, `{"tag_ids":["`+string(foreignTag.ID)+`"]}`, token)
	requireErrorCode(t, rec, http.StatusBadRequest, "TAG_NOT_IN_PROJECT")

	// An empty list clears every tag.
	rec = s.doBearer(http.MethodPut, path, `{"tag_ids":[]}`, token)
	require.Equal(t, http.StatusOK, rec.Code)
	rec = s.doBearer(http.MethodGet, "/api/v1/variables/"+string(variable.ID), "", token)
	require.Equal(t, http.StatusOK, rec.Code)
	require.Empty(t, decodeData[model.Variable](t, rec).Tags)
}

func TestRouter_Environments_ImportMultipart(t *testing.T) {
	s := newTestServer(t)
	s.fx.User()
	token := s.pat(types.PATScopeWrite)
	environmentID := s.fx.Project().Environments[0].ID
	path := "/api/v1/environments/" + string(environmentID) + "/imports"
	auth := map[string]string{"Authorization": "Bearer " + token}

	importFile := func(filename, content string) *httptest.ResponseRecorder {
		t.Helper()
		return s.doMultipart(path, filename, []byte(content), auth)
	}

	// JSON, YAML and .env all import successfully.
	rec := importFile("vars.json", `{"NEW_KEY":"new-value","API_KEY":"api-value"}`)
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	rec = importFile("vars.yaml", "YAML_KEY: yaml-value\n")
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	rec = importFile("vars.env", "ENV_KEY=env-value\n")
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())

	// Imported values are readable through the reveal endpoint.
	rec = s.doBearer(http.MethodGet, "/api/v1/environments/"+string(environmentID)+"/variables", "", token)
	require.Equal(t, http.StatusOK, rec.Code)
	variables := decodeData[[]model.Variable](t, rec)
	byName := make(map[string]model.Variable, len(variables))
	for _, v := range variables {
		byName[v.Name] = v
	}
	require.Contains(t, byName, "NEW_KEY")
	require.Contains(t, byName, "API_KEY")
	require.Contains(t, byName, "YAML_KEY")
	require.Contains(t, byName, "ENV_KEY")

	rec = s.doBearer(http.MethodGet, "/api/v1/variables/"+string(byName["NEW_KEY"].ID)+"/value", "", token)
	require.Equal(t, http.StatusOK, rec.Code)
	require.Equal(t, "new-value", decodeData[struct {
		Value string `json:"value"`
	}](t, rec).Value)

	tests := []struct {
		name     string
		filename string
		content  string
		status   int
		code     string
	}{
		{"unsupported extension", "vars.txt", "KEY=value", http.StatusBadRequest, "FILE_UNSUPPORTED_TYPE"},
		{"malformed JSON", "vars.json", `{"KEY":`, http.StatusBadRequest, "FILE_INVALID_JSON"},
		{"malformed YAML", "vars.yaml", "KEY: [unclosed", http.StatusBadRequest, "FILE_INVALID_YAML"},
		{"malformed env", "vars.env", "UNCLOSED=\"missing quote\n", http.StatusBadRequest, "FILE_INVALID_ENV_FORMAT"},
		{"duplicate normalized name", "vars.json", `{"api_key":"1","API_KEY":"2"}`, http.StatusBadRequest, "FILE_DUPLICATE_VARIABLE"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rec := importFile(tt.filename, tt.content)
			requireErrorCode(t, rec, tt.status, tt.code)
		})
	}

	// A request without a file part is rejected.
	rec = s.doBearer(http.MethodPost, path, "", token)
	requireErrorCode(t, rec, http.StatusBadRequest, "FILE_PARSE_FAILED")

	// An invalid environment identifier is rejected before multipart parsing.
	rec = s.doMultipart("/api/v1/environments/not-an-id/imports", "vars.json", []byte(`{}`), auth)
	requireErrorCode(t, rec, http.StatusBadRequest, "INVALID_ID")
}

func TestRouter_Environments_Export(t *testing.T) {
	s := newTestServer(t)
	s.fx.User()
	token := s.pat(types.PATScopeRead)
	environmentID := s.fx.Project().Environments[0].ID
	s.fx.Variable(environmentID, "API_KEY", "api-value")
	s.fx.Variable(environmentID, "DB_URL", "db-value")
	base := "/api/v1/environments/" + string(environmentID) + "/export"

	tests := []struct {
		format      string
		contentType string
		filename    string
		contains    string
	}{
		{"json", "application/json", `attachment; filename="export_default.json"`, `"API_KEY": "api-value"`},
		{"yaml", "application/x-yaml", `attachment; filename="export_default.yaml"`, "API_KEY: api-value"},
		{"env", "text/plain", `attachment; filename="export_default.env"`, "API_KEY="},
	}
	for _, tt := range tests {
		t.Run(tt.format, func(t *testing.T) {
			rec := s.doBearer(http.MethodGet, base+"?format="+tt.format, "", token)
			require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
			require.Equal(t, tt.contentType, rec.Header().Get("Content-Type"))
			require.Equal(t, tt.filename, rec.Header().Get("Content-Disposition"))
			require.Contains(t, rec.Body.String(), tt.contains)
		})
	}

	// Missing and unsupported formats are rejected.
	for _, format := range []string{"", "?format=toml"} {
		rec := s.doBearer(http.MethodGet, base+format, "", token)
		requireErrorCode(t, rec, http.StatusBadRequest, "FILE_UNSUPPORTED_TYPE")
	}

	rec := s.doBearer(http.MethodGet, "/api/v1/environments/not-an-id/export?format=json", "", token)
	requireErrorCode(t, rec, http.StatusBadRequest, "INVALID_ID")

	rec = s.doBearer(http.MethodGet, "/api/v1/environments/"+string(id.New(id.PrefixEnvironment))+"/export?format=json", "", token)
	requireErrorCode(t, rec, http.StatusNotFound, "ENVIRONMENT_NOT_FOUND")
}
