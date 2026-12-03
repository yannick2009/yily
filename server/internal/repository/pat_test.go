package repository_test

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	"github.com/yannick2009/yily/internal/domain/model"
	"github.com/yannick2009/yily/internal/domain/types"
	"github.com/yannick2009/yily/internal/id"
	"github.com/yannick2009/yily/internal/repository"
	"github.com/yannick2009/yily/internal/testutil"
)

func Test_PATRepository_RevokeByID(t *testing.T) {
	t.Parallel()

	db := testutil.NewDB(t)
	fx := testutil.NewFixtures(t, db)
	admin := fx.User()
	otherUser := &model.User{Name: "Other", Email: "other@example.com", PasswordHash: "hash"}
	require.NoError(t, db.Create(otherUser).Error)

	pats := repository.NewPATRepository(db)
	ctx := context.Background()
	now := time.Now()

	own := newPAT(admin.ID, "own", strings.Repeat("a", 64))
	foreign := newPAT(otherUser.ID, "foreign", strings.Repeat("b", 64))
	alreadyRevoked := newPAT(admin.ID, "revoked", strings.Repeat("c", 64))
	alreadyRevoked.RevokedAt = ptr(now.Add(-time.Hour))
	require.NoError(t, pats.Create(ctx, own))
	require.NoError(t, pats.Create(ctx, foreign))
	require.NoError(t, pats.Create(ctx, alreadyRevoked))

	require.NoError(t, pats.RevokeByID(ctx, own.ID, admin.ID, now))
	revoked, err := pats.GetByID(ctx, own.ID)
	require.NoError(t, err)
	require.NotNil(t, revoked.RevokedAt)
	require.WithinDuration(t, now, *revoked.RevokedAt, time.Second)

	// Another user's PAT cannot be revoked through this user's ID.
	err = pats.RevokeByID(ctx, foreign.ID, admin.ID, now)
	require.ErrorIs(t, err, repository.ErrPATNotFound)
	untouched, err := pats.GetByID(ctx, foreign.ID)
	require.NoError(t, err)
	require.Nil(t, untouched.RevokedAt)

	// Revoking an already revoked PAT is idempotent and keeps the original timestamp.
	require.NoError(t, pats.RevokeByID(ctx, alreadyRevoked.ID, admin.ID, now))
	stillRevoked, err := pats.GetByID(ctx, alreadyRevoked.ID)
	require.NoError(t, err)
	require.WithinDuration(t, *alreadyRevoked.RevokedAt, *stillRevoked.RevokedAt, time.Second)

	require.ErrorIs(t, pats.RevokeByID(ctx, id.New(id.PrefixPAT), admin.ID, now), repository.ErrPATNotFound)
}

func Test_PATRepository_TouchLastUsed(t *testing.T) {
	t.Parallel()

	db := testutil.NewDB(t)
	fx := testutil.NewFixtures(t, db)
	admin := fx.User()
	pats := repository.NewPATRepository(db)
	ctx := context.Background()

	pat := newPAT(admin.ID, "cli", strings.Repeat("d", 64))
	require.NoError(t, pats.Create(ctx, pat))

	lastUsedAt := time.Date(2026, time.January, 1, 12, 0, 0, 0, time.UTC)
	require.NoError(t, pats.TouchLastUsed(ctx, pat.ID, lastUsedAt))

	got, err := pats.GetByID(ctx, pat.ID)
	require.NoError(t, err)
	require.NotNil(t, got.LastUsedAt)
	require.WithinDuration(t, lastUsedAt, *got.LastUsedAt, time.Second)
}

// newPAT builds a valid active PAT with the given token hash.
func newPAT(userID id.ID, name, tokenHash string) *model.PersonalAccessToken {
	return &model.PersonalAccessToken{
		UserID:    userID,
		Name:      name,
		Scope:     types.PATScopeRead,
		TokenHash: tokenHash,
	}
}

// ptr returns a pointer to value, for the optional timestamps of the models.
func ptr[T any](value T) *T {
	return &value
}
