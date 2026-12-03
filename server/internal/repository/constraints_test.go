package repository_test

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	"github.com/yannick2009/yily/internal/domain/model"
	"github.com/yannick2009/yily/internal/domain/types"
	"github.com/yannick2009/yily/internal/repository"
	"github.com/yannick2009/yily/internal/testutil"
	"gorm.io/gorm"
)

func Test_VariableRepository_Create_EnforcesUniqueNamePerEnvironment(t *testing.T) {
	t.Parallel()

	db := testutil.NewDB(t)
	fx := testutil.NewFixtures(t, db)
	ctx := context.Background()

	project := fx.Project()
	environment := project.Environments[0]
	otherEnvironment := fx.Environment(project.ID, "staging")

	fx.Variable(environment.ID, "API_KEY", "one")
	// The same name in another environment is allowed.
	fx.Variable(otherEnvironment.ID, "API_KEY", "two")

	err := fx.Variables.Create(ctx, &model.Variable{Name: "API_KEY", EnvironmentID: environment.ID})
	require.ErrorIs(t, err, repository.ErrVariableNameAlreadyExists)
}

func Test_VariableRepository_SetName_RejectsDuplicateNameInEnvironment(t *testing.T) {
	t.Parallel()

	db := testutil.NewDB(t)
	fx := testutil.NewFixtures(t, db)
	ctx := context.Background()

	environment := fx.Project().Environments[0]
	fx.Variable(environment.ID, "API_KEY", "one")
	dbURL := fx.Variable(environment.ID, "DB_URL", "two")

	err := fx.Variables.SetName(ctx, dbURL.ID, "API_KEY")
	require.ErrorIs(t, err, repository.ErrVariableNameAlreadyExists)
}

func Test_TagRepository_Create_EnforcesUniqueNamePerProject(t *testing.T) {
	t.Parallel()

	db := testutil.NewDB(t)
	fx := testutil.NewFixtures(t, db)
	ctx := context.Background()

	project := fx.Project()
	otherProject := fx.ProjectNamed("other")

	fx.Tag(project.ID, "backend")
	// The same name in another project is allowed.
	fx.Tag(otherProject.ID, "backend")

	err := fx.Tags.Create(ctx, &model.Tag{Name: "backend", ProjectID: project.ID})
	require.ErrorIs(t, err, repository.ErrTagNameAlreadyExists)
}

func Test_VariableVersionRepository_Create_RejectsDuplicateVersion(t *testing.T) {
	t.Parallel()

	db := testutil.NewDB(t)
	fx := testutil.NewFixtures(t, db)
	ctx := context.Background()

	environment := fx.Project().Environments[0]
	variable := fx.Variable(environment.ID, "API_KEY", "one") // persists version 1

	err := fx.Versions.Create(ctx, &model.VariableVersion{
		VariableID: variable.ID,
		Version:    1,
		Value:      "duplicate",
		Active:     true,
	})
	require.ErrorIs(t, err, repository.ErrDuplicateVersion)
}

func Test_UserRepository_Create_RejectsSecondAdmin(t *testing.T) {
	t.Parallel()

	db := testutil.NewDB(t)
	users := repository.NewUserRepository(db)
	ctx := context.Background()

	first := &model.User{Name: "Admin", Email: "admin@example.com", PasswordHash: "hash"}
	require.NoError(t, users.Create(ctx, first))

	second := &model.User{Name: "Other", Email: "other@example.com", PasswordHash: "hash"}
	require.ErrorIs(t, users.Create(ctx, second), repository.ErrUserAlreadyExists)
}

func Test_UserEmail_HasUniqueIndex(t *testing.T) {
	t.Parallel()

	db := testutil.NewDB(t)

	first := &model.User{Name: "Admin", Email: "admin@example.com", PasswordHash: "hash"}
	require.NoError(t, db.Create(first).Error)

	duplicate := &model.User{Name: "Other", Email: "admin@example.com", PasswordHash: "hash"}
	require.ErrorIs(t, db.Create(duplicate).Error, gorm.ErrDuplicatedKey)
}

func Test_SessionRepository_Create_RejectsDuplicateTokenHash(t *testing.T) {
	t.Parallel()

	db := testutil.NewDB(t)
	fx := testutil.NewFixtures(t, db)
	user := fx.User()
	sessions := repository.NewSessionRepository(db)
	ctx := context.Background()

	now := time.Now()
	first := &model.Session{
		UserID:         user.ID,
		TokenHash:      strings.Repeat("a", 64),
		LastActivityAt: now,
		ExpiresAt:      now.Add(time.Hour),
	}
	require.NoError(t, sessions.Create(ctx, first))

	duplicate := &model.Session{
		UserID:         user.ID,
		TokenHash:      strings.Repeat("a", 64),
		LastActivityAt: now,
		ExpiresAt:      now.Add(time.Hour),
	}
	require.ErrorIs(t, sessions.Create(ctx, duplicate), gorm.ErrDuplicatedKey)
}

func Test_PATRepository_Create_RejectsDuplicateTokenHash(t *testing.T) {
	t.Parallel()

	db := testutil.NewDB(t)
	fx := testutil.NewFixtures(t, db)
	user := fx.User()
	pats := repository.NewPATRepository(db)
	ctx := context.Background()

	first := &model.PersonalAccessToken{
		UserID:    user.ID,
		Name:      "cli",
		Scope:     types.PATScopeRead,
		TokenHash: strings.Repeat("b", 64),
	}
	require.NoError(t, pats.Create(ctx, first))

	duplicate := &model.PersonalAccessToken{
		UserID:    user.ID,
		Name:      "other",
		Scope:     types.PATScopeWrite,
		TokenHash: strings.Repeat("b", 64),
	}
	require.ErrorIs(t, pats.Create(ctx, duplicate), gorm.ErrDuplicatedKey)
}
