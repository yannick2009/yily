package router_test

import (
	"bytes"
	"encoding/json"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/yannick2009/yily/internal/config"
	"github.com/yannick2009/yily/internal/router"
	"github.com/yannick2009/yily/internal/testutil"
)

// newRawTestServer builds a router with no default test options. Tests that
// exercise the rate limiter or the real version handler use it.
func newRawTestServer(t *testing.T, opts ...router.Option) *testServer {
	t.Helper()

	db := testutil.NewDB(t)
	cfg := &config.Config{MasterKey: []byte(testutil.TestMasterKey), SetupToken: testSetupToken}
	return &testServer{t: t, e: router.New(db, cfg, opts...), db: db, fx: testutil.NewFixtures(t, db)}
}

// session creates the Super Admin through the real setup route and signs in,
// returning the session cookie and CSRF token.
func (s *testServer) session() (*http.Cookie, string) {
	s.t.Helper()
	s.setup()
	return s.login()
}

// doSession performs a request authenticated by a web session. It adds the CSRF
// header on state-changing methods, as the web client does.
func (s *testServer) doSession(method, path, body string, cookie *http.Cookie, csrf string) *httptest.ResponseRecorder {
	s.t.Helper()

	var headers map[string]string
	switch method {
	case http.MethodGet, http.MethodHead, http.MethodOptions:
	default:
		headers = map[string]string{"X-CSRF-Token": csrf}
	}
	return s.do(method, path, body, headers, cookie)
}

// doBearer performs a request authenticated by a Personal Access Token.
func (s *testServer) doBearer(method, path, body, token string) *httptest.ResponseRecorder {
	s.t.Helper()
	return s.do(method, path, body, map[string]string{"Authorization": "Bearer " + token})
}

// doMultipart uploads content as the "file" form part of a multipart request.
func (s *testServer) doMultipart(path, filename string, content []byte, headers map[string]string, cookies ...*http.Cookie) *httptest.ResponseRecorder {
	s.t.Helper()

	var buf bytes.Buffer
	w := multipart.NewWriter(&buf)
	part, err := w.CreateFormFile("file", filename)
	require.NoError(s.t, err)
	_, err = part.Write(content)
	require.NoError(s.t, err)
	require.NoError(s.t, w.Close())

	req := httptest.NewRequest(http.MethodPost, path, &buf)
	req.Header.Set("Content-Type", w.FormDataContentType())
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

// decodeData unmarshals the "data" field of the standard response envelope.
func decodeData[T any](t *testing.T, rec *httptest.ResponseRecorder) T {
	t.Helper()

	var env struct {
		Data T `json:"data"`
	}
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &env), "body: %s", rec.Body.String())
	return env.Data
}

// decodeRawBody unmarshals the whole response body into a generic map.
func decodeRawBody(t *testing.T, rec *httptest.ResponseRecorder) map[string]any {
	t.Helper()

	var raw map[string]any
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &raw), "body: %s", rec.Body.String())
	return raw
}

// requireErrorCode asserts the HTTP status and the stable error code.
func requireErrorCode(t *testing.T, rec *httptest.ResponseRecorder, wantStatus int, wantCode string) {
	t.Helper()

	require.Equal(t, wantStatus, rec.Code, "body: %s", rec.Body.String())
	var env envelope
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &env), "body: %s", rec.Body.String())
	require.Equal(t, wantCode, env.Code, "body: %s", rec.Body.String())
}
