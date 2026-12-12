package handler

import (
	"bytes"
	"encoding/csv"
	"net/http"
	"strconv"
	"time"

	"github.com/labstack/echo/v5"
	"github.com/yannick2009/yily/internal/domain/model"
	"github.com/yannick2009/yily/internal/httputil"
	"github.com/yannick2009/yily/internal/service"
)

// Default pagination bounds for the audit log listing.
const (
	defaultAuditLimit = 50  // defaultAuditLimit is the page size used when no limit is provided.
	maxAuditLimit     = 100 // maxAuditLimit caps the page size to keep responses bounded.
)

// AuditHandler defines the interface for handling HTTP requests related to the audit log.
type AuditHandler interface {
	List(c *echo.Context) error   // List handles GET /audit to list audit events.
	Export(c *echo.Context) error // Export handles GET /audit/export to download audit events as CSV.
}

// auditHandler handles HTTP requests for the audit log.
type auditHandler struct {
	auditService service.AuditService
}

// NewAuditHandler creates a new auditHandler.
func NewAuditHandler(auditService service.AuditService) AuditHandler {
	return &auditHandler{auditService: auditService}
}

// List handles GET /audit.
// Optional query parameters: search, actor_type, action, limit, offset.
func (h *auditHandler) List(c *echo.Context) error {
	limit := parseIntParam(c, "limit", defaultAuditLimit)
	if limit <= 0 {
		limit = defaultAuditLimit
	}
	if limit > maxAuditLimit {
		limit = maxAuditLimit
	}
	offset := max(parseIntParam(c, "offset", 0), 0)

	var from, to *time.Time
	if raw := c.QueryParam("from"); raw != "" {
		parsed, err := parseAuditBoundary(raw, false)
		if err != nil {
			return httputil.NewHTTPResponse[any](c, http.StatusBadRequest, "invalid from", nil)
		}
		from = parsed
	}
	if raw := c.QueryParam("to"); raw != "" {
		parsed, err := parseAuditBoundary(raw, true)
		if err != nil {
			return httputil.NewHTTPResponse[any](c, http.StatusBadRequest, "invalid to", nil)
		}
		to = parsed
	}

	filter := service.AuditFilter{
		Search:    c.QueryParam("search"),
		ActorType: c.QueryParam("actor_type"),
		Action:    c.QueryParam("action"),
		From:      from,
		To:        to,
		Limit:     limit,
		Offset:    offset,
	}

	list, err := h.auditService.List(c.Request().Context(), filter)
	if err != nil {
		return respondError(c, err)
	}

	return httputil.NewHTTPResponse(c, http.StatusOK, "Audit log retrieved successfully", list)
}

// Export handles GET /audit/export, streaming every event matching the same
// filters as List as a CSV attachment. The export is not paginated.
func (h *auditHandler) Export(c *echo.Context) error {
	var from, to *time.Time
	if raw := c.QueryParam("from"); raw != "" {
		parsed, err := parseAuditBoundary(raw, false)
		if err != nil {
			return httputil.NewHTTPResponse[any](c, http.StatusBadRequest, "invalid from", nil)
		}
		from = parsed
	}
	if raw := c.QueryParam("to"); raw != "" {
		parsed, err := parseAuditBoundary(raw, true)
		if err != nil {
			return httputil.NewHTTPResponse[any](c, http.StatusBadRequest, "invalid to", nil)
		}
		to = parsed
	}

	filter := service.AuditFilter{
		Search:    c.QueryParam("search"),
		ActorType: c.QueryParam("actor_type"),
		Action:    c.QueryParam("action"),
		From:      from,
		To:        to,
	}

	events, err := h.auditService.Export(c.Request().Context(), filter)
	if err != nil {
		return respondError(c, err)
	}

	content, err := auditCSV(events)
	if err != nil {
		return respondError(c, err)
	}

	c.Response().Header().Set("Content-Disposition", `attachment; filename="audit-log.csv"`)
	return c.Blob(http.StatusOK, "text/csv", content)
}

// auditCSV serializes audit events into a CSV document with a header row.
func auditCSV(events []model.AuditEvent) ([]byte, error) {
	var buf bytes.Buffer
	w := csv.NewWriter(&buf)

	if err := w.Write([]string{"created_at", "actor_type", "actor_name", "action", "resource_type", "resource_name", "metadata"}); err != nil {
		return nil, err
	}
	for _, e := range events {
		if err := w.Write([]string{
			e.CreatedAt.UTC().Format(time.RFC3339),
			csvSafe(e.ActorType),
			csvSafe(e.ActorName),
			csvSafe(e.Action),
			csvSafe(e.ResourceType),
			csvSafe(e.ResourceName),
			csvSafe(e.Metadata),
		}); err != nil {
			return nil, err
		}
	}
	w.Flush()
	if err := w.Error(); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// csvSafe neutralizes spreadsheet formula injection. Excel, LibreOffice and
// Google Sheets evaluate a cell starting with '=', '+', '-', '@', a tab or a
// carriage return as a formula when the CSV is opened, and resource names are
// user-controlled (e.g. a project named "=HYPERLINK(...)"). A leading single
// quote makes the spreadsheet treat the cell as plain text.
func csvSafe(s string) string {
	if s == "" {
		return s
	}
	switch s[0] {
	case '=', '+', '-', '@', '\t', '\r':
		return "'" + s
	}
	return s
}

// parseIntParam parses an integer query parameter, falling back to def on any error.
func parseIntParam(c *echo.Context, name string, def int) int {
	raw := c.QueryParam(name)
	if raw == "" {
		return def
	}
	n, err := strconv.Atoi(raw)
	if err != nil {
		return def
	}
	return n
}

// parseAuditBoundary parses a non-empty audit log date boundary. Accepts a
// date-only value (YYYY-MM-DD) in UTC or a full RFC3339 timestamp. For a
// date-only upper bound, inclusiveDay shifts the result to the next midnight so
// the whole day is covered by the exclusive upper bound. Callers treat an empty
// value as "no boundary" before calling.
func parseAuditBoundary(raw string, inclusiveDay bool) (*time.Time, error) {
	if t, err := time.ParseInLocation("2006-01-02", raw, time.UTC); err == nil {
		if inclusiveDay {
			t = t.Add(24 * time.Hour)
		}
		return &t, nil
	}
	t, err := time.Parse(time.RFC3339, raw)
	if err != nil {
		return nil, err
	}
	return &t, nil
}
