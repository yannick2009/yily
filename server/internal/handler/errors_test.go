package handler

import (
	"errors"
	"fmt"
	"net/http"
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/yannick2009/yily/internal/domain/types"
	"github.com/yannick2009/yily/internal/env"
	"github.com/yannick2009/yily/internal/repository"
	"github.com/yannick2009/yily/internal/service"
)

// Test_codeFor_KnownSentinels exercises the whole sentinelCodes table, including
// wrapped errors, so any sentinel added to the mapping is covered automatically.
func Test_codeFor_KnownSentinels(t *testing.T) {
	for _, entry := range sentinelCodes {
		t.Run(string(entry.code), func(t *testing.T) {
			require.Equal(t, entry.code, codeFor(entry.err))
			require.Equal(t, entry.code, codeFor(fmt.Errorf("wrapped: %w", entry.err)))
		})
	}
}

func Test_codeFor_NilAndUnknown(t *testing.T) {
	require.Equal(t, ErrorCode(""), codeFor(nil))
	require.Equal(t, CodeInternal, codeFor(errors.New("unmapped error")))
}

func Test_httpStatus(t *testing.T) {
	tests := []struct {
		name string
		err  error
		want int
	}{
		// 401 Unauthorized
		{"invalid credentials", service.ErrInvalidCredentials, http.StatusUnauthorized},
		{"unauthorized", service.ErrUnauthorized, http.StatusUnauthorized},
		{"invalid setup token", service.ErrInvalidSetupToken, http.StatusUnauthorized},
		{"invalid recovery code", service.ErrInvalidRecoveryCode, http.StatusUnauthorized},
		{"session expired", service.ErrSessionExpired, http.StatusUnauthorized},
		{"session revoked", service.ErrSessionRevoked, http.StatusUnauthorized},
		{"pat expired", service.ErrPATExpired, http.StatusUnauthorized},
		{"pat revoked", service.ErrPATRevoked, http.StatusUnauthorized},
		{"totp required", service.ErrTOTPRequired, http.StatusUnauthorized},
		{"invalid totp code", service.ErrInvalidTOTPCode, http.StatusUnauthorized},

		// 403 Forbidden
		{"pat write forbidden", service.ErrPATWriteForbidden, http.StatusForbidden},

		// 409 Conflict
		{"variable name exists", repository.ErrVariableNameAlreadyExists, http.StatusConflict},
		{"tag name exists", repository.ErrTagNameAlreadyExists, http.StatusConflict},
		{"user already exists", repository.ErrUserAlreadyExists, http.StatusConflict},
		{"setup already done", service.ErrSetupAlreadyDone, http.StatusConflict},
		{"totp already enabled", service.ErrTOTPAlreadyEnabled, http.StatusConflict},

		// 429 Too Many Requests
		{"totp locked", service.ErrTOTPLocked, http.StatusTooManyRequests},

		// 400 Bad Request
		{"tag not in project", repository.ErrTagNotInProject, http.StatusBadRequest},
		{"invalid json", env.ErrInvalidJSONFormat, http.StatusBadRequest},
		{"invalid yaml", env.ErrInvalidYAMLFormat, http.StatusBadRequest},
		{"invalid env format", env.ErrInvalidEnvFileFormat, http.StatusBadRequest},
		{"unsupported file type", types.ErrUnsupportedFileType, http.StatusBadRequest},
		{"duplicate variable", env.ErrDuplicateVariableName, http.StatusBadRequest},
		{"weak password", service.ErrWeakPassword, http.StatusBadRequest},
		{"password too long", service.ErrPasswordTooLong, http.StatusBadRequest},
		{"password not complex", service.ErrPasswordNotComplex, http.StatusBadRequest},
		{"invalid pat name", service.ErrInvalidPATName, http.StatusBadRequest},
		{"invalid pat expiration", service.ErrInvalidPATExpiration, http.StatusBadRequest},
		{"invalid pat scope", service.ErrInvalidPATScope, http.StatusBadRequest},
		{"environment description too long", service.ErrEnvironmentDescriptionTooLong, http.StatusBadRequest},
		{"environment description invalid chars", service.ErrEnvironmentDescriptionInvalidChars, http.StatusBadRequest},
		{"invalid variable version", service.ErrInvalidVariableVersion, http.StatusBadRequest},
		{"duplicate variable selection", service.ErrDuplicateVariableSelection, http.StatusBadRequest},
		{"name too long", service.ErrNameTooLong, http.StatusBadRequest},
		{"name invalid chars", service.ErrInvalidNameChars, http.StatusBadRequest},
		{"name required", service.ErrNameRequired, http.StatusBadRequest},
		{"invalid email", service.ErrInvalidEmail, http.StatusBadRequest},
		{"current password required", service.ErrCurrentPasswordRequired, http.StatusBadRequest},
		{"invalid current password", service.ErrInvalidCurrentPassword, http.StatusBadRequest},
		{"no profile update", service.ErrNoProfileUpdate, http.StatusBadRequest},
		{"setup token not set", service.ErrSetupTokenNotSet, http.StatusBadRequest},
		{"totp not enabled", service.ErrTOTPNotEnabled, http.StatusBadRequest},

		// 404 Not Found
		{"project not found", repository.ErrProjectNotFound, http.StatusNotFound},
		{"environment not found", repository.ErrEnvironmentNotFound, http.StatusNotFound},
		{"variable not found", repository.ErrVariableNotFound, http.StatusNotFound},
		{"variable version not found", repository.ErrVariableVersionNotFound, http.StatusNotFound},
		{"tag not found", repository.ErrTagNotFound, http.StatusNotFound},
		{"user not found", repository.ErrUserNotFound, http.StatusNotFound},
		{"session not found", repository.ErrSessionNotFound, http.StatusNotFound},
		{"pat not found", repository.ErrPATNotFound, http.StatusNotFound},
		{"recovery unavailable", service.ErrRecoveryUnavailable, http.StatusNotFound},

		// 500 default
		{"unknown error", errors.New("boom"), http.StatusInternalServerError},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			require.Equal(t, tt.want, httpStatus(tt.err))
		})
	}
}
