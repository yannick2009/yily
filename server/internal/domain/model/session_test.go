package model_test

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	"github.com/yannick2009/yily/internal/domain/model"
	"github.com/yannick2009/yily/internal/id"
)

func Test_Session_IsExpired(t *testing.T) {
	t.Parallel()

	now := time.Date(2026, time.January, 1, 12, 0, 0, 0, time.UTC)
	idle := 2 * time.Hour

	tests := []struct {
		name        string
		session     model.Session
		idleTimeout time.Duration
		want        bool
	}{
		{
			name:        "active",
			session:     model.Session{ExpiresAt: now.Add(time.Hour), LastActivityAt: now},
			idleTimeout: idle,
			want:        false,
		},
		{
			name:        "absolute exactly reached",
			session:     model.Session{ExpiresAt: now, LastActivityAt: now},
			idleTimeout: idle,
			want:        true,
		},
		{
			name:        "absolute just before",
			session:     model.Session{ExpiresAt: now.Add(time.Nanosecond), LastActivityAt: now},
			idleTimeout: idle,
			want:        false,
		},
		{
			name:        "idle exactly reached",
			session:     model.Session{ExpiresAt: now.Add(time.Hour), LastActivityAt: now.Add(-idle)},
			idleTimeout: idle,
			want:        true,
		},
		{
			name:        "idle just under",
			session:     model.Session{ExpiresAt: now.Add(time.Hour), LastActivityAt: now.Add(-idle + time.Nanosecond)},
			idleTimeout: idle,
			want:        false,
		},
		{
			name:        "zero activity skips idle",
			session:     model.Session{ExpiresAt: now.Add(time.Hour), LastActivityAt: time.Time{}},
			idleTimeout: idle,
			want:        false,
		},
		{
			name:        "zero idle timeout disables idle",
			session:     model.Session{ExpiresAt: now.Add(time.Hour), LastActivityAt: now.Add(-3 * time.Hour)},
			idleTimeout: 0,
			want:        false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			require.Equal(t, tt.want, tt.session.IsExpired(now, tt.idleTimeout))
		})
	}
}

func Test_PersonalAccessToken_IsExpired(t *testing.T) {
	t.Parallel()

	now := time.Date(2026, time.January, 1, 12, 0, 0, 0, time.UTC)
	past := now.Add(-time.Second)
	future := now.Add(time.Hour)
	exact := now

	tests := []struct {
		name      string
		expiresAt *time.Time
		want      bool
	}{
		{"never expires", nil, false},
		{"before expiry", &future, false},
		{"exactly at expiry", &exact, true},
		{"after expiry", &past, true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			pat := model.PersonalAccessToken{ExpiresAt: tt.expiresAt}
			require.Equal(t, tt.want, pat.IsExpired(now))
		})
	}
}

func Test_User_JSONOmitsSecrets(t *testing.T) {
	t.Parallel()

	user := model.User{
		ID:                  id.New(id.PrefixUser),
		Name:                "Admin",
		Email:               "admin@example.com",
		PasswordHash:        "$argon2id$v=19$m=65536,t=3,p=4$c2FsdA$aGFzaA",
		RecoveryCodeHash:    "recovery-hash",
		TOTPSecretEncrypted: "encrypted-seed",
	}

	raw, err := json.Marshal(user)
	require.NoError(t, err)

	var got map[string]any
	require.NoError(t, json.Unmarshal(raw, &got))

	require.Contains(t, got, "id")
	require.Contains(t, got, "name")
	require.Contains(t, got, "email")

	require.NotContains(t, got, "password_hash")
	require.NotContains(t, got, "recovery_code_hash")
	require.NotContains(t, got, "totp_secret_encrypted")
	require.NotContains(t, got, "totp_last_step")
	require.NotContains(t, got, "totp_failed_attempts")
	require.NotContains(t, got, "totp_locked_until")
}

func Test_Session_JSONOmitsSecrets(t *testing.T) {
	t.Parallel()

	session := model.Session{
		ID:             id.New(id.PrefixSession),
		UserID:         id.New(id.PrefixUser),
		TokenHash:      "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef",
		CSRFToken:      "csrf-token",
		CreatedAt:      time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC),
		LastActivityAt: time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC),
		ExpiresAt:      time.Date(2026, 1, 2, 12, 0, 0, 0, time.UTC),
	}

	raw, err := json.Marshal(session)
	require.NoError(t, err)

	var got map[string]any
	require.NoError(t, json.Unmarshal(raw, &got))

	require.Contains(t, got, "id")
	require.Contains(t, got, "user_id")
	require.Contains(t, got, "expires_at")

	require.NotContains(t, got, "token_hash")
	require.NotContains(t, got, "csrf_token")
}
