package router_test

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	"github.com/yannick2009/yily/internal/id"
)

// createdPAT mirrors the handler's creation response without importing the
// handler package.
type createdPAT struct {
	ID        id.ID      `json:"id"`
	Name      string     `json:"name"`
	Scope     string     `json:"scope"`
	Token     string     `json:"token"`
	ExpiresAt *time.Time `json:"expires_at"`
}

func TestRouter_Tokens_Lifecycle(t *testing.T) {
	s := newTestServer(t)
	cookie, csrf := s.session()

	// A read PAT without expires_in_days never expires.
	rec := s.doSession(http.MethodPost, "/api/v1/tokens", `{"name":"ci-read","scope":"read"}`, cookie, csrf)
	require.Equal(t, http.StatusCreated, rec.Code, rec.Body.String())
	readPAT := decodeData[createdPAT](t, rec)
	require.True(t, strings.HasPrefix(readPAT.Token, "yily_"), "raw token %q must carry the yily_ prefix", readPAT.Token)
	require.Nil(t, readPAT.ExpiresAt)

	// The raw token authenticates read requests.
	rec = s.doBearer(http.MethodGet, "/api/v1/projects", "", readPAT.Token)
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())

	// A write PAT gets the default 30-day expiration.
	rec = s.doSession(http.MethodPost, "/api/v1/tokens", `{"name":"ci-write","scope":"write"}`, cookie, csrf)
	require.Equal(t, http.StatusCreated, rec.Code, rec.Body.String())
	writePAT := decodeData[createdPAT](t, rec)
	require.NotNil(t, writePAT.ExpiresAt)
	require.WithinDuration(t, time.Now().Add(30*24*time.Hour), *writePAT.ExpiresAt, time.Minute)

	// Token listings never expose raw values or hashes.
	rec = s.doSession(http.MethodGet, "/api/v1/tokens", "", cookie, csrf)
	require.Equal(t, http.StatusOK, rec.Code)
	var env struct {
		Data []map[string]any `json:"data"`
	}
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &env))
	require.GreaterOrEqual(t, len(env.Data), 2)
	for _, item := range env.Data {
		require.NotContains(t, item, "token")
		require.NotContains(t, item, "token_hash")
	}

	// A PAT can introspect itself.
	rec = s.doBearer(http.MethodGet, "/api/v1/tokens/me", "", readPAT.Token)
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	var meEnv struct {
		Data struct {
			ID id.ID `json:"id"`
		} `json:"data"`
	}
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &meEnv))
	require.Equal(t, readPAT.ID, meEnv.Data.ID)

	// Rotation revokes the old token and returns a working replacement.
	rec = s.doSession(http.MethodPost, "/api/v1/tokens/"+string(readPAT.ID)+"/rotate", "", cookie, csrf)
	require.Equal(t, http.StatusCreated, rec.Code, rec.Body.String())
	rotated := decodeData[createdPAT](t, rec)
	require.NotEqual(t, readPAT.Token, rotated.Token)

	rec = s.doBearer(http.MethodGet, "/api/v1/projects", "", readPAT.Token)
	requireErrorCode(t, rec, http.StatusUnauthorized, "AUTH_UNAUTHORIZED")
	rec = s.doBearer(http.MethodGet, "/api/v1/projects", "", rotated.Token)
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())

	// Revocation is idempotent and invalidates the replacement.
	rec = s.doSession(http.MethodDelete, "/api/v1/tokens/"+string(rotated.ID), "", cookie, csrf)
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	rec = s.doBearer(http.MethodGet, "/api/v1/projects", "", rotated.Token)
	requireErrorCode(t, rec, http.StatusUnauthorized, "AUTH_UNAUTHORIZED")
	rec = s.doSession(http.MethodDelete, "/api/v1/tokens/"+string(rotated.ID), "", cookie, csrf)
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())

	// Token management is web-session only, even for a write PAT.
	rec = s.doBearer(http.MethodGet, "/api/v1/tokens", "", writePAT.Token)
	require.Equal(t, http.StatusForbidden, rec.Code, rec.Body.String())
	rec = s.doBearer(http.MethodPost, "/api/v1/tokens", `{"name":"x","scope":"read"}`, writePAT.Token)
	require.Equal(t, http.StatusForbidden, rec.Code, rec.Body.String())
}

func TestRouter_Tokens_ExpirationPresets(t *testing.T) {
	s := newTestServer(t)
	cookie, csrf := s.session()

	for _, days := range []int{7, 30, 60, 90} {
		t.Run(fmt.Sprintf("%d days", days), func(t *testing.T) {
			body := fmt.Sprintf(`{"name":"preset-%d","scope":"read","expires_in_days":%d}`, days, days)
			rec := s.doSession(http.MethodPost, "/api/v1/tokens", body, cookie, csrf)
			require.Equal(t, http.StatusCreated, rec.Code, rec.Body.String())
			pat := decodeData[createdPAT](t, rec)
			require.NotNil(t, pat.ExpiresAt)
			require.WithinDuration(t, time.Now().Add(time.Duration(days)*24*time.Hour), *pat.ExpiresAt, time.Minute)
		})
	}

	for _, days := range []int{0, 1, 6, 10, 91} {
		body := fmt.Sprintf(`{"name":"invalid","scope":"read","expires_in_days":%d}`, days)
		rec := s.doSession(http.MethodPost, "/api/v1/tokens", body, cookie, csrf)
		requireErrorCode(t, rec, http.StatusBadRequest, "TOKEN_INVALID_EXPIRATION")
	}
}

func TestRouter_Tokens_ValidationAndErrors(t *testing.T) {
	s := newTestServer(t)
	cookie, csrf := s.session()
	unknownPAT := string(id.New(id.PrefixPAT))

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
			path:   "/api/v1/tokens",
			body:   `{not-json`,
			status: http.StatusBadRequest,
			code:   "INVALID_REQUEST_BODY",
		},
		{
			name:   "missing name",
			method: http.MethodPost,
			path:   "/api/v1/tokens",
			body:   `{"scope":"read"}`,
			status: http.StatusBadRequest,
			code:   "VALIDATION_FAILED",
		},
		{
			name:   "invalid scope",
			method: http.MethodPost,
			path:   "/api/v1/tokens",
			body:   `{"name":"x","scope":"admin"}`,
			status: http.StatusBadRequest,
			code:   "VALIDATION_FAILED",
		},
		{
			name:   "whitespace-only name",
			method: http.MethodPost,
			path:   "/api/v1/tokens",
			body:   `{"name":"   ","scope":"read"}`,
			status: http.StatusBadRequest,
			code:   "TOKEN_INVALID_NAME",
		},
		{
			name:   "invalid identifier on revoke",
			method: http.MethodDelete,
			path:   "/api/v1/tokens/not-an-id",
			status: http.StatusBadRequest,
			code:   "INVALID_ID",
		},
		{
			name:   "unknown token on revoke",
			method: http.MethodDelete,
			path:   "/api/v1/tokens/" + unknownPAT,
			status: http.StatusNotFound,
			code:   "TOKEN_NOT_FOUND",
		},
		{
			name:   "invalid identifier on rotate",
			method: http.MethodPost,
			path:   "/api/v1/tokens/not-an-id/rotate",
			status: http.StatusBadRequest,
			code:   "INVALID_ID",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rec := s.doSession(tt.method, tt.path, tt.body, cookie, csrf)
			requireErrorCode(t, rec, tt.status, tt.code)
		})
	}

	// Rotate rejects an unsupported TTL preset. The handler returns a bare
	// error envelope (no stable code) on this path.
	rec := s.doSession(http.MethodPost, "/api/v1/tokens", `{"name":"to-rotate","scope":"read"}`, cookie, csrf)
	require.Equal(t, http.StatusCreated, rec.Code)
	created := decodeData[createdPAT](t, rec)
	rec = s.doSession(http.MethodPost, "/api/v1/tokens/"+string(created.ID)+"/rotate", `{"expires_in_days":10}`, cookie, csrf)
	require.Equal(t, http.StatusBadRequest, rec.Code, rec.Body.String())
}
