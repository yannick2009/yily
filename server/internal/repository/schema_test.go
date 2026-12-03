package repository_test

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	"github.com/yannick2009/yily/internal/adapter"
	"github.com/yannick2009/yily/internal/domain/model"
	"github.com/yannick2009/yily/internal/domain/types"
	"github.com/yannick2009/yily/internal/id"
	"github.com/yannick2009/yily/internal/repository"
	"github.com/yannick2009/yily/internal/testutil"
	"gorm.io/gorm"
)

// modelTables lists every table created by the production migrations: the nine
// model tables plus the variable_tags many-to-many join table.
var modelTables = []string{
	"users",
	"sessions",
	"personal_access_tokens",
	"projects",
	"environments",
	"variables",
	"variable_versions",
	"tags",
	"audit_events",
	"variable_tags",
}

func Test_Migrate_CreatesEveryTableAndIsIdempotent(t *testing.T) {
	t.Parallel()

	db := testutil.NewDB(t)

	// NewDB already ran the production migration once; running it again must
	// leave the schema unchanged.
	require.NoError(t, adapter.Migrate(db))
	require.NoError(t, adapter.Migrate(db))

	var tables []string
	require.NoError(t, db.Table("sqlite_master").
		Where("type = ? AND name NOT LIKE ?", "table", "sqlite_%").
		Order("name").
		Pluck("name", &tables).Error)
	require.ElementsMatch(t, modelTables, tables)
}

func Test_Model_ForeignKeyRejectsOrphan(t *testing.T) {
	t.Parallel()

	db := testutil.NewDB(t)
	variables := repository.NewVariableRepository(db)

	err := variables.Create(context.Background(), &model.Variable{
		Name:          "ORPHAN",
		EnvironmentID: id.New(id.PrefixEnvironment),
	})
	require.ErrorIs(t, err, gorm.ErrForeignKeyViolated, "a variable with a missing environment must be rejected")
}

func Test_Models_BeforeCreate_AssignPrefixedIDs(t *testing.T) {
	t.Parallel()

	for _, tc := range idHookCases() {
		t.Run(tc.name, func(t *testing.T) {
			db := testutil.NewDB(t)

			got := tc.create(t, db, "")
			require.True(t, id.Match(tc.prefix, got.String()), "ID %q must carry the %s prefix", got, tc.prefix)
		})
	}
}

func Test_Models_BeforeCreate_PreserveSuppliedIDs(t *testing.T) {
	t.Parallel()

	for _, tc := range idHookCases() {
		t.Run(tc.name, func(t *testing.T) {
			db := testutil.NewDB(t)
			supplied := id.New(tc.prefix)

			got := tc.create(t, db, supplied)
			require.Equal(t, supplied, got, "BeforeCreate must not overwrite a caller-supplied ID")
		})
	}
}

// idHookCase describes one model whose BeforeCreate hook assigns its ID prefix.
type idHookCase struct {
	name   string
	prefix string
	create func(t *testing.T, db *gorm.DB, supplied id.ID) id.ID
}

// idHookCases returns one case per persisted model, each inserting a valid
// record through GORM (so the model hook runs) and returning the stored ID.
func idHookCases() []idHookCase {
	return []idHookCase{
		{
			name:   "User",
			prefix: id.PrefixUser,
			create: func(t *testing.T, db *gorm.DB, supplied id.ID) id.ID {
				user := &model.User{ID: supplied, Name: "Admin", Email: "admin@example.com", PasswordHash: "hash"}
				require.NoError(t, db.Create(user).Error)
				return user.ID
			},
		},
		{
			name:   "Session",
			prefix: id.PrefixSession,
			create: func(t *testing.T, db *gorm.DB, supplied id.ID) id.ID {
				user := mustCreateUser(t, db)
				now := time.Now()
				session := &model.Session{
					ID:             supplied,
					UserID:         user.ID,
					TokenHash:      strings.Repeat("a", 64),
					LastActivityAt: now,
					ExpiresAt:      now.Add(time.Hour),
				}
				require.NoError(t, db.Create(session).Error)
				return session.ID
			},
		},
		{
			name:   "PersonalAccessToken",
			prefix: id.PrefixPAT,
			create: func(t *testing.T, db *gorm.DB, supplied id.ID) id.ID {
				user := mustCreateUser(t, db)
				pat := &model.PersonalAccessToken{
					ID:        supplied,
					UserID:    user.ID,
					Name:      "cli",
					Scope:     types.PATScopeRead,
					TokenHash: strings.Repeat("b", 64),
				}
				require.NoError(t, db.Create(pat).Error)
				return pat.ID
			},
		},
		{
			name:   "Project",
			prefix: id.PrefixProject,
			create: func(t *testing.T, db *gorm.DB, supplied id.ID) id.ID {
				project := &model.Project{ID: supplied, Name: "project"}
				require.NoError(t, db.Create(project).Error)
				return project.ID
			},
		},
		{
			name:   "Environment",
			prefix: id.PrefixEnvironment,
			create: func(t *testing.T, db *gorm.DB, supplied id.ID) id.ID {
				project := mustCreateProject(t, db)
				environment := &model.Environment{ID: supplied, Name: "default", ProjectID: project.ID}
				require.NoError(t, db.Create(environment).Error)
				return environment.ID
			},
		},
		{
			name:   "Variable",
			prefix: id.PrefixVariable,
			create: func(t *testing.T, db *gorm.DB, supplied id.ID) id.ID {
				environment := mustCreateEnvironment(t, db)
				variable := &model.Variable{ID: supplied, Name: "API_KEY", EnvironmentID: environment.ID}
				require.NoError(t, db.Create(variable).Error)
				return variable.ID
			},
		},
		{
			name:   "VariableVersion",
			prefix: id.PrefixVersion,
			create: func(t *testing.T, db *gorm.DB, supplied id.ID) id.ID {
				variable := mustCreateVariable(t, db)
				version := &model.VariableVersion{ID: supplied, VariableID: variable.ID, Version: 1, Value: "secret", Active: true}
				require.NoError(t, db.Create(version).Error)
				return version.ID
			},
		},
		{
			name:   "Tag",
			prefix: id.PrefixTag,
			create: func(t *testing.T, db *gorm.DB, supplied id.ID) id.ID {
				project := mustCreateProject(t, db)
				tag := &model.Tag{ID: supplied, Name: "backend", ProjectID: project.ID}
				require.NoError(t, db.Create(tag).Error)
				return tag.ID
			},
		},
		{
			name:   "AuditEvent",
			prefix: id.PrefixAudit,
			create: func(t *testing.T, db *gorm.DB, supplied id.ID) id.ID {
				event := &model.AuditEvent{
					ID:           supplied,
					ActorType:    string(types.ActorTypeSystem),
					Action:       string(types.ActionCreated),
					ResourceType: string(types.ResourceProject),
				}
				require.NoError(t, db.Create(event).Error)
				return event.ID
			},
		},
	}
}

func mustCreateUser(t *testing.T, db *gorm.DB) *model.User {
	t.Helper()
	user := &model.User{Name: "Admin", Email: "admin@example.com", PasswordHash: "hash"}
	require.NoError(t, db.Create(user).Error)
	return user
}

func mustCreateProject(t *testing.T, db *gorm.DB) *model.Project {
	t.Helper()
	project := &model.Project{Name: "project"}
	require.NoError(t, db.Create(project).Error)
	return project
}

func mustCreateEnvironment(t *testing.T, db *gorm.DB) *model.Environment {
	t.Helper()
	project := mustCreateProject(t, db)
	environment := &model.Environment{Name: "default", ProjectID: project.ID}
	require.NoError(t, db.Create(environment).Error)
	return environment
}

func mustCreateVariable(t *testing.T, db *gorm.DB) *model.Variable {
	t.Helper()
	environment := mustCreateEnvironment(t, db)
	variable := &model.Variable{Name: "API_KEY", EnvironmentID: environment.ID}
	require.NoError(t, db.Create(variable).Error)
	return variable
}
