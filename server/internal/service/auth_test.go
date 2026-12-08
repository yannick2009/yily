package service_test

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	"github.com/yannick2009/yily/internal/crypto"
	"github.com/yannick2009/yily/internal/domain/model"
	"github.com/yannick2009/yily/internal/id"
	"github.com/yannick2009/yily/internal/repository"
	"github.com/yannick2009/yily/internal/service"
	"github.com/yannick2009/yily/internal/testutil"
	"gorm.io/gorm"
)

const (
	testSetupToken = "test-setup-token"
	validPassword  = "Super-Secret123!" // strong: upper, lower, digit and special character
)

// startTime is the fixed instant every AuthService under test boots at.
var startTime = time.Date(2026, time.January, 1, 12, 0, 0, 0, time.UTC)

// authEnv wires a real repository-backed AuthService against an isolated
// SQLite database and a fake clock, so time can be advanced deterministically.
type authEnv struct {
	svc      service.AuthService
	db       *gorm.DB
	users    repository.UserRepository
	sessions repository.SessionRepository
	clock    *testutil.FakeClock
}

// newAuthEnv builds an AuthService with the given config. The fake clock is
// always injected, and the setup token is fixed for the whole environment.
func newAuthEnv(t *testing.T, cfg service.AuthConfig) *authEnv {
	t.Helper()

	db := testutil.NewDB(t)
	users := repository.NewUserRepository(db)
	sessions := repository.NewSessionRepository(db)
	clock := testutil.NewFakeClock(startTime)
	cfg.NowFunc = clock.Now

	svc := service.NewAuthServiceWithConfig(users, sessions, testSetupToken, []byte(testutil.TestMasterKey), cfg)
	return &authEnv{svc: svc, db: db, users: users, sessions: sessions, clock: clock}
}

// newAuthEnvDefault builds an AuthService with the default TTL and idle timeout.
func newAuthEnvDefault(t *testing.T) *authEnv {
	return newAuthEnv(t, service.AuthConfig{})
}

// setupAdmin performs the first-run setup and returns the created Super Admin.
func (e *authEnv) setupAdmin(t *testing.T) *model.User {
	t.Helper()

	user, recovery, err := e.svc.Setup(context.Background(), "Admin", "admin@example.com", validPassword, testSetupToken)
	require.NoError(t, err)
	require.NotEmpty(t, recovery, "setup must return a one-time recovery code")
	return user
}

// seedSession persists an active session with the given last-activity time and
// a 24h absolute expiry, and returns its raw token. It bypasses Login so expiry
// boundaries can be controlled without paying for extra Argon2id hashes.
func (e *authEnv) seedSession(t *testing.T, userID id.ID, activity time.Time) string {
	t.Helper()

	raw, hash, err := crypto.GenerateSessionToken()
	require.NoError(t, err)

	session := &model.Session{
		UserID:         userID,
		TokenHash:      hash,
		LastActivityAt: activity,
		ExpiresAt:      activity.Add(24 * time.Hour),
	}
	require.NoError(t, e.sessions.Create(context.Background(), session))
	return raw
}

// sessionCount returns how many session rows are currently persisted.
func (e *authEnv) sessionCount(t *testing.T) int64 {
	t.Helper()

	var count int64
	require.NoError(t, e.db.Model(&model.Session{}).Count(&count).Error)
	return count
}

func Test_AuthService_Setup_CreatesSuperAdmin(t *testing.T) {
	ctx := context.Background()
	e := newAuthEnvDefault(t)

	user, recovery, err := e.svc.Setup(ctx, "  Admin  ", "  ADMIN@Example.COM  ", validPassword, testSetupToken)
	require.NoError(t, err)

	require.True(t, id.Match(id.PrefixUser, user.ID.String()), "user must carry a USR identifier")
	require.Equal(t, "Admin", user.Name, "name must be trimmed")
	require.Equal(t, "admin@example.com", user.Email, "email must be lowercased and trimmed")

	// The plaintext password is never stored; only its Argon2id hash is.
	require.NotEqual(t, validPassword, user.PasswordHash)
	require.True(t, strings.HasPrefix(user.PasswordHash, "$argon2id$"))
	ok, err := crypto.VerifyPassword(validPassword, user.PasswordHash)
	require.NoError(t, err)
	require.True(t, ok)

	// The recovery code is returned in the clear only once; the row stores a hash.
	require.NotEqual(t, recovery, user.RecoveryCodeHash)
	ok, err = crypto.VerifyRecoveryCode(recovery, user.RecoveryCodeHash)
	require.NoError(t, err)
	require.True(t, ok)
}

func Test_AuthService_Setup_PasswordLengthBoundary(t *testing.T) {
	ctx := context.Background()
	e := newAuthEnvDefault(t)

	// The length check is byte-based (len(password)), not rune-based.
	const (
		eleven = "Abcdefg1!23"  // 11 bytes, strong but too short
		twelve = "Abcdefg1!234" // 12 bytes, strong and long enough
	)

	_, _, err := e.svc.Setup(ctx, "Admin", "admin@example.com", eleven, testSetupToken)
	require.ErrorIs(t, err, service.ErrWeakPassword)

	// A rejected setup leaves the instance uninitialized.
	initialized, err := e.svc.IsInitialized(ctx)
	require.NoError(t, err)
	require.False(t, initialized)

	user, _, err := e.svc.Setup(ctx, "Admin", "admin@example.com", twelve, testSetupToken)
	require.NoError(t, err)
	require.NotEmpty(t, user.ID)
}

func Test_AuthService_Setup_SecondSetupFails(t *testing.T) {
	ctx := context.Background()
	e := newAuthEnvDefault(t)

	_, _, err := e.svc.Setup(ctx, "Admin", "admin@example.com", validPassword, testSetupToken)
	require.NoError(t, err)

	// The service short-circuits on IsInitialized, so a second setup is rejected
	// with ErrSetupAlreadyDone rather than reaching the repository's
	// ErrUserAlreadyExists.
	_, _, err = e.svc.Setup(ctx, "Other", "other@example.com", validPassword, testSetupToken)
	require.ErrorIs(t, err, service.ErrSetupAlreadyDone)

	count, err := e.users.Count(ctx)
	require.NoError(t, err)
	require.Equal(t, int64(1), count, "there must still be exactly one user")
}

func Test_AuthService_Setup_EmptyNameAccepted(t *testing.T) {
	ctx := context.Background()
	e := newAuthEnvDefault(t)

	// The service accepts an empty name; the HTTP handler rejects it. Pin the
	// current behavior explicitly.
	user, _, err := e.svc.Setup(ctx, "   ", "admin@example.com", validPassword, testSetupToken)
	require.NoError(t, err)
	require.Equal(t, "", user.Name)
}

func Test_AuthService_Login_IssuesSession(t *testing.T) {
	ctx := context.Background()
	e := newAuthEnvDefault(t)
	e.setupAdmin(t)

	rawToken, session, user, err := e.svc.Login(ctx, "  ADMIN@Example.COM ", validPassword, "", "")
	require.NoError(t, err)
	require.NotEmpty(t, rawToken)
	require.Equal(t, "admin@example.com", user.Email, "login must normalize the email")

	// The session stores only the SHA-256 hash of the raw token, never the token.
	require.Equal(t, crypto.HashToken(rawToken), session.TokenHash)
	require.NotEqual(t, rawToken, session.TokenHash)
	require.NotEmpty(t, session.CSRFToken)
	require.Equal(t, startTime, session.LastActivityAt)
	require.Equal(t, startTime.Add(service.DefaultSessionTTL), session.ExpiresAt)

	// The raw token never reaches the database.
	stored, err := e.sessions.GetByTokenHash(ctx, crypto.HashToken(rawToken))
	require.NoError(t, err)
	require.Equal(t, crypto.HashToken(rawToken), stored.TokenHash)
	require.NotEqual(t, rawToken, stored.TokenHash)
}

func Test_AuthService_Login_InvalidCredentials(t *testing.T) {
	ctx := context.Background()
	e := newAuthEnvDefault(t)
	e.setupAdmin(t)

	tests := []struct {
		name     string
		email    string
		password string
	}{
		{"wrong password", "admin@example.com", "Wrong-Password1!"},
		{"empty email", "", validPassword},
		{"empty password", "admin@example.com", ""},
		{"empty both", "", ""},
		{"whitespace email", "   ", validPassword},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			raw, session, user, err := e.svc.Login(ctx, tt.email, tt.password, "", "")
			require.ErrorIs(t, err, service.ErrInvalidCredentials)
			require.Empty(t, raw)
			require.Nil(t, session)
			require.Nil(t, user)
		})
	}

	require.Zero(t, e.sessionCount(t), "no failed login may create a session")
}

func Test_AuthService_Login_UnknownEmailUsesDummyHash(t *testing.T) {
	ctx := context.Background()
	e := newAuthEnvDefault(t)
	e.setupAdmin(t)

	// An unknown email must be indistinguishable from a wrong password: same
	// error and no session. (The dummy Argon2id hash equalizes timing, which is
	// not asserted here to avoid a flaky timing test.)
	raw, session, user, err := e.svc.Login(ctx, "ghost@example.com", validPassword, "", "")
	require.ErrorIs(t, err, service.ErrInvalidCredentials)
	require.Empty(t, raw)
	require.Nil(t, session)
	require.Nil(t, user)

	require.Zero(t, e.sessionCount(t))
}

func Test_AuthService_Login_RotatesExistingSession(t *testing.T) {
	ctx := context.Background()
	e := newAuthEnvDefault(t)
	e.setupAdmin(t)

	raw1, session1, _, err := e.svc.Login(ctx, "admin@example.com", validPassword, "", "")
	require.NoError(t, err)

	e.clock.Advance(time.Minute)

	raw2, session2, _, err := e.svc.Login(ctx, "admin@example.com", validPassword, "", raw1)
	require.NoError(t, err)
	require.NotEqual(t, raw1, raw2)
	require.NotEqual(t, session1.ID, session2.ID)

	// The session presented with the login request is revoked (fixation defense).
	revoked, err := e.sessions.GetByTokenHash(ctx, crypto.HashToken(raw1))
	require.NoError(t, err)
	require.NotNil(t, revoked.RevokedAt)
	require.WithinDuration(t, startTime.Add(time.Minute), *revoked.RevokedAt, time.Second)

	// The freshly issued session stays active.
	active, err := e.sessions.GetByTokenHash(ctx, crypto.HashToken(raw2))
	require.NoError(t, err)
	require.Nil(t, active.RevokedAt)
}

func Test_AuthService_Login_CustomSessionTTL(t *testing.T) {
	ctx := context.Background()
	e := newAuthEnv(t, service.AuthConfig{SessionTTL: time.Hour})
	e.setupAdmin(t)

	_, session, _, err := e.svc.Login(ctx, "admin@example.com", validPassword, "", "")
	require.NoError(t, err)
	require.Equal(t, startTime.Add(time.Hour), session.ExpiresAt, "custom SessionTTL must be honored")
}

func Test_AuthService_ValidateSession_Valid(t *testing.T) {
	ctx := context.Background()
	e := newAuthEnvDefault(t)
	user := e.setupAdmin(t)

	raw := e.seedSession(t, user.ID, startTime)

	e.clock.Advance(30 * time.Minute)

	gotUser, session, err := e.svc.ValidateSession(ctx, raw)
	require.NoError(t, err)
	require.Equal(t, user.ID, gotUser.ID)
	require.Equal(t, startTime.Add(30*time.Minute), session.LastActivityAt, "activity must be refreshed")

	// The activity refresh is persisted, not just returned.
	stored, err := e.sessions.GetByTokenHash(ctx, crypto.HashToken(raw))
	require.NoError(t, err)
	require.Equal(t, startTime.Add(30*time.Minute), stored.LastActivityAt)
}

func Test_AuthService_ValidateSession_InvalidTokens(t *testing.T) {
	ctx := context.Background()
	e := newAuthEnvDefault(t)
	e.setupAdmin(t)

	tests := []struct {
		name  string
		token string
	}{
		{"empty", ""},
		{"whitespace", "   "},
		{"unknown", "a-valid-looking-but-unknown-token"},
		{"malformed", "!!!not-a-token!!!"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			user, session, err := e.svc.ValidateSession(ctx, tt.token)
			require.ErrorIs(t, err, service.ErrUnauthorized)
			require.Nil(t, user)
			require.Nil(t, session)
		})
	}
}

func Test_AuthService_ValidateSession_Revoked(t *testing.T) {
	ctx := context.Background()
	e := newAuthEnvDefault(t)
	user := e.setupAdmin(t)

	raw := e.seedSession(t, user.ID, startTime)
	require.NoError(t, e.svc.Logout(ctx, raw))

	_, _, err := e.svc.ValidateSession(ctx, raw)
	require.ErrorIs(t, err, service.ErrSessionRevoked)
}

func Test_AuthService_ValidateSession_AbsoluteExpiryBoundary(t *testing.T) {
	ctx := context.Background()
	e := newAuthEnvDefault(t)
	user := e.setupAdmin(t)

	raw := e.seedSession(t, user.ID, startTime)

	// Pin the absolute expiry to a known instant and keep activity recent so only
	// the absolute bound is exercised.
	expiry := startTime.Add(24 * time.Hour)
	require.NoError(t, e.db.Model(&model.Session{}).
		Where("token_hash = ?", crypto.HashToken(raw)).
		Updates(map[string]any{"expires_at": expiry, "last_activity_at": expiry.Add(-time.Minute)}).Error)

	e.clock.Advance(24*time.Hour - time.Nanosecond)
	_, _, err := e.svc.ValidateSession(ctx, raw)
	require.NoError(t, err, "one nanosecond before ExpiresAt the session is still valid")

	e.clock.Advance(time.Nanosecond)
	_, _, err = e.svc.ValidateSession(ctx, raw)
	require.ErrorIs(t, err, service.ErrSessionExpired, "at exactly ExpiresAt the session is expired")
}

func Test_AuthService_ValidateSession_IdleExpiryBoundary(t *testing.T) {
	ctx := context.Background()
	e := newAuthEnvDefault(t)
	user := e.setupAdmin(t)

	rawUnder := e.seedSession(t, user.ID, startTime)
	rawExact := e.seedSession(t, user.ID, startTime)

	// Push the absolute expiry far away so only the idle bound is exercised, and
	// use two sessions because a successful validation refreshes LastActivityAt.
	farFuture := startTime.Add(48 * time.Hour)
	for _, raw := range []string{rawUnder, rawExact} {
		require.NoError(t, e.db.Model(&model.Session{}).
			Where("token_hash = ?", crypto.HashToken(raw)).
			Update("expires_at", farFuture).Error)
	}

	idle := service.DefaultSessionIdleTimeout

	e.clock.Advance(idle - time.Nanosecond)
	_, _, err := e.svc.ValidateSession(ctx, rawUnder)
	require.NoError(t, err, "one nanosecond before the idle timeout the session is still valid")

	e.clock.Advance(time.Nanosecond)
	_, _, err = e.svc.ValidateSession(ctx, rawExact)
	require.ErrorIs(t, err, service.ErrSessionExpired, "at exactly the idle timeout the session is expired")
}

func Test_AuthService_ValidateSession_DeletedUser(t *testing.T) {
	ctx := context.Background()
	e := newAuthEnvDefault(t)
	user := e.setupAdmin(t)

	raw := e.seedSession(t, user.ID, startTime)

	// Deleting the user cascades to its sessions; the token must now be refused.
	require.NoError(t, e.db.Delete(&model.User{ID: user.ID}).Error)

	_, _, err := e.svc.ValidateSession(ctx, raw)
	require.ErrorIs(t, err, service.ErrUnauthorized)
}

func Test_AuthService_Logout_RevokesIdempotently(t *testing.T) {
	ctx := context.Background()
	e := newAuthEnvDefault(t)
	user := e.setupAdmin(t)

	raw := e.seedSession(t, user.ID, startTime)

	require.NoError(t, e.svc.Logout(ctx, raw))

	stored, err := e.sessions.GetByTokenHash(ctx, crypto.HashToken(raw))
	require.NoError(t, err)
	require.NotNil(t, stored.RevokedAt)

	// A second logout is idempotent and keeps the original revocation timestamp.
	require.NoError(t, e.svc.Logout(ctx, raw))
	stored, err = e.sessions.GetByTokenHash(ctx, crypto.HashToken(raw))
	require.NoError(t, err)
	require.NotNil(t, stored.RevokedAt)
	require.WithinDuration(t, startTime, *stored.RevokedAt, time.Second)
}

func Test_AuthService_Logout_InvalidTokens(t *testing.T) {
	ctx := context.Background()
	e := newAuthEnvDefault(t)
	e.setupAdmin(t)

	require.ErrorIs(t, e.svc.Logout(ctx, ""), service.ErrUnauthorized)
	require.ErrorIs(t, e.svc.Logout(ctx, "   "), service.ErrUnauthorized)
	require.ErrorIs(t, e.svc.Logout(ctx, "unknown-token"), service.ErrUnauthorized)
}

func Test_AuthService_IsInitialized(t *testing.T) {
	ctx := context.Background()
	e := newAuthEnvDefault(t)

	initialized, err := e.svc.IsInitialized(ctx)
	require.NoError(t, err)
	require.False(t, initialized, "uninitialized before setup")

	e.setupAdmin(t)

	initialized, err = e.svc.IsInitialized(ctx)
	require.NoError(t, err)
	require.True(t, initialized, "initialized after setup")
}
