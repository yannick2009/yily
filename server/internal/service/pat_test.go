package service_test

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	"github.com/yannick2009/yily/internal/crypto"
	"github.com/yannick2009/yily/internal/domain/model"
	"github.com/yannick2009/yily/internal/domain/types"
	"github.com/yannick2009/yily/internal/id"
	"github.com/yannick2009/yily/internal/repository"
	"github.com/yannick2009/yily/internal/service"
	"github.com/yannick2009/yily/internal/testutil"
	"gorm.io/gorm"
)

// patEnv wires a real repository-backed PATService against an isolated SQLite
// database, a recording audit service and a fake clock.
type patEnv struct {
	svc   service.PATService
	db    *gorm.DB
	users repository.UserRepository
	pats  repository.PATRepository
	audit *testutil.RecordingAudit
	clock *testutil.FakeClock
}

// newPATEnv builds a PATService with an injected fake clock (shared with the
// auth tests' startTime) and a recording audit service.
func newPATEnv(t *testing.T) *patEnv {
	t.Helper()

	db := testutil.NewDB(t)
	users := repository.NewUserRepository(db)
	pats := repository.NewPATRepository(db)
	audit := testutil.NewRecordingAudit()
	clock := testutil.NewFakeClock(startTime)

	svc := service.NewPATServiceWithConfig(users, pats, audit, service.PATConfig{NowFunc: clock.Now})
	return &patEnv{svc: svc, db: db, users: users, pats: pats, audit: audit, clock: clock}
}

// seedAdmin persists the single Super Admin and returns it.
func (e *patEnv) seedAdmin(t *testing.T) *model.User {
	t.Helper()

	user := &model.User{Name: "Admin", Email: "admin@example.com", PasswordHash: "hash"}
	require.NoError(t, e.users.Create(context.Background(), user))
	return user
}

// seedOtherUser bypasses the single-admin repository check to persist a second
// user, so ownership isolation can be exercised.
func (e *patEnv) seedOtherUser(t *testing.T) *model.User {
	t.Helper()

	user := &model.User{Name: "Other", Email: "other@example.com", PasswordHash: "hash"}
	require.NoError(t, e.db.Create(user).Error)
	return user
}

func Test_PATService_Create_ReadScopeNonExpiring(t *testing.T) {
	ctx := context.Background()
	e := newPATEnv(t)
	user := e.seedAdmin(t)

	raw, pat, err := e.svc.Create(ctx, user.ID, "  read-token  ", types.PATScopeRead, 0)
	require.NoError(t, err)

	require.True(t, strings.HasPrefix(raw, crypto.PATPrefix), "raw token must carry the yily_ prefix")
	require.Equal(t, "read-token", pat.Name, "name must be trimmed")
	require.Equal(t, types.PATScopeRead, pat.Scope)
	require.Nil(t, pat.ExpiresAt, "read scope + ttl=0 must be non-expiring")

	// Only the SHA-256 hash is stored, never the raw token.
	require.Equal(t, crypto.HashToken(raw), pat.TokenHash)
	require.NotEqual(t, raw, pat.TokenHash)

	stored, err := e.pats.GetByID(ctx, pat.ID)
	require.NoError(t, err)
	require.Equal(t, crypto.HashToken(raw), stored.TokenHash)
	require.Nil(t, stored.ExpiresAt)
}

func Test_PATService_Create_WriteScopeDefaultExpiry(t *testing.T) {
	ctx := context.Background()
	e := newPATEnv(t)
	user := e.seedAdmin(t)

	raw, pat, err := e.svc.Create(ctx, user.ID, "write", types.PATScopeWrite, 0)
	require.NoError(t, err)
	require.True(t, strings.HasPrefix(raw, crypto.PATPrefix))
	require.NotNil(t, pat.ExpiresAt, "write scope + ttl=0 must fall back to the default TTL")
	require.Equal(t, startTime.Add(service.DefaultPATTTL), *pat.ExpiresAt)

	stored, err := e.pats.GetByID(ctx, pat.ID)
	require.NoError(t, err)
	require.NotNil(t, stored.ExpiresAt)
	require.Equal(t, startTime.Add(service.DefaultPATTTL), *stored.ExpiresAt)
}

func Test_PATService_Create_AllowedTTLs(t *testing.T) {
	ctx := context.Background()
	e := newPATEnv(t)
	user := e.seedAdmin(t)

	for _, days := range service.AllowedPATTTLDays {
		ttl := time.Duration(days) * 24 * time.Hour
		_, pat, err := e.svc.Create(ctx, user.ID, "tok", types.PATScopeRead, ttl)
		require.NoError(t, err)
		require.NotNil(t, pat.ExpiresAt)
		require.Equal(t, startTime.Add(ttl), *pat.ExpiresAt, "%d-day TTL must be accepted", days)
	}
}

func Test_PATService_Create_InvalidTTL(t *testing.T) {
	ctx := context.Background()
	e := newPATEnv(t)
	user := e.seedAdmin(t)

	_, _, err := e.svc.Create(ctx, user.ID, "tok", types.PATScopeRead, -time.Hour)
	require.ErrorIs(t, err, service.ErrInvalidPATExpiration)

	_, _, err = e.svc.Create(ctx, user.ID, "tok", types.PATScopeRead, 91*24*time.Hour)
	require.ErrorIs(t, err, service.ErrInvalidPATExpiration)

	require.Zero(t, e.patCount(t), "no rejected create may persist a PAT row")
}

func Test_PATService_Create_InvalidScope(t *testing.T) {
	ctx := context.Background()
	e := newPATEnv(t)
	user := e.seedAdmin(t)

	for _, scope := range []types.PATScope{"", "admin", "READ"} {
		_, _, err := e.svc.Create(ctx, user.ID, "tok", scope, 0)
		require.ErrorIs(t, err, service.ErrInvalidPATScope)
	}

	require.Zero(t, e.patCount(t))
}

func Test_PATService_Create_InvalidName(t *testing.T) {
	ctx := context.Background()
	e := newPATEnv(t)
	user := e.seedAdmin(t)

	for _, name := range []string{"", "   ", "\t\n"} {
		_, _, err := e.svc.Create(ctx, user.ID, name, types.PATScopeRead, 0)
		require.ErrorIs(t, err, service.ErrInvalidPATName)
	}

	require.Zero(t, e.patCount(t))
}

func Test_PATService_Create_UnknownUser(t *testing.T) {
	ctx := context.Background()
	e := newPATEnv(t)

	unknown := id.New(id.PrefixUser)
	_, _, err := e.svc.Create(ctx, unknown, "tok", types.PATScopeRead, 0)
	require.ErrorIs(t, err, repository.ErrUserNotFound)

	count, err := e.pats.CountActiveByUserID(ctx, unknown)
	require.NoError(t, err)
	require.Zero(t, count, "an unknown user must leave no PAT row")
}

func Test_PATService_Create_AuditEvent(t *testing.T) {
	ctx := context.Background()
	e := newPATEnv(t)
	user := e.seedAdmin(t)

	_, pat, err := e.svc.Create(ctx, user.ID, "ci", types.PATScopeRead, 7*24*time.Hour)
	require.NoError(t, err)

	events := e.audit.Events()
	require.Len(t, events, 1)
	require.Equal(t, string(types.ActionCreated), events[0].Action)
	require.Equal(t, string(types.ResourceToken), events[0].ResourceType)
	require.Equal(t, pat.ID, events[0].ResourceID)
	require.Equal(t, "ci", events[0].ResourceName)

	var meta map[string]string
	require.NoError(t, json.Unmarshal([]byte(events[0].Metadata), &meta))
	require.Equal(t, string(types.PATScopeRead), meta["scope"])
	require.NotEmpty(t, meta["expires_at"])
}

func Test_PATService_Validate_Valid(t *testing.T) {
	ctx := context.Background()
	e := newPATEnv(t)
	user := e.seedAdmin(t)

	raw, pat, err := e.svc.Create(ctx, user.ID, "cli", types.PATScopeRead, 0)
	require.NoError(t, err)
	require.Nil(t, pat.LastUsedAt, "a fresh PAT has no LastUsedAt")

	e.clock.Advance(time.Hour)

	gotUser, gotPat, err := e.svc.Validate(ctx, raw)
	require.NoError(t, err)
	require.Equal(t, user.ID, gotUser.ID)
	require.Equal(t, pat.ID, gotPat.ID)
	require.NotNil(t, gotPat.LastUsedAt)
	require.Equal(t, startTime.Add(time.Hour), *gotPat.LastUsedAt)

	stored, err := e.pats.GetByID(ctx, pat.ID)
	require.NoError(t, err)
	require.NotNil(t, stored.LastUsedAt)
	require.Equal(t, startTime.Add(time.Hour), *stored.LastUsedAt)
}

func Test_PATService_Validate_MalformedTokens(t *testing.T) {
	ctx := context.Background()
	e := newPATEnv(t)
	e.seedAdmin(t)

	tests := []struct {
		name  string
		token string
	}{
		{"empty", ""},
		{"whitespace", "   "},
		{"missing prefix", "not-a-yily-token"},
		{"bare prefix", crypto.PATPrefix},
		{"unknown hash", "yily_unknownhash"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			user, pat, err := e.svc.Validate(ctx, tt.token)
			require.ErrorIs(t, err, service.ErrUnauthorized)
			require.Nil(t, user)
			require.Nil(t, pat)
		})
	}
}

func Test_PATService_Validate_Revoked(t *testing.T) {
	ctx := context.Background()
	e := newPATEnv(t)
	user := e.seedAdmin(t)

	raw, pat, err := e.svc.Create(ctx, user.ID, "ci", types.PATScopeRead, 0)
	require.NoError(t, err)
	require.NoError(t, e.svc.Revoke(ctx, user.ID, pat.ID))

	_, _, err = e.svc.Validate(ctx, raw)
	require.ErrorIs(t, err, service.ErrPATRevoked)
}

func Test_PATService_Validate_ExpiryBoundary(t *testing.T) {
	ctx := context.Background()
	e := newPATEnv(t)
	user := e.seedAdmin(t)

	raw, _, err := e.svc.Create(ctx, user.ID, "exp", types.PATScopeRead, 24*time.Hour)
	require.NoError(t, err)

	e.clock.Advance(24*time.Hour - time.Nanosecond)
	_, _, err = e.svc.Validate(ctx, raw)
	require.NoError(t, err, "one nanosecond before ExpiresAt the PAT is still valid")

	e.clock.Advance(time.Nanosecond)
	_, _, err = e.svc.Validate(ctx, raw)
	require.ErrorIs(t, err, service.ErrPATExpired, "at exactly ExpiresAt the PAT is expired")
}

func Test_PATService_Validate_DeletedUser(t *testing.T) {
	ctx := context.Background()
	e := newPATEnv(t)
	user := e.seedAdmin(t)

	raw, _, err := e.svc.Create(ctx, user.ID, "ci", types.PATScopeRead, 0)
	require.NoError(t, err)

	// Deleting the user cascades to its PATs; the token must now be refused.
	require.NoError(t, e.db.Delete(&model.User{ID: user.ID}).Error)

	_, _, err = e.svc.Validate(ctx, raw)
	require.ErrorIs(t, err, service.ErrUnauthorized)
}

func Test_PATService_Rotate_ReplacesAndRevokes(t *testing.T) {
	ctx := context.Background()
	e := newPATEnv(t)
	user := e.seedAdmin(t)

	raw1, pat1, err := e.svc.Create(ctx, user.ID, "ci", types.PATScopeWrite, 7*24*time.Hour)
	require.NoError(t, err)

	e.clock.Advance(time.Hour)

	raw2, pat2, err := e.svc.Rotate(ctx, user.ID, pat1.ID, 30*24*time.Hour)
	require.NoError(t, err)
	require.NotEqual(t, raw1, raw2, "rotation must issue a fresh raw token")
	require.NotEqual(t, pat1.ID, pat2.ID)
	require.Equal(t, pat1.Name, pat2.Name, "replacement keeps the name")
	require.Equal(t, pat1.Scope, pat2.Scope, "replacement keeps the scope")
	require.NotNil(t, pat2.ExpiresAt)
	require.Equal(t, startTime.Add(time.Hour).Add(30*24*time.Hour), *pat2.ExpiresAt)

	// The old PAT is immediately revoked and its token stops authenticating.
	old, err := e.pats.GetByID(ctx, pat1.ID)
	require.NoError(t, err)
	require.NotNil(t, old.RevokedAt)
	require.Equal(t, startTime.Add(time.Hour), *old.RevokedAt)

	_, _, err = e.svc.Validate(ctx, raw1)
	require.ErrorIs(t, err, service.ErrPATRevoked)
}

func Test_PATService_Rotate_NotFoundAndForeign(t *testing.T) {
	ctx := context.Background()
	e := newPATEnv(t)
	user := e.seedAdmin(t)

	_, _, err := e.svc.Rotate(ctx, user.ID, id.New(id.PrefixPAT), 0)
	require.ErrorIs(t, err, repository.ErrPATNotFound)

	other := e.seedOtherUser(t)
	_, foreign, err := e.svc.Create(ctx, other.ID, "other-tok", types.PATScopeRead, 0)
	require.NoError(t, err)

	_, _, err = e.svc.Rotate(ctx, user.ID, foreign.ID, 0)
	require.ErrorIs(t, err, repository.ErrPATNotFound)

	// The foreign PAT is untouched.
	stored, err := e.pats.GetByID(ctx, foreign.ID)
	require.NoError(t, err)
	require.Nil(t, stored.RevokedAt)
}

func Test_PATService_Rotate_TTLValidation(t *testing.T) {
	ctx := context.Background()
	e := newPATEnv(t)
	user := e.seedAdmin(t)

	_, write, err := e.svc.Create(ctx, user.ID, "write", types.PATScopeWrite, 7*24*time.Hour)
	require.NoError(t, err)
	_, read, err := e.svc.Create(ctx, user.ID, "read", types.PATScopeRead, 0)
	require.NoError(t, err)

	// Write-scoped ttl=0 falls back to the default TTL.
	_, replacement, err := e.svc.Rotate(ctx, user.ID, write.ID, 0)
	require.NoError(t, err)
	require.NotNil(t, replacement.ExpiresAt)
	require.Equal(t, startTime.Add(service.DefaultPATTTL), *replacement.ExpiresAt)

	// Invalid TTLs are rejected before any lookup.
	_, _, err = e.svc.Rotate(ctx, user.ID, read.ID, -time.Hour)
	require.ErrorIs(t, err, service.ErrInvalidPATExpiration)
	_, _, err = e.svc.Rotate(ctx, user.ID, read.ID, 91*24*time.Hour)
	require.ErrorIs(t, err, service.ErrInvalidPATExpiration)
}

func Test_PATService_Rotate_AlreadyRevoked(t *testing.T) {
	ctx := context.Background()
	e := newPATEnv(t)
	user := e.seedAdmin(t)

	_, pat, err := e.svc.Create(ctx, user.ID, "ci", types.PATScopeRead, 0)
	require.NoError(t, err)
	require.NoError(t, e.svc.Revoke(ctx, user.ID, pat.ID))

	// The service refuses to rotate an already-revoked PAT (it does not issue a
	// replacement for a dead token).
	_, _, err = e.svc.Rotate(ctx, user.ID, pat.ID, 0)
	require.ErrorIs(t, err, service.ErrPATRevoked)
}

func Test_PATService_Rotate_AuditEvents(t *testing.T) {
	ctx := context.Background()
	e := newPATEnv(t)
	user := e.seedAdmin(t)

	_, pat, err := e.svc.Create(ctx, user.ID, "ci", types.PATScopeWrite, 7*24*time.Hour)
	require.NoError(t, err)

	e.audit.Reset()

	_, replacement, err := e.svc.Rotate(ctx, user.ID, pat.ID, 30*24*time.Hour)
	require.NoError(t, err)

	events := e.audit.Events()
	require.Len(t, events, 2)
	require.Equal(t, string(types.ActionRotated), events[0].Action)
	require.Equal(t, pat.ID, events[0].ResourceID)
	require.Equal(t, string(types.ActionCreated), events[1].Action)
	require.Equal(t, replacement.ID, events[1].ResourceID)
}

func Test_PATService_Revoke_IdempotentAndNotFound(t *testing.T) {
	ctx := context.Background()
	e := newPATEnv(t)
	user := e.seedAdmin(t)

	_, pat, err := e.svc.Create(ctx, user.ID, "ci", types.PATScopeRead, 0)
	require.NoError(t, err)

	require.NoError(t, e.svc.Revoke(ctx, user.ID, pat.ID))
	stored, err := e.pats.GetByID(ctx, pat.ID)
	require.NoError(t, err)
	require.NotNil(t, stored.RevokedAt)
	require.Equal(t, startTime, *stored.RevokedAt)

	// A second revoke is idempotent and keeps the original timestamp.
	require.NoError(t, e.svc.Revoke(ctx, user.ID, pat.ID))
	stored, err = e.pats.GetByID(ctx, pat.ID)
	require.NoError(t, err)
	require.Equal(t, startTime, *stored.RevokedAt)

	require.ErrorIs(t, e.svc.Revoke(ctx, user.ID, id.New(id.PrefixPAT)), repository.ErrPATNotFound)

	other := e.seedOtherUser(t)
	_, foreign, err := e.svc.Create(ctx, other.ID, "other-tok", types.PATScopeRead, 0)
	require.NoError(t, err)
	require.ErrorIs(t, e.svc.Revoke(ctx, user.ID, foreign.ID), repository.ErrPATNotFound)
}

func Test_PATService_Revoke_AuditOnlyWhenOwned(t *testing.T) {
	ctx := context.Background()
	e := newPATEnv(t)
	user := e.seedAdmin(t)

	_, pat, err := e.svc.Create(ctx, user.ID, "ci", types.PATScopeRead, 0)
	require.NoError(t, err)

	e.audit.Reset()

	require.NoError(t, e.svc.Revoke(ctx, user.ID, pat.ID))
	events := e.audit.Events()
	require.Len(t, events, 1)
	require.Equal(t, string(types.ActionRevoked), events[0].Action)
	require.Equal(t, pat.ID, events[0].ResourceID)

	// Unknown and foreign IDs fail and emit no audit event.
	e.audit.Reset()
	require.ErrorIs(t, e.svc.Revoke(ctx, user.ID, id.New(id.PrefixPAT)), repository.ErrPATNotFound)
	require.Empty(t, e.audit.Events())

	other := e.seedOtherUser(t)
	_, foreign, err := e.svc.Create(ctx, other.ID, "other-tok", types.PATScopeRead, 0)
	require.NoError(t, err)

	e.audit.Reset()
	require.ErrorIs(t, e.svc.Revoke(ctx, user.ID, foreign.ID), repository.ErrPATNotFound)
	require.Empty(t, e.audit.Events())
}

func Test_PATService_GetAll_OwnOnlyNewestFirst(t *testing.T) {
	ctx := context.Background()
	e := newPATEnv(t)
	user := e.seedAdmin(t)

	raw1, pat1, err := e.svc.Create(ctx, user.ID, "first", types.PATScopeRead, 0)
	require.NoError(t, err)

	e.clock.Advance(time.Hour)
	raw2, pat2, err := e.svc.Create(ctx, user.ID, "second", types.PATScopeWrite, 7*24*time.Hour)
	require.NoError(t, err)

	other := e.seedOtherUser(t)
	rawOther, _, err := e.svc.Create(ctx, other.ID, "other-tok", types.PATScopeRead, 0)
	require.NoError(t, err)

	got, err := e.svc.GetAll(ctx, user.ID)
	require.NoError(t, err)
	require.Len(t, got, 2, "only the user's PATs are returned")

	require.Equal(t, pat2.ID, got[0].ID, "newest first")
	require.Equal(t, pat1.ID, got[1].ID)

	// No raw token or foreign token is exposed; the stored field is the hash.
	require.Equal(t, crypto.HashToken(raw2), got[0].TokenHash)
	require.Equal(t, crypto.HashToken(raw1), got[1].TokenHash)
	require.NotEqual(t, raw2, got[0].TokenHash)

	data, err := json.Marshal(got)
	require.NoError(t, err)
	require.NotContains(t, string(data), "token_hash")
	require.NotContains(t, string(data), raw1)
	require.NotContains(t, string(data), raw2)
	require.NotContains(t, string(data), rawOther)
}

// patCount returns the total number of PAT rows in the database.
func (e *patEnv) patCount(t *testing.T) int64 {
	t.Helper()

	var count int64
	require.NoError(t, e.db.Model(&model.PersonalAccessToken{}).Count(&count).Error)
	return count
}
