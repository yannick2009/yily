package cli

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"
)

func Test_Client_GetFile(t *testing.T) {
	t.Parallel()

	t.Run("returns the body and the server filename", func(t *testing.T) {
		t.Parallel()

		srv, _ := newRecordingServer(t, http.StatusOK, "A=1\n", map[string]string{
			"Content-Disposition": `attachment; filename="export_default.env"`,
		})
		client := NewClient(srv.URL, "tok")

		content, filename, err := client.GetFile(context.Background(), "/api/v1/environments/e/export")
		require.NoError(t, err)
		require.Equal(t, "A=1\n", string(content))
		require.Equal(t, "export_default.env", filename)
	})

	t.Run("strips path components from the suggested filename", func(t *testing.T) {
		t.Parallel()

		srv, _ := newRecordingServer(t, http.StatusOK, "secret", map[string]string{
			"Content-Disposition": `attachment; filename="../../etc/passwd"`,
		})
		client := NewClient(srv.URL, "tok")

		_, filename, err := client.GetFile(context.Background(), "/x")
		require.NoError(t, err)
		require.Equal(t, "passwd", filename)
	})

	t.Run("tolerates a missing header", func(t *testing.T) {
		t.Parallel()

		srv, _ := newRecordingServer(t, http.StatusOK, "body", nil)
		client := NewClient(srv.URL, "tok")

		content, filename, err := client.GetFile(context.Background(), "/x")
		require.NoError(t, err)
		require.Equal(t, "body", string(content))
		require.Empty(t, filename)
	})

	t.Run("maps non-2xx to an APIError", func(t *testing.T) {
		t.Parallel()

		srv, _ := newRecordingServer(t, http.StatusNotFound, `{"status":404,"code":"ENVIRONMENT_NOT_FOUND","message":"missing"}`, nil)
		client := NewClient(srv.URL, "tok")

		_, _, err := client.GetFile(context.Background(), "/x")

		var apiErr *APIError
		require.True(t, errors.As(err, &apiErr))
		require.Equal(t, http.StatusNotFound, apiErr.StatusCode)
		require.Equal(t, "ENVIRONMENT_NOT_FOUND", apiErr.Code)
	})
}

// uploadCapture records the multipart request received by the fake server.
type uploadCapture struct {
	field    string
	filename string
	content  string
	err      error
}

func Test_Client_PostFile(t *testing.T) {
	t.Parallel()

	path := filepath.Join(t.TempDir(), "vars.json")
	require.NoError(t, os.WriteFile(path, []byte(`{"A":"1"}`), 0o600))

	uploads := make(chan uploadCapture, 1)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var capture uploadCapture
		if err := r.ParseMultipartForm(1 << 20); err != nil {
			capture.err = err
		} else {
			file, header, err := r.FormFile("file")
			if err != nil {
				capture.err = err
			} else {
				defer func() { _ = file.Close() }()
				content, err := io.ReadAll(file)
				capture.err = err
				capture.field = "file"
				capture.filename = header.Filename
				capture.content = string(content)
			}
		}
		uploads <- capture

		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"status":200,"message":"ok","data":{"value":"uploaded"}}`))
	}))
	t.Cleanup(srv.Close)

	client := NewClient(srv.URL, "tok")
	type payload struct {
		Value string `json:"value"`
	}

	resp, err := client.PostFile[payload](context.Background(), "/api/v1/environments/e/imports", path)
	require.NoError(t, err)
	require.Equal(t, "uploaded", resp.Data.Value)

	capture := <-uploads
	require.NoError(t, capture.err)
	require.Equal(t, "file", capture.field)
	require.Equal(t, "vars.json", capture.filename)
	require.Equal(t, `{"A":"1"}`, capture.content)
}

func Test_Client_PostFile_Errors(t *testing.T) {
	t.Parallel()

	t.Run("missing file", func(t *testing.T) {
		t.Parallel()

		client := NewClient("http://127.0.0.1:1", "tok")
		_, err := client.PostFile[any](context.Background(), "/x", filepath.Join(t.TempDir(), "absent.json"))
		require.ErrorContains(t, err, "open file")
	})

	t.Run("non-2xx response", func(t *testing.T) {
		t.Parallel()

		srv, _ := newRecordingServer(t, http.StatusBadRequest, `{"status":400,"code":"FILE_INVALID_JSON","message":"bad file"}`, nil)
		path := filepath.Join(t.TempDir(), "vars.json")
		require.NoError(t, os.WriteFile(path, []byte(`{}`), 0o600))

		client := NewClient(srv.URL, "tok")
		_, err := client.PostFile[any](context.Background(), "/x", path)

		var apiErr *APIError
		require.True(t, errors.As(err, &apiErr))
		require.Equal(t, "FILE_INVALID_JSON", apiErr.Code)
	})
}
