package config_test

import (
	"bytes"
	"encoding/base64"
	"os"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/yannick2009/yily/internal/config"
)

func Test_Load_MasterKeyErrors(t *testing.T) {
	t.Run("missing env var", func(t *testing.T) {
		t.Setenv("YILY_MASTER_KEY", "")
		require.NoError(t, os.Unsetenv("YILY_MASTER_KEY"))

		cfg, err := config.Load()
		require.ErrorIs(t, err, config.ErrMissingMasterKey)
		assert.Nil(t, cfg)
	})

	t.Run("empty env var", func(t *testing.T) {
		t.Setenv("YILY_MASTER_KEY", "")

		cfg, err := config.Load()
		require.ErrorIs(t, err, config.ErrMissingMasterKey)
		assert.Nil(t, cfg)
	})

	t.Run("whitespace only env var", func(t *testing.T) {
		t.Setenv("YILY_MASTER_KEY", "   \t\n ")

		cfg, err := config.Load()
		require.ErrorIs(t, err, config.ErrMissingMasterKey)
		assert.Nil(t, cfg)
	})

	t.Run("invalid base64", func(t *testing.T) {
		t.Setenv("YILY_MASTER_KEY", "not-valid-base64!!!")

		cfg, err := config.Load()
		require.ErrorIs(t, err, config.ErrInvalidMasterKeyBase64)
		assert.Nil(t, cfg)
	})

	for _, size := range []int{31, 33} {
		t.Run(map[int]string{31: "31 bytes", 33: "33 bytes"}[size], func(t *testing.T) {
			key := bytes.Repeat([]byte{0xab}, size)
			t.Setenv("YILY_MASTER_KEY", base64.StdEncoding.EncodeToString(key))

			cfg, err := config.Load()
			require.ErrorIs(t, err, config.ErrInvalidMasterKeyLength)
			assert.Nil(t, cfg)
		})
	}
}

func Test_Load_Success(t *testing.T) {
	wantKey := make([]byte, config.MasterKeySize)
	for i := range wantKey {
		wantKey[i] = byte(i)
	}
	encoded := base64.StdEncoding.EncodeToString(wantKey)

	t.Run("exact 32 bytes round-trip", func(t *testing.T) {
		t.Setenv("YILY_MASTER_KEY", encoded)
		t.Setenv("YILY_SETUP_TOKEN", "")
		require.NoError(t, os.Unsetenv("YILY_SETUP_TOKEN"))

		cfg, err := config.Load()
		require.NoError(t, err)
		require.NotNil(t, cfg)
		assert.Equal(t, wantKey, cfg.MasterKey)
		assert.Empty(t, cfg.SetupToken)
	})

	t.Run("surrounding whitespace trimmed", func(t *testing.T) {
		t.Setenv("YILY_MASTER_KEY", "  \t"+encoded+"\n ")
		t.Setenv("YILY_SETUP_TOKEN", "  setup-secret-123 \t")

		cfg, err := config.Load()
		require.NoError(t, err)
		require.NotNil(t, cfg)
		assert.Equal(t, wantKey, cfg.MasterKey)
		assert.Equal(t, "setup-secret-123", cfg.SetupToken)
	})
}
