package deployment

import (
	"errors"
	"os"
	"testing"

	"github.com/stretchr/testify/assert"
)

// fakeStat returns a Stat hook where only the listed paths exist.
func fakeStat(existing ...string) func(string) (os.FileInfo, error) {
	set := make(map[string]bool, len(existing))
	for _, p := range existing {
		set[p] = true
	}
	return func(path string) (os.FileInfo, error) {
		if set[path] {
			return nil, nil
		}
		return nil, errors.New("not found")
	}
}

func Test_Detect(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		env  Environment
		want Kind
	}{
		{
			name: "docker marker file",
			env:  Environment{Executable: "/usr/local/bin/yily", Stat: fakeStat("/.dockerenv")},
			want: Docker,
		},
		{
			name: "podman marker file",
			env:  Environment{Executable: "/usr/local/bin/yily", Stat: fakeStat("/run/.containerenv")},
			want: Docker,
		},
		{
			name: "container environment variable",
			env: Environment{
				Executable: "/usr/local/bin/yily",
				Getenv:     func(string) string { return "podman" },
			},
			want: Docker,
		},
		{
			name: "plain binary",
			env:  Environment{Executable: "/usr/local/bin/yily"},
			want: Binary,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			assert.Equal(t, tc.want, Detect(tc.env))
		})
	}
}

func Test_Current_ReturnsKnownKind(t *testing.T) {
	t.Parallel()

	assert.NotEmpty(t, Current())
}
