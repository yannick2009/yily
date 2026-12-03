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
	"gorm.io/gorm"
)

func Test_UserRepository_Lookups(t *testing.T) {
	t.Parallel()

	db := testutil.NewDB(t)
	users := repository.NewUserRepository(db)
	ctx := context.Background()

	count, err := users.Count(ctx)
	require.NoError(t, err)
	require.Zero(t, count)

	_, err = users.GetByEmail(ctx, "admin@example.com")
	require.ErrorIs(t, err, repository.ErrUserNotFound)
	_, err = users.GetByID(ctx, id.New(id.PrefixUser))
	require.ErrorIs(t, err, repository.ErrUserNotFound)
	_, err = users.GetAdmin(ctx)
	require.ErrorIs(t, err, repository.ErrUserNotFound)

	fx := testutil.NewFixtures(t, db)
	admin := fx.User()

	count, err = users.Count(ctx)
	require.NoError(t, err)
	require.Equal(t, int64(1), count)

	byEmail, err := users.GetByEmail(ctx, "admin@example.com")
	require.NoError(t, err)
	require.Equal(t, admin.ID, byEmail.ID)

	// The repository lookup is exact; email normalization is the service's job.
	_, err = users.GetByEmail(ctx, "ADMIN@EXAMPLE.COM")
	require.ErrorIs(t, err, repository.ErrUserNotFound)

	byID, err := users.GetByID(ctx, admin.ID)
	require.NoError(t, err)
	require.Equal(t, admin.Email, byID.Email)

	byAdmin, err := users.GetAdmin(ctx)
	require.NoError(t, err)
	require.Equal(t, admin.ID, byAdmin.ID)
}

func Test_UserRepository_SetNameAndSetEmail(t *testing.T) {
	t.Parallel()

	db := testutil.NewDB(t)
	fx := testutil.NewFixtures(t, db)
	admin := fx.User()
	users := repository.NewUserRepository(db)
	ctx := context.Background()

	second := &model.User{Name: "Other", Email: "other@example.com", PasswordHash: "hash"}
	require.NoError(t, db.Create(second).Error)

	require.NoError(t, users.SetName(ctx, admin.ID, "Renamed Admin"))
	require.Equal(t, "Renamed Admin", reloadUser(t, db, admin.ID).Name)

	require.NoError(t, users.SetEmail(ctx, admin.ID, "new@example.com"))
	require.Equal(t, "new@example.com", reloadUser(t, db, admin.ID).Email)
	_, err := users.GetByEmail(ctx, "new@example.com")
	require.NoError(t, err)

	// The other user is untouched.
	other := reloadUser(t, db, second.ID)
	require.Equal(t, "Other", other.Name)
	require.Equal(t, "other@example.com", other.Email)

	// Unknown IDs are a silent no-op in the current implementation.
	require.NoError(t, users.SetName(ctx, id.New(id.PrefixUser), "Ghost"))
	require.NoError(t, users.SetEmail(ctx, id.New(id.PrefixUser), "ghost@example.com"))

	// The unique email index rejects a conflicting update.
	err = users.SetEmail(ctx, admin.ID, "other@example.com")
	require.ErrorIs(t, err, gorm.ErrDuplicatedKey)
	require.Equal(t, "new@example.com", reloadUser(t, db, admin.ID).Email, "a failed update must leave the email unchanged")
}

func Test_UserRepository_ResetCredentials(t *testing.T) {
	t.Parallel()

	db := testutil.NewDB(t)
	fx := testutil.NewFixtures(t, db)
	admin := fx.User()
	users := repository.NewUserRepository(db)
	sessions := repository.NewSessionRepository(db)
	pats := repository.NewPATRepository(db)
	ctx := context.Background()

	second := &model.User{Name: "Other", Email: "other@example.com", PasswordHash: "hash"}
	require.NoError(t, db.Create(second).Error)

	now := time.Date(2026, time.February, 1, 12, 0, 0, 0, time.UTC)
	oldRevoked := now.Add(-24 * time.Hour)
	lockedUntil := now.Add(time.Hour)

	require.NoError(t, db.Model(&model.User{}).Where("id = ?", admin.ID).Updates(map[string]any{
		"totp_secret_encrypted": "seed",
		"totp_enabled":          true,
		"totp_last_step":        int64(7),
		"totp_failed_attempts":  2,
		"totp_locked_until":     lockedUntil,
	}).Error)

	activeSession := newSession(admin.ID, strings.Repeat("a", 64), now)
	revokedSession := newSession(admin.ID, strings.Repeat("b", 64), now)
	revokedSession.RevokedAt = ptr(oldRevoked)
	otherSession := newSession(second.ID, strings.Repeat("c", 64), now)
	for _, session := range []*model.Session{activeSession, revokedSession, otherSession} {
		require.NoError(t, sessions.Create(ctx, session))
	}

	activePAT := newPAT(admin.ID, "active", strings.Repeat("d", 64))
	unexpiredPAT := newPAT(admin.ID, "unexpired", strings.Repeat("e", 64))
	unexpiredPAT.ExpiresAt = ptr(now.Add(time.Hour))
	expiredPAT := newPAT(admin.ID, "expired", strings.Repeat("f", 64))
	expiredPAT.ExpiresAt = ptr(now.Add(-time.Hour))
	alreadyRevokedPAT := newPAT(admin.ID, "revoked", strings.Repeat("g", 64))
	alreadyRevokedPAT.RevokedAt = ptr(oldRevoked)
	otherPAT := newPAT(second.ID, "other", strings.Repeat("h", 64))
	for _, pat := range []*model.PersonalAccessToken{activePAT, unexpiredPAT, expiredPAT, alreadyRevokedPAT, otherPAT} {
		require.NoError(t, pats.Create(ctx, pat))
	}

	require.NoError(t, users.ResetCredentials(ctx, admin.ID, "new-password-hash", "new-recovery-hash", now))

	user := reloadUser(t, db, admin.ID)
	require.Equal(t, "new-password-hash", user.PasswordHash)
	require.Equal(t, "new-recovery-hash", user.RecoveryCodeHash)
	require.Empty(t, user.TOTPSecretEncrypted)
	require.False(t, user.TOTPEnabled)
	require.Zero(t, user.TOTPLastStep)
	require.Zero(t, user.TOTPFailedAttempts)
	require.Nil(t, user.TOTPLockedUntil)

	requireRevokedAt(t, reloadSession(t, db, activeSession.ID).RevokedAt, now)
	requireRevokedAt(t, reloadSession(t, db, revokedSession.ID).RevokedAt, oldRevoked)
	require.Nil(t, reloadSession(t, db, otherSession.ID).RevokedAt, "another user's sessions must not be revoked")

	requireRevokedAt(t, reloadPAT(t, db, activePAT.ID).RevokedAt, now)
	requireRevokedAt(t, reloadPAT(t, db, unexpiredPAT.ID).RevokedAt, now)
	require.Nil(t, reloadPAT(t, db, expiredPAT.ID).RevokedAt, "expired PATs must be left untouched")
	requireRevokedAt(t, reloadPAT(t, db, alreadyRevokedPAT.ID).RevokedAt, oldRevoked)
	require.Nil(t, reloadPAT(t, db, otherPAT.ID).RevokedAt, "another user's PATs must not be revoked")

	// The update methods are silent no-ops for unknown users.
	require.NoError(t, users.ResetCredentials(ctx, id.New(id.PrefixUser), "x", "y", now.Add(time.Minute)))
}

func Test_UserRepository_ChangePassword(t *testing.T) {
	t.Parallel()

	db := testutil.NewDB(t)
	fx := testutil.NewFixtures(t, db)
	admin := fx.User()
	users := repository.NewUserRepository(db)
	sessions := repository.NewSessionRepository(db)
	ctx := context.Background()

	second := &model.User{Name: "Other", Email: "other@example.com", PasswordHash: "hash"}
	require.NoError(t, db.Create(second).Error)

	now := time.Date(2026, time.February, 1, 12, 0, 0, 0, time.UTC)
	oldRevoked := now.Add(-24 * time.Hour)
	keep := newSession(admin.ID, strings.Repeat("a", 64), now)
	revoked := newSession(admin.ID, strings.Repeat("b", 64), now)
	revoked.RevokedAt = ptr(oldRevoked)
	otherSession := newSession(second.ID, strings.Repeat("c", 64), now)
	for _, session := range []*model.Session{keep, revoked, otherSession} {
		require.NoError(t, sessions.Create(ctx, session))
	}

	require.NoError(t, users.ChangePassword(ctx, admin.ID, "new-hash", keep.ID, now))
	require.Equal(t, "new-hash", reloadUser(t, db, admin.ID).PasswordHash)
	require.Nil(t, reloadSession(t, db, keep.ID).RevokedAt, "the caller's session must survive")
	requireRevokedAt(t, reloadSession(t, db, revoked.ID).RevokedAt, oldRevoked)
	require.Nil(t, reloadSession(t, db, otherSession.ID).RevokedAt)

	// An empty keepSessionID revokes every active session of the user.
	later := now.Add(time.Hour)
	require.NoError(t, users.ChangePassword(ctx, admin.ID, "newer-hash", "", later))
	requireRevokedAt(t, reloadSession(t, db, keep.ID).RevokedAt, later)
	require.Nil(t, reloadSession(t, db, otherSession.ID).RevokedAt)

	require.NoError(t, users.ChangePassword(ctx, id.New(id.PrefixUser), "x", "", later))
}

func Test_UserRepository_TOTPState(t *testing.T) {
	t.Parallel()

	db := testutil.NewDB(t)
	fx := testutil.NewFixtures(t, db)
	admin := fx.User()
	users := repository.NewUserRepository(db)
	ctx := context.Background()

	lockedUntil := time.Date(2026, time.March, 1, 12, 0, 0, 0, time.UTC)
	require.NoError(t, db.Model(&model.User{}).Where("id = ?", admin.ID).Updates(map[string]any{
		"totp_enabled":         true,
		"totp_last_step":       5,
		"totp_failed_attempts": 3,
		"totp_locked_until":    lockedUntil,
	}).Error)

	require.NoError(t, users.SetTOTPSecret(ctx, admin.ID, "encrypted-seed"))
	user := reloadUser(t, db, admin.ID)
	require.Equal(t, "encrypted-seed", user.TOTPSecretEncrypted)
	require.False(t, user.TOTPEnabled)
	require.Zero(t, user.TOTPLastStep)
	require.Zero(t, user.TOTPFailedAttempts)
	require.Nil(t, user.TOTPLockedUntil)

	require.NoError(t, users.EnableTOTP(ctx, admin.ID, 42))
	user = reloadUser(t, db, admin.ID)
	require.True(t, user.TOTPEnabled)
	require.Equal(t, int64(42), user.TOTPLastStep)
	require.Zero(t, user.TOTPFailedAttempts)
	require.Nil(t, user.TOTPLockedUntil)

	require.NoError(t, users.DisableTOTP(ctx, admin.ID))
	user = reloadUser(t, db, admin.ID)
	require.Empty(t, user.TOTPSecretEncrypted)
	require.False(t, user.TOTPEnabled)
	require.Zero(t, user.TOTPLastStep)
	require.Zero(t, user.TOTPFailedAttempts)
	require.Nil(t, user.TOTPLockedUntil)
}

func Test_UserRepository_ConsumeTOTPStep(t *testing.T) {
	t.Parallel()

	db := testutil.NewDB(t)
	fx := testutil.NewFixtures(t, db)
	admin := fx.User()
	users := repository.NewUserRepository(db)
	ctx := context.Background()

	lockedUntil := time.Date(2026, time.March, 1, 12, 0, 0, 0, time.UTC)
	require.NoError(t, db.Model(&model.User{}).Where("id = ?", admin.ID).Updates(map[string]any{
		"totp_last_step":       int64(10),
		"totp_failed_attempts": 2,
		"totp_locked_until":    lockedUntil,
	}).Error)

	// The current step is a replay and changes nothing.
	accepted, err := users.ConsumeTOTPStep(ctx, admin.ID, 10)
	require.NoError(t, err)
	require.False(t, accepted)
	user := reloadUser(t, db, admin.ID)
	require.Equal(t, int64(10), user.TOTPLastStep)
	require.Equal(t, 2, user.TOTPFailedAttempts)
	require.NotNil(t, user.TOTPLockedUntil)

	accepted, err = users.ConsumeTOTPStep(ctx, admin.ID, 11)
	require.NoError(t, err)
	require.True(t, accepted)
	user = reloadUser(t, db, admin.ID)
	require.Equal(t, int64(11), user.TOTPLastStep)
	require.Zero(t, user.TOTPFailedAttempts)
	require.Nil(t, user.TOTPLockedUntil)

	accepted, err = users.ConsumeTOTPStep(ctx, admin.ID, 11)
	require.NoError(t, err)
	require.False(t, accepted)

	accepted, err = users.ConsumeTOTPStep(ctx, admin.ID, 12)
	require.NoError(t, err)
	require.True(t, accepted)

	accepted, err = users.ConsumeTOTPStep(ctx, id.New(id.PrefixUser), 13)
	require.NoError(t, err)
	require.False(t, accepted, "an unknown user must never accept a step")
}

func Test_UserRepository_RecordTOTPFailure(t *testing.T) {
	t.Parallel()

	db := testutil.NewDB(t)
	fx := testutil.NewFixtures(t, db)
	admin := fx.User()
	users := repository.NewUserRepository(db)
	ctx := context.Background()

	lockedUntil := time.Date(2026, time.March, 1, 12, 0, 0, 0, time.UTC)
	const threshold = 2

	require.NoError(t, users.RecordTOTPFailure(ctx, admin.ID, threshold, lockedUntil))
	user := reloadUser(t, db, admin.ID)
	require.Equal(t, 1, user.TOTPFailedAttempts)
	require.Nil(t, user.TOTPLockedUntil)

	// Reaching the threshold resets the counter and sets the lock.
	require.NoError(t, users.RecordTOTPFailure(ctx, admin.ID, threshold, lockedUntil))
	user = reloadUser(t, db, admin.ID)
	require.Zero(t, user.TOTPFailedAttempts)
	require.NotNil(t, user.TOTPLockedUntil)
	require.WithinDuration(t, lockedUntil, *user.TOTPLockedUntil, time.Second)

	// A later failure starts counting again without clearing the lock.
	require.NoError(t, users.RecordTOTPFailure(ctx, admin.ID, threshold, lockedUntil))
	user = reloadUser(t, db, admin.ID)
	require.Equal(t, 1, user.TOTPFailedAttempts)
	require.NotNil(t, user.TOTPLockedUntil)

	require.NoError(t, users.RecordTOTPFailure(ctx, id.New(id.PrefixUser), threshold, lockedUntil))
}

// requireRevokedAt asserts that the optional revocation timestamp is set to the
// expected instant.
func requireRevokedAt(t *testing.T, revokedAt *time.Time, want time.Time) {
	t.Helper()

	require.NotNil(t, revokedAt)
	require.WithinDuration(t, want, *revokedAt, time.Second)
}

// reloadUser reads a user row directly from the database.
func reloadUser(t *testing.T, db *gorm.DB, userID id.ID) *model.User {
	t.Helper()

	var user model.User
	require.NoError(t, db.Where("id = ?", userID).First(&user).Error)
	return &user
}

// reloadSession reads a session row directly from the database.
func reloadSession(t *testing.T, db *gorm.DB, sessionID id.ID) *model.Session {
	t.Helper()

	var session model.Session
	require.NoError(t, db.Where("id = ?", sessionID).First(&session).Error)
	return &session
}

// reloadPAT reads a personal access token row directly from the database.
func reloadPAT(t *testing.T, db *gorm.DB, patID id.ID) *model.PersonalAccessToken {
	t.Helper()

	var pat model.PersonalAccessToken
	require.NoError(t, db.Where("id = ?", patID).First(&pat).Error)
	return &pat
}
