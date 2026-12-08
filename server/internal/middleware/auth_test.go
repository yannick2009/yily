package middleware

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func Test_extractBearerToken(t *testing.T) {
	tests := []struct {
		name       string
		authHeader string
		wantToken  string
		wantOK     bool
	}{
		{"plain", "Bearer abc123", "abc123", true},
		{"lowercase scheme", "bearer abc123", "abc123", true},
		{"mixed-case scheme", "bEaReR abc123", "abc123", true},
		{"surrounding whitespace", "  Bearer abc123  ", "abc123", true},
		{"extra inner spaces", "Bearer   abc123", "abc123", true},
		{"token with trailing spaces", "Bearer abc123  ", "abc123", true},
		{"empty header", "", "", false},
		{"whitespace-only header", "   ", "", false},
		{"missing scheme", "abc123", "", false},
		{"basic scheme", "Basic abc123", "", false},
		{"scheme only", "Bearer", "", false},
		{"scheme and empty token", "Bearer ", "", false},
		{"token containing a space", "Bearer abc 123", "", false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			token, ok := extractBearerToken(tt.authHeader)
			require.Equal(t, tt.wantOK, ok)
			require.Equal(t, tt.wantToken, token)
		})
	}
}
