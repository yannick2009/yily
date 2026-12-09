package cli

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"
)

func Test_ReplaceExecutable_ReplacesTarget(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	source := filepath.Join(dir, "new")
	target := filepath.Join(dir, "yily-cli")
	require.NoError(t, os.WriteFile(source, []byte("new binary"), 0o755))
	require.NoError(t, os.WriteFile(target, []byte("old binary"), 0o755))

	require.NoError(t, replaceExecutable(source, target))

	data, err := os.ReadFile(target)
	require.NoError(t, err)
	require.Equal(t, "new binary", string(data))

	_, err = os.Stat(source)
	require.ErrorIs(t, err, os.ErrNotExist)
}

func Test_ReplaceExecutable_RemovesSourceOnFailure(t *testing.T) {
	t.Parallel()

	source := filepath.Join(t.TempDir(), "new")
	require.NoError(t, os.WriteFile(source, []byte("new binary"), 0o755))
	target := filepath.Join(t.TempDir(), "missing", "yily-cli")

	err := replaceExecutable(source, target)
	require.ErrorContains(t, err, "replace")

	_, statErr := os.Stat(source)
	require.ErrorIs(t, statErr, os.ErrNotExist, "a failed replacement must not leave the new binary behind")
}

func Test_ReplaceExecutable_PermissionDenied(t *testing.T) {
	skipIfRoot(t)

	dir := t.TempDir()
	require.NoError(t, os.Chmod(dir, 0o500))
	t.Cleanup(func() {
		_ = os.Chmod(dir, 0o700)
	})

	source := filepath.Join(t.TempDir(), "new")
	require.NoError(t, os.WriteFile(source, []byte("new binary"), 0o755))
	target := filepath.Join(dir, "yily-cli")

	err := replaceExecutable(source, target)
	require.ErrorContains(t, err, "permission denied")
	require.ErrorContains(t, err, "reinstall")

	_, statErr := os.Stat(source)
	require.ErrorIs(t, statErr, os.ErrNotExist)
}

func Test_RemoveExecutable_RemovesFile(t *testing.T) {
	t.Parallel()

	path := filepath.Join(t.TempDir(), "yily-cli")
	require.NoError(t, os.WriteFile(path, []byte("binary"), 0o755))

	require.NoError(t, removeExecutable(path))

	_, err := os.Stat(path)
	require.ErrorIs(t, err, os.ErrNotExist)
}

func Test_RemoveExecutable_MissingFile(t *testing.T) {
	t.Parallel()

	err := removeExecutable(filepath.Join(t.TempDir(), "yily-cli"))
	require.ErrorContains(t, err, "remove")
}

func Test_RemoveExecutable_PermissionDenied(t *testing.T) {
	skipIfRoot(t)

	dir := t.TempDir()
	path := filepath.Join(dir, "yily-cli")
	require.NoError(t, os.WriteFile(path, []byte("binary"), 0o755))
	require.NoError(t, os.Chmod(dir, 0o500))
	t.Cleanup(func() {
		_ = os.Chmod(dir, 0o700)
	})

	err := removeExecutable(path)
	require.ErrorContains(t, err, "permission denied")
	require.ErrorContains(t, err, "sudo rm")
}
