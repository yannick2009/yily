package cli

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

// isolateConfig points os.UserConfigDir at a temporary directory. These tests
// must not run in parallel: t.Setenv mutates process-wide state.
func isolateConfig(t *testing.T) string {
	t.Helper()

	dir := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", dir)
	return dir
}

func configFilePath(t *testing.T) string {
	t.Helper()

	path, err := configPath()
	require.NoError(t, err)
	return path
}

func Test_LoadConfigFile(t *testing.T) {
	isolateConfig(t)

	// A missing file is not a hard error: the CLI is simply not configured yet.
	cfg, err := LoadConfigFile()
	require.ErrorIs(t, err, ErrConfigNotFound)
	require.Nil(t, cfg)

	// Corrupt JSON is an error carrying the decode context.
	path := configFilePath(t)
	require.NoError(t, os.MkdirAll(filepath.Dir(path), 0o700))
	require.NoError(t, os.WriteFile(path, []byte(`{not-json`), 0o600))
	_, err = LoadConfigFile()
	require.ErrorContains(t, err, "decode config file")

	// A valid file round-trips through WriteConfigFile.
	expire := time.Date(2026, 2, 3, 4, 5, 6, 0, time.UTC)
	want := &Config{BaseURL: "https://yily.example.com", Token: "yily_secret", Scope: "write", ExpireAt: &expire}
	require.NoError(t, WriteConfigFile(want))

	got, err := LoadConfigFile()
	require.NoError(t, err)
	require.NotNil(t, got)
	require.Equal(t, want.BaseURL, got.BaseURL)
	require.Equal(t, want.Token, got.Token)
	require.Equal(t, want.Scope, got.Scope)
	require.NotNil(t, got.ExpireAt)
	require.True(t, got.ExpireAt.Equal(expire))
}

func Test_WriteConfigFile_Permissions(t *testing.T) {
	isolateConfig(t)

	require.Error(t, WriteConfigFile(nil), "a nil config must be rejected")

	require.NoError(t, WriteConfigFile(&Config{BaseURL: "https://yily.example.com", Token: "t"}))

	path := configFilePath(t)
	fileInfo, err := os.Stat(path)
	require.NoError(t, err)
	require.Equal(t, os.FileMode(0o600), fileInfo.Mode().Perm(), "the config file holds a PAT and must be owner-only")

	dirInfo, err := os.Stat(filepath.Dir(path))
	require.NoError(t, err)
	require.Equal(t, os.FileMode(0o700), dirInfo.Mode().Perm(), "the config directory must be owner-only")

	// Existing, looser permissions are tightened on rewrite.
	require.NoError(t, os.Chmod(filepath.Dir(path), 0o755))
	require.NoError(t, os.Chmod(path, 0o644))
	require.NoError(t, WriteConfigFile(&Config{BaseURL: "https://yily.example.com", Token: "t2"}))

	fileInfo, err = os.Stat(path)
	require.NoError(t, err)
	require.Equal(t, os.FileMode(0o600), fileInfo.Mode().Perm())
	dirInfo, err = os.Stat(filepath.Dir(path))
	require.NoError(t, err)
	require.Equal(t, os.FileMode(0o700), dirInfo.Mode().Perm())
}

func Test_CleanupConfigFile(t *testing.T) {
	isolateConfig(t)

	// Removing a missing file is a no-op.
	require.NoError(t, CleanupConfigFile())

	require.NoError(t, WriteConfigFile(&Config{BaseURL: "https://yily.example.com", Token: "t"}))
	require.NoError(t, CleanupConfigFile())

	_, err := os.Stat(configFilePath(t))
	require.ErrorIs(t, err, os.ErrNotExist)
}

func Test_NewClientFromConfig(t *testing.T) {
	isolateConfig(t)

	// No saved configuration at all.
	_, err := NewClientFromConfig()
	require.ErrorIs(t, err, ErrNotAuthenticated)

	// A saved configuration without a token is not authenticated.
	require.NoError(t, WriteConfigFile(&Config{BaseURL: "https://yily.example.com"}))
	_, err = NewClientFromConfig()
	require.ErrorIs(t, err, ErrNotAuthenticated)

	// A complete configuration yields a client pointing at the saved server.
	require.NoError(t, WriteConfigFile(&Config{BaseURL: "https://yily.example.com/", Token: "  yily_token  "}))
	client, err := NewClientFromConfig()
	require.NoError(t, err)
	require.Equal(t, "https://yily.example.com", client.BaseURL)
	require.Equal(t, "yily_token", client.token)
	require.NotNil(t, client.httpClient)
}

func Test_NewClientFromConfig_PropagatesDecodeErrors(t *testing.T) {
	isolateConfig(t)

	path := configFilePath(t)
	require.NoError(t, os.MkdirAll(filepath.Dir(path), 0o700))
	require.NoError(t, os.WriteFile(path, []byte(`{not-json`), 0o600))

	_, err := NewClientFromConfig()
	require.Error(t, err)
	require.False(t, errors.Is(err, ErrNotAuthenticated))
}
