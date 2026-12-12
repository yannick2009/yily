package cli

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/spf13/cobra"
	"github.com/stretchr/testify/require"
	"github.com/yannick2009/yily/internal/api"
	"github.com/yannick2009/yily/internal/domain/model"
	"github.com/yannick2009/yily/internal/domain/types"
	"github.com/yannick2009/yily/internal/httputil"
	"github.com/yannick2009/yily/internal/id"
)

// commandRequest is one request received by the fake API used by command-level
// smoke tests.
type commandRequest struct {
	method      string
	path        string
	query       url.Values
	contentType string
	body        []byte
}

// commandServer is a fake Yily API covering every endpoint the CLI commands
// touch. It records requests so tests can assert the wire contract.
type commandServer struct {
	*httptest.Server

	projectID     id.ID
	environmentID id.ID
	variableID    id.ID
	versionID     id.ID
	tagID         id.ID

	mu       sync.Mutex
	requests []commandRequest
}

// newCommandServer starts a fake API with freshly generated, valid resource
// identifiers and closes it when the test finishes.
func newCommandServer(t *testing.T) *commandServer {
	t.Helper()

	s := &commandServer{
		projectID:     id.New(id.PrefixProject),
		environmentID: id.New(id.PrefixEnvironment),
		variableID:    id.New(id.PrefixVariable),
		versionID:     id.New(id.PrefixVersion),
		tagID:         id.New(id.PrefixTag),
	}
	s.Server = httptest.NewServer(http.HandlerFunc(s.handle))
	t.Cleanup(s.Close)
	return s
}

// record stores a copy of the request (method, path, query, content type and
// body) and restores the body, so the routing handler can still read it.
func (s *commandServer) record(r *http.Request) {
	body, _ := io.ReadAll(r.Body)
	r.Body = io.NopCloser(bytes.NewReader(body))

	s.mu.Lock()
	defer s.mu.Unlock()
	s.requests = append(s.requests, commandRequest{
		method:      r.Method,
		path:        r.URL.Path,
		query:       r.URL.Query(),
		contentType: r.Header.Get("Content-Type"),
		body:        body,
	})
}

// requestsSnapshot returns a copy of the recorded requests. Callers can read
// the slice without holding the mutex or racing with the server goroutine.
func (s *commandServer) requestsSnapshot() []commandRequest {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]commandRequest, len(s.requests))
	copy(out, s.requests)
	return out
}

// lastRequest returns the most recent recorded request, failing the test when
// the CLI made no call at all.
func (s *commandServer) lastRequest(t *testing.T) commandRequest {
	t.Helper()
	requests := s.requestsSnapshot()
	require.NotEmpty(t, requests, "the CLI must call the API")
	return requests[len(requests)-1]
}

// requestCount returns how many requests the CLI has sent to the fake API so
// far, so tests can assert that a declined confirmation made no call.
func (s *commandServer) requestCount() int {
	return len(s.requestsSnapshot())
}

// handle routes the requests needed by the command smoke tests.
func (s *commandServer) handle(w http.ResponseWriter, r *http.Request) {
	s.record(r)

	path := r.URL.Path
	now := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	projectPath := "/api/v1/projects/" + s.projectID.String()
	environmentPath := "/api/v1/environments/" + s.environmentID.String()
	variablePath := "/api/v1/variables/" + s.variableID.String()

	project := model.Project{ID: s.projectID, Name: "Alpha", CreatedAt: now, UpdatedAt: now}
	environment := model.Environment{ID: s.environmentID, Name: "staging", ProjectID: s.projectID, Description: "Staging env", CreatedAt: now, UpdatedAt: now}
	variable := model.Variable{
		ID: s.variableID, Name: "API_KEY", EnvironmentID: s.environmentID, Active: true,
		CreatedAt: now, UpdatedAt: now,
		Tags: []model.Tag{{ID: s.tagID, Name: "backend", CreatedAt: now, UpdatedAt: now}},
	}
	version := model.VariableVersion{ID: s.versionID, VariableID: s.variableID, Version: 2, Active: true, CreatedAt: now, UpdatedAt: now}
	tag := model.Tag{ID: s.tagID, Name: "backend", ProjectID: s.projectID, CreatedAt: now, UpdatedAt: now}

	switch {
	// Auth
	case r.Method == http.MethodGet && path == "/api/v1/tokens/me":
		writeEnvelope(w, http.StatusOK, model.PersonalAccessToken{
			ID: id.New(id.PrefixPAT), UserID: id.New(id.PrefixUser), Name: "ci", Scope: types.PATScopeWrite, CreatedAt: now,
		})

	// Dashboard
	case r.Method == http.MethodGet && path == "/api/v1/dashboard":
		writeEnvelope(w, http.StatusOK, api.DashboardRecapResponse{Stats: api.DashboardStats{
			Projects: 1, Environments: 2, Variables: 3, Tokens: 4,
		}})

	// Projects
	case r.Method == http.MethodGet && path == "/api/v1/projects":
		writeEnvelope(w, http.StatusOK, []api.ProjectSummaryResponse{{
			ID: s.projectID, Name: "Alpha", EnvironmentCount: 1, TagCount: 1, CreatedAt: now, UpdatedAt: now,
		}})
	case r.Method == http.MethodPost && path == "/api/v1/projects":
		writeEnvelope(w, http.StatusCreated, project)
	case path == projectPath:
		switch r.Method {
		case http.MethodGet:
			writeEnvelope(w, http.StatusOK, project)
		case http.MethodPatch, http.MethodDelete:
			writeEnvelope(w, http.StatusOK, nil)
		default:
			http.NotFound(w, r)
		}

	// Environments
	case path == projectPath+"/environments":
		switch r.Method {
		case http.MethodGet:
			writeEnvelope(w, http.StatusOK, []api.EnvironmentSummaryResponse{{
				ID: s.environmentID, Name: "staging", Description: "Staging env", ProjectID: s.projectID,
				VariableCount: 1, CreatedAt: now, UpdatedAt: now,
			}})
		case http.MethodPost:
			writeEnvelope(w, http.StatusCreated, environment)
		default:
			http.NotFound(w, r)
		}
	case path == environmentPath:
		switch r.Method {
		case http.MethodGet:
			writeEnvelope(w, http.StatusOK, environment)
		case http.MethodDelete:
			writeEnvelope(w, http.StatusOK, nil)
		default:
			http.NotFound(w, r)
		}
	case path == environmentPath+"/clone":
		writeEnvelope(w, http.StatusCreated, nil)
	case path == environmentPath+"/name" || path == environmentPath+"/description":
		writeEnvelope(w, http.StatusOK, nil)
	case path == environmentPath+"/export" && r.Method == http.MethodGet:
		writeExport(w, r.URL.Query().Get("format"))
	case path == environmentPath+"/imports" && r.Method == http.MethodPost:
		if err := r.ParseMultipartForm(1 << 20); err == nil {
			if file, _, err := r.FormFile("file"); err == nil {
				_, _ = io.Copy(io.Discard, file)
				_ = file.Close()
			}
		}
		writeEnvelope(w, http.StatusOK, nil)

	// Variables
	case path == "/api/v1/environments/"+s.environmentID.String()+"/variables":
		switch r.Method {
		case http.MethodGet:
			writeEnvelope(w, http.StatusOK, []model.Variable{variable})
		case http.MethodPost:
			writeEnvelope(w, http.StatusCreated, variable)
		default:
			http.NotFound(w, r)
		}
	case path == variablePath:
		switch r.Method {
		case http.MethodGet:
			writeEnvelope(w, http.StatusOK, variable)
		case http.MethodPatch, http.MethodDelete:
			writeEnvelope(w, http.StatusOK, nil)
		default:
			http.NotFound(w, r)
		}
	case path == variablePath+"/value":
		switch r.Method {
		case http.MethodGet:
			writeEnvelope(w, http.StatusOK, api.VariableValueResponse{Value: "secret"})
		case http.MethodDelete:
			writeEnvelope(w, http.StatusOK, nil)
		default:
			http.NotFound(w, r)
		}
	case path == variablePath+"/tags" && r.Method == http.MethodPut:
		writeEnvelope(w, http.StatusOK, nil)
	case path == variablePath+"/versions":
		switch r.Method {
		case http.MethodGet:
			writeEnvelope(w, http.StatusOK, []model.VariableVersion{version})
		case http.MethodPost:
			writeEnvelope(w, http.StatusCreated, version)
		default:
			http.NotFound(w, r)
		}
	case path == variablePath+"/versions/current":
		writeEnvelope(w, http.StatusOK, version)
	case path == variablePath+"/versions/"+s.versionID.String() && r.Method == http.MethodPatch:
		writeEnvelope(w, http.StatusOK, nil)

	// Tags
	case path == projectPath+"/tags":
		switch r.Method {
		case http.MethodGet:
			writeEnvelope(w, http.StatusOK, []model.Tag{tag})
		case http.MethodPost:
			writeEnvelope(w, http.StatusCreated, api.CreateTagResponse{
				Created: []model.Tag{
					{ID: s.tagID, Name: "backend", CreatedAt: now, UpdatedAt: now},
					{ID: id.New(id.PrefixTag), Name: "api", CreatedAt: now, UpdatedAt: now},
				},
				Skipped: []string{},
			})
		default:
			http.NotFound(w, r)
		}
	case path == projectPath+"/tags/"+s.tagID.String() && r.Method == http.MethodDelete:
		writeEnvelope(w, http.StatusOK, nil)

	default:
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusNotFound)
		_, _ = w.Write([]byte(`{"status":404,"code":"NOT_FOUND","message":"unexpected path ` + path + `"}`))
	}
}

// writeEnvelope replies with the standard Yily response envelope.
func writeEnvelope(w http.ResponseWriter, status int, data any) {
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(httputil.HTTPResponse[any]{Status: status, Message: "ok", Data: data})
}

// writeExport replies with the raw file export used by the export command.
func writeExport(w http.ResponseWriter, format string) {
	var content, filename, contentType string
	switch format {
	case "json":
		content, filename, contentType = `{"A":"1"}`, "export_default.json", "application/json"
	case "yaml":
		content, filename, contentType = "A: 1\n", "export_default.yaml", "application/x-yaml"
	default:
		content, filename, contentType = "A=1\n", "export_default.env", "text/plain"
	}
	w.Header().Set("Content-Disposition", `attachment; filename="`+filename+`"`)
	w.Header().Set("Content-Type", contentType)
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write([]byte(content))
}

// setupCommandConfig isolates the user config directory and saves a client
// configuration pointing at baseURL. It must not be combined with t.Parallel.
func setupCommandConfig(t *testing.T, baseURL string) {
	t.Helper()
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	require.NoError(t, WriteConfigFile(&Config{BaseURL: baseURL, Token: "yily_test"}))
}

// resetCommandGlobals restores the flag backing variables shared by command
// tests. Cobra keeps flag values between executions, so each test resets them.
func resetCommandGlobals() {
	deleteProjectYes = false
	environmentDescription = ""
	environmentCopyTags = false
	environmentDeleteYes = false
	environmentExportFormat = "env"
	environmentExportOutput = ""
	variableSearch = ""
	variableTagFilter = ""
	variableSort = "name"
	variableOrder = "asc"
	variableCreateValue = ""
	variableVersionValue = ""
	variableClearYes = false
	variableDeleteYes = false
	tagDeleteYes = false

	if flag := environmentsExportCmd.Flags().Lookup("format"); flag != nil {
		flag.Changed = false
	}
}

// runCLI executes a command with isolated stdio and returns its combined output.
func runCLI(t *testing.T, cmd *cobra.Command, stdin string, args ...string) (string, error) {
	t.Helper()

	var out bytes.Buffer
	cmd.SetOut(&out)
	cmd.SetErr(&out)
	cmd.SetIn(strings.NewReader(stdin))
	cmd.SetArgs(args)

	err := cmd.Execute()
	return out.String(), err
}

func Test_confirm(t *testing.T) {
	tests := []struct {
		name       string
		yes        bool
		input      string
		want       bool
		wantPrompt bool
	}{
		{"yes flag bypasses the prompt", true, "", true, false},
		{"lowercase y", false, "y\n", true, true},
		{"yes word", false, "YES\n", true, true},
		{"surrounding spaces", false, "  y  \n", true, true},
		{"no", false, "n\n", false, true},
		{"empty line", false, "\n", false, true},
		{"EOF is a no", false, "", false, true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cmd := &cobra.Command{}
			var out bytes.Buffer
			cmd.SetOut(&out)
			cmd.SetIn(strings.NewReader(tt.input))

			got, err := confirm(cmd, "Delete project?", tt.yes)
			require.NoError(t, err)
			require.Equal(t, tt.want, got)
			require.Equal(t, tt.wantPrompt, strings.Contains(out.String(), "[y/N]: "))
		})
	}
}

func Test_Commands_Auth(t *testing.T) {
	srv := newCommandServer(t)
	setupCommandConfig(t, srv.URL)

	out, err := runCLI(t, WhoamiCmd, "")
	require.NoError(t, err)
	require.Contains(t, out, `Authenticated as "ci" (scope: write)`)
	require.Contains(t, out, "Expires: never")
	require.Equal(t, "/api/v1/tokens/me", srv.lastRequest(t).path)

	// Logout deletes the saved configuration.
	out, err = runCLI(t, LogoutCmd, "")
	require.NoError(t, err)
	require.Contains(t, out, "Logged out successfully.")

	cfg, err := LoadConfigFile()
	require.ErrorIs(t, err, ErrConfigNotFound)
	require.Nil(t, cfg)

	// Login validates the token and saves it for subsequent commands.
	out, err = runCLI(t, LoginCmd, "", "--url", srv.URL, "--token", "yily_login")
	require.NoError(t, err)
	require.Contains(t, out, "Authenticated successfully.")

	cfg, err = LoadConfigFile()
	require.NoError(t, err)
	require.NotNil(t, cfg)
	require.Equal(t, srv.URL, cfg.BaseURL)
	require.Equal(t, "yily_login", cfg.Token)
	require.Equal(t, "write", cfg.Scope)

	// whoami now uses the newly saved token.
	out, err = runCLI(t, WhoamiCmd, "")
	require.NoError(t, err)
	require.Contains(t, out, `Authenticated as "ci"`)
}

func Test_Command_Recap(t *testing.T) {
	srv := newCommandServer(t)
	setupCommandConfig(t, srv.URL)

	out, err := runCLI(t, RecapCmd, "")
	require.NoError(t, err)
	for _, want := range []string{"Projects", "Environments", "Variables", "Tokens"} {
		require.Contains(t, out, want)
	}
	require.Equal(t, "/api/v1/dashboard", srv.lastRequest(t).path)
}
