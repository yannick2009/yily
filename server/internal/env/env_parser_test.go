package env_test

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/yannick2009/yily/internal/env"
)

func Test_ParseJSONVariables(t *testing.T) {
	t.Parallel()

	t.Run("valid object", func(t *testing.T) {
		t.Parallel()

		got, err := env.ParseJSONVariables([]byte(`{"KEY1":"value1","KEY2":"value2","EMPTY":""}`))
		require.NoError(t, err)
		assert.Equal(t, map[string]string{
			"KEY1":  "value1",
			"KEY2":  "value2",
			"EMPTY": "",
		}, got)
	})

	t.Run("empty object", func(t *testing.T) {
		t.Parallel()

		got, err := env.ParseJSONVariables([]byte(`{}`))
		require.NoError(t, err)
		assert.Empty(t, got)
	})

	t.Run("null", func(t *testing.T) {
		t.Parallel()

		got, err := env.ParseJSONVariables([]byte(`null`))
		require.NoError(t, err)
		assert.Nil(t, got)
	})

	invalidCases := []struct {
		name string
		raw  string
	}{
		{"array", `["KEY1","KEY2"]`},
		{"number value", `{"PORT":8080}`},
		{"boolean value", `{"DEBUG":true}`},
		{"nested object", `{"DB":{"HOST":"localhost"}}`},
		{"invalid JSON", `{"KEY":"unclosed`},
		{"trailing garbage", `{"KEY":"val"} trailing`},
		{"empty input", ``},
	}

	for _, tc := range invalidCases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			got, err := env.ParseJSONVariables([]byte(tc.raw))
			require.ErrorIs(t, err, env.ErrInvalidJSONFormat)
			assert.Nil(t, got)
		})
	}
}

func Test_ParseYAMLVariables(t *testing.T) {
	t.Parallel()

	t.Run("valid mapping", func(t *testing.T) {
		t.Parallel()

		raw := "KEY1: value1\nKEY2: \"value2\"\nEMPTY: \"\"\n"
		got, err := env.ParseYAMLVariables([]byte(raw))
		require.NoError(t, err)
		assert.Equal(t, map[string]string{
			"KEY1":  "value1",
			"KEY2":  "value2",
			"EMPTY": "",
		}, got)
	})

	t.Run("yml style mapping", func(t *testing.T) {
		t.Parallel()

		raw := "---\nAPP_ENV: production\nLOG_LEVEL: info\n"
		got, err := env.ParseYAMLVariables([]byte(raw))
		require.NoError(t, err)
		assert.Equal(t, map[string]string{
			"APP_ENV":   "production",
			"LOG_LEVEL": "info",
		}, got)
	})

	t.Run("empty mapping", func(t *testing.T) {
		t.Parallel()

		got, err := env.ParseYAMLVariables([]byte(`{}`))
		require.NoError(t, err)
		assert.Empty(t, got)
	})

	t.Run("scalar coercion to string", func(t *testing.T) {
		t.Parallel()

		got, err := env.ParseYAMLVariables([]byte("PORT: 8080\nDEBUG: true\n"))
		require.NoError(t, err)
		assert.Equal(t, map[string]string{
			"PORT":  "8080",
			"DEBUG": "true",
		}, got)
	})

	invalidCases := []struct {
		name string
		raw  string
	}{
		{"nested mapping", "DB:\n  HOST: localhost\n"},
		{"sequence value", "LIST:\n  - a\n  - b\n"},
		{"top-level sequence", "- a\n- b\n"},
		{"invalid YAML", "KEY: [unclosed\n"},
		{"scalar document", "just a string\n"},
	}

	for _, tc := range invalidCases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			got, err := env.ParseYAMLVariables([]byte(tc.raw))
			require.ErrorIs(t, err, env.ErrInvalidYAMLFormat)
			assert.Nil(t, got)
		})
	}
}

func Test_ParseEnvFileVariables(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		raw  string
		want map[string]string
	}{
		{
			name: "basic key value and comments",
			raw:  "# header comment\nKEY1=value1\nKEY2=value2 # inline comment\n",
			want: map[string]string{"KEY1": "value1", "KEY2": "value2"},
		},
		{
			name: "quoted values",
			raw:  "SINGLE='hello world'\nDOUBLE=\"line1\\nline2\"\n",
			want: map[string]string{"SINGLE": "hello world", "DOUBLE": "line1\nline2"},
		},
		{
			name: "export prefix",
			raw:  "export APP_KEY=secret\nexport   TRIMMED=ok\n",
			want: map[string]string{"APP_KEY": "secret", "TRIMMED": "ok"},
		},
		{
			name: "empty values",
			raw:  "EMPTY=\nEMPTY_QUOTED=\"\"\n",
			want: map[string]string{"EMPTY": "", "EMPTY_QUOTED": ""},
		},
		{
			name: "CRLF line endings",
			raw:  "A=1\r\nB=2\r\n",
			want: map[string]string{"A": "1", "B": "2"},
		},
		{
			name: "empty file",
			raw:  "",
			want: map[string]string{},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			got, err := env.ParseEnvFileVariables([]byte(tc.raw))
			require.NoError(t, err)
			assert.Equal(t, tc.want, got)
		})
	}

	t.Run("invalid inputs return ErrInvalidEnvFileFormat", func(t *testing.T) {
		t.Parallel()

		for name, raw := range map[string]string{
			"unclosed quote":   "UNCLOSED=\"missing quote\n",
			"UTF-8 BOM prefix": "\xef\xbb\xbfBOM_KEY=bom_val\n",
		} {
			t.Run(name, func(t *testing.T) {
				t.Parallel()

				got, err := env.ParseEnvFileVariables([]byte(raw))
				require.ErrorIs(t, err, env.ErrInvalidEnvFileFormat)
				assert.Nil(t, got)
			})
		}
	})
}

func Test_FormatVariables_RoundTrip(t *testing.T) {
	t.Parallel()

	sample := map[string]string{
		"API_KEY":   "abc123",
		"EMPTY":     "",
		"MULTILINE": "hello\nworld",
		"SPACES":    "a b c",
	}

	t.Run("JSON round-trip and formatting", func(t *testing.T) {
		t.Parallel()

		formatted, err := env.FormatJSONVariables(sample)
		require.NoError(t, err)
		assert.True(t, strings.HasSuffix(string(formatted), "\n"), "JSON output must end with trailing newline")
		assert.True(t, json.Valid(formatted), "JSON output must be valid JSON")
		assert.Contains(t, string(formatted), "\n  \"API_KEY\": \"abc123\"", "JSON output must be indented with two spaces")

		parsed, err := env.ParseJSONVariables(formatted)
		require.NoError(t, err)
		assert.Equal(t, sample, parsed)
	})

	t.Run("YAML round-trip", func(t *testing.T) {
		t.Parallel()

		formatted, err := env.FormatYAMLVariables(sample)
		require.NoError(t, err)

		parsed, err := env.ParseYAMLVariables(formatted)
		require.NoError(t, err)
		assert.Equal(t, sample, parsed)
	})

	t.Run("Env round-trip", func(t *testing.T) {
		t.Parallel()

		formatted, err := env.FormatEnvFileVariables(sample)
		require.NoError(t, err)

		parsed, err := env.ParseEnvFileVariables(formatted)
		require.NoError(t, err)
		assert.Equal(t, sample, parsed)
	})
}

func Test_FormatVariables_EmptyMaps(t *testing.T) {
	t.Parallel()

	for name, input := range map[string]map[string]string{
		"empty": {},
		"nil":   nil,
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			jsonOut, err := env.FormatJSONVariables(input)
			require.NoError(t, err)
			assert.NotEmpty(t, jsonOut)

			yamlOut, err := env.FormatYAMLVariables(input)
			require.NoError(t, err)
			assert.NotEmpty(t, yamlOut)

			envOut, err := env.FormatEnvFileVariables(input)
			require.NoError(t, err)
			assert.Empty(t, envOut)
		})
	}
}

func FuzzParseJSONVariables(f *testing.F) {
	f.Add([]byte(`{"KEY":"val"}`))
	f.Add([]byte(`{}`))
	f.Add([]byte(`null`))
	f.Add([]byte(`[]`))
	f.Fuzz(func(t *testing.T, data []byte) {
		_, _ = env.ParseJSONVariables(data)
	})
}

func FuzzParseYAMLVariables(f *testing.F) {
	f.Add([]byte("KEY: val\n"))
	f.Add([]byte("{}"))
	f.Add([]byte("-\n"))
	f.Fuzz(func(t *testing.T, data []byte) {
		_, _ = env.ParseYAMLVariables(data)
	})
}

func FuzzParseEnvFileVariables(f *testing.F) {
	f.Add([]byte("KEY=val\n"))
	f.Add([]byte("export FOO='bar'\r\n"))
	f.Add([]byte(""))
	f.Fuzz(func(t *testing.T, data []byte) {
		_, _ = env.ParseEnvFileVariables(data)
	})
}
