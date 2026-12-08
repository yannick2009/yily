package id_test

import (
	"regexp"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/yannick2009/yily/internal/id"
)

var allPrefixes = []string{
	id.PrefixProject,
	id.PrefixEnvironment,
	id.PrefixVariable,
	id.PrefixVersion,
	id.PrefixTag,
	id.PrefixUser,
	id.PrefixSession,
	id.PrefixPAT,
	id.PrefixAudit,
}

func Test_New_Shape(t *testing.T) {
	t.Parallel()

	got := id.New(id.PrefixProject).String()

	require.Len(t, got, 15, "a trigram plus twelve base62 characters")
	assert.Equal(t, id.PrefixProject, got[:3], "the trigram matches the argument")
	assert.Regexp(t, regexp.MustCompile(`^PRJ[0-9A-Za-z]{12}$`), got, "no separator, base62 only after the trigram")
}

func Test_New_IsUnique(t *testing.T) {
	t.Parallel()

	const n = 1000
	seen := make(map[id.ID]struct{}, n)
	for range n {
		seen[id.New(id.PrefixVariable)] = struct{}{}
	}

	assert.Len(t, seen, n, "1,000 generated identifiers are all different")
}

func Test_New_PanicsOnInvalidPrefix(t *testing.T) {
	t.Parallel()

	for name, prefix := range map[string]string{
		"empty":       "",
		"too short":   "PR",
		"too long":    "PROJ",
		"lower case":  "prj",
		"mixed case":  "PrJ",
		"digit":       "PR1",
		"punctuation": "PR-",
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			assert.Panics(t, func() { id.New(prefix) })
		})
	}
}

func Test_Parse_And_Match(t *testing.T) {
	t.Parallel()

	valid := id.New(id.PrefixUser).String()

	tests := []struct {
		name   string
		prefix string
		raw    string
		ok     bool
	}{
		{"valid", id.PrefixUser, valid, true},
		{"wrong prefix", id.PrefixProject, valid, false},
		{"too short", id.PrefixUser, valid[:14], false},
		{"too long", id.PrefixUser, valid + "a", false},
		{"lower case trigram", id.PrefixUser, "usr" + valid[3:], false},
		{"invalid character in suffix", id.PrefixUser, valid[:14] + "-", false},
		{"separator in suffix", id.PrefixUser, valid[:3] + "_" + valid[4:], false},
		{"empty identifier", id.PrefixUser, "", false},
		{"prefix of the wrong length", "US", valid, false},
		{"empty prefix", "", valid, false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			assert.Equal(t, tt.ok, id.Match(tt.prefix, tt.raw))

			got, err := id.Parse(tt.prefix, tt.raw)
			if tt.ok {
				require.NoError(t, err)
				assert.Equal(t, id.ID(tt.raw), got)
				return
			}
			require.ErrorIs(t, err, id.ErrInvalidID)
			assert.Empty(t, got)
		})
	}
}

func Test_Prefixes_AreValidTrigrams(t *testing.T) {
	t.Parallel()

	seen := make(map[string]struct{}, len(allPrefixes))
	for _, prefix := range allPrefixes {
		assert.Regexp(t, regexp.MustCompile(`^[A-Z]{3}$`), prefix)
		assert.NotPanics(t, func() { id.New(prefix) })
		_, dup := seen[prefix]
		assert.False(t, dup, "prefix %s is declared twice", prefix)
		seen[prefix] = struct{}{}
		assert.True(t, id.Match(prefix, id.New(prefix).String()))
	}
}
