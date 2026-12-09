package router_test

import (
	"context"
	"net/http"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/yannick2009/yily/internal/api"
	"github.com/yannick2009/yily/internal/domain/model"
	"github.com/yannick2009/yily/internal/domain/types"
	"github.com/yannick2009/yily/internal/id"
)

func TestRouter_Environments_CRUD(t *testing.T) {
	s := newTestServer(t)
	s.fx.User()
	token := s.pat(types.PATScopeWrite)
	project := s.fx.Project()

	// Create.
	rec := s.doBearer(http.MethodPost, "/api/v1/projects/"+string(project.ID)+"/environments",
		`{"name":"staging","description":"Staging env"}`, token)
	require.Equal(t, http.StatusCreated, rec.Code, rec.Body.String())
	created := decodeData[model.Environment](t, rec)
	require.Equal(t, "staging", created.Name)
	require.Equal(t, "Staging env", created.Description)
	require.Equal(t, project.ID, created.ProjectID)

	// List includes the default environment and the new one, with variable counts.
	rec = s.doBearer(http.MethodGet, "/api/v1/projects/"+string(project.ID)+"/environments", "", token)
	require.Equal(t, http.StatusOK, rec.Code)
	environments := decodeData[[]api.EnvironmentSummaryResponse](t, rec)
	require.Len(t, environments, 2)
	names := make(map[string]api.EnvironmentSummaryResponse, len(environments))
	for _, env := range environments {
		names[env.Name] = env
		require.Equal(t, 0, env.VariableCount)
	}
	require.Contains(t, names, "default")
	require.Contains(t, names, "staging")

	// Get by ID.
	rec = s.doBearer(http.MethodGet, "/api/v1/environments/"+string(created.ID), "", token)
	require.Equal(t, http.StatusOK, rec.Code)
	require.Equal(t, "staging", decodeData[model.Environment](t, rec).Name)

	// Rename and update the description.
	rec = s.doBearer(http.MethodPatch, "/api/v1/environments/"+string(created.ID)+"/name", `{"name":"prod"}`, token)
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	rec = s.doBearer(http.MethodPatch, "/api/v1/environments/"+string(created.ID)+"/description", `{"description":"Production"}`, token)
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())

	rec = s.doBearer(http.MethodGet, "/api/v1/environments/"+string(created.ID), "", token)
	require.Equal(t, http.StatusOK, rec.Code)
	got := decodeData[model.Environment](t, rec)
	require.Equal(t, "prod", got.Name)
	require.Equal(t, "Production", got.Description)

	// Delete, then it is gone.
	rec = s.doBearer(http.MethodDelete, "/api/v1/environments/"+string(created.ID), "", token)
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	rec = s.doBearer(http.MethodGet, "/api/v1/environments/"+string(created.ID), "", token)
	requireErrorCode(t, rec, http.StatusNotFound, "ENVIRONMENT_NOT_FOUND")
}

func TestRouter_Environments_ValidationAndErrors(t *testing.T) {
	s := newTestServer(t)
	s.fx.User()
	token := s.pat(types.PATScopeWrite)
	project := s.fx.Project()
	unknownID := string(id.New(id.PrefixEnvironment))

	tests := []struct {
		name   string
		method string
		path   string
		body   string
		status int
		code   string
	}{
		{
			name:   "invalid project identifier",
			method: http.MethodPost,
			path:   "/api/v1/projects/not-an-id/environments",
			body:   `{"name":"staging"}`,
			status: http.StatusBadRequest,
			code:   "INVALID_ID",
		},
		{
			name:   "missing name",
			method: http.MethodPost,
			path:   "/api/v1/projects/" + string(project.ID) + "/environments",
			body:   `{}`,
			status: http.StatusBadRequest,
			code:   "VALIDATION_FAILED",
		},
		{
			name:   "description too long",
			method: http.MethodPost,
			path:   "/api/v1/projects/" + string(project.ID) + "/environments",
			body:   `{"name":"staging","description":"` + strings.Repeat("x", 51) + `"}`,
			status: http.StatusBadRequest,
			code:   "ENVIRONMENT_DESCRIPTION_TOO_LONG",
		},
		{
			name:   "description with control character",
			method: http.MethodPost,
			path:   "/api/v1/projects/" + string(project.ID) + "/environments",
			body:   `{"name":"staging","description":"bad\u0001"}`,
			status: http.StatusBadRequest,
			code:   "ENVIRONMENT_DESCRIPTION_INVALID_CHARS",
		},
		{
			name:   "invalid identifier on rename",
			method: http.MethodPatch,
			path:   "/api/v1/environments/not-an-id/name",
			body:   `{"name":"prod"}`,
			status: http.StatusBadRequest,
			code:   "INVALID_ID",
		},
		{
			name:   "unknown environment",
			method: http.MethodGet,
			path:   "/api/v1/environments/" + unknownID,
			status: http.StatusNotFound,
			code:   "ENVIRONMENT_NOT_FOUND",
		},
		{
			name:   "delete unknown environment",
			method: http.MethodDelete,
			path:   "/api/v1/environments/" + unknownID,
			status: http.StatusNotFound,
			code:   "ENVIRONMENT_NOT_FOUND",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rec := s.doBearer(tt.method, tt.path, tt.body, token)
			requireErrorCode(t, rec, tt.status, tt.code)
		})
	}
}

func TestRouter_Environments_CloneCopiesVariablesWithoutValues(t *testing.T) {
	s := newTestServer(t)
	s.fx.User()
	token := s.pat(types.PATScopeWrite)
	project := s.fx.Project()
	source := project.Environments[0]

	tag := s.fx.Tag(project.ID, "team-a")
	variable := s.fx.Variable(source.ID, "API_KEY", "super-secret")
	require.NoError(t, s.fx.Variables.SetTags(context.Background(), variable.ID, []id.ID{tag.ID}))

	rec := s.doBearer(http.MethodPost, "/api/v1/environments/"+string(source.ID)+"/clone",
		`{"name":"clone","copy_tags":true}`, token)
	require.Equal(t, http.StatusCreated, rec.Code, rec.Body.String())

	// Find the clone through the environment listing.
	rec = s.doBearer(http.MethodGet, "/api/v1/projects/"+string(project.ID)+"/environments", "", token)
	require.Equal(t, http.StatusOK, rec.Code)
	var clone api.EnvironmentSummaryResponse
	for _, env := range decodeData[[]api.EnvironmentSummaryResponse](t, rec) {
		if env.Name == "clone" {
			clone = env
		}
	}
	require.NotEmpty(t, clone.ID, "the cloned environment must be listed")

	// Variables are copied by name only: no value, hence inactive.
	rec = s.doBearer(http.MethodGet, "/api/v1/environments/"+string(clone.ID)+"/variables", "", token)
	require.Equal(t, http.StatusOK, rec.Code)
	variables := decodeData[[]model.Variable](t, rec)
	require.Len(t, variables, 1)
	require.Equal(t, "API_KEY", variables[0].Name)
	require.False(t, variables[0].Active, "cloned variables must not carry a value")
	require.Len(t, variables[0].Tags, 1)
	require.Equal(t, "team-a", variables[0].Tags[0].Name)
}

func TestRouter_Environments_CloneErrors(t *testing.T) {
	s := newTestServer(t)
	s.fx.User()
	token := s.pat(types.PATScopeWrite)
	source := s.fx.Project().Environments[0]

	rec := s.doBearer(http.MethodPost, "/api/v1/environments/"+string(source.ID)+"/clone", `{}`, token)
	requireErrorCode(t, rec, http.StatusBadRequest, "VALIDATION_FAILED")

	rec = s.doBearer(http.MethodPost, "/api/v1/environments/"+string(source.ID)+"/clone",
		`{"name":"`+strings.Repeat("a", 256)+`"}`, token)
	requireErrorCode(t, rec, http.StatusBadRequest, "VALIDATION_FAILED")

	rec = s.doBearer(http.MethodPost, "/api/v1/environments/"+string(id.New(id.PrefixEnvironment))+"/clone",
		`{"name":"clone"}`, token)
	require.Equal(t, http.StatusNotFound, rec.Code, rec.Body.String())
}
