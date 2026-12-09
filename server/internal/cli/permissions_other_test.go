//go:build !unix

package cli

import "testing"

// This file provides skipIfRoot on non-Unix platforms, where the Unix half in
// permissions_unix_test.go is excluded. os.Geteuid does not exist here, and the
// permission semantics the tests assert are Unix-specific, so they skip.

// skipIfRoot skips permission tests on platforms without Unix file modes.
func skipIfRoot(t *testing.T) {
	t.Helper()

	t.Skip("filesystem permission semantics are Unix-specific")
}
