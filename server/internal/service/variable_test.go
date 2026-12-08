package service_test

import (
	"context"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/yannick2009/yily/internal/domain/model"
	"github.com/yannick2009/yily/internal/domain/types"
	"github.com/yannick2009/yily/internal/id"
	"github.com/yannick2009/yily/internal/repository"
	"github.com/yannick2009/yily/internal/service"
	"github.com/yannick2009/yily/internal/testutil"
	"gorm.io/gorm"
)

func Test_VariableService_Create_NormalizesName(t *testing.T) {
	t.Parallel()

	fx, variables, _ := newVariableService(t)
	ctx := context.Background()
	environment := fx.Project().Environments[0]

	tests := []struct {
		name  string
		input string
		want  string
	}{
		{"surrounding spaces", " my var ", "MY_VAR"},
		{"tab", "my\tother", "MY_OTHER"},
		{"multiple spaces", "my   third", "MY_THIRD"},
		{"already normalized", "already_normalized", "ALREADY_NORMALIZED"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			variable, err := variables.Create(ctx, environment.ID, tt.input, "")
			require.NoError(t, err)
			require.Equal(t, tt.want, variable.Name)
		})
	}

	// normalizeVariableName preserves hyphens, but validateVariableName rejects
	// them; if the hyphen had been folded into an underscore the create would
	// have succeeded.
	t.Run("hyphens are preserved and rejected", func(t *testing.T) {
		_, err := variables.Create(ctx, environment.ID, "my-var", "")
		require.ErrorIs(t, err, service.ErrInvalidNameChars)
	})
}

func Test_VariableService_Create_StoresEncryptedFirstVersion(t *testing.T) {
	t.Parallel()

	fx, variables, audit := newVariableService(t)
	ctx := context.Background()
	environment := fx.Project().Environments[0]

	variable, err := variables.Create(ctx, environment.ID, "API_KEY", "super-secret-value")
	require.NoError(t, err)
	require.True(t, id.Match(id.PrefixVariable, variable.ID.String()))
	require.Equal(t, "API_KEY", variable.Name)
	require.Equal(t, environment.ID, variable.EnvironmentID)

	// The raw row must hold a v1 envelope and never the plaintext.
	version := rawActiveVersion(t, fx.DB, variable.ID)
	require.Equal(t, 1, version.Version)
	require.True(t, version.Active)
	require.True(t, strings.HasPrefix(version.Value, "v1:"))
	require.NotContains(t, version.Value, "super-secret-value")

	value, err := variables.GetValue(ctx, variable.ID)
	require.NoError(t, err)
	require.Equal(t, "super-secret-value", value)

	events := audit.Events()
	require.Len(t, events, 2)
	requireVariableAudit(t, events[0], types.ActionCreated, variable.ID, "API_KEY")
	requireVariableAudit(t, events[1], types.ActionRevealed, variable.ID, "API_KEY")
}

func Test_VariableService_Create_WithoutValueSkipsVersion(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name  string
		value string
	}{
		{"empty value", ""},
		{"whitespace-only value", "   "},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			fx, variables, audit := newVariableService(t)
			ctx := context.Background()
			environment := fx.Project().Environments[0]

			variable, err := variables.Create(ctx, environment.ID, "API_KEY", tt.value)
			require.NoError(t, err)
			require.Zero(t, versionCount(t, fx.DB, variable.ID))

			list, err := variables.List(ctx, environment.ID, service.VariableListFilter{})
			require.NoError(t, err)
			require.Len(t, list, 1)
			require.False(t, list[0].Active)

			_, err = variables.GetCurrentVersion(ctx, variable.ID)
			require.ErrorIs(t, err, repository.ErrVariableVersionNotFound)
			_, err = variables.GetValue(ctx, variable.ID)
			require.ErrorIs(t, err, repository.ErrVariableVersionNotFound)

			events := audit.Events()
			require.Len(t, events, 1)
			requireVariableAudit(t, events[0], types.ActionCreated, variable.ID, "API_KEY")
		})
	}
}

func Test_VariableService_Create_RejectsDuplicateNamePerEnvironment(t *testing.T) {
	t.Parallel()

	fx, variables, _ := newVariableService(t)
	ctx := context.Background()
	project := fx.Project()
	environment := project.Environments[0]
	staging := fx.Environment(project.ID, "staging")

	_, err := variables.Create(ctx, environment.ID, "api key", "")
	require.NoError(t, err)

	_, err = variables.Create(ctx, environment.ID, "API_KEY", "")
	require.ErrorIs(t, err, repository.ErrVariableNameAlreadyExists)

	// The same name in another environment is allowed.
	_, err = variables.Create(ctx, staging.ID, "API_KEY", "")
	require.NoError(t, err)
}

func Test_VariableService_AddVersion_IncrementsAndStaysActive(t *testing.T) {
	t.Parallel()

	fx, variables, audit := newVariableService(t)
	ctx := context.Background()
	environment := fx.Project().Environments[0]

	variable, err := variables.Create(ctx, environment.ID, "API_KEY", "one")
	require.NoError(t, err)
	audit.Reset()

	two, err := variables.AddVersion(ctx, variable.ID, "two")
	require.NoError(t, err)
	require.Equal(t, 2, two.Version)
	require.True(t, two.Active)
	require.Empty(t, two.Value, "the returned version must not expose its value")

	three, err := variables.AddVersion(ctx, variable.ID, "three")
	require.NoError(t, err)
	require.Equal(t, 3, three.Version)

	// Each new version is stored encrypted.
	rawThree := rawVersion(t, fx.DB, variable.ID, 3)
	require.True(t, strings.HasPrefix(rawThree.Value, "v1:"))
	require.NotContains(t, rawThree.Value, "three")

	current, err := variables.GetCurrentVersion(ctx, variable.ID)
	require.NoError(t, err)
	require.Equal(t, 3, current.Version)
	require.Empty(t, current.Value)

	// Pin the current multi-active behavior: adding a version does not
	// deactivate the previous ones.
	require.Equal(t, int64(3), activeVersionCount(t, fx.DB, variable.ID))

	events := audit.Events()
	require.Len(t, events, 2)
	for _, event := range events {
		requireVariableAudit(t, event, types.ActionUpdated, variable.ID, "API_KEY")
	}
}

func Test_VariableService_ClearValue_DeactivatesAllVersions(t *testing.T) {
	t.Parallel()

	fx, variables, audit := newVariableService(t)
	ctx := context.Background()
	environment := fx.Project().Environments[0]

	variable, err := variables.Create(ctx, environment.ID, "API_KEY", "one")
	require.NoError(t, err)
	_, err = variables.AddVersion(ctx, variable.ID, "two")
	require.NoError(t, err)
	audit.Reset()

	require.NoError(t, variables.ClearValue(ctx, variable.ID))

	_, err = variables.GetValue(ctx, variable.ID)
	require.ErrorIs(t, err, repository.ErrVariableVersionNotFound)
	_, err = variables.GetCurrentVersion(ctx, variable.ID)
	require.ErrorIs(t, err, repository.ErrVariableVersionNotFound)

	require.Zero(t, activeVersionCount(t, fx.DB, variable.ID))
	require.Equal(t, int64(2), versionCount(t, fx.DB, variable.ID), "versions are deactivated, not deleted")

	events := audit.Events()
	require.Len(t, events, 1)
	requireVariableAudit(t, events[0], types.ActionUpdated, variable.ID, "API_KEY")
}

func Test_VariableService_SetVersionActive(t *testing.T) {
	t.Parallel()

	fx, variables, audit := newVariableService(t)
	ctx := context.Background()
	environment := fx.Project().Environments[0]

	variable, err := variables.Create(ctx, environment.ID, "API_KEY", "one")
	require.NoError(t, err)
	_, err = variables.AddVersion(ctx, variable.ID, "two")
	require.NoError(t, err)

	versions, err := variables.GetAllVersions(ctx, variable.ID)
	require.NoError(t, err)
	require.Len(t, versions, 2)
	newest, oldest := versions[0], versions[1]

	other, err := variables.Create(ctx, environment.ID, "OTHER", "alpha")
	require.NoError(t, err)
	otherVersions, err := variables.GetAllVersions(ctx, other.ID)
	require.NoError(t, err)
	require.Len(t, otherVersions, 1)
	audit.Reset()

	// A version ID that does not belong to the path variable is rejected
	// (ownership enforced since #96) and the other variable is untouched.
	err = variables.SetVersionActive(ctx, variable.ID, otherVersions[0].ID, false)
	require.ErrorIs(t, err, repository.ErrVariableVersionNotFound)
	require.Equal(t, int64(1), activeVersionCount(t, fx.DB, other.ID))

	// Deactivating the oldest leaves the newest active.
	require.NoError(t, variables.SetVersionActive(ctx, variable.ID, oldest.ID, false))
	require.False(t, versionActive(t, fx.DB, oldest.ID))
	current, err := variables.GetCurrentVersion(ctx, variable.ID)
	require.NoError(t, err)
	require.Equal(t, newest.Version, current.Version)

	// Reactivating keeps both active; the highest version still wins.
	require.NoError(t, variables.SetVersionActive(ctx, variable.ID, oldest.ID, true))
	require.Equal(t, int64(2), activeVersionCount(t, fx.DB, variable.ID))
	current, err = variables.GetCurrentVersion(ctx, variable.ID)
	require.NoError(t, err)
	require.Equal(t, newest.Version, current.Version)

	// Deactivating the newest falls back to the oldest.
	require.NoError(t, variables.SetVersionActive(ctx, variable.ID, newest.ID, false))
	current, err = variables.GetCurrentVersion(ctx, variable.ID)
	require.NoError(t, err)
	require.Equal(t, oldest.Version, current.Version)

	// Unknown version IDs are rejected without recording an event.
	err = variables.SetVersionActive(ctx, variable.ID, id.New(id.PrefixVersion), false)
	require.ErrorIs(t, err, repository.ErrVariableVersionNotFound)

	events := audit.Events()
	require.Len(t, events, 3, "only successful updates are audited")
	for _, event := range events {
		requireVariableAudit(t, event, types.ActionUpdated, variable.ID, "API_KEY")
	}
}

func Test_VariableService_AddVersion_UnknownVariableFailsWithForeignKey(t *testing.T) {
	t.Parallel()

	fx, variables, audit := newVariableService(t)
	unknown := id.New(id.PrefixVariable)

	_, err := variables.AddVersion(context.Background(), unknown, "value")
	require.ErrorIs(t, err, gorm.ErrForeignKeyViolated)
	require.Zero(t, versionCount(t, fx.DB, unknown), "a failed version must not leave an orphan row")
	require.Empty(t, audit.Events())
}

func Test_VariableService_GetValue_RevealsAndAudits(t *testing.T) {
	t.Parallel()

	fx, variables, audit := newVariableService(t)
	ctx := context.Background()
	environment := fx.Project().Environments[0]

	variable, err := variables.Create(ctx, environment.ID, "API_KEY", "correct horse battery staple")
	require.NoError(t, err)
	audit.Reset()

	value, err := variables.GetValue(ctx, variable.ID)
	require.NoError(t, err)
	require.Equal(t, "correct horse battery staple", value)

	events := audit.Events()
	require.Len(t, events, 1)
	requireVariableAudit(t, events[0], types.ActionRevealed, variable.ID, "API_KEY")
}

func Test_VariableService_GetValue_RejectsTamperedCiphertext(t *testing.T) {
	t.Parallel()

	fx, variables, _ := newVariableService(t)
	ctx := context.Background()
	environment := fx.Project().Environments[0]

	variable, err := variables.Create(ctx, environment.ID, "API_KEY", "secret")
	require.NoError(t, err)

	// A structurally valid envelope with the wrong authentication tag.
	require.NoError(t, fx.DB.Model(&model.VariableVersion{}).
		Where("variable_id = ?", variable.ID).
		Update("value", "v1:AAAAAAAAAAAAAAAA:AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA").Error)

	value, err := variables.GetValue(ctx, variable.ID)
	require.ErrorIs(t, err, service.ErrDecryptionFailed)
	require.Empty(t, value)
}

func Test_VariableService_GetValue_RejectsSwappedCiphertexts(t *testing.T) {
	t.Parallel()

	fx, variables, _ := newVariableService(t)
	ctx := context.Background()
	environment := fx.Project().Environments[0]

	alpha, err := variables.Create(ctx, environment.ID, "ALPHA", "alpha-value")
	require.NoError(t, err)
	bravo, err := variables.Create(ctx, environment.ID, "BRAVO", "bravo-value")
	require.NoError(t, err)

	alphaVersion := rawActiveVersion(t, fx.DB, alpha.ID)
	bravoVersion := rawActiveVersion(t, fx.DB, bravo.ID)
	require.NotEqual(t, alphaVersion.Value, bravoVersion.Value)

	// The AAD binds each ciphertext to its variable ID and version.
	require.NoError(t, fx.DB.Model(&model.VariableVersion{}).Where("id = ?", alphaVersion.ID).Update("value", bravoVersion.Value).Error)
	require.NoError(t, fx.DB.Model(&model.VariableVersion{}).Where("id = ?", bravoVersion.ID).Update("value", alphaVersion.Value).Error)

	_, err = variables.GetValue(ctx, alpha.ID)
	require.ErrorIs(t, err, service.ErrDecryptionFailed)
	_, err = variables.GetValue(ctx, bravo.ID)
	require.ErrorIs(t, err, service.ErrDecryptionFailed)
}

func Test_VariableService_GetCurrentVersionAndGetAllVersions_RedactValues(t *testing.T) {
	t.Parallel()

	fx, variables, _ := newVariableService(t)
	ctx := context.Background()
	environment := fx.Project().Environments[0]

	variable, err := variables.Create(ctx, environment.ID, "API_KEY", "one")
	require.NoError(t, err)
	_, err = variables.AddVersion(ctx, variable.ID, "two")
	require.NoError(t, err)

	current, err := variables.GetCurrentVersion(ctx, variable.ID)
	require.NoError(t, err)
	require.Equal(t, 2, current.Version)
	require.Empty(t, current.Value)

	versions, err := variables.GetAllVersions(ctx, variable.ID)
	require.NoError(t, err)
	require.Len(t, versions, 2)
	require.Equal(t, 2, versions[0].Version, "versions must be newest first")
	require.Equal(t, 1, versions[1].Version)
	for _, version := range versions {
		require.Empty(t, version.Value)
	}

	// The values are still encrypted at rest; only the API response is redacted.
	require.True(t, strings.HasPrefix(rawActiveVersion(t, fx.DB, variable.ID).Value, "v1:"))
}

// newVariableService wires the real repositories, a recording audit service and
// the fixture master key, each against its own isolated database.
func newVariableService(t *testing.T) (*testutil.Fixtures, service.VariableService, *testutil.RecordingAudit) {
	t.Helper()

	fx := testutil.NewFixtures(t, testutil.NewDB(t))
	audit := testutil.NewRecordingAudit()
	variables := service.NewVariableService(fx.Variables, fx.Versions, fx.Environments, audit, fx.MasterKey)
	return fx, variables, audit
}

// requireVariableAudit asserts one recorded audit event for a variable.
func requireVariableAudit(t *testing.T, event model.AuditEvent, action types.Action, variableID id.ID, name string) {
	t.Helper()
	require.Equal(t, string(action), event.Action)
	require.Equal(t, string(types.ResourceVariable), event.ResourceType)
	require.Equal(t, variableID, event.ResourceID)
	require.Equal(t, name, event.ResourceName)
}

// rawActiveVersion returns the newest active row as stored in the database,
// including its encrypted value.
func rawActiveVersion(t *testing.T, db *gorm.DB, variableID id.ID) *model.VariableVersion {
	t.Helper()

	var version model.VariableVersion
	require.NoError(t, db.Where("variable_id = ? AND active = ?", variableID, true).Order("version DESC").First(&version).Error)
	return &version
}

// rawVersion returns the row for one version number as stored in the database.
func rawVersion(t *testing.T, db *gorm.DB, variableID id.ID, version int) *model.VariableVersion {
	t.Helper()

	var row model.VariableVersion
	require.NoError(t, db.Where("variable_id = ? AND version = ?", variableID, version).First(&row).Error)
	return &row
}

// versionCount returns how many version rows a variable has.
func versionCount(t *testing.T, db *gorm.DB, variableID id.ID) int64 {
	t.Helper()

	var count int64
	require.NoError(t, db.Model(&model.VariableVersion{}).Where("variable_id = ?", variableID).Count(&count).Error)
	return count
}

// activeVersionCount returns how many active version rows a variable has.
func activeVersionCount(t *testing.T, db *gorm.DB, variableID id.ID) int64 {
	t.Helper()

	var count int64
	require.NoError(t, db.Model(&model.VariableVersion{}).Where("variable_id = ? AND active = ?", variableID, true).Count(&count).Error)
	return count
}

// versionActive reports the persisted Active flag of a version row.
func versionActive(t *testing.T, db *gorm.DB, versionID id.ID) bool {
	t.Helper()

	var version model.VariableVersion
	require.NoError(t, db.Where("id = ?", versionID).First(&version).Error)
	return version.Active
}
