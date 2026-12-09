//go:build unix

package cli

import (
	"os"
	"testing"
)

// This file provides skipIfRoot on Unix; permissions_other_test.go provides the
// same helper elsewhere. The //go:build constraints make the Go toolchain
// compile exactly one of the two: "unix" is satisfied automatically on Linux,
// macOS, the BSDs and the other Unix GOOS values, where os.Geteuid exists.

// skipIfRoot skips filesystem-permission assertions that root bypasses.
//
// The calling tests make a directory unwritable (mode 0500) and expect the
// operation to fail with EACCES. The kernel exempts processes whose effective
// UID is 0 from those checks, so as root the operation would succeed and the
// test would fail. CI and normal local runs are non-root, where the assertions
// do run.
func skipIfRoot(t *testing.T) {
	t.Helper()

	// Geteuid is the effective UID, the identity the kernel uses for
	// permission checks; 0 is root, which bypasses them.
	if os.Geteuid() == 0 {
		t.Skip("filesystem permissions are not enforced for root")
	}
}
