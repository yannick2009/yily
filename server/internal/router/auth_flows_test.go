package router_test

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	"github.com/yannick2009/yily/internal/crypto"
)

const newValidPassword = "New-Super-Secret-123!"

func TestRouter_Auth_RecoverResetsPassword(t *testing.T) {
	s := newTestServer(t)

	rec := s.do(http.MethodPost, "/api/v1/auth/setup",
		`{"name":"Admin","email":"admin@example.com","password":"`+validPassword+`","confirm":"`+validPassword+`","setup_token":"`+testSetupToken+`"}`, nil)
	require.Equal(t, http.StatusCreated, rec.Code, rec.Body.String())
	require.Equal(t, `attachment; filename="yily-recovery-code.txt"`, rec.Header().Get("Content-Disposition"))
	recoveryCode := strings.TrimSpace(rec.Body.String())
	require.NotEmpty(t, recoveryCode)

	// A wrong recovery code changes nothing.
	rec = s.do(http.MethodPost, "/api/v1/auth/recover",
		`{"recovery_code":"wrong-code","password":"`+newValidPassword+`","confirm":"`+newValidPassword+`"}`, nil)
	requireErrorCode(t, rec, http.StatusUnauthorized, "AUTH_INVALID_RECOVERY_CODE")

	// The new password still has to satisfy the complexity policy.
	rec = s.do(http.MethodPost, "/api/v1/auth/recover",
		`{"recovery_code":"`+recoveryCode+`","password":"abcdefghijkl","confirm":"abcdefghijkl"}`, nil)
	requireErrorCode(t, rec, http.StatusBadRequest, "AUTH_PASSWORD_NOT_COMPLEX")

	// A valid recovery replaces the password and rotates the recovery code.
	rec = s.do(http.MethodPost, "/api/v1/auth/recover",
		`{"recovery_code":"`+recoveryCode+`","password":"`+newValidPassword+`","confirm":"`+newValidPassword+`"}`, nil)
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	newRecoveryCode := strings.TrimSpace(rec.Body.String())
	require.NotEmpty(t, newRecoveryCode)
	require.NotEqual(t, recoveryCode, newRecoveryCode)

	// The old password no longer authenticates; the new one does.
	rec = s.do(http.MethodPost, "/api/v1/auth/login", `{"email":"admin@example.com","password":"`+validPassword+`"}`, nil)
	requireErrorCode(t, rec, http.StatusUnauthorized, "AUTH_INVALID_CREDENTIALS")
	rec = s.do(http.MethodPost, "/api/v1/auth/login", `{"email":"admin@example.com","password":"`+newValidPassword+`"}`, nil)
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
}

func TestRouter_Auth_TOTPEnrollmentLoginAndDisable(t *testing.T) {
	s := newTestServer(t)
	cookie, csrf := s.session()

	// Enrollment returns the seed, the otpauth URI and a QR data URI.
	rec := s.doSession(http.MethodPost, "/api/v1/auth/totp/setup", "", cookie, csrf)
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	setup := decodeData[struct {
		Secret string `json:"secret"`
		URI    string `json:"otpauth_uri"`
		QR     string `json:"qr_png"`
	}](t, rec)
	require.NotEmpty(t, setup.Secret)
	require.Contains(t, setup.URI, "otpauth://totp/")
	require.True(t, strings.HasPrefix(setup.QR, "data:image/png;base64,"), "QR must be a PNG data URI")

	// A malformed code cannot enable TOTP.
	rec = s.doSession(http.MethodPost, "/api/v1/auth/totp/confirm", `{"code":"abc"}`, cookie, csrf)
	requireErrorCode(t, rec, http.StatusUnauthorized, "AUTH_INVALID_TOTP_CODE")

	// Confirm with a code from the current time step.
	code, err := crypto.TOTPCode(setup.Secret, time.Now())
	require.NoError(t, err)
	rec = s.doSession(http.MethodPost, "/api/v1/auth/totp/confirm", `{"code":"`+code+`"}`, cookie, csrf)
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	require.True(t, decodeData[struct {
		Enabled bool `json:"enabled"`
	}](t, rec).Enabled)

	// Enrolling twice is a conflict.
	rec = s.doSession(http.MethodPost, "/api/v1/auth/totp/setup", "", cookie, csrf)
	requireErrorCode(t, rec, http.StatusConflict, "AUTH_TOTP_ALREADY_ENABLED")

	// Password-only login now demands the second factor.
	rec = s.do(http.MethodPost, "/api/v1/auth/login", `{"email":"admin@example.com","password":"`+validPassword+`"}`, nil)
	requireErrorCode(t, rec, http.StatusUnauthorized, "AUTH_TOTP_REQUIRED")

	// A well-formed but wrong code is rejected as an invalid TOTP code.
	wrongCode, err := crypto.TOTPCode(setup.Secret, nextTOTPStep(time.Now(), 5))
	require.NoError(t, err)
	rec = s.do(http.MethodPost, "/api/v1/auth/login",
		`{"email":"admin@example.com","password":"`+validPassword+`","totp_code":"`+wrongCode+`"}`, nil)
	requireErrorCode(t, rec, http.StatusUnauthorized, "AUTH_INVALID_TOTP_CODE")

	// A code for an unconsumed step completes the login.
	nextCode, err := crypto.TOTPCode(setup.Secret, nextTOTPStep(time.Now(), 1))
	require.NoError(t, err)
	rec = s.do(http.MethodPost, "/api/v1/auth/login",
		`{"email":"admin@example.com","password":"`+validPassword+`","totp_code":"`+nextCode+`"}`, nil)
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())

	cookies := rec.Result().Cookies()
	require.Len(t, cookies, 1)
	cookie2 := cookies[0]
	var loginEnv struct {
		Data struct {
			CSRFToken string `json:"csrf_token"`
		} `json:"data"`
	}
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &loginEnv))
	csrf2 := loginEnv.Data.CSRFToken
	require.NotEmpty(t, csrf2)

	// Disabling requires the account password.
	rec = s.doSession(http.MethodPost, "/api/v1/auth/totp/disable", `{"password":"Wrong-Password1!"}`, cookie2, csrf2)
	requireErrorCode(t, rec, http.StatusUnauthorized, "AUTH_INVALID_CREDENTIALS")
	rec = s.doSession(http.MethodPost, "/api/v1/auth/totp/disable", `{"password":"`+validPassword+`"}`, cookie2, csrf2)
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	require.False(t, decodeData[struct {
		Enabled bool `json:"enabled"`
	}](t, rec).Enabled)

	// Password-only login works again.
	rec = s.do(http.MethodPost, "/api/v1/auth/login", `{"email":"admin@example.com","password":"`+validPassword+`"}`, nil)
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
}

func TestRouter_Auth_PasswordlessTOTPLogin(t *testing.T) {
	s := newTestServer(t)
	cookie, csrf := s.session()

	rec := s.doSession(http.MethodPost, "/api/v1/auth/totp/setup", "", cookie, csrf)
	require.Equal(t, http.StatusOK, rec.Code)
	setup := decodeData[struct {
		Secret string `json:"secret"`
	}](t, rec)

	code, err := crypto.TOTPCode(setup.Secret, time.Now())
	require.NoError(t, err)
	rec = s.doSession(http.MethodPost, "/api/v1/auth/totp/confirm", `{"code":"`+code+`"}`, cookie, csrf)
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())

	nextCode, err := crypto.TOTPCode(setup.Secret, nextTOTPStep(time.Now(), 1))
	require.NoError(t, err)

	rec = s.do(http.MethodPost, "/api/v1/auth/login/totp",
		`{"email":"admin@example.com","code":"`+nextCode+`"}`, nil)
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	require.Len(t, rec.Result().Cookies(), 1)

	// Unknown accounts are indistinguishable from a bad code.
	rec = s.do(http.MethodPost, "/api/v1/auth/login/totp", `{"email":"nobody@example.com","code":"123456"}`, nil)
	requireErrorCode(t, rec, http.StatusUnauthorized, "AUTH_INVALID_CREDENTIALS")

	// The code is required.
	rec = s.do(http.MethodPost, "/api/v1/auth/login/totp", `{"email":"admin@example.com"}`, nil)
	requireErrorCode(t, rec, http.StatusBadRequest, "VALIDATION_FAILED")
}

func TestRouter_Auth_ProfilePasswordAndCSRF(t *testing.T) {
	s := newTestServer(t)
	cookie, csrf := s.session()

	// The CSRF endpoint echoes the session token.
	rec := s.doSession(http.MethodGet, "/api/v1/auth/csrf", "", cookie, csrf)
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	require.Equal(t, csrf, decodeData[struct {
		CSRFToken string `json:"csrf_token"`
	}](t, rec).CSRFToken)

	// Display name update.
	rec = s.doSession(http.MethodPatch, "/api/v1/auth/me", `{"name":"New Name"}`, cookie, csrf)
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	require.Equal(t, "New Name", decodeData[struct {
		Name string `json:"name"`
	}](t, rec).Name)

	// An empty update is a validation error.
	rec = s.doSession(http.MethodPatch, "/api/v1/auth/me", `{}`, cookie, csrf)
	requireErrorCode(t, rec, http.StatusBadRequest, "VALIDATION_FAILED")

	// Changing the email requires re-authentication.
	rec = s.doSession(http.MethodPatch, "/api/v1/auth/me", `{"email":"new@example.com"}`, cookie, csrf)
	requireErrorCode(t, rec, http.StatusBadRequest, "AUTH_CURRENT_PASSWORD_REQUIRED")
	rec = s.doSession(http.MethodPatch, "/api/v1/auth/me",
		`{"email":"new@example.com","current_password":"Wrong-Password1!"}`, cookie, csrf)
	requireErrorCode(t, rec, http.StatusBadRequest, "AUTH_INVALID_CURRENT_PASSWORD")
	rec = s.doSession(http.MethodPatch, "/api/v1/auth/me",
		`{"email":"new@example.com","current_password":"`+validPassword+`"}`, cookie, csrf)
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	require.Equal(t, "new@example.com", decodeData[struct {
		Email string `json:"email"`
	}](t, rec).Email)

	// The old address no longer logs in; the new one does.
	rec = s.do(http.MethodPost, "/api/v1/auth/login", `{"email":"admin@example.com","password":"`+validPassword+`"}`, nil)
	requireErrorCode(t, rec, http.StatusUnauthorized, "AUTH_INVALID_CREDENTIALS")
	rec = s.do(http.MethodPost, "/api/v1/auth/login", `{"email":"new@example.com","password":"`+validPassword+`"}`, nil)
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	secondCookie := rec.Result().Cookies()[0]

	// Password change validation.
	rec = s.doSession(http.MethodPatch, "/api/v1/auth/me/password",
		`{"current_password":"Wrong-Password1!","new_password":"`+newValidPassword+`","confirm":"`+newValidPassword+`"}`, cookie, csrf)
	requireErrorCode(t, rec, http.StatusBadRequest, "AUTH_INVALID_CURRENT_PASSWORD")
	rec = s.doSession(http.MethodPatch, "/api/v1/auth/me/password",
		`{"current_password":"`+validPassword+`","new_password":"`+newValidPassword+`","confirm":"Mismatch-Password-123!"}`, cookie, csrf)
	requireErrorCode(t, rec, http.StatusBadRequest, "VALIDATION_FAILED")
	rec = s.doSession(http.MethodPatch, "/api/v1/auth/me/password",
		`{"current_password":"`+validPassword+`","new_password":"abcdefghijkl","confirm":"abcdefghijkl"}`, cookie, csrf)
	requireErrorCode(t, rec, http.StatusBadRequest, "AUTH_PASSWORD_NOT_COMPLEX")

	// A successful change revokes other sessions but keeps the current one.
	rec = s.doSession(http.MethodPatch, "/api/v1/auth/me/password",
		`{"current_password":"`+validPassword+`","new_password":"`+newValidPassword+`","confirm":"`+newValidPassword+`"}`, cookie, csrf)
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())

	rec = s.do(http.MethodGet, "/api/v1/auth/me", "", nil, secondCookie)
	requireErrorCode(t, rec, http.StatusUnauthorized, "AUTH_UNAUTHORIZED")
	rec = s.do(http.MethodGet, "/api/v1/auth/me", "", nil, cookie)
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())

	// Old password stops working, new one starts.
	rec = s.do(http.MethodPost, "/api/v1/auth/login", `{"email":"new@example.com","password":"`+validPassword+`"}`, nil)
	requireErrorCode(t, rec, http.StatusUnauthorized, "AUTH_INVALID_CREDENTIALS")
	rec = s.do(http.MethodPost, "/api/v1/auth/login", `{"email":"new@example.com","password":"`+newValidPassword+`"}`, nil)
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
}

// nextTOTPStep returns a time inside the TOTP step offset periods away from now.
func nextTOTPStep(now time.Time, offset int64) time.Time {
	step := now.Unix() / crypto.TOTPPeriod
	return time.Unix((step+offset)*crypto.TOTPPeriod, 0)
}
