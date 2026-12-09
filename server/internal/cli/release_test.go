package cli

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

func Test_ValidateVersion(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		version string
		wantErr bool
	}{
		{"empty", "", true},
		{"leading v", "v1.0.0", true},
		{"leading letter", "release-1", true},
		{"space", "1.0.0 beta", true},
		{"slash", "1.0.0/../../evil", true},
		{"underscore", "1.0.0_rc1", true},
		{"stable", "1.0.0", false},
		{"prerelease", "1.0.0-beta.1", false},
		{"uppercase prerelease", "2.1.0-RC.2", false},
		{"long patch", "0.10.123", false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			err := validateVersion(tt.version)
			if tt.wantErr {
				require.Error(t, err)
				return
			}
			require.NoError(t, err)
		})
	}
}

func Test_FindChecksum(t *testing.T) {
	t.Parallel()

	const asset = "yily-cli_1.2.3_linux_amd64.tar.gz"
	const hashA = "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
	const hashB = "bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb"

	tests := []struct {
		name    string
		data    string
		want    string
		wantErr bool
	}{
		{
			name: "two spaces",
			data: hashA + "  " + asset + "\n",
			want: hashA,
		},
		{
			name: "binary mode marker",
			data: hashA + " *" + asset + "\n",
			want: hashA,
		},
		{
			name: "dot slash prefix",
			data: hashA + "  ./" + asset + "\n",
			want: hashA,
		},
		{
			name: "CRLF line ending",
			data: hashA + "  " + asset + "\r\n",
			want: hashA,
		},
		{
			name: "multiple lines",
			data: hashA + "  other.tar.gz\n" + hashB + "  " + asset + "\n",
			want: hashB,
		},
		{
			name: "malformed lines skipped",
			data: "garbage\n" + hashA + "  extra fields\n" + hashB + "  " + asset + "\n",
			want: hashB,
		},
		{
			name:    "missing entry",
			data:    hashA + "  other.tar.gz\n",
			wantErr: true,
		},
		{
			name:    "empty file",
			data:    "",
			wantErr: true,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			got, err := findChecksum([]byte(tt.data), asset)
			if tt.wantErr {
				require.ErrorContains(t, err, "not found")
				return
			}
			require.NoError(t, err)
			require.Equal(t, tt.want, got)
		})
	}
}

func Test_AssetLabel(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		goos    string
		goarch  string
		want    string
		wantErr bool
	}{
		{name: "linux amd64", goos: "linux", goarch: "amd64", want: "linux_amd64"},
		{name: "linux arm64", goos: "linux", goarch: "arm64", want: "linux_arm64"},
		{name: "linux arm", goos: "linux", goarch: "arm", want: "linux_armv7"},
		{name: "darwin amd64", goos: "darwin", goarch: "amd64", want: "darwin_amd64"},
		{name: "darwin arm64", goos: "darwin", goarch: "arm64", want: "darwin_arm64"},
		{name: "windows amd64", goos: "windows", goarch: "amd64", wantErr: true},
		{name: "windows 386", goos: "windows", goarch: "386", wantErr: true},
		{name: "linux 386", goos: "linux", goarch: "386", wantErr: true},
		{name: "darwin arm", goos: "darwin", goarch: "arm", wantErr: true},
		{name: "freebsd amd64", goos: "freebsd", goarch: "amd64", wantErr: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			got, err := assetLabel(tt.goos, tt.goarch)
			if tt.wantErr {
				require.ErrorContains(t, err, "unsupported platform")
				require.Empty(t, got)
				return
			}
			require.NoError(t, err)
			require.Equal(t, tt.want, got)
		})
	}
}

func Test_ExtractBinary_ExtractsOnlyTheBinary(t *testing.T) {
	t.Parallel()

	root := t.TempDir()
	destDir := filepath.Join(root, "bin")
	require.NoError(t, os.Mkdir(destDir, 0o755))
	archive := filepath.Join(root, "release.tar.gz")
	writeArchive(t, archive,
		archiveEntry{name: "yily-cli_1.2.3_linux_amd64/", typeflag: tar.TypeDir},
		archiveEntry{name: "yily-cli_1.2.3_linux_amd64/README.md", body: "readme"},
		archiveEntry{name: "yily-cli_1.2.3_linux_amd64/checksums.txt", body: "checksums"},
		archiveEntry{name: "yily-cli_1.2.3_linux_amd64/yily-cli", body: "binary"},
	)

	path, err := extractBinary(archive, destDir)
	require.NoError(t, err)
	require.Equal(t, destDir, filepath.Dir(path))

	data, err := os.ReadFile(path)
	require.NoError(t, err)
	require.Equal(t, "binary", string(data))

	info, err := os.Stat(path)
	require.NoError(t, err)
	require.Equal(t, os.FileMode(0o755), info.Mode().Perm())

	entries, err := os.ReadDir(destDir)
	require.NoError(t, err)
	require.Len(t, entries, 1, "directories and unrelated files must not be extracted")
}

func Test_ExtractBinary_PathTraversalStaysInDestination(t *testing.T) {
	t.Parallel()

	// destDir is nested two levels under outer so the literal escape target of
	// "../../yily-cli" is a path we own and can assert on.
	outer := t.TempDir()
	root := filepath.Join(outer, "a", "b")
	destDir := filepath.Join(root, "bin")
	require.NoError(t, os.MkdirAll(destDir, 0o755))
	archive := filepath.Join(root, "evil.tar.gz")
	writeArchive(t, archive, archiveEntry{name: "../../yily-cli", body: "evil binary"})

	path, err := extractBinary(archive, destDir)
	require.NoError(t, err)
	require.Equal(t, destDir, filepath.Dir(path), "the archive entry name must never choose the extraction directory")

	data, err := os.ReadFile(path)
	require.NoError(t, err)
	require.Equal(t, "evil binary", string(data))

	escaped := filepath.Join(outer, "a", "yily-cli")
	_, err = os.Stat(escaped)
	require.ErrorIs(t, err, os.ErrNotExist, "the archive must not write outside the destination directory")
}

func Test_ExtractBinary_MissingBinary(t *testing.T) {
	t.Parallel()

	root := t.TempDir()
	archive := filepath.Join(root, "release.tar.gz")
	writeArchive(t, archive,
		archiveEntry{name: "yily-cli_1.2.3_linux_amd64/", typeflag: tar.TypeDir},
		archiveEntry{name: "yily-cli_1.2.3_linux_amd64/yily-cli.sha256", body: "checksum"},
	)

	_, err := extractBinary(archive, root)
	require.ErrorContains(t, err, "yily-cli not found in archive")
}

func Test_ExtractBinary_CorruptGzip(t *testing.T) {
	t.Parallel()

	root := t.TempDir()
	archive := filepath.Join(root, "release.tar.gz")
	require.NoError(t, os.WriteFile(archive, []byte("this is not a gzip stream"), 0o644))

	_, err := extractBinary(archive, root)
	require.ErrorContains(t, err, "read archive")
}

func Test_ExtractBinary_MissingArchive(t *testing.T) {
	t.Parallel()

	_, err := extractBinary(filepath.Join(t.TempDir(), "missing.tar.gz"), t.TempDir())
	require.ErrorContains(t, err, "open archive")
}

func Test_WriteExecutable_CreatesExecutableFile(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	path, err := writeExecutable(strings.NewReader("binary content"), dir)
	require.NoError(t, err)
	require.Equal(t, dir, filepath.Dir(path))

	data, err := os.ReadFile(path)
	require.NoError(t, err)
	require.Equal(t, "binary content", string(data))

	info, err := os.Stat(path)
	require.NoError(t, err)
	require.Equal(t, os.FileMode(0o755), info.Mode().Perm())
}

func Test_WriteExecutable_RemovesPartialFileOnFailure(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	_, err := writeExecutable(errorReader{}, dir)
	require.ErrorContains(t, err, "write binary")

	entries, err := os.ReadDir(dir)
	require.NoError(t, err)
	require.Empty(t, entries, "a failed write must not leave a partial binary behind")
}

func Test_WriteExecutable_PermissionDenied(t *testing.T) {
	skipIfRoot(t)

	dir := t.TempDir()
	require.NoError(t, os.Chmod(dir, 0o500))
	t.Cleanup(func() {
		_ = os.Chmod(dir, 0o700)
	})

	_, err := writeExecutable(strings.NewReader("binary content"), dir)
	require.ErrorContains(t, err, "permission denied")
	require.ErrorContains(t, err, "reinstall")
}

func Test_ResolveRelease_ExplicitVersion(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		version string
		wantTag string
		wantErr string
	}{
		{name: "plain", version: "1.2.3", wantTag: "v1.2.3"},
		{name: "prefixed", version: "v1.2.3", wantTag: "v1.2.3"},
		{name: "surrounding spaces", version: "  v1.2.3  ", wantTag: "v1.2.3"},
		{name: "prerelease", version: "2.0.0-rc.1", wantTag: "v2.0.0-rc.1"},
		{name: "leading letter", version: "main", wantErr: "invalid version"},
		{name: "empty after prefix", version: "v", wantErr: "version cannot be empty"},
		{name: "slash", version: "1.2.3/../evil", wantErr: "invalid version"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			rel, err := resolveRelease(context.Background(), tt.version, false)
			if tt.wantErr != "" {
				require.ErrorContains(t, err, tt.wantErr)
				return
			}
			require.NoError(t, err)
			require.Equal(t, tt.wantTag, rel.Tag)
			require.Equal(t, strings.TrimPrefix(tt.wantTag, "v"), rel.Version())
		})
	}
}

func Test_ResolveRelease_LatestStable(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/repos/"+repository+"/releases/latest" {
			http.NotFound(w, r)
			return
		}
		writeJSON(w, `{"tag_name":"v1.2.3"}`)
	}))
	t.Cleanup(server.Close)
	useTestServer(t, server)

	rel, err := resolveRelease(context.Background(), "", false)
	require.NoError(t, err)
	require.Equal(t, "v1.2.3", rel.Tag)
	require.Equal(t, "1.2.3", rel.Version())
}

func Test_ResolveRelease_PrereleaseList(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/repos/"+repository+"/releases" || r.URL.Query().Get("per_page") != "1" {
			http.NotFound(w, r)
			return
		}
		writeJSON(w, `[{"tag_name":"v2.0.0-rc.1"},{"tag_name":"v1.9.0"}]`)
	}))
	t.Cleanup(server.Close)
	useTestServer(t, server)

	rel, err := resolveRelease(context.Background(), "", true)
	require.NoError(t, err)
	require.Equal(t, "v2.0.0-rc.1", rel.Tag)
	require.Equal(t, "2.0.0-rc.1", rel.Version())
}

func Test_ResolveRelease_Errors(t *testing.T) {
	tests := []struct {
		name       string
		preRelease bool
		status     int
		body       string
		wantErr    string
	}{
		{name: "stable 404", status: http.StatusNotFound, wantErr: "no stable release found"},
		{name: "prerelease 404", preRelease: true, status: http.StatusNotFound, wantErr: "no release found"},
		{name: "forbidden rate limit", status: http.StatusForbidden, wantErr: "rate limit"},
		{name: "too many requests rate limit", preRelease: true, status: http.StatusTooManyRequests, wantErr: "rate limit"},
		{name: "invalid tag", status: http.StatusOK, body: `{"tag_name":"release-1"}`, wantErr: "invalid release tag"},
		{name: "empty tag", status: http.StatusOK, body: `{"tag_name":""}`, wantErr: "invalid release tag"},
		{name: "malformed release", status: http.StatusOK, body: `{`, wantErr: "decode release"},
		{name: "malformed release list", preRelease: true, status: http.StatusOK, body: `{`, wantErr: "decode releases"},
		{name: "empty release list", preRelease: true, status: http.StatusOK, body: `[]`, wantErr: "no release found"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				w.WriteHeader(tt.status)
				_, _ = io.WriteString(w, tt.body)
			}))
			t.Cleanup(server.Close)
			useTestServer(t, server)

			_, err := resolveRelease(context.Background(), "", tt.preRelease)
			require.ErrorContains(t, err, tt.wantErr)
		})
	}
}

func Test_InstallRelease_ReplacesExecutable(t *testing.T) {
	label, err := assetLabel(runtime.GOOS, runtime.GOARCH)
	if err != nil {
		t.Skipf("current platform %s/%s is not supported by the updater", runtime.GOOS, runtime.GOARCH)
	}

	const version = "1.2.3"
	asset := fmt.Sprintf("%s_%s_%s.tar.gz", binaryName, version, label)
	archive := buildReleaseArchive(t, fmt.Sprintf("%s_%s_%s/%s", binaryName, version, label, binaryName), "new binary")
	checksums := fmt.Sprintf("%x  %s\n", sha256.Sum256(archive), asset)
	server := releaseDownloadServer(t, asset, archive, checksums)
	useTestServer(t, server)

	dir := t.TempDir()
	exePath := filepath.Join(dir, "yily-cli")
	require.NoError(t, os.WriteFile(exePath, []byte("old binary"), 0o755))

	require.NoError(t, installRelease(context.Background(), exePath, release{Tag: "v" + version}))

	data, err := os.ReadFile(exePath)
	require.NoError(t, err)
	require.Equal(t, "new binary", string(data))

	info, err := os.Stat(exePath)
	require.NoError(t, err)
	require.Equal(t, os.FileMode(0o755), info.Mode().Perm())

	entries, err := os.ReadDir(dir)
	require.NoError(t, err)
	require.Len(t, entries, 1, "temporary download files must be cleaned up")
}

func Test_InstallRelease_ChecksumMismatch(t *testing.T) {
	label, err := assetLabel(runtime.GOOS, runtime.GOARCH)
	if err != nil {
		t.Skipf("current platform %s/%s is not supported by the updater", runtime.GOOS, runtime.GOARCH)
	}

	const version = "1.2.3"
	asset := fmt.Sprintf("%s_%s_%s.tar.gz", binaryName, version, label)
	archive := buildReleaseArchive(t, fmt.Sprintf("%s_%s_%s/%s", binaryName, version, label, binaryName), "new binary")
	checksums := fmt.Sprintf("%x  %s\n", sha256.Sum256([]byte("tampered")), asset)
	server := releaseDownloadServer(t, asset, archive, checksums)
	useTestServer(t, server)

	dir := t.TempDir()
	exePath := filepath.Join(dir, "yily-cli")
	require.NoError(t, os.WriteFile(exePath, []byte("old binary"), 0o755))

	err = installRelease(context.Background(), exePath, release{Tag: "v" + version})
	require.ErrorContains(t, err, "checksum mismatch")

	data, err := os.ReadFile(exePath)
	require.NoError(t, err)
	require.Equal(t, "old binary", string(data), "a checksum failure must leave the installed binary untouched")
}

func Test_InstallRelease_MissingChecksumEntry(t *testing.T) {
	label, err := assetLabel(runtime.GOOS, runtime.GOARCH)
	if err != nil {
		t.Skipf("current platform %s/%s is not supported by the updater", runtime.GOOS, runtime.GOARCH)
	}

	const version = "1.2.3"
	asset := fmt.Sprintf("%s_%s_%s.tar.gz", binaryName, version, label)
	archive := buildReleaseArchive(t, fmt.Sprintf("%s_%s_%s/%s", binaryName, version, label, binaryName), "new binary")
	checksums := fmt.Sprintf("%x  other.tar.gz\n", sha256.Sum256(archive))
	server := releaseDownloadServer(t, asset, archive, checksums)
	useTestServer(t, server)

	err = installRelease(context.Background(), filepath.Join(t.TempDir(), "yily-cli"), release{Tag: "v" + version})
	require.ErrorContains(t, err, "not found")
}

func Test_InstallRelease_DownloadFailures(t *testing.T) {
	label, err := assetLabel(runtime.GOOS, runtime.GOARCH)
	if err != nil {
		t.Skipf("current platform %s/%s is not supported by the updater", runtime.GOOS, runtime.GOARCH)
	}

	const version = "1.2.3"
	asset := fmt.Sprintf("%s_%s_%s.tar.gz", binaryName, version, label)
	archive := buildReleaseArchive(t, fmt.Sprintf("%s_%s_%s/%s", binaryName, version, label, binaryName), "new binary")
	checksums := fmt.Sprintf("%x  %s\n", sha256.Sum256(archive), asset)

	tests := []struct {
		name     string
		failPath string
		wantErr  string
	}{
		{name: "archive unavailable", failPath: "/" + asset, wantErr: "download " + asset},
		{name: "checksums unavailable", failPath: "/checksums.txt", wantErr: "download checksums"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				switch {
				case strings.HasSuffix(r.URL.Path, tt.failPath):
					http.Error(w, "unavailable", http.StatusInternalServerError)
				case strings.HasSuffix(r.URL.Path, "/"+asset):
					_, _ = w.Write(archive)
				case strings.HasSuffix(r.URL.Path, "/checksums.txt"):
					_, _ = io.WriteString(w, checksums)
				default:
					http.NotFound(w, r)
				}
			}))
			t.Cleanup(server.Close)
			useTestServer(t, server)

			err := installRelease(context.Background(), filepath.Join(t.TempDir(), "yily-cli"), release{Tag: "v" + version})
			require.ErrorContains(t, err, tt.wantErr)
			require.ErrorContains(t, err, "HTTP 500")
		})
	}
}

// useTestServer points the package-level release endpoints at an httptest
// server and restores the GitHub defaults when the test ends.
func useTestServer(t *testing.T, server *httptest.Server) {
	t.Helper()

	previousAPI, previousDownload, previousClient := apiBase, downloadBase, httpClient
	apiBase = server.URL
	downloadBase = server.URL
	httpClient = server.Client()
	t.Cleanup(func() {
		apiBase = previousAPI
		downloadBase = previousDownload
		httpClient = previousClient
	})
}

// releaseDownloadServer serves one release archive and its checksums file.
func releaseDownloadServer(t *testing.T, asset string, archive []byte, checksums string) *httptest.Server {
	t.Helper()

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case strings.HasSuffix(r.URL.Path, "/"+asset):
			_, _ = w.Write(archive)
		case strings.HasSuffix(r.URL.Path, "/checksums.txt"):
			_, _ = io.WriteString(w, checksums)
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(server.Close)
	return server
}

// buildReleaseArchive returns a tar.gz archive holding one executable entry.
func buildReleaseArchive(t *testing.T, name, content string) []byte {
	t.Helper()

	var buffer bytes.Buffer
	gz := gzip.NewWriter(&buffer)
	writer := tar.NewWriter(gz)
	require.NoError(t, writer.WriteHeader(&tar.Header{
		Name:     name,
		Mode:     0o755,
		Size:     int64(len(content)),
		Typeflag: tar.TypeReg,
	}))
	_, err := io.WriteString(writer, content)
	require.NoError(t, err)
	require.NoError(t, writer.Close())
	require.NoError(t, gz.Close())
	return buffer.Bytes()
}

type archiveEntry struct {
	name     string
	body     string
	typeflag byte
}

// writeArchive writes a tar.gz file containing entries, in order.
func writeArchive(t *testing.T, path string, entries ...archiveEntry) {
	t.Helper()

	file, err := os.Create(path)
	require.NoError(t, err)

	gz := gzip.NewWriter(file)
	writer := tar.NewWriter(gz)
	for _, entry := range entries {
		typeflag := entry.typeflag
		if typeflag == 0 {
			typeflag = tar.TypeReg
		}
		mode := int64(0o644)
		if typeflag == tar.TypeDir {
			mode = 0o755
		}
		require.NoError(t, writer.WriteHeader(&tar.Header{
			Name:     entry.name,
			Mode:     mode,
			Size:     int64(len(entry.body)),
			Typeflag: typeflag,
		}))
		if typeflag == tar.TypeReg {
			_, err := io.WriteString(writer, entry.body)
			require.NoError(t, err)
		}
	}
	require.NoError(t, writer.Close())
	require.NoError(t, gz.Close())
	require.NoError(t, file.Close())
}

type errorReader struct{}

// Read always fails, simulating a broken download stream.
func (errorReader) Read([]byte) (int, error) {
	return 0, errors.New("stream failed")
}

// writeJSON writes a JSON response body.
func writeJSON(w http.ResponseWriter, body string) {
	w.Header().Set("Content-Type", "application/json")
	_, _ = io.WriteString(w, body)
}
