package service_test

import (
	"context"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/yannick2009/yily/internal/crypto"
	"github.com/yannick2009/yily/internal/domain/model"
	"github.com/yannick2009/yily/internal/domain/types"
	"github.com/yannick2009/yily/internal/id"
	"github.com/yannick2009/yily/internal/service"
)

func Test_AuthService_UpdateProfile_Name(t *testing.T) {
	ctx := context.Background()
	e := newAuthEnvDefault(t)
	user := e.setupAdmin(t)

	newName := "New Admin"
	updated, err := e.svc.UpdateProfile(ctx, user.ID, &newName, nil, nil)
	require.NoError(t, err)
	require.Equal(t, "New Admin", updated.Name)

	stored, err := e.users.GetByID(ctx, user.ID)
	require.NoError(t, err)
	require.Equal(t, "New Admin", stored.Name)
}

func Test_AuthService_UpdateProfile_EmailRequiresPassword(t *testing.T) {
	ctx := context.Background()
	e := newAuthEnvDefault(t)
	user := e.setupAdmin(t)

	newEmail := "new@example.com"

	// Changing the email without the current password is refused.
	_, err := e.svc.UpdateProfile(ctx, user.ID, nil, &newEmail, nil)
	require.ErrorIs(t, err, service.ErrCurrentPasswordRequired)

	// A wrong current password is refused.
	wrong := "Wrong-Password1!"
	_, err = e.svc.UpdateProfile(ctx, user.ID, nil, &newEmail, &wrong)
	require.ErrorIs(t, err, service.ErrInvalidCurrentPassword)

	// The correct password allows the change and normalizes the address.
	password := validPassword
	updated, err := e.svc.UpdateProfile(ctx, user.ID, nil, &newEmail, &password)
	require.NoError(t, err)
	require.Equal(t, "new@example.com", updated.Email)

	// Changing to the same normalized email does not require a password.
	same := "NEW@EXAMPLE.COM"
	updated, err = e.svc.UpdateProfile(ctx, user.ID, nil, &same, nil)
	require.NoError(t, err)
	require.Equal(t, "new@example.com", updated.Email)
}

func Test_AuthService_UpdateProfile_Validation(t *testing.T) {
	ctx := context.Background()
	e := newAuthEnvDefault(t)
	user := e.setupAdmin(t)

	// Neither field is a no-op.
	_, err := e.svc.UpdateProfile(ctx, user.ID, nil, nil, nil)
	require.ErrorIs(t, err, service.ErrNoProfileUpdate)

	// A blank name is rejected.
	blank := "   "
	_, err = e.svc.UpdateProfile(ctx, user.ID, &blank, nil, nil)
	require.ErrorIs(t, err, service.ErrNameRequired)

	// An invalid email is rejected before any password check.
	badEmail := "not-an-email"
	_, err = e.svc.UpdateProfile(ctx, user.ID, nil, &badEmail, nil)
	require.ErrorIs(t, err, service.ErrInvalidEmail)
}

func Test_AuthService_ChangePassword_RevokesOtherSessions(t *testing.T) {
	ctx := context.Background()
	e := newAuthEnvDefault(t)
	user := e.setupAdmin(t)

	currentRaw := e.seedSession(t, user.ID, startTime)
	otherRaw := e.seedSession(t, user.ID, startTime)
	require.Equal(t, int64(2), e.sessionCount(t))

	currentSession, err := e.sessions.GetByTokenHash(ctx, crypto.HashToken(currentRaw))
	require.NoError(t, err)

	newPassword := "New-Password456!"
	require.NoError(t, e.svc.ChangePassword(ctx, user.ID, currentSession.ID, validPassword, newPassword))

	// The password hash is replaced.
	stored, err := e.users.GetByID(ctx, user.ID)
	require.NoError(t, err)
	ok, err := crypto.VerifyPassword(newPassword, stored.PasswordHash)
	require.NoError(t, err)
	require.True(t, ok)
	ok, err = crypto.VerifyPassword(validPassword, stored.PasswordHash)
	require.NoError(t, err)
	require.False(t, ok)

	// The session that performed the change survives; the other is revoked.
	kept, err := e.sessions.GetByTokenHash(ctx, crypto.HashToken(currentRaw))
	require.NoError(t, err)
	require.Nil(t, kept.RevokedAt)

	revoked, err := e.sessions.GetByTokenHash(ctx, crypto.HashToken(otherRaw))
	require.NoError(t, err)
	require.NotNil(t, revoked.RevokedAt)
}

func Test_AuthService_ChangePassword_Validation(t *testing.T) {
	ctx := context.Background()
	e := newAuthEnvDefault(t)
	user := e.setupAdmin(t)
	sessionID := id.New(id.PrefixSession)

	require.ErrorIs(t, e.svc.ChangePassword(ctx, user.ID, "", validPassword, "New-Password456!"), service.ErrUnauthorized)
	require.ErrorIs(t, e.svc.ChangePassword(ctx, user.ID, sessionID, validPassword, "weak"), service.ErrWeakPassword)
	require.ErrorIs(t, e.svc.ChangePassword(ctx, user.ID, sessionID, validPassword, "Aa1!"+strings.Repeat("x", 128)), service.ErrPasswordTooLong)
	require.ErrorIs(t, e.svc.ChangePassword(ctx, user.ID, sessionID, validPassword, "alllowercase12"), service.ErrPasswordNotComplex)
	require.ErrorIs(t, e.svc.ChangePassword(ctx, user.ID, sessionID, "Wrong-Password1!", "New-Password456!"), service.ErrInvalidCurrentPassword)
}

func Test_AuthService_Recover_ResetsCredentials(t *testing.T) {
	ctx := context.Background()
	e := newAuthEnvDefault(t)

	user, recoveryCode, err := e.svc.Setup(ctx, "Admin", "admin@example.com", validPassword, testSetupToken)
	require.NoError(t, err)

	// The account has TOTP enabled, an active session and an active PAT so the
	// reset can be asserted to tear all of them down.
	e.enrollTOTP(t, user.ID)
	sessionRaw := e.seedSession(t, user.ID, startTime)
	pat := &model.PersonalAccessToken{
		UserID:    user.ID,
		Name:      "ci",
		Scope:     types.PATScopeWrite,
		TokenHash: crypto.HashToken("yily_ci_token"),
	}
	require.NoError(t, e.db.Create(pat).Error)

	newPassword := "Reset-Password789!"
	newRecoveryCode, err := e.svc.Recover(ctx, recoveryCode, newPassword)
	require.NoError(t, err)
	require.NotEmpty(t, newRecoveryCode)
	require.NotEqual(t, recoveryCode, newRecoveryCode)

	stored, err := e.users.GetByID(ctx, user.ID)
	require.NoError(t, err)

	// The password is replaced.
	ok, err := crypto.VerifyPassword(newPassword, stored.PasswordHash)
	require.NoError(t, err)
	require.True(t, ok)
	ok, err = crypto.VerifyPassword(validPassword, stored.PasswordHash)
	require.NoError(t, err)
	require.False(t, ok)

	// The recovery code is rotated: the new one verifies, the old one does not.
	ok, err = crypto.VerifyRecoveryCode(newRecoveryCode, stored.RecoveryCodeHash)
	require.NoError(t, err)
	require.True(t, ok)
	ok, err = crypto.VerifyRecoveryCode(recoveryCode, stored.RecoveryCodeHash)
	require.NoError(t, err)
	require.False(t, ok)

	// TOTP is disabled and its seed cleared.
	require.False(t, stored.TOTPEnabled)
	require.Empty(t, stored.TOTPSecretEncrypted)

	// The session and PAT are revoked.
	revokedSession, err := e.sessions.GetByTokenHash(ctx, crypto.HashToken(sessionRaw))
	require.NoError(t, err)
	require.NotNil(t, revokedSession.RevokedAt)

	var revokedPAT model.PersonalAccessToken
	require.NoError(t, e.db.Where("id = ?", pat.ID).First(&revokedPAT).Error)
	require.NotNil(t, revokedPAT.RevokedAt)
}

func Test_AuthService_Recover_InvalidCode(t *testing.T) {
	ctx := context.Background()
	e := newAuthEnvDefault(t)
	user, _, err := e.svc.Setup(ctx, "Admin", "admin@example.com", validPassword, testSetupToken)
	require.NoError(t, err)

	_, err = e.svc.Recover(ctx, "any-code", "weak")
	require.ErrorIs(t, err, service.ErrWeakPassword)

	_, err = e.svc.Recover(ctx, "wrong-code", "Reset-Password789!")
	require.ErrorIs(t, err, service.ErrInvalidRecoveryCode)

	// A failed recovery changes nothing: the old password still verifies.
	stored, err := e.users.GetByID(ctx, user.ID)
	require.NoError(t, err)
	ok, err := crypto.VerifyPassword(validPassword, stored.PasswordHash)
	require.NoError(t, err)
	require.True(t, ok)
}

func Test_AuthService_Recover_Unavailable(t *testing.T) {
	ctx := context.Background()
	e := newAuthEnvDefault(t)
	user := e.setupAdmin(t)

	require.NoError(t, e.db.Model(&model.User{}).Where("id = ?", user.ID).Update("recovery_code_hash", "").Error)

	_, err := e.svc.Recover(ctx, "any-code", "Reset-Password789!")
	require.ErrorIs(t, err, service.ErrRecoveryUnavailable)
}
