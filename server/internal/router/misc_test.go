package router_test

import (
	"net/http"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/yannick2009/yily/internal/api"
	"github.com/yannick2009/yily/internal/domain/model"
	"github.com/yannick2009/yily/internal/domain/types"
	"github.com/yannick2009/yily/internal/router"
	"github.com/yannick2009/yily/internal/service"
	"github.com/yannick2009/yily/internal/version"
)

func TestRouter_Middleware_SecurityHeaders(t *testing.T) {
	s := newTestServer(t)

	rec := s.do(http.MethodGet, "/api/v1/auth/status", "", nil)
	require.Equal(t, http.StatusOK, rec.Code)
	require.Equal(t, "nosniff", rec.Header().Get("X-Content-Type-Options"))
	require.Equal(t, "SAMEORIGIN", rec.Header().Get("X-Frame-Options"))
	require.Equal(t, "1; mode=block", rec.Header().Get("X-XSS-Protection"))
}

func TestRouter_Middleware_BodyLimit(t *testing.T) {
	s := newTestServer(t)

	body := `{"email":"admin@example.com","password":"` + strings.Repeat("a", 1<<20) + `"}`
	rec := s.do(http.MethodPost, "/api/v1/auth/login", body, nil)
	require.Equal(t, http.StatusRequestEntityTooLarge, rec.Code, rec.Body.String())
}

func TestRouter_Middleware_RateLimit(t *testing.T) {
	s := newRawTestServer(t, router.WithRateLimit(1))

	rec := s.do(http.MethodGet, "/api/v1/auth/status", "", nil)
	require.Equal(t, http.StatusOK, rec.Code)

	rec = s.do(http.MethodGet, "/api/v1/auth/status", "", nil)
	require.Equal(t, http.StatusTooManyRequests, rec.Code, rec.Body.String())
}

func TestRouter_Dashboard(t *testing.T) {
	s := newTestServer(t)
	s.fx.User()
	token := s.pat(types.PATScopeWrite)

	rec := s.doBearer(http.MethodPost, "/api/v1/projects", `{"name":"dashboard"}`, token)
	require.Equal(t, http.StatusCreated, rec.Code, rec.Body.String())
	project := decodeData[model.Project](t, rec)

	rec = s.doBearer(http.MethodGet, "/api/v1/projects/"+string(project.ID)+"/environments", "", token)
	require.Equal(t, http.StatusOK, rec.Code)
	environmentID := decodeData[[]api.EnvironmentSummaryResponse](t, rec)[0].ID

	rec = s.doBearer(http.MethodPost, "/api/v1/environments/"+string(environmentID)+"/variables",
		`{"name":"API_KEY","value":"secret"}`, token)
	require.Equal(t, http.StatusCreated, rec.Code, rec.Body.String())

	rec = s.doBearer(http.MethodGet, "/api/v1/dashboard", "", token)
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	dashboard := decodeData[service.Dashboard](t, rec)
	require.Equal(t, 1, dashboard.Stats.Projects)
	require.Equal(t, 1, dashboard.Stats.Environments)
	require.Equal(t, 1, dashboard.Stats.Variables)
	require.Equal(t, 1, dashboard.Stats.Tokens, "the PAT used to authenticate must be counted")
	require.Len(t, dashboard.Projects, 1)
	require.Equal(t, "dashboard", dashboard.Projects[0].Name)
	require.Equal(t, 1, dashboard.Projects[0].EnvironmentCount)
	require.Equal(t, 1, dashboard.Projects[0].VariableCount)
	require.NotEmpty(t, dashboard.RecentActivity)
	require.Equal(t, "created", dashboard.RecentActivity[0].Action, "recent activity must be newest first")
}

func TestRouter_Version_ReturnsBuildVersion(t *testing.T) {
	s := newRawTestServer(t) // real version handler
	cookie, csrf := s.session()

	rec := s.doSession(http.MethodGet, "/api/v1/version", "", cookie, csrf)
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	require.Equal(t, version.Get().Number, decodeData[api.VersionResponse](t, rec).Version)
}
