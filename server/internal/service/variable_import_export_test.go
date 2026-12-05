package service_test

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/yannick2009/yily/internal/domain/model"
	"github.com/yannick2009/yily/internal/domain/types"
	"github.com/yannick2009/yily/internal/env"
	"github.com/yannick2009/yily/internal/id"
	"github.com/yannick2009/yily/internal/service"
)

// exportMap exports the environment in the given format and parses the output
// back into a name→value map, using the same parsers the service uses.
func exportMap(t *testing.T, svc service.VariableService, environmentID id.ID, fileType types.FileType) map[string]string {
	t.Helper()

	content, err := svc.Export(context.Background(), environmentID, fileType)
	require.NoError(t, err)

	var m map[string]string
	switch fileType {
	case types.FileTypeJSON:
		m, err = env.ParseJSONVariables(content)
	case types.FileTypeYAML:
		m, err = env.ParseYAMLVariables(content)
	case types.FileTypeEnv:
		m, err = env.ParseEnvFileVariables(content)
	default:
		t.Fatalf("unsupported file type %q in exportMap", fileType)
	}
	require.NoError(t, err)
	return m
}

// findVariable returns the variable with the given normalized name, or fails.
func findVariable(t *testing.T, svc service.VariableService, environmentID id.ID, name string) *model.Variable {
	t.Helper()

	list, err := svc.List(context.Background(), environmentID, service.VariableListFilter{})
	require.NoError(t, err)
	for i := range list {
		if list[i].Name == name {
			return &list[i]
		}
	}
	t.Fatalf("variable %q not found", name)
	return nil
}

// importAuditMetadata decodes the JSON metadata of an audit event.
func importAuditMetadata(t *testing.T, ev model.AuditEvent) map[string]string {
	t.Helper()

	var meta map[string]string
	require.NoError(t, json.Unmarshal([]byte(ev.Metadata), &meta))
	return meta
}

func Test_VariableService_Import_CreatesVariablesAcrossFormats(t *testing.T) {
	ctx := context.Background()

	tests := []struct {
		name     string
		fileType types.FileType
		data     []byte
	}{
		{"json", types.FileTypeJSON, []byte(`{"api_key": "secret", "DB_URL": "postgres://db"}`)},
		{"yaml", types.FileTypeYAML, []byte("api_key: secret\nDB_URL: postgres://db\n")},
		{"env", types.FileTypeEnv, []byte("api_key=secret\nDB_URL=postgres://db\n")},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			fx, variables, _ := newVariableService(t)
			environment := fx.Project().Environments[0]

			require.NoError(t, variables.Import(ctx, environment.ID, tt.data, tt.fileType, "secrets"))

			got := exportMap(t, variables, environment.ID, types.FileTypeJSON)
			require.Equal(t, map[string]string{"API_KEY": "secret", "DB_URL": "postgres://db"}, got,
				"names must be normalized and values set across %s", tt.name)
		})
	}
}

func Test_VariableService_Import_NormalizesNamesAndTrimsValues(t *testing.T) {
	ctx := context.Background()
	fx, variables, _ := newVariableService(t)
	environment := fx.Project().Environments[0]

	require.NoError(t, variables.Import(ctx, environment.ID,
		[]byte(`{"  api key  ": "  secret  ", "MY VAR": "  123  "}`), types.FileTypeJSON, "f.json"))

	got := exportMap(t, variables, environment.ID, types.FileTypeJSON)
	require.Equal(t, map[string]string{"API_KEY": "secret", "MY_VAR": "123"}, got)
}

func Test_VariableService_Import_SameValueNoNewVersion(t *testing.T) {
	ctx := context.Background()
	fx, variables, _ := newVariableService(t)
	environment := fx.Project().Environments[0]

	variable, err := variables.Create(ctx, environment.ID, "API_KEY", "secret")
	require.NoError(t, err)
	before := versionCount(t, fx.DB, variable.ID)

	require.NoError(t, variables.Import(ctx, environment.ID, []byte(`{"API_KEY": "secret"}`), types.FileTypeJSON, "f.json"))

	require.Equal(t, before, versionCount(t, fx.DB, variable.ID), "an unchanged value must not create a version")
}

func Test_VariableService_Import_ChangedValueOneNewVersion(t *testing.T) {
	ctx := context.Background()
	fx, variables, _ := newVariableService(t)
	environment := fx.Project().Environments[0]

	variable, err := variables.Create(ctx, environment.ID, "API_KEY", "old")
	require.NoError(t, err)
	before := versionCount(t, fx.DB, variable.ID)

	require.NoError(t, variables.Import(ctx, environment.ID, []byte(`{"API_KEY": "new"}`), types.FileTypeJSON, "f.json"))

	require.Equal(t, before+1, versionCount(t, fx.DB, variable.ID), "a changed value must add exactly one version")
}

func Test_VariableService_Import_EmptyValueIsNoOp(t *testing.T) {
	ctx := context.Background()
	fx, variables, _ := newVariableService(t)
	environment := fx.Project().Environments[0]

	variable, err := variables.Create(ctx, environment.ID, "API_KEY", "secret")
	require.NoError(t, err)
	before := versionCount(t, fx.DB, variable.ID)

	require.NoError(t, variables.Import(ctx, environment.ID, []byte(`{"API_KEY": ""}`), types.FileTypeJSON, "f.json"))

	require.Equal(t, before, versionCount(t, fx.DB, variable.ID), "an empty value must not add a version")
	value, err := variables.GetValue(ctx, variable.ID)
	require.NoError(t, err)
	require.Equal(t, "secret", value, "an empty value must not clear the secret")
}

func Test_VariableService_Import_DuplicateNormalizedNames(t *testing.T) {
	ctx := context.Background()
	fx, variables, _ := newVariableService(t)
	environment := fx.Project().Environments[0]

	err := variables.Import(ctx, environment.ID, []byte(`{"a b": "1", "A_B": "2"}`), types.FileTypeJSON, "f.json")
	require.ErrorIs(t, err, env.ErrDuplicateVariableName)

	count, err := fx.Variables.CountByEnvironmentID(ctx, environment.ID)
	require.NoError(t, err)
	require.Zero(t, count, "a duplicate name must leave no partial writes")
}

func Test_VariableService_Import_MalformedAndUnsupported(t *testing.T) {
	ctx := context.Background()
	fx, variables, _ := newVariableService(t)
	environment := fx.Project().Environments[0]

	tests := []struct {
		name     string
		fileType types.FileType
		data     []byte
		wantErr  error
	}{
		{"malformed json", types.FileTypeJSON, []byte(`{not json`), env.ErrInvalidJSONFormat},
		{"malformed yaml", types.FileTypeYAML, []byte("- a\n- b\n"), env.ErrInvalidYAMLFormat},
		{"malformed env", types.FileTypeEnv, []byte("BAD-KEY=value\n"), env.ErrInvalidEnvFileFormat},
		{"unsupported", types.FileType("toml"), []byte("x"), types.ErrUnsupportedFileType},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := variables.Import(ctx, environment.ID, tt.data, tt.fileType, "f")
			require.ErrorIs(t, err, tt.wantErr)
		})
	}

	count, err := fx.Variables.CountByEnvironmentID(ctx, environment.ID)
	require.NoError(t, err)
	require.Zero(t, count, "malformed input must leave no variables behind")
}

func Test_VariableService_Import_ReimportIsIdempotent(t *testing.T) {
	ctx := context.Background()
	fx, variables, audit := newVariableService(t)
	environment := fx.Project().Environments[0]

	data := []byte(`{"API_KEY": "secret", "DB_URL": "postgres://db"}`)
	require.NoError(t, variables.Import(ctx, environment.ID, data, types.FileTypeJSON, "f.json"))

	api := findVariable(t, variables, environment.ID, "API_KEY")
	dbURL := findVariable(t, variables, environment.ID, "DB_URL")
	apiBefore := versionCount(t, fx.DB, api.ID)
	dbBefore := versionCount(t, fx.DB, dbURL.ID)

	audit.Reset()
	require.NoError(t, variables.Import(ctx, environment.ID, data, types.FileTypeJSON, "f.json"))

	require.Equal(t, apiBefore, versionCount(t, fx.DB, api.ID), "re-import must not add versions")
	require.Equal(t, dbBefore, versionCount(t, fx.DB, dbURL.ID), "re-import must not add versions")

	events := audit.Events()
	require.Len(t, events, 1, "re-import still records a single import event")
	require.Equal(t, string(types.ActionImport), events[0].Action)
}

func Test_VariableService_Import_AuditEvent(t *testing.T) {
	ctx := context.Background()
	fx, variables, audit := newVariableService(t)
	environment := fx.Project().Environments[0]

	require.NoError(t, variables.Import(ctx, environment.ID,
		[]byte(`{"API_KEY": "a", "DB_URL": "b"}`), types.FileTypeJSON, "/tmp/some/dir/secrets.json"))

	events := audit.Events()
	require.Len(t, events, 1)
	require.Equal(t, string(types.ActionImport), events[0].Action)
	require.Equal(t, string(types.ResourceEnvironment), events[0].ResourceType)
	require.Equal(t, environment.ID, events[0].ResourceID)

	meta := importAuditMetadata(t, events[0])
	require.Equal(t, "secrets.json", meta["file"], "filename must be reduced to its base name")
	require.Equal(t, "json", meta["file_type"])
	require.Equal(t, "2", meta["created_count"])
	require.Equal(t, "0", meta["updated_count"])
}

func Test_VariableService_Import_UnknownEnvironment(t *testing.T) {
	ctx := context.Background()
	_, variables, audit := newVariableService(t)

	err := variables.Import(ctx, id.New(id.PrefixEnvironment), []byte(`{"A": "1"}`), types.FileTypeJSON, "f.json")
	require.Error(t, err)
	require.Empty(t, audit.Events(), "an unknown environment must not record an audit event")
}

func Test_VariableService_Import_NotTransactional(t *testing.T) {
	ctx := context.Background()
	fx, variables, _ := newVariableService(t)
	environment := fx.Project().Environments[0]

	// "A_VALID" sorts before "B-INVALID", so it is created before the invalid
	// name fails. This pins the known limitation: the import loop is not
	// transactional, so a mid-file failure leaves earlier variables created.
	err := variables.Import(ctx, environment.ID, []byte(`{"A_VALID": "x", "B-INVALID": "y"}`), types.FileTypeJSON, "f.json")
	require.ErrorIs(t, err, service.ErrInvalidNameChars)

	count, err := fx.Variables.CountByEnvironmentID(ctx, environment.ID)
	require.NoError(t, err)
	require.Equal(t, int64(1), count, "A_VALID is created before B-INVALID fails")
}

func Test_VariableService_Export_AllVariablesIncludingEmpty(t *testing.T) {
	ctx := context.Background()
	fx, variables, _ := newVariableService(t)
	environment := fx.Project().Environments[0]

	_, err := variables.Create(ctx, environment.ID, "SECRET", "value")
	require.NoError(t, err)
	_, err = variables.Create(ctx, environment.ID, "EMPTY", "")
	require.NoError(t, err)

	content, err := variables.Export(ctx, environment.ID, types.FileTypeJSON)
	require.NoError(t, err)

	got, err := env.ParseJSONVariables(content)
	require.NoError(t, err)
	require.Equal(t, "value", got["SECRET"])
	require.Contains(t, got, "EMPTY", "a variable without a version must still be exported")
	require.Equal(t, "", got["EMPTY"])
}

func Test_VariableService_Export_FormatsParseBack(t *testing.T) {
	ctx := context.Background()
	fx, variables, _ := newVariableService(t)
	environment := fx.Project().Environments[0]

	_, err := variables.Create(ctx, environment.ID, "API_KEY", "secret")
	require.NoError(t, err)
	_, err = variables.Create(ctx, environment.ID, "DB_URL", "postgres://db")
	require.NoError(t, err)

	want := map[string]string{"API_KEY": "secret", "DB_URL": "postgres://db"}

	for _, fileType := range []types.FileType{types.FileTypeJSON, types.FileTypeYAML, types.FileTypeEnv} {
		t.Run(string(fileType), func(t *testing.T) {
			require.Equal(t, want, exportMap(t, variables, environment.ID, fileType))
		})
	}

	// JSON specifics: indented and terminated with a newline.
	content, err := variables.Export(ctx, environment.ID, types.FileTypeJSON)
	require.NoError(t, err)
	require.True(t, json.Valid(content))
	require.True(t, strings.HasPrefix(string(content), "{\n"))
	require.Contains(t, string(content), "\n  \"")
	require.True(t, strings.HasSuffix(string(content), "\n"))
}

func Test_VariableService_Export_RoundTripSpecialValues(t *testing.T) {
	ctx := context.Background()
	fx, variables, _ := newVariableService(t)
	environment := fx.Project().Environments[0]

	// Values every supported format must round-trip exactly.
	specials := map[string]string{
		"LINE":    "line1\nline2",
		"HASH":    "hash # value",
		"EQ":      "a=b=c",
		"SPACE":   "hello world",
		"UNICODE": "héllo wörld 你好",
	}
	for name, value := range specials {
		_, err := variables.Create(ctx, environment.ID, name, value)
		require.NoError(t, err)
	}

	for _, fileType := range []types.FileType{types.FileTypeJSON, types.FileTypeYAML, types.FileTypeEnv} {
		t.Run(string(fileType), func(t *testing.T) {
			content, err := variables.Export(ctx, environment.ID, fileType)
			require.NoError(t, err)

			fresh := fx.Environment(environment.ProjectID, "fresh")
			require.NoError(t, variables.Import(ctx, fresh.ID, content, fileType, "roundtrip"))

			require.Equal(t, specials, exportMap(t, variables, fresh.ID, fileType), "round-trip must preserve names and values")
		})
	}
}

func Test_VariableService_Export_RoundTripQuotes(t *testing.T) {
	ctx := context.Background()
	fx, variables, _ := newVariableService(t)
	environment := fx.Project().Environments[0]

	_, err := variables.Create(ctx, environment.ID, "QUOTE", `say "hi"`)
	require.NoError(t, err)

	// JSON and YAML round-trip a value containing quotes.
	for _, fileType := range []types.FileType{types.FileTypeJSON, types.FileTypeYAML} {
		t.Run(string(fileType), func(t *testing.T) {
			content, err := variables.Export(ctx, environment.ID, fileType)
			require.NoError(t, err)

			fresh := fx.Environment(environment.ProjectID, "fresh")
			require.NoError(t, variables.Import(ctx, fresh.ID, content, fileType, "roundtrip"))

			require.Equal(t, `say "hi"`, exportMap(t, variables, fresh.ID, fileType)["QUOTE"])
		})
	}

	// Known limitation: the .env format (godotenv) does not round-trip a
	// double-quote inside a value cleanly, so .env is excluded here.
}

func Test_VariableService_Export_UnsupportedFormat(t *testing.T) {
	ctx := context.Background()
	fx, variables, _ := newVariableService(t)
	environment := fx.Project().Environments[0]

	_, err := variables.Export(ctx, environment.ID, types.FileType("toml"))
	require.ErrorIs(t, err, types.ErrUnsupportedFileType)
}

func Test_VariableService_Export_AuditEvent(t *testing.T) {
	ctx := context.Background()
	fx, variables, audit := newVariableService(t)
	environment := fx.Project().Environments[0]

	_, err := variables.Create(ctx, environment.ID, "A", "1")
	require.NoError(t, err)
	_, err = variables.Create(ctx, environment.ID, "B", "2")
	require.NoError(t, err)

	audit.Reset()
	_, err = variables.Export(ctx, environment.ID, types.FileTypeJSON)
	require.NoError(t, err)

	events := audit.Events()
	require.Len(t, events, 1)
	require.Equal(t, string(types.ActionExport), events[0].Action)
	require.Equal(t, string(types.ResourceEnvironment), events[0].ResourceType)

	meta := importAuditMetadata(t, events[0])
	require.Equal(t, "json", meta["file_type"])
	require.Equal(t, "2", meta["variable_count"])
}

func Test_VariableService_Export_Deterministic(t *testing.T) {
	ctx := context.Background()
	fx, variables, _ := newVariableService(t)
	environment := fx.Project().Environments[0]

	_, err := variables.Create(ctx, environment.ID, "B", "2")
	require.NoError(t, err)
	_, err = variables.Create(ctx, environment.ID, "A", "1")
	require.NoError(t, err)

	first, err := variables.Export(ctx, environment.ID, types.FileTypeJSON)
	require.NoError(t, err)
	second, err := variables.Export(ctx, environment.ID, types.FileTypeJSON)
	require.NoError(t, err)

	require.Equal(t, first, second, "export output must be deterministic")
}
