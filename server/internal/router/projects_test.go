package router_test

import (
	"net/http"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/yannick2009/yily/internal/api"
	"github.com/yannick2009/yily/internal/domain/model"
	"github.com/yannick2009/yily/internal/domain/types"
	"github.com/yannick2009/yily/internal/id"
)

func TestRouter_Projects_CRUD(t *testing.T) {
	s := newTestServer(t)
	s.fx.User()
	token := s.pat(types.PATScopeWrite)

	// Create.
	rec := s.doBearer(http.MethodPost, "/api/v1/projects", `{"name":"Alpha"}`, token)
	require.Equal(t, http.StatusCreated, rec.Code, rec.Body.String())
	created := decodeData[model.Project](t, rec)
	require.Equal(t, "Alpha", created.Name)
	require.True(t, id.Match(id.PrefixProject, created.ID.String()), "id %q must carry the project prefix", created.ID)

	// Create automatically provisions the default environment.
	rec = s.doBearer(http.MethodGet, "/api/v1/projects", "", token)
	require.Equal(t, http.StatusOK, rec.Code)
	projects := decodeData[[]api.ProjectSummaryResponse](t, rec)
	require.Len(t, projects, 1)
	require.Equal(t, "Alpha", projects[0].Name)
	require.Equal(t, 1, projects[0].EnvironmentCount)
	require.Equal(t, 0, projects[0].TagCount)

	// Get by ID.
	rec = s.doBearer(http.MethodGet, "/api/v1/projects/"+created.ID.String(), "", token)
	require.Equal(t, http.StatusOK, rec.Code)
	got := decodeData[model.Project](t, rec)
	require.Equal(t, created.ID, got.ID)
	require.Equal(t, "Alpha", got.Name)

	// Rename.
	rec = s.doBearer(http.MethodPatch, "/api/v1/projects/"+created.ID.String(), `{"name":"Beta"}`, token)
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	rec = s.doBearer(http.MethodGet, "/api/v1/projects/"+created.ID.String(), "", token)
	require.Equal(t, http.StatusOK, rec.Code)
	require.Equal(t, "Beta", decodeData[model.Project](t, rec).Name)

	// Delete, then it is gone.
	rec = s.doBearer(http.MethodDelete, "/api/v1/projects/"+created.ID.String(), "", token)
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	rec = s.doBearer(http.MethodGet, "/api/v1/projects/"+created.ID.String(), "", token)
	requireErrorCode(t, rec, http.StatusNotFound, "PROJECT_NOT_FOUND")
}

func TestRouter_Projects_ValidationAndErrors(t *testing.T) {
	s := newTestServer(t)
	s.fx.User()
	token := s.pat(types.PATScopeWrite)

	tests := []struct {
		name   string
		method string
		path   string
		body   string
		status int
		code   string
	}{
		{
			name:   "malformed JSON",
			method: http.MethodPost,
			path:   "/api/v1/projects",
			body:   `{not-json`,
			status: http.StatusBadRequest,
			code:   "INVALID_REQUEST_BODY",
		},
		{
			name:   "missing name",
			method: http.MethodPost,
			path:   "/api/v1/projects",
			body:   `{}`,
			status: http.StatusBadRequest,
			code:   "VALIDATION_FAILED",
		},
		{
			name:   "name over 255 characters",
			method: http.MethodPost,
			path:   "/api/v1/projects",
			body:   `{"name":"` + strings.Repeat("a", 256) + `"}`,
			status: http.StatusBadRequest,
			code:   "VALIDATION_FAILED",
		},
		{
			name:   "invalid identifier",
			method: http.MethodGet,
			path:   "/api/v1/projects/not-an-id",
			status: http.StatusBadRequest,
			code:   "INVALID_ID",
		},
		{
			name:   "unknown project",
			method: http.MethodGet,
			path:   "/api/v1/projects/" + string(id.New(id.PrefixProject)),
			status: http.StatusNotFound,
			code:   "PROJECT_NOT_FOUND",
		},
		{
			name:   "rename unknown project",
			method: http.MethodPatch,
			path:   "/api/v1/projects/" + string(id.New(id.PrefixProject)),
			body:   `{"name":"Other"}`,
			status: http.StatusNotFound,
			code:   "PROJECT_NOT_FOUND",
		},
		{
			name:   "delete unknown project",
			method: http.MethodDelete,
			path:   "/api/v1/projects/" + string(id.New(id.PrefixProject)),
			status: http.StatusNotFound,
			code:   "PROJECT_NOT_FOUND",
		},
		{
			name:   "rename with empty name",
			method: http.MethodPatch,
			path:   "/api/v1/projects/" + string(id.New(id.PrefixProject)),
			body:   `{"name":""}`,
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

func TestRouter_Projects_ClearRequiresSessionAndCSRF(t *testing.T) {
	s := newTestServer(t)
	cookie, csrf := s.session()
	s.fx.Project()
	s.fx.ProjectNamed("second")

	// A session request without the CSRF token is rejected.
	rec := s.do(http.MethodDelete, "/api/v1/projects", "", nil, cookie)
	require.Equal(t, http.StatusForbidden, rec.Code, rec.Body.String())

	// With the session and token, every project is deleted.
	rec = s.doSession(http.MethodDelete, "/api/v1/projects", "", cookie, csrf)
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())

	rec = s.doSession(http.MethodGet, "/api/v1/projects", "", cookie, csrf)
	require.Equal(t, http.StatusOK, rec.Code)
	require.NotContains(t, decodeRawBody(t, rec), "data", "an empty project list must omit the data field")
}
