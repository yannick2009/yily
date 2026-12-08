package version

import (
	"runtime"
	"testing"

	"github.com/stretchr/testify/assert"
)

func Test_Get_Defaults(t *testing.T) {
	t.Parallel()

	info := Get()

	assert.Equal(t, Dev, info.Number)
	assert.Equal(t, Unknown, info.Commit)
	assert.Equal(t, Unknown, info.Date)
	assert.Equal(t, runtime.Version(), info.Go)
	assert.Equal(t, runtime.GOOS+"/"+runtime.GOARCH, info.Platform)
	assert.NotEmpty(t, info.Platform)
}

func Test_FormatDate(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name  string
		input string
		want  string
	}{
		{"empty returns unknown", "", Unknown},
		{"nix timestamp normalized to RFC3339 UTC", "20261208150405", "2026-12-08T15:04:05Z"},
		{"RFC3339 passthrough", "2026-12-08T15:04:05Z", "2026-12-08T15:04:05Z"},
		{"14-char non-date passthrough", "abcdefghijklmn", "abcdefghijklmn"},
		{"invalid nix calendar date passthrough", "20261345999999", "20261345999999"},
		{"garbage passthrough", "not-a-date", "not-a-date"},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			assert.Equal(t, tc.want, formatDate(tc.input))
		})
	}
}
