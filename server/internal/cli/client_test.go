package cli

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/require"
)

// recordedCall captures what the CLI client sent to the fake API.
type recordedCall struct {
	method        string
	path          string
	body          string
	contentType   string
	accept        string
	userAgent     string
	authorization string
}

// newRecordingServer returns a server that records every request on the
// returned channel and replies with status/body. The channel is buffered and
// produced before the response, so reading it after the call is race-free.
func newRecordingServer(t *testing.T, status int, body string, headers map[string]string) (*httptest.Server, <-chan recordedCall) {
	t.Helper()

	calls := make(chan recordedCall, 8)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw, _ := io.ReadAll(r.Body)
		calls <- recordedCall{
			method:        r.Method,
			path:          r.URL.Path,
			body:          string(raw),
			contentType:   r.Header.Get("Content-Type"),
			accept:        r.Header.Get("Accept"),
			userAgent:     r.Header.Get("User-Agent"),
			authorization: r.Header.Get("Authorization"),
		}
		for key, value := range headers {
			w.Header().Set(key, value)
		}
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(status)
		_, _ = w.Write([]byte(body))
	}))
	t.Cleanup(srv.Close)
	return srv, calls
}

func Test_Client_endpoint(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		baseURL string
		path    string
		want    string
	}{
		{"absolute path", "https://yily.example.com", "/api/v1/projects", "https://yily.example.com/api/v1/projects"},
		{"relative path", "https://yily.example.com", "api/v1/projects", "https://yily.example.com/api/v1/projects"},
		{"trailing base slash", "https://yily.example.com/", "/api/v1/projects", "https://yily.example.com/api/v1/projects"},
		{"repeated path slashes", "https://yily.example.com", "///api/v1", "https://yily.example.com/api/v1"},
		{"base with path", "https://yily.example.com/prefix", "/api", "https://yily.example.com/prefix/api"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			client := NewClient(tt.baseURL, "")
			require.Equal(t, tt.want, client.endpoint(tt.path))
		})
	}
}

func Test_Client_RequestHeaders(t *testing.T) {
	t.Parallel()

	srv, calls := newRecordingServer(t, http.StatusOK, `{"status":200,"message":"ok"}`, nil)
	client := NewClient(srv.URL+"/", "  yily_token  ")

	_, err := client.Get[any](context.Background(), "/api/v1/projects")
	require.NoError(t, err)

	call := <-calls
	require.Equal(t, http.MethodGet, call.method)
	require.Equal(t, "/api/v1/projects", call.path)
	require.Equal(t, "application/json", call.accept)
	require.Equal(t, "yily-cli", call.userAgent)
	require.Equal(t, "Bearer yily_token", call.authorization)
	require.Empty(t, call.contentType, "GET has no body and must not set Content-Type")

	_, err = client.Post[any](context.Background(), "api/v1/projects", map[string]string{"name": "Alpha"})
	require.NoError(t, err)

	call = <-calls
	require.Equal(t, http.MethodPost, call.method)
	require.Equal(t, "/api/v1/projects", call.path)
	require.Equal(t, "application/json", call.contentType)
	require.JSONEq(t, `{"name":"Alpha"}`, call.body)

	// Without a token, no Authorization header is sent.
	anonymous := NewClient(srv.URL, "")
	_, err = anonymous.Delete[any](context.Background(), "/api/v1/projects/x")
	require.NoError(t, err)

	call = <-calls
	require.Equal(t, http.MethodDelete, call.method)
	require.Empty(t, call.authorization)
}

func Test_Client_Methods(t *testing.T) {
	t.Parallel()

	srv, calls := newRecordingServer(t, http.StatusOK, `{"status":200,"message":"ok","data":{"value":"v"}}`, nil)
	client := NewClient(srv.URL, "tok")
	ctx := context.Background()
	type payload struct {
		Value string `json:"value"`
	}

	tests := []struct {
		name   string
		method string
		call   func() (*payload, error)
	}{
		{
			name:   "GET",
			method: http.MethodGet,
			call: func() (*payload, error) {
				resp, err := client.Get[payload](ctx, "/x")
				if err != nil {
					return nil, err
				}
				return &resp.Data, nil
			},
		},
		{
			name:   "POST",
			method: http.MethodPost,
			call: func() (*payload, error) {
				resp, err := client.Post[payload](ctx, "/x", map[string]string{"k": "v"})
				if err != nil {
					return nil, err
				}
				return &resp.Data, nil
			},
		},
		{
			name:   "PATCH",
			method: http.MethodPatch,
			call: func() (*payload, error) {
				resp, err := client.Patch[payload](ctx, "/x", map[string]string{"k": "v"})
				if err != nil {
					return nil, err
				}
				return &resp.Data, nil
			},
		},
		{
			name:   "PUT",
			method: http.MethodPut,
			call: func() (*payload, error) {
				resp, err := client.Put[payload](ctx, "/x", map[string]string{"k": "v"})
				if err != nil {
					return nil, err
				}
				return &resp.Data, nil
			},
		},
		{
			name:   "DELETE",
			method: http.MethodDelete,
			call: func() (*payload, error) {
				resp, err := client.Delete[payload](ctx, "/x")
				if err != nil {
					return nil, err
				}
				return &resp.Data, nil
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := tt.call()
			require.NoError(t, err)
			require.Equal(t, "v", got.Value)
			require.Equal(t, tt.method, (<-calls).method)
		})
	}
}

func Test_Client_SuccessBodyHandling(t *testing.T) {
	t.Parallel()

	t.Run("empty body yields a zero envelope", func(t *testing.T) {
		t.Parallel()

		srv, _ := newRecordingServer(t, http.StatusOK, "", nil)
		client := NewClient(srv.URL, "tok")

		resp, err := client.Get[any](context.Background(), "/x")
		require.NoError(t, err)
		require.NotNil(t, resp)
		require.Zero(t, resp.Status)
		require.Empty(t, resp.Message)
		require.Nil(t, resp.Data)
	})

	t.Run("malformed JSON is an error", func(t *testing.T) {
		t.Parallel()

		srv, _ := newRecordingServer(t, http.StatusOK, "not-json", nil)
		client := NewClient(srv.URL, "tok")

		_, err := client.Get[any](context.Background(), "/x")
		require.ErrorContains(t, err, "decode response body")
	})
}

func Test_Client_APIErrors(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name        string
		status      int
		body        string
		wantStatus  int
		wantCode    string
		wantMessage string
	}{
		{
			name:        "standard envelope",
			status:      http.StatusForbidden,
			body:        `{"status":403,"code":"TOKEN_WRITE_FORBIDDEN","message":"write scope required"}`,
			wantStatus:  http.StatusForbidden,
			wantCode:    "TOKEN_WRITE_FORBIDDEN",
			wantMessage: "write scope required",
		},
		{
			name:        "non-JSON body falls back to status text",
			status:      http.StatusTeapot,
			body:        "teapot",
			wantStatus:  http.StatusTeapot,
			wantMessage: "I'm a teapot",
		},
		{
			name:        "envelope without a message falls back to status text",
			status:      http.StatusInternalServerError,
			body:        `{"status":500}`,
			wantStatus:  http.StatusInternalServerError,
			wantMessage: "Internal Server Error",
		},
		{
			name:        "unknown status has a generic message",
			status:      599,
			body:        "boom",
			wantStatus:  599,
			wantMessage: "unexpected HTTP status",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			srv, _ := newRecordingServer(t, tt.status, tt.body, nil)
			client := NewClient(srv.URL, "tok")

			_, err := client.Get[any](context.Background(), "/x")
			require.Error(t, err)

			var apiErr *APIError
			require.True(t, errors.As(err, &apiErr))
			require.Equal(t, tt.wantStatus, apiErr.StatusCode)
			require.Equal(t, tt.wantCode, apiErr.Code)
			require.Equal(t, tt.wantMessage, apiErr.Message)
		})
	}
}

func Test_APIError_Error(t *testing.T) {
	t.Parallel()

	withCode := &APIError{StatusCode: 403, Code: "TOKEN_WRITE_FORBIDDEN", Message: "forbidden"}
	require.Equal(t, "forbidden (HTTP 403, code TOKEN_WRITE_FORBIDDEN)", withCode.Error())

	withoutCode := &APIError{StatusCode: 500, Message: "boom"}
	require.Equal(t, "boom (HTTP 500)", withoutCode.Error())
}

func Test_decodeResponse_Nil(t *testing.T) {
	t.Parallel()

	_, err := decodeResponse[any](nil)
	require.ErrorContains(t, err, "empty HTTP response")
}

func Test_Client_InvalidURL(t *testing.T) {
	t.Parallel()

	client := NewClient("http://[::1", "tok")
	_, err := client.Get[any](context.Background(), "/x")
	require.ErrorContains(t, err, "build request")
}
