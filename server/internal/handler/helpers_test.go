package handler

import (
	"bytes"
	"encoding/csv"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	"github.com/yannick2009/yily/internal/domain/model"
	"github.com/yannick2009/yily/internal/domain/types"
	"github.com/yannick2009/yily/internal/id"
	"github.com/yannick2009/yily/internal/repository"
	"github.com/yannick2009/yily/internal/service"
)

func Test_csvSafe(t *testing.T) {
	tests := []struct {
		name string
		in   string
		want string
	}{
		{"empty", "", ""},
		{"plain text", "API_KEY", "API_KEY"},
		{"equals formula", "=HYPERLINK(\"x\")", "'=HYPERLINK(\"x\")"},
		{"plus formula", "+SUM(A1)", "'+SUM(A1)"},
		{"minus formula", "-1+2", "'-1+2"},
		{"at formula", "@SUM(A1)", "'@SUM(A1)"},
		{"leading tab", "\tcmd", "'\tcmd"},
		{"leading carriage return", "\rcmd", "'\rcmd"},
		{"formula character inside", "a=b", "a=b"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			require.Equal(t, tt.want, csvSafe(tt.in))
		})
	}
}

func Test_auditCSV(t *testing.T) {
	created := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	events := []model.AuditEvent{
		{
			CreatedAt:    created,
			ActorType:    "user",
			ActorName:    "=Admin",
			Action:       "created",
			ResourceType: "variable",
			ResourceName: `He said "hi", ok`,
			Metadata:     "{\"note\":\"line1\nline2\"}",
		},
		{
			CreatedAt:    created.Add(time.Hour),
			ActorType:    "token",
			ActorName:    "ci",
			Action:       "deleted",
			ResourceType: "variable",
			ResourceName: "+cmd",
		},
	}

	data, err := auditCSV(events)
	require.NoError(t, err)

	records, err := csv.NewReader(bytes.NewReader(data)).ReadAll()
	require.NoError(t, err)
	require.Len(t, records, 3)
	require.Equal(t,
		[]string{"created_at", "actor_type", "actor_name", "action", "resource_type", "resource_name", "metadata"},
		records[0])
	require.Equal(t, "2026-01-02T03:04:05Z", records[1][0])
	require.Equal(t, "'=Admin", records[1][2])
	require.Equal(t, `He said "hi", ok`, records[1][5])
	require.Equal(t, "{\"note\":\"line1\nline2\"}", records[1][6])
	require.Equal(t, "'+cmd", records[2][5])
}

func Test_parseAuditBoundary(t *testing.T) {
	value := func(got *time.Time) time.Time {
		t.Helper()
		if got == nil {
			t.Fatal("expected a parsed boundary, got nil")
		}
		return *got
	}

	got, err := parseAuditBoundary("", false)
	require.NoError(t, err)
	require.Nil(t, got)

	got, err = parseAuditBoundary("2026-01-31", false)
	require.NoError(t, err)
	require.Equal(t, time.Date(2026, 1, 31, 0, 0, 0, 0, time.UTC), value(got).UTC())

	got, err = parseAuditBoundary("2026-01-31", true)
	require.NoError(t, err)
	require.Equal(t, time.Date(2026, 2, 1, 0, 0, 0, 0, time.UTC), value(got).UTC())

	got, err = parseAuditBoundary("2026-01-15T10:30:00+02:00", false)
	require.NoError(t, err)
	require.Equal(t, time.Date(2026, 1, 15, 8, 30, 0, 0, time.UTC), value(got).UTC())

	_, err = parseAuditBoundary("yesterday", false)
	require.Error(t, err)
}

func Test_parseIntParam(t *testing.T) {
	tests := []struct {
		name  string
		query string
		want  int
	}{
		{"missing", "", 7},
		{"valid", "?limit=42", 42},
		{"zero", "?limit=0", 0},
		{"negative", "?limit=-3", -3},
		{"not a number", "?limit=abc", 7},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			c, _ := newEchoContext(http.MethodGet, "/"+tt.query)
			require.Equal(t, tt.want, parseIntParam(c, "limit", 7))
		})
	}
}

func Test_parseTagIDs(t *testing.T) {
	first := id.New(id.PrefixTag)
	second := id.New(id.PrefixTag)

	c, _ := newEchoContext(http.MethodGet, "/")
	ids, err := parseTagIDs(c)
	require.NoError(t, err)
	require.Empty(t, ids)

	c, _ = newEchoContext(http.MethodGet, "/?tag_ids=,,"+string(first)+",,%20"+string(second)+",")
	ids, err = parseTagIDs(c)
	require.NoError(t, err)
	require.Equal(t, []id.ID{first, second}, ids)

	c, _ = newEchoContext(http.MethodGet, "/?tag_ids=not-an-id")
	_, err = parseTagIDs(c)
	require.Error(t, err)

	c, _ = newEchoContext(http.MethodGet, "/?tag_ids="+string(id.New(id.PrefixEnvironment)))
	_, err = parseTagIDs(c)
	require.Error(t, err, "a valid identifier with the wrong prefix must be rejected")
}

func Test_parseVariableSortAndOrder(t *testing.T) {
	require.Equal(t, repository.VariableSortByName, parseVariableSort("name"))
	require.Equal(t, repository.VariableSortByCreatedAt, parseVariableSort("created_at"))
	require.Equal(t, repository.VariableSortByName, parseVariableSort(""))
	require.Equal(t, repository.VariableSortByName, parseVariableSort("updated_at"))

	require.Equal(t, repository.VariableSortDesc, parseVariableOrder("desc"))
	require.Equal(t, repository.VariableSortAsc, parseVariableOrder("asc"))
	require.Equal(t, repository.VariableSortAsc, parseVariableOrder(""))
	require.Equal(t, repository.VariableSortAsc, parseVariableOrder("sideways"))
}

func Test_resolvePATTTL(t *testing.T) {
	ttl, err := resolvePATTTL(nil)
	require.NoError(t, err)
	require.Zero(t, ttl)

	for _, days := range []int{7, 30, 60, 90} {
		value := days
		ttl, err = resolvePATTTL(&value)
		require.NoError(t, err)
		require.Equal(t, time.Duration(days)*24*time.Hour, ttl)
	}

	for _, days := range []int{-1, 0, 1, 6, 8, 10, 91} {
		value := days
		_, err := resolvePATTTL(&value)
		require.ErrorIs(t, err, service.ErrInvalidPATExpiration, "days=%d", days)
	}
}

func Test_exportFilenameAndContentType(t *testing.T) {
	require.Equal(t, "export_staging.json", exportFilename("staging", types.FileTypeJSON))
	require.Equal(t, "export_staging.yaml", exportFilename("staging", types.FileTypeYAML))
	require.Equal(t, "export_staging.env", exportFilename("staging", types.FileTypeEnv))

	// Characters that could break the Content-Disposition header never survive.
	malicious := "my \"env\"\r\nname"
	name := exportFilename(malicious, types.FileTypeJSON)
	require.NotContains(t, name, "\"")
	require.NotContains(t, name, "\r")
	require.NotContains(t, name, "\n")
	require.True(t, strings.HasPrefix(name, "export_"))
	require.True(t, strings.HasSuffix(name, ".json"))
	require.NotContains(t, name, " ")

	require.Equal(t, "application/json", exportContentType(types.FileTypeJSON))
	require.Equal(t, "application/x-yaml", exportContentType(types.FileTypeYAML))
	require.Equal(t, "text/plain", exportContentType(types.FileTypeEnv))
	require.Equal(t, "application/octet-stream", exportContentType(types.FileType("toml")))
}
