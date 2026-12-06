package service_test

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	"github.com/yannick2009/yily/internal/crypto"
	"github.com/yannick2009/yily/internal/id"
	"github.com/yannick2009/yily/internal/service"
	"github.com/yannick2009/yily/internal/testutil"
)

// enrollTOTP completes TOTP enrollment (SetupTOTP then ConfirmTOTP with a code
// minted for the current fake-clock instant) and returns the plaintext seed so
// tests can mint further deterministic codes.
func (e *authEnv) enrollTOTP(t *testing.T, userID id.ID) string {
	t.Helper()
	ctx := context.Background()

	setup, err := e.svc.SetupTOTP(ctx, userID)
	require.NoError(t, err)

	code, err := crypto.TOTPCode(setup.Secret, e.clock.Now())
	require.NoError(t, err)
	require.NoError(t, e.svc.ConfirmTOTP(ctx, userID, code))

	return setup.Secret
}

// staleTOTPCode returns a well-formed code two time steps before now, which is
// always outside the ±1 step acceptance window and therefore never valid.
func staleTOTPCode(t *testing.T, secret string, now time.Time) string {
	t.Helper()

	code, err := crypto.TOTPCode(secret, now.Add(-2*time.Duration(crypto.TOTPPeriod)*time.Second))
	require.NoError(t, err)
	return code
}

func Test_AuthService_SetupTOTP_StoresEncryptedSeed(t *testing.T) {
	ctx := context.Background()
	e := newAuthEnvDefault(t)
	user := e.setupAdmin(t)

	setup, err := e.svc.SetupTOTP(ctx, user.ID)
	require.NoError(t, err)
	require.NotEmpty(t, setup.Secret)
	require.Contains(t, setup.URI, "otpauth://totp/")
	require.True(t, strings.HasPrefix(setup.QR, "data:image/png;base64,"), "the response must carry a PNG QR data URI")

	// The persisted seed is encrypted, never the plaintext secret, and TOTP stays
	// inert until the enrollment code is confirmed.
	stored, err := e.users.GetByID(ctx, user.ID)
	require.NoError(t, err)
	require.NotEmpty(t, stored.TOTPSecretEncrypted)
	require.NotEqual(t, setup.Secret, stored.TOTPSecretEncrypted)
	require.NotContains(t, stored.TOTPSecretEncrypted, setup.Secret)
	require.False(t, stored.TOTPEnabled, "enrollment must remain inert until confirmed")

	// The stored ciphertext round-trips to the exact seed that was returned.
	decrypted, err := crypto.DecryptTOTPSecret(stored.TOTPSecretEncrypted, []byte(testutil.TestMasterKey), user.ID)
	require.NoError(t, err)
	require.Equal(t, setup.Secret, decrypted)
}

func Test_AuthService_SetupTOTP_AlreadyEnabled(t *testing.T) {
	ctx := context.Background()
	e := newAuthEnvDefault(t)
	user := e.setupAdmin(t)
	e.enrollTOTP(t, user.ID)

	_, err := e.svc.SetupTOTP(ctx, user.ID)
	require.ErrorIs(t, err, service.ErrTOTPAlreadyEnabled)
}

func Test_AuthService_ConfirmTOTP_EnablesTOTP(t *testing.T) {
	ctx := context.Background()
	e := newAuthEnvDefault(t)
	user := e.setupAdmin(t)

	setup, err := e.svc.SetupTOTP(ctx, user.ID)
	require.NoError(t, err)

	code, err := crypto.TOTPCode(setup.Secret, e.clock.Now())
	require.NoError(t, err)
	require.NoError(t, e.svc.ConfirmTOTP(ctx, user.ID, code))

	stored, err := e.users.GetByID(ctx, user.ID)
	require.NoError(t, err)
	require.True(t, stored.TOTPEnabled)
	require.NotEmpty(t, stored.TOTPSecretEncrypted)
	require.NotZero(t, stored.TOTPLastStep, "the confirming code's step must be recorded to reject replays")
}

func Test_AuthService_ConfirmTOTP_RejectsInvalidCode(t *testing.T) {
	ctx := context.Background()
	e := newAuthEnvDefault(t)
	user := e.setupAdmin(t)

	setup, err := e.svc.SetupTOTP(ctx, user.ID)
	require.NoError(t, err)

	require.ErrorIs(t, e.svc.ConfirmTOTP(ctx, user.ID, staleTOTPCode(t, setup.Secret, e.clock.Now())), service.ErrInvalidTOTPCode)

	stored, err := e.users.GetByID(ctx, user.ID)
	require.NoError(t, err)
	require.False(t, stored.TOTPEnabled, "a rejected confirmation must leave TOTP disabled")
}

func Test_AuthService_ConfirmTOTP_WithoutPendingSeed(t *testing.T) {
	ctx := context.Background()
	e := newAuthEnvDefault(t)
	user := e.setupAdmin(t)

	require.ErrorIs(t, e.svc.ConfirmTOTP(ctx, user.ID, "123456"), service.ErrTOTPNotEnabled)
}

func Test_AuthService_DisableTOTP(t *testing.T) {
	ctx := context.Background()
	e := newAuthEnvDefault(t)
	user := e.setupAdmin(t)
	e.enrollTOTP(t, user.ID)

	// A wrong password must not disable TOTP.
	require.ErrorIs(t, e.svc.DisableTOTP(ctx, user.ID, "Wrong-Password1!"), service.ErrInvalidCredentials)
	stored, err := e.users.GetByID(ctx, user.ID)
	require.NoError(t, err)
	require.True(t, stored.TOTPEnabled)

	require.NoError(t, e.svc.DisableTOTP(ctx, user.ID, validPassword))
	stored, err = e.users.GetByID(ctx, user.ID)
	require.NoError(t, err)
	require.False(t, stored.TOTPEnabled)
	require.Empty(t, stored.TOTPSecretEncrypted)
}

func Test_AuthService_DisableTOTP_NotEnabled(t *testing.T) {
	ctx := context.Background()
	e := newAuthEnvDefault(t)
	user := e.setupAdmin(t)

	require.ErrorIs(t, e.svc.DisableTOTP(ctx, user.ID, validPassword), service.ErrTOTPNotEnabled)
}

func Test_AuthService_LoginWithTOTP_IssuesSession(t *testing.T) {
	ctx := context.Background()
	e := newAuthEnvDefault(t)
	user := e.setupAdmin(t)
	secret := e.enrollTOTP(t, user.ID)

	// The enrollment code's time step was already consumed by ConfirmTOTP; move to
	// a fresh step so the login code is not mistaken for a replay.
	e.clock.Advance(time.Duration(crypto.TOTPPeriod) * time.Second)

	code, err := crypto.TOTPCode(secret, e.clock.Now())
	require.NoError(t, err)

	raw, session, gotUser, err := e.svc.LoginWithTOTP(ctx, "admin@example.com", code, "")
	require.NoError(t, err)
	require.NotEmpty(t, raw)
	require.NotEmpty(t, session.CSRFToken)
	require.Equal(t, user.ID, gotUser.ID)

	// Only the SHA-256 hash of the raw token reaches the database.
	stored, err := e.sessions.GetByTokenHash(ctx, crypto.HashToken(raw))
	require.NoError(t, err)
	require.NotEqual(t, raw, stored.TokenHash)
	require.Equal(t, crypto.HashToken(raw), stored.TokenHash)
}

func Test_AuthService_LoginWithTOTP_NonTOTPAccount(t *testing.T) {
	ctx := context.Background()
	e := newAuthEnvDefault(t)
	e.setupAdmin(t)

	// An account without TOTP cannot use passwordless sign-in, and the failure is
	// indistinguishable from an unknown email.
	_, _, _, err := e.svc.LoginWithTOTP(ctx, "admin@example.com", "123456", "")
	require.ErrorIs(t, err, service.ErrInvalidCredentials)
	require.Zero(t, e.sessionCount(t))
}

func Test_AuthService_LoginWithTOTP_FailsSilently(t *testing.T) {
	ctx := context.Background()
	e := newAuthEnvDefault(t)
	user := e.setupAdmin(t)
	secret := e.enrollTOTP(t, user.ID)

	stale := staleTOTPCode(t, secret, e.clock.Now())

	tests := []struct {
		name  string
		email string
		code  string
	}{
		{"unknown email", "ghost@example.com", stale},
		{"empty email", "", stale},
		{"empty code", "admin@example.com", ""},
		{"wrong code", "admin@example.com", stale},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			raw, session, gotUser, err := e.svc.LoginWithTOTP(ctx, tt.email, tt.code, "")
			require.ErrorIs(t, err, service.ErrInvalidCredentials)
			require.Empty(t, raw)
			require.Nil(t, session)
			require.Nil(t, gotUser)
		})
	}

	require.Zero(t, e.sessionCount(t), "no failed passwordless login may create a session")
}

func Test_AuthService_Login_TOTPRequiredAndReplay(t *testing.T) {
	ctx := context.Background()
	e := newAuthEnvDefault(t)
	user := e.setupAdmin(t)
	secret := e.enrollTOTP(t, user.ID)

	// A valid password with no TOTP code asks for the second factor.
	raw, _, _, err := e.svc.Login(ctx, "admin@example.com", validPassword, "", "")
	require.ErrorIs(t, err, service.ErrTOTPRequired)
	require.Empty(t, raw)

	// A wrong code is rejected without issuing a session.
	raw, _, _, err = e.svc.Login(ctx, "admin@example.com", validPassword, staleTOTPCode(t, secret, e.clock.Now()), "")
	require.ErrorIs(t, err, service.ErrInvalidTOTPCode)
	require.Empty(t, raw)

	// Advance to a fresh time step: the enrollment step was already consumed.
	e.clock.Advance(time.Duration(crypto.TOTPPeriod) * time.Second)

	// A valid code issues a session.
	code, err := crypto.TOTPCode(secret, e.clock.Now())
	require.NoError(t, err)
	raw, session, gotUser, err := e.svc.Login(ctx, "admin@example.com", validPassword, code, "")
	require.NoError(t, err)
	require.NotEmpty(t, raw)
	require.NotEmpty(t, session.CSRFToken)
	require.Equal(t, user.ID, gotUser.ID)

	// Reusing the same code is a replay and must be rejected.
	_, _, _, err = e.svc.Login(ctx, "admin@example.com", validPassword, code, "")
	require.ErrorIs(t, err, service.ErrInvalidTOTPCode)
}

func Test_AuthService_Login_TOTPLockout(t *testing.T) {
	ctx := context.Background()
	e := newAuthEnvDefault(t)
	user := e.setupAdmin(t)
	secret := e.enrollTOTP(t, user.ID)

	stale := staleTOTPCode(t, secret, e.clock.Now())

	for range service.TOTPMaxAttempts {
		_, _, _, err := e.svc.Login(ctx, "admin@example.com", validPassword, stale, "")
		require.ErrorIs(t, err, service.ErrInvalidTOTPCode)
	}

	// After TOTPMaxAttempts failures, even the correct code is refused.
	code, err := crypto.TOTPCode(secret, e.clock.Now())
	require.NoError(t, err)
	_, _, _, err = e.svc.Login(ctx, "admin@example.com", validPassword, code, "")
	require.ErrorIs(t, err, service.ErrTOTPLocked)

	// Once the lockout window elapses, the correct code is accepted again.
	e.clock.Advance(service.TOTPLockoutDuration)
	code, err = crypto.TOTPCode(secret, e.clock.Now())
	require.NoError(t, err)
	raw, _, _, err := e.svc.Login(ctx, "admin@example.com", validPassword, code, "")
	require.NoError(t, err)
	require.NotEmpty(t, raw)
}
