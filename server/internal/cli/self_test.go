package cli

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func Test_CompareVersions(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		current string
		latest  string
		want    int
	}{
		{name: "equal", current: "1.0.0", latest: "1.0.0", want: 0},
		{name: "equal with v prefixes", current: "v1.0.0", latest: "v1.0.0", want: 0},
		{name: "one v prefix", current: "v1.0.0", latest: "1.0.0", want: 0},
		{name: "latest newer patch", current: "1.0.0", latest: "1.0.1", want: -1},
		{name: "latest newer minor", current: "1.0.9", latest: "1.1.0", want: -1},
		{name: "current newer", current: "1.1.0", latest: "1.0.9", want: 1},
		{name: "prerelease is older than release", current: "1.0.0-beta.1", latest: "1.0.0", want: -1},
		{name: "release is newer than prerelease", current: "1.0.0", latest: "1.0.0-beta.1", want: 1},
		{name: "prerelease ordering", current: "1.0.0-beta.1", latest: "1.0.0-beta.2", want: -1},
		{name: "invalid current is older", current: "dev", latest: "1.0.0", want: -1},
		{name: "invalid latest is older", current: "1.0.0", latest: "dev", want: -1},
		{name: "both invalid", current: "dev", latest: "dev", want: -1},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			require.Equal(t, tt.want, compareVersions(tt.current, tt.latest))
		})
	}
}
