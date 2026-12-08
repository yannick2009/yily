package repository_test

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	"github.com/yannick2009/yily/internal/domain/model"
	"github.com/yannick2009/yily/internal/id"
	"github.com/yannick2009/yily/internal/repository"
	"github.com/yannick2009/yily/internal/testutil"
)

func Test_SessionRepository_RevokeByTokenHash(t *testing.T) {
	t.Parallel()

	db := testutil.NewDB(t)
	fx := testutil.NewFixtures(t, db)
	user := fx.User()
	sessions := repository.NewSessionRepository(db)
	ctx := context.Background()

	now := time.Now()
	target := newSession(user.ID, strings.Repeat("a", 64), now)
	other := newSession(user.ID, strings.Repeat("b", 64), now)
	require.NoError(t, sessions.Create(ctx, target))
	require.NoError(t, sessions.Create(ctx, other))

	require.NoError(t, sessions.RevokeByTokenHash(ctx, target.TokenHash, now))

	revoked, err := sessions.GetByTokenHash(ctx, target.TokenHash)
	require.NoError(t, err)
	require.NotNil(t, revoked.RevokedAt)
	require.WithinDuration(t, now, *revoked.RevokedAt, time.Second)

	untouched, err := sessions.GetByTokenHash(ctx, other.TokenHash)
	require.NoError(t, err)
	require.Nil(t, untouched.RevokedAt, "revoking one session must not touch the others")

	// Revoking an already revoked session is idempotent and keeps the first timestamp.
	later := now.Add(time.Minute)
	require.NoError(t, sessions.RevokeByTokenHash(ctx, target.TokenHash, later))
	revoked, err = sessions.GetByTokenHash(ctx, target.TokenHash)
	require.NoError(t, err)
	require.WithinDuration(t, now, *revoked.RevokedAt, time.Second)

	require.ErrorIs(t, sessions.RevokeByTokenHash(ctx, "unknown", now), repository.ErrSessionNotFound)
}

func Test_SessionRepository_TouchActivity(t *testing.T) {
	t.Parallel()

	db := testutil.NewDB(t)
	fx := testutil.NewFixtures(t, db)
	user := fx.User()
	sessions := repository.NewSessionRepository(db)
	ctx := context.Background()

	createdAt := time.Date(2026, time.January, 1, 12, 0, 0, 0, time.UTC)
	session := newSession(user.ID, strings.Repeat("c", 64), createdAt)
	require.NoError(t, sessions.Create(ctx, session))

	activityAt := createdAt.Add(15 * time.Minute)
	require.NoError(t, sessions.TouchActivity(ctx, session.ID, activityAt))

	got, err := sessions.GetByTokenHash(ctx, session.TokenHash)
	require.NoError(t, err)
	require.WithinDuration(t, activityAt, got.LastActivityAt, time.Second)
}

// newSession builds a valid active session with the given token hash.
func newSession(userID id.ID, tokenHash string, now time.Time) *model.Session {
	return &model.Session{
		UserID:         userID,
		TokenHash:      tokenHash,
		LastActivityAt: now,
		ExpiresAt:      now.Add(time.Hour),
	}
}
