package authctx_test

import (
	"context"
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/yannick2009/yily/internal/authctx"
	"github.com/yannick2009/yily/internal/domain/model"
	"github.com/yannick2009/yily/internal/domain/types"
	"github.com/yannick2009/yily/internal/id"
)

func Test_AuthContext_IdentityRoundTrip(t *testing.T) {
	t.Parallel()

	user := &model.User{ID: id.New(id.PrefixUser), Name: "Admin", Email: "admin@example.com"}
	session := &model.Session{ID: id.New(id.PrefixSession)}

	ctx := authctx.WithAuthenticatedIdentity(context.Background(), user, session)

	gotUser, ok := authctx.AuthenticatedUserFromContext(ctx)
	require.True(t, ok)
	require.Equal(t, user, gotUser)

	gotSession, ok := authctx.AuthenticatedSessionFromContext(ctx)
	require.True(t, ok)
	require.Equal(t, session, gotSession)

	_, ok = authctx.AuthenticatedPATFromContext(ctx)
	require.False(t, ok, "an identity context carries no PAT")
}

func Test_AuthContext_PATRoundTrip(t *testing.T) {
	t.Parallel()

	user := &model.User{ID: id.New(id.PrefixUser), Name: "Admin"}
	pat := &model.PersonalAccessToken{ID: id.New(id.PrefixPAT), Name: "CI", Scope: types.PATScopeRead}

	ctx := authctx.WithAuthenticatedPAT(context.Background(), user, pat)

	gotUser, ok := authctx.AuthenticatedUserFromContext(ctx)
	require.True(t, ok)
	require.Equal(t, user, gotUser)

	gotPAT, ok := authctx.AuthenticatedPATFromContext(ctx)
	require.True(t, ok)
	require.Equal(t, pat, gotPAT)

	_, ok = authctx.AuthenticatedSessionFromContext(ctx)
	require.False(t, ok, "a PAT context carries no session")
}

func Test_AuthContext_EmptyContext(t *testing.T) {
	t.Parallel()

	ctx := context.Background()

	_, ok := authctx.AuthenticatedUserFromContext(ctx)
	require.False(t, ok)
	_, ok = authctx.AuthenticatedSessionFromContext(ctx)
	require.False(t, ok)
	_, ok = authctx.AuthenticatedPATFromContext(ctx)
	require.False(t, ok)

	scope, ok := authctx.AuthenticatedScopeFromContext(ctx)
	require.False(t, ok)
	require.Empty(t, scope)
}

func Test_AuthContext_ScopeResolution(t *testing.T) {
	t.Parallel()

	user := &model.User{ID: id.New(id.PrefixUser)}
	session := &model.Session{ID: id.New(id.PrefixSession)}

	// A session (super admin UI) implicitly grants write access.
	scope, ok := authctx.AuthenticatedScopeFromContext(
		authctx.WithAuthenticatedIdentity(context.Background(), user, session))
	require.True(t, ok)
	require.Equal(t, types.PATScopeWrite, scope)

	// A read-scope PAT wins over the session when both are present.
	pat := &model.PersonalAccessToken{ID: id.New(id.PrefixPAT), Scope: types.PATScopeRead}
	ctx := authctx.WithAuthenticatedIdentity(context.Background(), user, session)
	ctx = authctx.WithAuthenticatedPAT(ctx, user, pat)
	scope, ok = authctx.AuthenticatedScopeFromContext(ctx)
	require.True(t, ok)
	require.Equal(t, types.PATScopeRead, scope)
}

func Test_AuthContext_ActorPrecedence(t *testing.T) {
	t.Parallel()

	user := &model.User{ID: id.New(id.PrefixUser), Name: "Admin"}
	session := &model.Session{ID: id.New(id.PrefixSession)}
	pat := &model.PersonalAccessToken{ID: id.New(id.PrefixPAT), Name: "CI"}

	// An empty context resolves to the system actor.
	actor := authctx.ActorFromContext(context.Background())
	require.Equal(t, types.ActorTypeSystem, actor.Type)
	require.Empty(t, actor.ID)
	require.Empty(t, actor.Name)

	// A session resolves to the super admin user.
	actor = authctx.ActorFromContext(authctx.WithAuthenticatedIdentity(context.Background(), user, session))
	require.Equal(t, types.ActorTypeUser, actor.Type)
	require.Equal(t, user.ID, actor.ID)
	require.Equal(t, "Admin", actor.Name)

	// A PAT takes precedence over the session user.
	ctx := authctx.WithAuthenticatedIdentity(context.Background(), user, session)
	ctx = authctx.WithAuthenticatedPAT(ctx, user, pat)
	actor = authctx.ActorFromContext(ctx)
	require.Equal(t, types.ActorTypeToken, actor.Type)
	require.Equal(t, pat.ID, actor.ID)
	require.Equal(t, "CI", actor.Name)
}
