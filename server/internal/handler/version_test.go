package handler

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/labstack/echo/v5"
	"github.com/stretchr/testify/require"
	"github.com/yannick2009/yily/internal/api"
	"github.com/yannick2009/yily/internal/version"
)

func Test_normalizedVersion(t *testing.T) {
	tests := []struct {
		name string
		in   string
		want string
	}{
		{"empty", "", ""},
		{"dev build", version.Dev, ""},
		{"plain semver", "1.2.3", "v1.2.3"},
		{"already prefixed", "v1.2.3", "v1.2.3"},
		{"surrounding whitespace", " 1.2.3 ", "v1.2.3"},
		{"not semver", "not-a-version", ""},
		{"too many components", "1.2.3.4", ""},
		{"prerelease", "1.2.3-rc.1", "v1.2.3-rc.1"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			require.Equal(t, tt.want, normalizedVersion(tt.in))
		})
	}
}

// updateEnvelope mirrors httputil.HTTPResponse[api.UpdateResponse] so the test
// can read the payload nested under "data".
type updateEnvelope struct {
	Status  int                `json:"status"`
	Message string             `json:"message"`
	Data    api.UpdateResponse `json:"data"`
}

// Test_VersionHandler_GetUpdate_MapsResponse drives the handler against a local
// GitHub-style tags endpoint so the update check performs no network I/O.
func Test_VersionHandler_GetUpdate_MapsResponse(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`[{"name":"v9.8.7"}]`))
	}))
	defer server.Close()

	h := &versionHandler{client: server.Client(), endpoint: server.URL}

	c, rec := newEchoContext(http.MethodGet, "/version/update")
	require.NoError(t, h.GetUpdate(c))

	require.Equal(t, http.StatusOK, rec.Code)
	var env updateEnvelope
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &env))
	require.Equal(t, "9.8.7", env.Data.LatestVersion)
	require.Contains(t, env.Data.ReleaseURL, "yannick2009/yily/tree/v9.8.7")
}

// Test_VersionHandler_GetUpdate_Unavailable pins the graceful degradation when
// the upstream check fails: the response stays 200 with an empty payload.
func Test_VersionHandler_GetUpdate_Unavailable(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "boom", http.StatusInternalServerError)
	}))
	defer server.Close()

	h := &versionHandler{client: server.Client(), endpoint: server.URL}

	c, rec := newEchoContext(http.MethodGet, "/version/update")
	require.NoError(t, h.GetUpdate(c))

	require.Equal(t, http.StatusOK, rec.Code)
	var env updateEnvelope
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &env))
	require.Equal(t, "Update information unavailable", env.Message)
	require.Empty(t, env.Data.LatestVersion)
}

// Test_VersionHandler_GetUpdate_InvalidTag rejects an upstream tag that is not a
// valid semantic version.
func Test_VersionHandler_GetUpdate_InvalidTag(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`[{"name":"not-a-version"}]`))
	}))
	defer server.Close()

	h := &versionHandler{client: server.Client(), endpoint: server.URL}

	c, rec := newEchoContext(http.MethodGet, "/version/update")
	require.NoError(t, h.GetUpdate(c))

	require.Equal(t, http.StatusOK, rec.Code)
	var env updateEnvelope
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &env))
	require.Equal(t, "Update information unavailable", env.Message)
	require.Empty(t, env.Data.LatestVersion)
}

// newEchoContext builds a minimal echo context bound to a recorder.
func newEchoContext(method, target string) (*echo.Context, *httptest.ResponseRecorder) {
	e := echo.New()
	req := httptest.NewRequest(method, target, nil)
	rec := httptest.NewRecorder()
	return e.NewContext(req, rec), rec
}
