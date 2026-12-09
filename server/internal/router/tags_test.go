package router_test

import (
	"net/http"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/yannick2009/yily/internal/api"
	"github.com/yannick2009/yily/internal/domain/model"
	"github.com/yannick2009/yily/internal/domain/types"
	"github.com/yannick2009/yily/internal/id"
)

func TestRouter_Tags_CreateListDelete(t *testing.T) {
	s := newTestServer(t)
	s.fx.User()
	token := s.pat(types.PATScopeWrite)
	project := s.fx.Project()
	base := "/api/v1/projects/" + string(project.ID) + "/tags"

	// Legacy single-name body.
	rec := s.doBearer(http.MethodPost, base, `{"name":"Backend"}`, token)
	require.Equal(t, http.StatusCreated, rec.Code, rec.Body.String())
	result := decodeData[api.CreateTagResponse](t, rec)
	require.Len(t, result.Created, 1)
	require.Equal(t, "Backend", result.Created[0].Name)
	require.Empty(t, result.Skipped)

	// Batch body: trimmed, empty entries dropped, exact duplicates collapsed,
	// and names that already exist are reported in skipped instead of failing.
	rec = s.doBearer(http.MethodPost, base, `{"names":["Backend","API","  ","api","Backend"]}`, token)
	require.Equal(t, http.StatusCreated, rec.Code, rec.Body.String())
	result = decodeData[api.CreateTagResponse](t, rec)
	createdNames := make([]string, 0, len(result.Created))
	for _, tag := range result.Created {
		createdNames = append(createdNames, tag.Name)
	}
	require.ElementsMatch(t, []string{"API", "api"}, createdNames)
	require.Equal(t, []string{"Backend"}, result.Skipped)

	// Listing is ordered case-insensitively.
	rec = s.doBearer(http.MethodGet, base, "", token)
	require.Equal(t, http.StatusOK, rec.Code)
	tags := decodeData[[]model.Tag](t, rec)
	names := make([]string, 0, len(tags))
	for _, tag := range tags {
		names = append(names, tag.Name)
	}
	require.Len(t, names, 3)
	require.ElementsMatch(t, []string{"API", "api"}, names[:2], "case-insensitive ties are broken by ID, not by spelling")
	require.Equal(t, "Backend", names[2])

	// Delete removes the tag.
	tagID := result.Created[0].ID
	rec = s.doBearer(http.MethodDelete, base+"/"+string(tagID), "", token)
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	rec = s.doBearer(http.MethodGet, base, "", token)
	require.Equal(t, http.StatusOK, rec.Code)
	for _, tag := range decodeData[[]model.Tag](t, rec) {
		require.NotEqual(t, tagID, tag.ID)
	}

	// Deleting it again yields 404.
	rec = s.doBearer(http.MethodDelete, base+"/"+string(tagID), "", token)
	requireErrorCode(t, rec, http.StatusNotFound, "TAG_NOT_FOUND")
}

func TestRouter_Tags_ValidationAndErrors(t *testing.T) {
	s := newTestServer(t)
	s.fx.User()
	token := s.pat(types.PATScopeWrite)
	project := s.fx.Project()
	otherProject := s.fx.ProjectNamed("other")
	foreignTag := s.fx.Tag(otherProject.ID, "foreign")
	base := "/api/v1/projects/" + string(project.ID) + "/tags"

	tests := []struct {
		name   string
		method string
		path   string
		body   string
		status int
		code   string
	}{
		{
			name:   "empty body",
			method: http.MethodPost,
			path:   base,
			body:   `{}`,
			status: http.StatusBadRequest,
			code:   "",
		},
		{
			name:   "malformed JSON",
			method: http.MethodPost,
			path:   base,
			body:   `{not-json`,
			status: http.StatusBadRequest,
			code:   "",
		},
		{
			name:   "name too long",
			method: http.MethodPost,
			path:   base,
			body:   `{"name":"` + strings.Repeat("a", 256) + `"}`,
			status: http.StatusBadRequest,
			code:   "NAME_TOO_LONG",
		},
		{
			name:   "invalid project identifier",
			method: http.MethodGet,
			path:   "/api/v1/projects/not-an-id/tags",
			status: http.StatusBadRequest,
			code:   "INVALID_ID",
		},
		{
			name:   "foreign tag cannot be deleted through another project",
			method: http.MethodDelete,
			path:   base + "/" + string(foreignTag.ID),
			status: http.StatusNotFound,
			code:   "TAG_NOT_FOUND",
		},
		{
			name:   "invalid tag identifier",
			method: http.MethodDelete,
			path:   base + "/" + string(id.New(id.PrefixProject)),
			status: http.StatusBadRequest,
			code:   "INVALID_ID",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rec := s.doBearer(tt.method, tt.path, tt.body, token)
			requireErrorCode(t, rec, tt.status, tt.code)
		})
	}
}
