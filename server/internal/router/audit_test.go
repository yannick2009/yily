package router_test

import (
	"encoding/csv"
	"fmt"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	"github.com/yannick2009/yily/internal/domain/model"
	"github.com/yannick2009/yily/internal/domain/types"
	"github.com/yannick2009/yily/internal/service"
)

func seedAuditEvent(t *testing.T, s *testServer, event model.AuditEvent) {
	t.Helper()
	require.NoError(t, s.db.Create(&event).Error)
}

func TestRouter_Audit_ListPagination(t *testing.T) {
	s := newTestServer(t)
	s.fx.User()
	token := s.pat(types.PATScopeRead)

	base := time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)
	for i := range 120 {
		seedAuditEvent(t, s, model.AuditEvent{
			CreatedAt:    base.Add(time.Duration(i) * time.Minute),
			ActorType:    "user",
			ActorName:    "Admin",
			Action:       "created",
			ResourceType: "project",
			ResourceName: fmt.Sprintf("P%03d", i),
		})
	}

	page := func(query string) service.AuditList {
		t.Helper()
		rec := s.doBearer(http.MethodGet, "/api/v1/audit"+query, "", token)
		require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
		return decodeData[service.AuditList](t, rec)
	}

	// Default page size is 50, newest first.
	list := page("")
	require.Len(t, list.Events, 50)
	require.Equal(t, int64(120), list.Total)
	require.Equal(t, "P119", list.Events[0].ResourceName)
	require.Equal(t, "P070", list.Events[49].ResourceName)

	// The page size is capped at 100 and invalid values fall back to the default.
	require.Len(t, page("?limit=1000").Events, 100)
	require.Len(t, page("?limit=0").Events, 50)
	require.Len(t, page("?limit=-5").Events, 50)
	require.Len(t, page("?limit=abc").Events, 50)
	require.Len(t, page("?offset=-1").Events, 50)

	// Offset pagination keeps the total count.
	list = page("?limit=5&offset=118")
	require.Len(t, list.Events, 2)
	require.Equal(t, "P001", list.Events[0].ResourceName)
	require.Equal(t, "P000", list.Events[1].ResourceName)
	require.Equal(t, int64(120), list.Total)

	list = page("?offset=1000")
	require.Empty(t, list.Events)
	require.Equal(t, int64(120), list.Total)
}

func TestRouter_Audit_DateFilters(t *testing.T) {
	s := newTestServer(t)
	s.fx.User()
	token := s.pat(types.PATScopeRead)

	events := []struct {
		at   time.Time
		name string
	}{
		{time.Date(2026, 1, 1, 10, 0, 0, 0, time.UTC), "JAN1"},
		{time.Date(2026, 1, 15, 10, 0, 0, 0, time.UTC), "JAN15"},
		{time.Date(2026, 1, 31, 23, 0, 0, 0, time.UTC), "JAN31"},
		{time.Date(2026, 2, 1, 0, 0, 0, 0, time.UTC), "FEB1"},
	}
	for _, event := range events {
		seedAuditEvent(t, s, model.AuditEvent{
			CreatedAt:    event.at,
			ActorType:    "user",
			ActorName:    "Admin",
			Action:       "created",
			ResourceType: "project",
			ResourceName: event.name,
		})
	}

	names := func(query string) []string {
		t.Helper()
		rec := s.doBearer(http.MethodGet, "/api/v1/audit"+query, "", token)
		require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
		list := decodeData[service.AuditList](t, rec)
		out := make([]string, 0, len(list.Events))
		for _, event := range list.Events {
			out = append(out, event.ResourceName)
		}
		return out
	}

	// A date-only lower bound starts at midnight.
	require.ElementsMatch(t, []string{"JAN15", "JAN31", "FEB1"}, names("?from=2026-01-15"))

	// A date-only upper bound covers the whole day.
	require.ElementsMatch(t, []string{"JAN1", "JAN15", "JAN31"}, names("?to=2026-01-31"))

	// RFC3339 boundaries are exact.
	require.ElementsMatch(t, []string{"JAN15", "JAN31"},
		names("?from=2026-01-15T10:00:00Z&to=2026-02-01T00:00:00Z"))

	rec := s.doBearer(http.MethodGet, "/api/v1/audit?from=yesterday", "", token)
	require.Equal(t, http.StatusBadRequest, rec.Code)
	require.Contains(t, rec.Body.String(), "invalid from")

	rec = s.doBearer(http.MethodGet, "/api/v1/audit?to=yesterday", "", token)
	require.Equal(t, http.StatusBadRequest, rec.Code)
	require.Contains(t, rec.Body.String(), "invalid to")
}

func TestRouter_Audit_Filters(t *testing.T) {
	s := newTestServer(t)
	s.fx.User()
	token := s.pat(types.PATScopeRead)

	seedAuditEvent(t, s, model.AuditEvent{ActorType: "user", ActorName: "Admin", Action: "created", ResourceType: "project", ResourceName: "Web"})
	seedAuditEvent(t, s, model.AuditEvent{ActorType: "token", ActorName: "ci", Action: "deleted", ResourceType: "variable", ResourceName: "API_KEY"})
	seedAuditEvent(t, s, model.AuditEvent{ActorType: "token", ActorName: "ci", Action: "created", ResourceType: "variable", ResourceName: "DB_URL"})

	names := func(query string) []string {
		t.Helper()
		rec := s.doBearer(http.MethodGet, "/api/v1/audit"+query, "", token)
		require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
		list := decodeData[service.AuditList](t, rec)
		out := make([]string, 0, len(list.Events))
		for _, event := range list.Events {
			out = append(out, event.ResourceName)
		}
		return out
	}

	require.ElementsMatch(t, []string{"API_KEY", "DB_URL"}, names("?actor_type=token"))
	require.Equal(t, []string{"API_KEY"}, names("?action=deleted"))
	require.Equal(t, []string{"API_KEY"}, names("?search=API"))
	require.Equal(t, []string{"Web"}, names("?search=admin"))
}

func TestRouter_Audit_ExportCSV(t *testing.T) {
	s := newTestServer(t)
	s.fx.User()
	writeToken := s.pat(types.PATScopeWrite)
	readToken := s.pat(types.PATScopeRead)

	metadata := `{"note":"line1` + "\n" + `line2"}`
	seedAuditEvent(t, s, model.AuditEvent{
		CreatedAt:    time.Date(2026, 1, 1, 10, 0, 0, 0, time.UTC),
		ActorType:    "user",
		ActorName:    "=Admin",
		Action:       "created",
		ResourceType: "variable",
		ResourceName: `He said "hi", ok`,
		Metadata:     metadata,
	})
	seedAuditEvent(t, s, model.AuditEvent{
		CreatedAt:    time.Date(2026, 1, 2, 10, 0, 0, 0, time.UTC),
		ActorType:    "token",
		ActorName:    "ci",
		Action:       "deleted",
		ResourceType: "variable",
		ResourceName: "+cmd",
	})

	// Export is a write route: a read PAT is forbidden.
	rec := s.doBearer(http.MethodGet, "/api/v1/audit/export", "", readToken)
	requireErrorCode(t, rec, http.StatusForbidden, "TOKEN_WRITE_FORBIDDEN")

	rec = s.doBearer(http.MethodGet, "/api/v1/audit/export", "", writeToken)
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	require.Equal(t, "text/csv", rec.Header().Get("Content-Type"))
	require.Equal(t, `attachment; filename="audit-log.csv"`, rec.Header().Get("Content-Disposition"))

	records, err := csv.NewReader(strings.NewReader(rec.Body.String())).ReadAll()
	require.NoError(t, err)
	require.Len(t, records, 3)
	require.Equal(t, []string{"created_at", "actor_type", "actor_name", "action", "resource_type", "resource_name", "metadata"}, records[0])

	// Oldest first.
	require.Equal(t, "2026-01-01T10:00:00Z", records[1][0])
	require.Equal(t, "user", records[1][1])
	require.Equal(t, "'=Admin", records[1][2], "formula-looking cells must be neutralized")
	require.Equal(t, `He said "hi", ok`, records[1][5], "commas and quotes must survive CSV round-tripping")
	require.Equal(t, metadata, records[1][6], "newlines must survive CSV round-tripping")
	require.Equal(t, "'+cmd", records[2][5])

	// The same filters as the list apply to the export.
	rec = s.doBearer(http.MethodGet, "/api/v1/audit/export?action=created", "", writeToken)
	require.Equal(t, http.StatusOK, rec.Code)
	records, err = csv.NewReader(strings.NewReader(rec.Body.String())).ReadAll()
	require.NoError(t, err)
	require.Len(t, records, 2)

	rec = s.doBearer(http.MethodGet, "/api/v1/audit/export?from=invalid", "", writeToken)
	require.Equal(t, http.StatusBadRequest, rec.Code)
	require.Contains(t, rec.Body.String(), "invalid from")
}
