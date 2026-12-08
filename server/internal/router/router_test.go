package router_test

import (
	"context"
	"crypto/tls"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/labstack/echo/v5"
	"github.com/stretchr/testify/require"
	"github.com/yannick2009/yily/internal/config"
	"github.com/yannick2009/yily/internal/domain/model"
	"github.com/yannick2009/yily/internal/domain/types"
	"github.com/yannick2009/yily/internal/id"
	"github.com/yannick2009/yily/internal/repository"
	"github.com/yannick2009/yily/internal/router"
	"github.com/yannick2009/yily/internal/service"
	"github.com/yannick2009/yily/internal/testutil"
	"gorm.io/gorm"
)

const (
	testSetupToken = "test-setup-token"
	validPassword  = "Super-Secret123!"
)

// stubVersionHandler never performs the GitHub update check.
type stubVersionHandler struct{}

func (stubVersionHandler) Get(c *echo.Context) error {
	return c.JSON(http.StatusOK, map[string]any{"status": http.StatusOK, "message": "ok"})
}

func (stubVersionHandler) GetUpdate(c *echo.Context) error {
	return c.JSON(http.StatusOK, map[string]any{"status": http.StatusOK, "message": "ok"})
}

type testServer struct {
	t  *testing.T
	e  *echo.Echo
	db *gorm.DB
	fx *testutil.Fixtures
}

func newTestServer(t *testing.T) *testServer {
	t.Helper()
	db := testutil.NewDB(t)
	cfg := &config.Config{MasterKey: []byte(testutil.TestMasterKey), SetupToken: testSetupToken}
	e := router.New(db, cfg, router.WithRateLimiterDisabled(), router.WithVersionHandler(stubVersionHandler{}))
	return &testServer{t: t, e: e, db: db, fx: testutil.NewFixtures(t, db)}
}

func (s *testServer) do(method, path, body string, headers map[string]string, cookies ...*http.Cookie) *httptest.ResponseRecorder {
	s.t.Helper()
	var rdr io.Reader
	if body != "" {
		rdr = strings.NewReader(body)
	}
	req := httptest.NewRequest(method, path, rdr)
	if body != "" {
		req.Header.Set("Content-Type", "application/json")
	}
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	for _, c := range cookies {
		req.AddCookie(c)
	}
	rec := httptest.NewRecorder()
	s.e.ServeHTTP(rec, req)
	return rec
}

// setup creates the Super Admin through the real route so the password hash is
// a valid Argon2id hash that Login can verify.
func (s *testServer) setup() {
	s.t.Helper()
	body := `{"name":"Admin","email":"admin@example.com","password":"` + validPassword + `","confirm":"` + validPassword + `","setup_token":"` + testSetupToken + `"}`
	rec := s.do(http.MethodPost, "/api/v1/auth/setup", body, nil)
	require.Equal(s.t, http.StatusCreated, rec.Code)
}

// login authenticates through the real route and returns the session cookie and
// the CSRF token needed for session write requests.
func (s *testServer) login() (*http.Cookie, string) {
	s.t.Helper()
	rec := s.do(http.MethodPost, "/api/v1/auth/login", `{"email":"admin@example.com","password":"`+validPassword+`"}`, nil)
	require.Equal(s.t, http.StatusOK, rec.Code)

	cookies := rec.Result().Cookies()
	require.Len(s.t, cookies, 1)

	var env struct {
		Data struct {
			CSRFToken string `json:"csrf_token"`
		} `json:"data"`
	}
	require.NoError(s.t, json.Unmarshal(rec.Body.Bytes(), &env))
	return cookies[0], env.Data.CSRFToken
}

// pat mints a PAT for the existing (or freshly created) Super Admin.
func (s *testServer) pat(scope types.PATScope) string {
	s.t.Helper()
	raw, _ := s.patWithModel(scope)
	return raw
}

// patWithModel is pat but also returns the persisted PAT so tests can revoke or
// expire it directly in the database.
func (s *testServer) patWithModel(scope types.PATScope) (string, *model.PersonalAccessToken) {
	s.t.Helper()
	ctx := context.Background()

	user, err := s.fx.Users.GetByEmail(ctx, "admin@example.com")
	if err != nil {
		user = s.fx.User()
	}

	patSvc := service.NewPATService(s.fx.Users, repository.NewPATRepository(s.db), testutil.NewRecordingAudit())
	ttl := time.Duration(0)
	if scope == types.PATScopeWrite {
		ttl = time.Hour // write-scoped PATs must expire
	}
	raw, pat, err := patSvc.Create(ctx, user.ID, "test-"+string(scope), scope, ttl)
	require.NoError(s.t, err)
	return raw, pat
}

type envelope struct {
	Status  int             `json:"status"`
	Code    string          `json:"code"`
	Message string          `json:"message"`
	Data    json.RawMessage `json:"data"`
}

func decodeEnvelope(t *testing.T, rec *httptest.ResponseRecorder) envelope {
	t.Helper()
	var env envelope
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &env))
	return env
}

// --- Public auth routes ---

func TestRouter_AuthStatus(t *testing.T) {
	s := newTestServer(t)

	rec := s.do(http.MethodGet, "/api/v1/auth/status", "", nil)
	require.Equal(t, http.StatusOK, rec.Code)
	require.JSONEq(t, `{"initialized":false}`, string(decodeEnvelope(t, rec).Data))

	s.setup()

	rec = s.do(http.MethodGet, "/api/v1/auth/status", "", nil)
	require.Equal(t, http.StatusOK, rec.Code)
	require.JSONEq(t, `{"initialized":true}`, string(decodeEnvelope(t, rec).Data))
}

func TestRouter_AuthSetup(t *testing.T) {
	s := newTestServer(t)

	// Malformed JSON → 400 INVALID_REQUEST_BODY.
	rec := s.do(http.MethodPost, "/api/v1/auth/setup", `{not-json`, nil)
	require.Equal(t, http.StatusBadRequest, rec.Code)
	require.Equal(t, "INVALID_REQUEST_BODY", decodeEnvelope(t, rec).Code)

	// A short password fails request validation.
	rec = s.do(http.MethodPost, "/api/v1/auth/setup", `{"name":"Admin","email":"admin@example.com","password":"short","confirm":"short","setup_token":"`+testSetupToken+`"}`, nil)
	require.Equal(t, http.StatusBadRequest, rec.Code)
	require.Equal(t, "VALIDATION_FAILED", decodeEnvelope(t, rec).Code)

	// A 12-char but non-complex password reaches the service and is rejected.
	rec = s.do(http.MethodPost, "/api/v1/auth/setup", `{"name":"Admin","email":"admin@example.com","password":"abcdefghijkl","confirm":"abcdefghijkl","setup_token":"`+testSetupToken+`"}`, nil)
	require.Equal(t, http.StatusBadRequest, rec.Code)
	require.Equal(t, "AUTH_PASSWORD_NOT_COMPLEX", decodeEnvelope(t, rec).Code)

	// Successful setup returns 201.
	s.setup()

	// A second setup is a conflict.
	rec = s.do(http.MethodPost, "/api/v1/auth/setup", `{"name":"Admin","email":"admin@example.com","password":"`+validPassword+`","confirm":"`+validPassword+`","setup_token":"`+testSetupToken+`"}`, nil)
	require.Equal(t, http.StatusConflict, rec.Code)
	require.Equal(t, "AUTH_ALREADY_INITIALIZED", decodeEnvelope(t, rec).Code)
}

func TestRouter_AuthLogin_SetsSessionCookie(t *testing.T) {
	s := newTestServer(t)
	s.setup()

	rec := s.do(http.MethodPost, "/api/v1/auth/login", `{"email":"admin@example.com","password":"`+validPassword+`"}`, nil)
	require.Equal(t, http.StatusOK, rec.Code)

	cookies := rec.Result().Cookies()
	require.Len(t, cookies, 1)
	c := cookies[0]
	require.Equal(t, "yily_session", c.Name)
	require.NotEmpty(t, c.Value)
	require.True(t, c.HttpOnly)
	require.Equal(t, http.SameSiteStrictMode, c.SameSite)
	require.Equal(t, "/", c.Path)
	require.Positive(t, c.MaxAge)
	require.False(t, c.Secure, "over plain HTTP the cookie must not be Secure")
}

func TestRouter_AuthLogin_SecureCookieOverTLS(t *testing.T) {
	s := newTestServer(t)
	s.setup()

	body := `{"email":"admin@example.com","password":"` + validPassword + `"}`
	req := httptest.NewRequest(http.MethodPost, "/api/v1/auth/login", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	req.TLS = &tls.ConnectionState{} // simulate an HTTPS connection

	rec := httptest.NewRecorder()
	s.e.ServeHTTP(rec, req)

	require.Equal(t, http.StatusOK, rec.Code)
	require.True(t, rec.Result().Cookies()[0].Secure, "the cookie must be Secure over HTTPS")
}

func TestRouter_AuthLogin_SecureCookieViaForwardedProto(t *testing.T) {
	s := newTestServer(t)
	s.setup()

	body := `{"email":"admin@example.com","password":"` + validPassword + `"}`
	req := httptest.NewRequest(http.MethodPost, "/api/v1/auth/login", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Forwarded-Proto", "https")
	req.RemoteAddr = "127.0.0.1:1234" // loopback peers are trusted to set the header

	rec := httptest.NewRecorder()
	s.e.ServeHTTP(rec, req)

	require.Equal(t, http.StatusOK, rec.Code)
	require.True(t, rec.Result().Cookies()[0].Secure, "the cookie must be Secure when a trusted proxy reports https")
}

func TestRouter_AuthLogin_InvalidCredentials(t *testing.T) {
	s := newTestServer(t)
	s.setup()

	rec := s.do(http.MethodPost, "/api/v1/auth/login", `{"email":"admin@example.com","password":"Wrong-Password1!"}`, nil)
	require.Equal(t, http.StatusUnauthorized, rec.Code)
	env := decodeEnvelope(t, rec)
	require.Equal(t, "AUTH_INVALID_CREDENTIALS", env.Code)
	require.Len(t, rec.Result().Cookies(), 0, "a failed login must not set a cookie")
}

func TestRouter_AuthLogin_RotatesExistingCookie(t *testing.T) {
	s := newTestServer(t)
	s.setup()

	cookie1, _ := s.login()

	rec := s.do(http.MethodPost, "/api/v1/auth/login", `{"email":"admin@example.com","password":"`+validPassword+`"}`, nil, cookie1)
	require.Equal(t, http.StatusOK, rec.Code)
	cookie2 := rec.Result().Cookies()[0]
	require.NotEqual(t, cookie1.Value, cookie2.Value, "the session cookie must be rotated on login")
}

func TestRouter_AuthLogout(t *testing.T) {
	s := newTestServer(t)
	s.setup()
	cookie, csrf := s.login()

	rec := s.do(http.MethodPost, "/api/v1/auth/logout", "", map[string]string{"X-CSRF-Token": csrf}, cookie)
	require.Equal(t, http.StatusOK, rec.Code)

	logoutCookie := rec.Result().Cookies()[0]
	require.Equal(t, "yily_session", logoutCookie.Name)
	require.Equal(t, -1, logoutCookie.MaxAge, "logout must expire the cookie")

	// Without credentials, logout is rejected.
	rec = s.do(http.MethodPost, "/api/v1/auth/logout", "", nil)
	require.Equal(t, http.StatusUnauthorized, rec.Code)
}

// --- Auth middleware and scopes ---

func TestRouter_NoCredentials(t *testing.T) {
	s := newTestServer(t)

	rec := s.do(http.MethodGet, "/api/v1/projects", "", nil)
	require.Equal(t, http.StatusUnauthorized, rec.Code)
	require.Equal(t, "AUTH_UNAUTHORIZED", decodeEnvelope(t, rec).Code)
}

func TestRouter_MalformedAuthorization(t *testing.T) {
	s := newTestServer(t)

	tests := []struct {
		name   string
		header string
	}{
		{"basic scheme", "Basic abc123"},
		{"no scheme", "abc123"},
		{"scheme only", "Bearer"},
		{"empty token", "Bearer "},
		{"token with space", "Bearer abc 123"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rec := s.do(http.MethodGet, "/api/v1/projects", "", map[string]string{"Authorization": tt.header})
			require.Equal(t, http.StatusUnauthorized, rec.Code)
			require.Equal(t, "AUTH_UNAUTHORIZED", decodeEnvelope(t, rec).Code)
		})
	}
}

func TestRouter_InvalidBearerToken(t *testing.T) {
	s := newTestServer(t)
	s.fx.User()

	rec := s.do(http.MethodGet, "/api/v1/projects", "", map[string]string{"Authorization": "Bearer yily_does-not-exist"})
	require.Equal(t, http.StatusUnauthorized, rec.Code)
	require.Equal(t, "AUTH_UNAUTHORIZED", decodeEnvelope(t, rec).Code)
}

func TestRouter_RevokedBearerToken(t *testing.T) {
	s := newTestServer(t)
	token, pat := s.patWithModel(types.PATScopeRead)

	require.NoError(t, s.db.Model(&model.PersonalAccessToken{}).
		Where("id = ?", pat.ID).Update("revoked_at", time.Now()).Error)

	rec := s.do(http.MethodGet, "/api/v1/projects", "", map[string]string{"Authorization": "Bearer " + token})
	require.Equal(t, http.StatusUnauthorized, rec.Code)
	require.Equal(t, "AUTH_UNAUTHORIZED", decodeEnvelope(t, rec).Code)
}

func TestRouter_ExpiredBearerToken(t *testing.T) {
	s := newTestServer(t)
	token, pat := s.patWithModel(types.PATScopeRead)

	require.NoError(t, s.db.Model(&model.PersonalAccessToken{}).
		Where("id = ?", pat.ID).Update("expires_at", time.Now().Add(-time.Hour)).Error)

	rec := s.do(http.MethodGet, "/api/v1/projects", "", map[string]string{"Authorization": "Bearer " + token})
	require.Equal(t, http.StatusUnauthorized, rec.Code)
	require.Equal(t, "AUTH_UNAUTHORIZED", decodeEnvelope(t, rec).Code)
}

func TestRouter_BearerPrecedenceOverCookie(t *testing.T) {
	s := newTestServer(t)
	s.setup()
	cookie, _ := s.login()

	// A valid session cookie is present, but an invalid Bearer header must not
	// fall back to it.
	rec := s.do(http.MethodGet, "/api/v1/projects", "", map[string]string{"Authorization": "Bearer yily_not-a-real-token"}, cookie)
	require.Equal(t, http.StatusUnauthorized, rec.Code)
	require.Equal(t, "AUTH_UNAUTHORIZED", decodeEnvelope(t, rec).Code)
}

func TestRouter_ReadPAT_Scopes(t *testing.T) {
	s := newTestServer(t)
	token := s.pat(types.PATScopeRead)
	auth := map[string]string{"Authorization": "Bearer " + token}

	// Read routes succeed.
	rec := s.do(http.MethodGet, "/api/v1/projects", "", auth)
	require.Equal(t, http.StatusOK, rec.Code)

	// A write route is forbidden with the write-scope code.
	rec = s.do(http.MethodPost, "/api/v1/projects", `{"name":"P"}`, auth)
	require.Equal(t, http.StatusForbidden, rec.Code)
	require.Equal(t, "TOKEN_WRITE_FORBIDDEN", decodeEnvelope(t, rec).Code)

	// Session-only routes are forbidden.
	for _, path := range []string{"/api/v1/auth/me", "/api/v1/tokens", "/api/v1/version"} {
		rec = s.do(http.MethodGet, path, "", auth)
		require.Equal(t, http.StatusForbidden, rec.Code, path)
	}
}

func TestRouter_WritePAT_Scopes(t *testing.T) {
	s := newTestServer(t)
	token := s.pat(types.PATScopeWrite)
	auth := map[string]string{"Authorization": "Bearer " + token}

	// Write routes succeed without CSRF (PATs are exempt).
	rec := s.do(http.MethodPost, "/api/v1/projects", `{"name":"P"}`, auth)
	require.Equal(t, http.StatusCreated, rec.Code)

	// Session-only routes are forbidden.
	rec = s.do(http.MethodGet, "/api/v1/auth/me", "", auth)
	require.Equal(t, http.StatusForbidden, rec.Code)
}

func TestRouter_Session_Scopes(t *testing.T) {
	s := newTestServer(t)
	s.setup()
	cookie, csrf := s.login()

	// /auth/me returns the authenticated user.
	rec := s.do(http.MethodGet, "/api/v1/auth/me", "", nil, cookie)
	require.Equal(t, http.StatusOK, rec.Code)
	var env struct {
		Data struct {
			Email string `json:"email"`
		} `json:"data"`
	}
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &env))
	require.Equal(t, "admin@example.com", env.Data.Email)

	// /tokens/me requires a PAT, not a session.
	rec = s.do(http.MethodGet, "/api/v1/tokens/me", "", nil, cookie)
	require.Equal(t, http.StatusForbidden, rec.Code)
	require.Equal(t, "TOKEN_REQUIRED", decodeEnvelope(t, rec).Code)

	// A session can write, provided it carries the CSRF token.
	rec = s.do(http.MethodPost, "/api/v1/projects", `{"name":"P"}`, map[string]string{"X-CSRF-Token": csrf}, cookie)
	require.Equal(t, http.StatusCreated, rec.Code)
}

// --- Error contract ---

func TestRouter_ErrorContract_InvalidID(t *testing.T) {
	s := newTestServer(t)
	auth := map[string]string{"Authorization": "Bearer " + s.pat(types.PATScopeRead)}

	// A malformed id and a wrong-prefix id both map to 400 INVALID_ID.
	for _, badID := range []string{"not-a-valid-id", string(id.New(id.PrefixEnvironment))} {
		rec := s.do(http.MethodGet, "/api/v1/projects/"+badID, "", auth)
		require.Equal(t, http.StatusBadRequest, rec.Code)
		require.Equal(t, "INVALID_ID", decodeEnvelope(t, rec).Code)
	}
}

func TestRouter_ErrorContract_NotFound(t *testing.T) {
	s := newTestServer(t)
	auth := map[string]string{"Authorization": "Bearer " + s.pat(types.PATScopeRead)}

	rec := s.do(http.MethodGet, "/api/v1/projects/"+string(id.New(id.PrefixProject)), "", auth)
	require.Equal(t, http.StatusNotFound, rec.Code)
	require.Equal(t, "PROJECT_NOT_FOUND", decodeEnvelope(t, rec).Code)
}

func TestRouter_ErrorContract_Conflict(t *testing.T) {
	s := newTestServer(t)
	auth := map[string]string{"Authorization": "Bearer " + s.pat(types.PATScopeWrite)}

	project := s.fx.Project()
	envID := project.Environments[0].ID

	createVar := `{"name":"API_KEY","value":"secret"}`
	rec := s.do(http.MethodPost, "/api/v1/environments/"+string(envID)+"/variables", createVar, auth)
	require.Equal(t, http.StatusCreated, rec.Code)

	rec = s.do(http.MethodPost, "/api/v1/environments/"+string(envID)+"/variables", createVar, auth)
	require.Equal(t, http.StatusConflict, rec.Code)
	require.Equal(t, "VARIABLE_NAME_ALREADY_EXISTS", decodeEnvelope(t, rec).Code)
}

func TestRouter_ErrorContract_EnvelopeShape(t *testing.T) {
	s := newTestServer(t)

	// Error: status, code and message; no data.
	rec := s.do(http.MethodGet, "/api/v1/projects", "", nil)
	var raw map[string]any
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &raw))
	require.Contains(t, raw, "status")
	require.Contains(t, raw, "code")
	require.Contains(t, raw, "message")
	require.NotContains(t, raw, "data")

	// Success: status, message and data; no code.
	rec = s.do(http.MethodGet, "/api/v1/auth/status", "", nil)
	raw = nil
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &raw))
	require.Contains(t, raw, "status")
	require.Contains(t, raw, "message")
	require.Contains(t, raw, "data")
	require.NotContains(t, raw, "code")
}
