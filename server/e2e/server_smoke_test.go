//go:build e2e

// Package e2e holds the black-box smoke test for the assembled server binary.
// It compiles cmd/server, runs it against a real SQLite file on a real HTTP
// port, and exercises the critical user journey end to end: setup, login,
// variables and versions, import/export, PATs, audit, SPA fallback, clean
// shutdown, restart and at-rest encryption assertions.
//
// The build tag keeps it out of `go test ./...` (the unit suite); run it with
// `just test-e2e` (or `go test -tags e2e ./e2e/...`).
package e2e

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"

	"github.com/glebarez/sqlite"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

const (
	addr       = "127.0.0.1:52015" // the server's hardcoded listen address
	setupToken = "e2e-setup-token"
	adminName  = "Admin"
	adminEmail = "admin@example.com"
	// A password that satisfies the complexity policy (upper, lower, digit,
	// special, >= 12 chars).
	adminPassword = "Str0ng-Passw0rd!"
)

// envelope is the standard JSON response envelope used by every API endpoint.
type envelope struct {
	Status  int             `json:"status"`
	Code    string          `json:"code"`
	Message string          `json:"message"`
	Data    json.RawMessage `json:"data"`
}

// idHolder and nameHolder decode the id (and optional name) of a created resource.
type idHolder struct {
	ID string `json:"id"`
}

type nameHolder struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

// syncBuffer is a concurrency-safe buffer for capturing the subprocess output.
type syncBuffer struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (b *syncBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.Write(p)
}

func (b *syncBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.String()
}

// serverProc wraps a running server subprocess and the HTTP client used to talk
// to it. The client keeps a cookie jar so the session cookie persists between
// requests, mirroring a browser.
type serverProc struct {
	t       *testing.T
	cmd     *exec.Cmd
	out     *syncBuffer
	baseURL string
	client  *http.Client
	csrf    string
}

func TestServerSmoke(t *testing.T) {
	bin := buildServerBinary(t)
	workDir := filepath.Dir(bin)
	writeSPADist(t, workDir)

	masterKeyB64 := base64.StdEncoding.EncodeToString([]byte("01234567890123456789012345678901"))

	s := startServer(t, workDir, masterKeyB64, setupToken)
	rawSession := ""

	// --- Status before setup -------------------------------------------------
	status, env := s.doJSON(http.MethodGet, "/api/v1/auth/status", nil, "", false)
	require.Equal(t, http.StatusOK, status)
	var initStatus struct {
		Initialized bool `json:"initialized"`
	}
	decodeData(t, env, &initStatus)
	require.False(t, initStatus.Initialized, "fresh instance must not be initialized")

	// --- Setup ---------------------------------------------------------------
	raw, _ := json.Marshal(map[string]string{
		"name": adminName, "email": adminEmail, "password": adminPassword,
		"confirm": adminPassword, "setup_token": setupToken,
	})
	status, _ = s.request(http.MethodPost, "/api/v1/auth/setup", raw, "application/json", "", false)
	require.Equal(t, http.StatusCreated, status)

	status, env = s.doJSON(http.MethodGet, "/api/v1/auth/status", nil, "", false)
	decodeData(t, env, &initStatus)
	require.True(t, initStatus.Initialized, "instance must be initialized after setup")

	// --- Login + session cookie + CSRF --------------------------------------
	raw, _ = json.Marshal(map[string]string{"email": adminEmail, "password": adminPassword})
	status, respBody := s.request(http.MethodPost, "/api/v1/auth/login", raw, "application/json", "", false)
	require.Equal(t, http.StatusOK, status)
	var loginEnv envelope
	require.NoError(t, json.Unmarshal(respBody, &loginEnv), "login body: %s", respBody)
	var loginData struct {
		User struct {
			Email string `json:"email"`
		} `json:"user"`
		CSRFToken string `json:"csrf_token"`
	}
	decodeData(t, loginEnv, &loginData)
	require.Equal(t, adminEmail, loginData.User.Email)
	require.NotEmpty(t, loginData.CSRFToken)
	s.csrf = loginData.CSRFToken

	u, _ := url.Parse(s.baseURL)
	for _, c := range s.client.Jar.Cookies(u) {
		if c.Name == "yily_session" {
			rawSession = c.Value
		}
	}
	require.NotEmpty(t, rawSession, "login must set the yily_session cookie")

	status, env = s.doJSON(http.MethodGet, "/api/v1/auth/me", nil, "", false)
	require.Equal(t, http.StatusOK, status)
	var me struct {
		Email string `json:"email"`
	}
	decodeData(t, env, &me)
	require.Equal(t, adminEmail, me.Email)

	// --- Project, environments, variables -----------------------------------
	status, env = s.doJSON(http.MethodPost, "/api/v1/projects", map[string]string{"name": "e2e-project"}, "", true)
	require.Equal(t, http.StatusCreated, status)
	var project idHolder
	decodeData(t, env, &project)
	require.NotEmpty(t, project.ID)

	status, env = s.doJSON(http.MethodGet, "/api/v1/projects/"+project.ID+"/environments", nil, "", false)
	require.Equal(t, http.StatusOK, status)
	var envs []nameHolder
	decodeData(t, env, &envs)
	require.Len(t, envs, 1, "a new project must come with one default environment")
	require.Equal(t, "default", envs[0].Name)
	envA := envs[0].ID

	status, env = s.doJSON(http.MethodPost, "/api/v1/projects/"+project.ID+"/environments", map[string]string{"name": "staging"}, "", true)
	require.Equal(t, http.StatusCreated, status)
	var envBRes idHolder
	decodeData(t, env, &envBRes)
	envB := envBRes.ID
	require.NotEmpty(t, envB)

	status, env = s.doJSON(http.MethodPost, "/api/v1/environments/"+envA+"/variables", map[string]string{"name": "API_KEY", "value": "secret-v1"}, "", true)
	require.Equal(t, http.StatusCreated, status)
	var apiVar idHolder
	decodeData(t, env, &apiVar)
	require.NotEmpty(t, apiVar.ID)

	// A second variable kept active so the restart decrypt check has a target.
	status, env = s.doJSON(http.MethodPost, "/api/v1/environments/"+envA+"/variables", map[string]string{"name": "DB_PASS", "value": "db-secret"}, "", true)
	require.Equal(t, http.StatusCreated, status)
	var dbVar idHolder
	decodeData(t, env, &dbVar)

	status, env = s.doJSON(http.MethodGet, "/api/v1/environments/"+envA+"/variables", nil, "", false)
	require.Equal(t, http.StatusOK, status)
	var vars []nameHolder
	decodeData(t, env, &vars)
	require.Len(t, vars, 2)

	// Reveal the exact plaintext.
	status, env = s.doJSON(http.MethodGet, "/api/v1/variables/"+apiVar.ID+"/value", nil, "", false)
	require.Equal(t, http.StatusOK, status)
	var val struct {
		Value string `json:"value"`
	}
	decodeData(t, env, &val)
	require.Equal(t, "secret-v1", val.Value)

	// --- Versions ------------------------------------------------------------
	status, env = s.doJSON(http.MethodPost, "/api/v1/variables/"+apiVar.ID+"/versions", map[string]string{"value": "secret-v2"}, "", true)
	require.Equal(t, http.StatusCreated, status)
	var v2 struct {
		Version int `json:"version"`
	}
	decodeData(t, env, &v2)
	require.Equal(t, 2, v2.Version)

	// One batch request selects two variables at specific versions (1 and 2).
	status, env = s.doJSON(http.MethodPost, "/api/v1/environments/"+envA+"/variables/values",
		map[string]any{"variables": []map[string]any{
			{"name": "API_KEY", "version": 1},
			{"name": "DB_PASS", "version": 1},
		}}, "", false)
	require.Equal(t, http.StatusOK, status)
	var values map[string]string
	decodeData(t, env, &values)
	require.Equal(t, "secret-v1", values["API_KEY"])
	require.Equal(t, "db-secret", values["DB_PASS"])

	// The API rejects selecting the same variable twice in one batch, so fetch
	// version 2 of API_KEY in its own selection.
	status, env = s.doJSON(http.MethodPost, "/api/v1/environments/"+envA+"/variables/values",
		map[string]any{"variables": []map[string]any{
			{"name": "API_KEY", "version": 1},
			{"name": "API_KEY", "version": 2},
		}}, "", false)
	require.Equal(t, http.StatusBadRequest, status)
	require.Equal(t, "VARIABLE_SELECTION_DUPLICATE", env.Code)

	status, env = s.doJSON(http.MethodPost, "/api/v1/environments/"+envA+"/variables/values",
		map[string]any{"variables": []map[string]any{{"name": "API_KEY", "version": 2}}}, "", false)
	require.Equal(t, http.StatusOK, status)
	decodeData(t, env, &values)
	require.Equal(t, "secret-v2", values["API_KEY"])

	// Clear the value: the active version disappears, so reveal returns 404.
	status, _ = s.doJSON(http.MethodDelete, "/api/v1/variables/"+apiVar.ID+"/value", nil, "", true)
	require.Equal(t, http.StatusOK, status)
	status, env = s.doJSON(http.MethodGet, "/api/v1/variables/"+apiVar.ID+"/value", nil, "", false)
	require.Equal(t, http.StatusNotFound, status)
	require.Equal(t, "VARIABLE_VERSION_NOT_FOUND", env.Code)

	// --- Import / export -----------------------------------------------------
	importedJSON := []byte(`{"IMPORTED_ONE":"val-one","IMPORTED_TWO":"val-two"}`)
	status = s.importFile("/api/v1/environments/"+envA+"/imports", "secrets.json", importedJSON)
	require.Equal(t, http.StatusOK, status)

	for _, format := range []string{"json", "yaml", "env"} {
		status, body := s.request(http.MethodGet, "/api/v1/environments/"+envA+"/export?format="+format, nil, "", "", false)
		require.Equal(t, http.StatusOK, status, "export format %s", format)
		require.Contains(t, string(body), "IMPORTED_ONE", "export format %s", format)
	}

	// Re-import into the second environment and compare values.
	status = s.importFile("/api/v1/environments/"+envB+"/imports", "secrets.json", importedJSON)
	require.Equal(t, http.StatusOK, status)
	status, body := s.request(http.MethodGet, "/api/v1/environments/"+envB+"/export?format=json", nil, "", "", false)
	require.Equal(t, http.StatusOK, status)
	var exportedB map[string]string
	require.NoError(t, json.Unmarshal(body, &exportedB), "envB export: %s", body)
	require.Equal(t, "val-one", exportedB["IMPORTED_ONE"])
	require.Equal(t, "val-two", exportedB["IMPORTED_TWO"])

	// --- PATs -----------------------------------------------------------------
	status, env = s.doJSON(http.MethodPost, "/api/v1/tokens", map[string]string{"name": "read-pat", "scope": "read"}, "", true)
	require.Equal(t, http.StatusCreated, status)
	var readPAT patResponse
	decodeData(t, env, &readPAT)
	require.NotEmpty(t, readPAT.Token)

	// read PAT: GET succeeds, POST (write) is forbidden.
	status, _ = s.doJSON(http.MethodGet, "/api/v1/projects", nil, readPAT.Token, false)
	require.Equal(t, http.StatusOK, status)
	status, env = s.doJSON(http.MethodPost, "/api/v1/projects", map[string]string{"name": "nope"}, readPAT.Token, false)
	require.Equal(t, http.StatusForbidden, status)
	require.Equal(t, "TOKEN_WRITE_FORBIDDEN", env.Code)

	status, env = s.doJSON(http.MethodPost, "/api/v1/tokens", map[string]string{"name": "write-pat", "scope": "write"}, "", true)
	require.Equal(t, http.StatusCreated, status)
	var writePAT patResponse
	decodeData(t, env, &writePAT)
	require.NotEmpty(t, writePAT.Token)

	status, env = s.doJSON(http.MethodPost, "/api/v1/projects", map[string]string{"name": "pat-project"}, writePAT.Token, false)
	require.Equal(t, http.StatusCreated, status)
	var patProject idHolder
	decodeData(t, env, &patProject)

	// Rotate: old token stops working, new token works.
	status, env = s.doJSON(http.MethodPost, "/api/v1/tokens/"+writePAT.ID+"/rotate", map[string]any{}, "", true)
	require.Equal(t, http.StatusCreated, status)
	var rotated patResponse
	decodeData(t, env, &rotated)
	require.NotEmpty(t, rotated.Token)

	status, _ = s.doJSON(http.MethodGet, "/api/v1/projects", nil, writePAT.Token, false)
	require.Equal(t, http.StatusUnauthorized, status, "rotated-out token must be rejected")
	status, _ = s.doJSON(http.MethodGet, "/api/v1/projects", nil, rotated.Token, false)
	require.Equal(t, http.StatusOK, status, "rotated-in token must authenticate")

	// Revoke: the current token stops working.
	status, _ = s.doJSON(http.MethodDelete, "/api/v1/tokens/"+rotated.ID, nil, "", true)
	require.Equal(t, http.StatusOK, status)
	status, _ = s.doJSON(http.MethodGet, "/api/v1/projects", nil, rotated.Token, false)
	require.Equal(t, http.StatusUnauthorized, status, "revoked token must be rejected")

	// --- Audit log -----------------------------------------------------------
	status, env = s.doJSON(http.MethodGet, "/api/v1/audit", nil, "", false)
	require.Equal(t, http.StatusOK, status)
	var audit auditList
	decodeData(t, env, &audit)
	require.Greater(t, audit.Total, int64(0), "audit log must contain events")
	require.True(t, auditHasAction(audit, "signed_in"), "audit log must record the session sign-in")

	status, env = s.doJSON(http.MethodGet, "/api/v1/audit?actor_type=token", nil, "", false)
	require.Equal(t, http.StatusOK, status)
	var tokenAudit auditList
	decodeData(t, env, &tokenAudit)
	require.True(t, auditHas(tokenAudit, func(e auditEvent) bool {
		return e.ActorType == "token" && e.ActorName == "write-pat" && e.Action == "created" && e.ResourceType == "project"
	}), "audit log must attribute the write-PAT project creation to the token")

	// CSV export succeeds and carries the header + at least one row.
	status, body = s.request(http.MethodGet, "/api/v1/audit/export", nil, "", "", false)
	require.Equal(t, http.StatusOK, status)
	require.Contains(t, string(body), "actor_type")
	require.Contains(t, string(body), "created")

	// --- SPA / static fallback (still authenticated) ---------------------------
	status, body = s.request(http.MethodGet, "/", nil, "", "", false)
	require.Equal(t, http.StatusOK, status)
	require.Contains(t, string(body), spaMarker)

	status, body = s.request(http.MethodGet, "/some/unknown/path", nil, "", "", false)
	require.Equal(t, http.StatusOK, status)
	require.Contains(t, string(body), spaMarker, "unknown non-API path must fall back to index.html")

	status, body = s.request(http.MethodGet, "/api/v1/does-not-exist", nil, "", "", false)
	require.Equal(t, http.StatusNotFound, status)
	require.NotContains(t, string(body), spaMarker, "unknown API path must return JSON, not the SPA")

	// --- Logout --------------------------------------------------------------
	status, _ = s.doJSON(http.MethodPost, "/api/v1/auth/logout", nil, "", true)
	require.Equal(t, http.StatusOK, status)
	status, _ = s.doJSON(http.MethodGet, "/api/v1/auth/me", nil, "", false)
	require.Equal(t, http.StatusUnauthorized, status, "logged-out session must no longer authenticate")

	// --- Clean shutdown --------------------------------------------------------
	rawPATs := []string{readPAT.Token, writePAT.Token, rotated.Token}
	s.stop()

	// --- At-rest assertions on the SQLite file --------------------------------
	assertAtRest(t, filepath.Join(workDir, "instance", "database.db"), rawSession, rawPATs, "secret-v1", "secret-v2", "db-secret", "val-one", "val-two")

	// --- Restart: same data dir + key ------------------------------------------
	s = startServer(t, workDir, masterKeyB64, setupToken)

	// Login works and the secret is still decryptable.
	raw, _ = json.Marshal(map[string]string{"email": adminEmail, "password": adminPassword})
	status, respBody = s.request(http.MethodPost, "/api/v1/auth/login", raw, "application/json", "", false)
	require.Equal(t, http.StatusOK, status)
	require.NoError(t, json.Unmarshal(respBody, &loginEnv), "restart login body: %s", respBody)
	decodeData(t, loginEnv, &loginData)
	require.NotEmpty(t, loginData.CSRFToken)
	s.csrf = loginData.CSRFToken

	status, env = s.doJSON(http.MethodGet, "/api/v1/variables/"+dbVar.ID+"/value", nil, "", false)
	require.Equal(t, http.StatusOK, status)
	decodeData(t, env, &val)
	require.Equal(t, "db-secret", val.Value, "secret must still decrypt after restart")

	// Second clean shutdown.
	s.stop()
}

// TestServerRejectsMissingMasterKey asserts the server refuses to start with a
// clear, non-panic error when YILY_MASTER_KEY is absent.
func TestServerRejectsMissingMasterKey(t *testing.T) {
	bin := buildServerBinary(t)
	cmd := exec.Command(bin)
	cmd.Dir = t.TempDir()
	cmd.Env = os.Environ() // no YILY_MASTER_KEY

	var out syncBuffer
	cmd.Stdout = &out
	cmd.Stderr = &out

	err := cmd.Run()
	require.Error(t, err, "server must not start without YILY_MASTER_KEY")
	var exitErr *exec.ExitError
	require.True(t, errors.As(err, &exitErr), "expected a non-zero exit, got %v", err)
	require.Equal(t, 1, exitErr.ExitCode(), "server must exit with code 1")
	require.Contains(t, out.String(), "YILY_MASTER_KEY")
}

// --- helpers ---------------------------------------------------------------

func buildServerBinary(t *testing.T) string {
	t.Helper()
	wd, err := os.Getwd()
	require.NoError(t, err)
	serverDir := filepath.Dir(wd) // server/e2e -> server
	if _, err := os.Stat(filepath.Join(serverDir, "go.mod")); err != nil {
		t.Fatalf("cannot locate server module root from %s: %v", wd, err)
	}

	bin := filepath.Join(t.TempDir(), "yily")
	cmd := exec.Command("go", "build", "-o", bin, "./cmd/server")
	cmd.Dir = serverDir
	cmd.Env = os.Environ()
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("go build failed: %v\n%s", err, out)
	}
	return bin
}

const spaMarker = "yily-e2e-spa-marker"

func writeSPADist(t *testing.T, workDir string) {
	t.Helper()
	dist := filepath.Join(workDir, "dist")
	require.NoError(t, os.MkdirAll(dist, 0o755))
	require.NoError(t, os.WriteFile(filepath.Join(dist, "index.html"), []byte("<!doctype html><title>Yily</title><div id=\"app\">"+spaMarker+"</div>"), 0o644))
}

func startServer(t *testing.T, workDir, masterKeyB64, setupToken string) *serverProc {
	t.Helper()
	s := &serverProc{t: t, baseURL: "http://" + addr, out: &syncBuffer{}}

	cmd := exec.Command(filepath.Join(workDir, "yily"))
	cmd.Dir = workDir
	cmd.Env = append(os.Environ(),
		"YILY_MASTER_KEY="+masterKeyB64,
		"YILY_SETUP_TOKEN="+setupToken,
	)
	cmd.Stdout = s.out
	cmd.Stderr = s.out
	require.NoError(t, cmd.Start())
	s.cmd = cmd

	jar, err := cookiejar.New(nil)
	require.NoError(t, err)
	s.client = &http.Client{Timeout: 10 * time.Second, Jar: jar}

	t.Cleanup(func() {
		if s.cmd.ProcessState == nil { // still running: kill it so the test never leaks a process
			_ = s.cmd.Process.Kill()
			_ = s.cmd.Wait()
		}
		t.Logf("server output:\n%s", s.out.String())
	})

	waitReady(t, s)
	return s
}

// waitReady polls /api/v1/auth/status until the server answers, with a bounded
// retry loop (no fixed sleep assuming readiness).
func waitReady(t *testing.T, s *serverProc) {
	t.Helper()
	deadline := time.Now().Add(15 * time.Second)
	client := &http.Client{Timeout: 2 * time.Second}
	for time.Now().Before(deadline) {
		resp, err := client.Get(s.baseURL + "/api/v1/auth/status")
		if err == nil {
			io.Copy(io.Discard, resp.Body)
			resp.Body.Close()
			if resp.StatusCode == http.StatusOK {
				return
			}
		}
		time.Sleep(100 * time.Millisecond)
	}
	t.Fatalf("server did not become ready on %s within timeout; output:\n%s", addr, s.out.String())
}

// stop sends SIGTERM and requires a clean (exit code 0) shutdown.
func (s *serverProc) stop() {
	s.t.Helper()
	require.NoError(s.t, s.cmd.Process.Signal(syscall.SIGTERM))

	done := make(chan error, 1)
	go func() { done <- s.cmd.Wait() }()

	select {
	case err := <-done:
		require.NoError(s.t, err, "server did not shut down cleanly; output:\n%s", s.out.String())
	case <-time.After(15 * time.Second):
		s.t.Fatalf("server did not exit after SIGTERM; output:\n%s", s.out.String())
	}
}

// request performs one HTTP request, retrying on 429 with backoff (the default
// rate limiter is 50 req/s) and pacing requests naturally to stay under it.
func (s *serverProc) request(method, path string, body []byte, contentType, bearer string, csrf bool) (int, []byte) {
	s.t.Helper()

	var resp *http.Response
	for attempt := 0; ; attempt++ {
		var rdr io.Reader
		if body != nil {
			rdr = bytes.NewReader(body)
		}
		req, err := http.NewRequest(method, s.baseURL+path, rdr)
		require.NoError(s.t, err)
		if contentType != "" {
			req.Header.Set("Content-Type", contentType)
		}
		if bearer != "" {
			req.Header.Set("Authorization", "Bearer "+bearer)
		}
		if csrf {
			req.Header.Set("X-CSRF-Token", s.csrf)
		}

		resp, err = s.client.Do(req)
		require.NoError(s.t, err)
		if resp.StatusCode != http.StatusTooManyRequests || attempt >= 4 {
			break
		}
		io.Copy(io.Discard, resp.Body)
		resp.Body.Close()
		time.Sleep(time.Duration(attempt+1) * 150 * time.Millisecond)
	}
	defer resp.Body.Close()

	data, err := io.ReadAll(resp.Body)
	require.NoError(s.t, err)

	// Natural pacing keeps the test well under the 50 req/s default limiter.
	time.Sleep(30 * time.Millisecond)
	return resp.StatusCode, data
}

// doJSON marshals body (if non-nil) to JSON, sends it, and decodes the response
// envelope. The bearer token and CSRF flag select the authentication style.
func (s *serverProc) doJSON(method, path string, body any, bearer string, csrf bool) (int, envelope) {
	s.t.Helper()
	var raw []byte
	if body != nil {
		var err error
		raw, err = json.Marshal(body)
		require.NoError(s.t, err)
	}
	status, respBody := s.request(method, path, raw, "application/json", bearer, csrf)

	var env envelope
	if len(respBody) > 0 {
		require.NoError(s.t, json.Unmarshal(respBody, &env), "%s %s: %s", method, path, respBody)
	}
	return status, env
}

// importFile uploads content as the "file" form part of a multipart request.
func (s *serverProc) importFile(path, filename string, content []byte) int {
	s.t.Helper()
	var buf bytes.Buffer
	w := multipart.NewWriter(&buf)
	part, err := w.CreateFormFile("file", filename)
	require.NoError(s.t, err)
	_, err = part.Write(content)
	require.NoError(s.t, err)
	require.NoError(s.t, w.Close())

	status, _ := s.request(http.MethodPost, path, buf.Bytes(), w.FormDataContentType(), "", true)
	return status
}

func decodeData(t *testing.T, env envelope, v any) {
	t.Helper()
	require.NotEmpty(t, env.Data, "expected a data field in the response envelope")
	require.NoError(t, json.Unmarshal(env.Data, v))
}

type patResponse struct {
	ID    string `json:"id"`
	Token string `json:"token"`
	Name  string `json:"name"`
	Scope string `json:"scope"`
}

type auditEvent struct {
	ActorType    string `json:"actor_type"`
	ActorName    string `json:"actor_name"`
	Action       string `json:"action"`
	ResourceType string `json:"resource_type"`
}

type auditList struct {
	Events []auditEvent `json:"events"`
	Total  int64        `json:"total"`
}

func auditHasAction(list auditList, action string) bool {
	return auditHas(list, func(e auditEvent) bool { return e.Action == action })
}

func auditHas(list auditList, match func(auditEvent) bool) bool {
	for _, e := range list.Events {
		if match(e) {
			return true
		}
	}
	return false
}

// assertAtRest inspects the SQLite file directly: password hashes use Argon2id,
// variable values are versioned ciphertext that never contains the plaintext,
// session/PAT tokens are stored only as 64-char SHA-256 hex hashes, and the
// instance directory / database file carry the expected permissions.
func assertAtRest(t *testing.T, dbPath, rawSession string, rawPATs []string, plaintexts ...string) {
	t.Helper()

	info, err := os.Stat(dbPath)
	require.NoError(t, err)
	require.Equal(t, os.FileMode(0o600), info.Mode().Perm(), "database file must be 0600")

	dirInfo, err := os.Stat(filepath.Dir(dbPath))
	require.NoError(t, err)
	require.Equal(t, os.FileMode(0o700), dirInfo.Mode().Perm(), "instance directory must be 0700")

	db, err := gorm.Open(sqlite.Open(dbPath), &gorm.Config{})
	require.NoError(t, err)
	sqlDB, err := db.DB()
	require.NoError(t, err)
	defer sqlDB.Close()

	var passwordHash string
	require.NoError(t, db.Raw("SELECT password_hash FROM users LIMIT 1").Scan(&passwordHash).Error)
	require.True(t, strings.HasPrefix(passwordHash, "$argon2id$"), "password hash must be Argon2id, got %q", passwordHash)

	type valueRow struct {
		Value string
	}
	var versionValues []valueRow
	require.NoError(t, db.Raw("SELECT value FROM variable_versions").Scan(&versionValues).Error)
	require.NotEmpty(t, versionValues)
	for _, row := range versionValues {
		require.True(t, strings.HasPrefix(row.Value, "v1:"), "variable value must be a v1 envelope, got %q", row.Value)
		for _, plain := range plaintexts {
			require.NotContains(t, row.Value, plain, "ciphertext must not contain plaintext %q", plain)
		}
	}

	type hashRow struct {
		TokenHash string
	}
	for _, table := range []string{"sessions", "personal_access_tokens"} {
		var hashes []hashRow
		require.NoError(t, db.Raw("SELECT token_hash FROM " + table).Scan(&hashes).Error)
		for _, row := range hashes {
			assert64Hex(t, row.TokenHash)
		}
	}

	// No raw session or PAT token may appear anywhere in the database file.
	fileBytes, err := os.ReadFile(dbPath)
	require.NoError(t, err)
	raws := append([]string{rawSession}, rawPATs...)
	for _, raw := range raws {
		if raw == "" {
			continue
		}
		require.False(t, bytes.Contains(fileBytes, []byte(raw)), "database file must not store raw token %q", raw)
	}
}

func assert64Hex(t *testing.T, s string) {
	t.Helper()
	require.Len(t, s, 64, "token hash must be 64 hex chars, got %q", s)
	for _, r := range s {
		require.True(t, (r >= '0' && r <= '9') || (r >= 'a' && r <= 'f'), "non-hex char %q in token hash %q", r, s)
	}
}
