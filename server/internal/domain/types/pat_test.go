package types_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/yannick2009/yily/internal/domain/types"
)

func Test_PATScope_IsValid(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name  string
		scope types.PATScope
		want  bool
	}{
		{"read", types.PATScopeRead, true},
		{"write", types.PATScopeWrite, true},
		{"invalid", types.PATScope("admin"), false},
		{"empty", types.PATScope(""), false},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			assert.Equal(t, tc.want, tc.scope.IsValid())
		})
	}
}

func Test_PATScope_AllowsWrite(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name  string
		scope types.PATScope
		want  bool
	}{
		{"write", types.PATScopeWrite, true},
		{"read", types.PATScopeRead, false},
		{"invalid", types.PATScope("admin"), false},
		{"empty", types.PATScope(""), false},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			assert.Equal(t, tc.want, tc.scope.AllowsWrite())
		})
	}
}
