package types_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/yannick2009/yily/internal/domain/types"
)

func Test_FromFilename(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name     string
		filename string
		want     types.FileType
		wantErr  bool
	}{
		{"json lowercase", "secrets.json", types.FileTypeJSON, false},
		{"yaml lowercase", "secrets.yaml", types.FileTypeYAML, false},
		{"yml lowercase", "secrets.yml", types.FileTypeYAML, false},
		{"env lowercase", "secrets.env", types.FileTypeEnv, false},
		{"dot env file", ".env", types.FileTypeEnv, false},
		{"json uppercase", "SECRETS.JSON", types.FileTypeJSON, false},
		{"yaml mixed case", "Secrets.YaMl", types.FileTypeYAML, false},
		{"yml uppercase", "SECRETS.YML", types.FileTypeYAML, false},
		{"env uppercase", "PROD.ENV", types.FileTypeEnv, false},
		{"path with directories", "/etc/yily/prod/config.yaml", types.FileTypeYAML, false},
		{"directory has ext file has env", "dir.json/app.env", types.FileTypeEnv, false},
		{"unsupported extension", "config.toml", "", true},
		{"no extension", "Makefile", "", true},
		{"directory has ext file has none", "dir.yaml/Makefile", "", true},
		{"empty filename", "", "", true},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			got, err := types.FromFilename(tc.filename)
			if tc.wantErr {
				require.ErrorIs(t, err, types.ErrUnsupportedFileType)
				assert.Empty(t, got)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, tc.want, got)
		})
	}
}

func Test_FromString(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		input   string
		want    types.FileType
		wantErr bool
	}{
		{"json", "json", types.FileTypeJSON, false},
		{"yaml", "yaml", types.FileTypeYAML, false},
		{"yml alias", "yml", types.FileTypeYAML, false},
		{"env", "env", types.FileTypeEnv, false},
		{"uppercase and whitespace", "  YAML \t", types.FileTypeYAML, false},
		{"mixed case yml", " YmL ", types.FileTypeYAML, false},
		{"mixed case json", "JsOn", types.FileTypeJSON, false},
		{"mixed case env", " EnV\n", types.FileTypeEnv, false},
		{"unsupported", "toml", "", true},
		{"empty", "", "", true},
		{"whitespace only", "   ", "", true},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			got, err := types.FromString(tc.input)
			if tc.wantErr {
				require.ErrorIs(t, err, types.ErrUnsupportedFileType)
				assert.Empty(t, got)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, tc.want, got)
		})
	}
}

func Test_FileType_Extension(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name     string
		fileType types.FileType
		want     string
	}{
		{"json", types.FileTypeJSON, ".json"},
		{"yaml", types.FileTypeYAML, ".yaml"},
		{"env", types.FileTypeEnv, ".env"},
		{"zero value", types.FileType(""), ""},
		{"unknown", types.FileType("toml"), ""},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			assert.Equal(t, tc.want, tc.fileType.Extension())
		})
	}
}
