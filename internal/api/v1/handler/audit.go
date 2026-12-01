package handler

import (
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"goonhub/internal/api/middleware"
	"goonhub/internal/api/v1/response"
	"goonhub/internal/core"
	"goonhub/internal/data"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

// AuditHandler serves the audit log (docs/AUDIT_LOG.md). audit:view sees every entry,
// audit:view_own only the entries the user is the actor of; audit:export adds the CSV export
// of what the user can see.
type AuditHandler struct {
	audit   *core.AuditService
	maxPage int
}

func NewAuditHandler(audit *core.AuditService, maxPage int) *AuditHandler {
	if maxPage <= 0 {
		maxPage = 200
	}
	return &AuditHandler{audit: audit, maxPage: maxPage}
}

// auditScopeAll / auditScopeOwn tell what the caller can read.
const (
	auditScopeAll = "all"
	auditScopeOwn = "own"
)

// auditEntryItem is an entry with the current state of its resource.
type auditEntryItem struct {
	data.AuditEntry
	ActionLabel string `json:"action_label"`
	// ResourcePath is the app page of the resource when it still exists
	ResourcePath string `json:"resource_path,omitempty"`
	// ResourceExists is set when the resource type can be looked up
	ResourceExists *bool `json:"resource_exists,omitempty"`
	// ResourceCurrentLabel is the resource's current name when it changed since
	ResourceCurrentLabel string `json:"resource_current_label,omitempty"`
}

type auditListResponse struct {
	Data       []auditEntryItem    `json:"data"`
	Pagination response.Pagination `json:"pagination"`
	Scope      string              `json:"scope"`
}

// auditScope returns the caller's scope and user ID; ok is false without any audit permission.
func auditScope(c *gin.Context) (scope string, userID uint, ok bool) {
	user, err := middleware.GetUserFromContext(c)
	if err != nil {
		return "", 0, false
	}
	switch {
	case middleware.HasPermission(c, core.PermAuditView):
		return auditScopeAll, user.UserID, true
	case middleware.HasPermission(c, core.PermAuditViewOwn):
		return auditScopeOwn, user.UserID, true
	}
	return "", 0, false
}

// parseAuditTime reads an RFC 3339 time or a date (YYYY-MM-DD, UTC). endOfDay moves a date to
// the next midnight (an inclusive "until" date).
func parseAuditTime(s string, endOfDay bool) (*time.Time, error) {
	s = strings.TrimSpace(s)
	if s == "" {
		return nil, nil
	}
	if t, err := time.Parse(time.RFC3339, s); err == nil {
		return &t, nil
	}
	t, err := time.Parse("2006-01-02", s)
	if err != nil {
		return nil, fmt.Errorf("invalid date %q (RFC 3339 or YYYY-MM-DD)", s)
	}
	if endOfDay {
		t = t.AddDate(0, 0, 1)
	}
	return &t, nil
}

// auditFilterFromQuery builds the filter of a request, restricted to the caller's scope.
func auditFilterFromQuery(c *gin.Context, scope string, userID uint) (data.AuditFilter, error) {
	f := data.AuditFilter{
		ActorKind:    c.Query("actor_kind"),
		Action:       c.Query("action"),
		Category:     c.Query("category"),
		ResourceType: c.Query("resource_type"),
		ResourceID:   c.Query("resource_id"),
		Severity:     c.Query("severity"),
		Query:        c.Query("q"),
	}
	if len(f.Query) > 200 {
		f.Query = f.Query[:200]
	}
	switch f.ActorKind {
	case "", data.AuditActorUser, data.AuditActorSystem, data.AuditActorAnonymous:
	default:
		return f, fmt.Errorf("invalid actor_kind")
	}
	if f.Severity != "" && !core.ValidAuditSeverity(f.Severity) {
		return f, fmt.Errorf("invalid severity")
	}
	if v := c.Query("failures"); v == "true" || v == "1" {
		f.FailuresOnly = true
	}
	if v := c.Query("actor_id"); v != "" {
		id, err := strconv.ParseUint(v, 10, 64)
		if err != nil || id == 0 {
			return f, fmt.Errorf("invalid actor_id")
		}
		uid := uint(id)
		f.ActorUserID = &uid
	}
	var err error
	if f.Since, err = parseAuditTime(c.Query("since"), false); err != nil {
		return f, err
	}
	if f.Until, err = parseAuditTime(c.Query("until"), true); err != nil {
		return f, err
	}
	if scope == auditScopeOwn {
		own := userID
		f.ActorUserID = &own
	}
	return f, nil
}

// withResources adds the current state of the entries' resources.
func (h *AuditHandler) withResources(c *gin.Context, entries []data.AuditEntry) []auditEntryItem {
	keys := make([]core.AuditResourceKey, 0, len(entries))
	for _, e := range entries {
		if e.ResourceType != "" && e.ResourceID != "" {
			keys = append(keys, core.AuditResourceKey{Type: e.ResourceType, ID: e.ResourceID})
		}
	}
	refs := h.audit.ResourceRefs(c.Request.Context(), keys)
	items := make([]auditEntryItem, len(entries))
	for i, e := range entries {
		item := auditEntryItem{AuditEntry: e}
		if a, ok := core.LookupAuditAction(e.Action); ok {
			item.ActionLabel = a.Label
		}
		if e.ResourceType != "" && e.ResourceID != "" && core.AuditResourceLinkable(e.ResourceType) {
			ref, exists := refs[core.AuditResourceKey{Type: e.ResourceType, ID: e.ResourceID}]
			item.ResourceExists = &exists
			if exists {
				item.ResourcePath = ref.Path
				if ref.Label != e.ResourceLabel {
					item.ResourceCurrentLabel = ref.Label
				}
			}
		}
		items[i] = item
	}
	return items
}

// List answers GET /audit: a page of the entries the caller can see, newest first.
func (h *AuditHandler) List(c *gin.Context) {
	scope, userID, ok := auditScope(c)
	if !ok {
		c.JSON(http.StatusForbidden, response.NewErrorResponse("Insufficient permissions"))
		return
	}
	filter, err := auditFilterFromQuery(c, scope, userID)
	if err != nil {
		response.BadRequest(c, err.Error())
		return
	}
	page, _ := strconv.Atoi(c.DefaultQuery("page", "1"))
	limit, _ := strconv.Atoi(c.DefaultQuery("limit", "50"))
	page, limit = clampPagination(page, limit, 50, h.maxPage)
	entries, total, err := h.audit.List(c.Request.Context(), filter, page, limit)
	if err != nil {
		response.InternalError(c, "Failed to load the audit log")
		return
	}
	response.OK(c, auditListResponse{
		Data:       h.withResources(c, entries),
		Pagination: response.NewPagination(page, limit, total),
		Scope:      scope,
	})
}

// Get answers GET /audit/:id.
func (h *AuditHandler) Get(c *gin.Context) {
	scope, userID, ok := auditScope(c)
	if !ok {
		c.JSON(http.StatusForbidden, response.NewErrorResponse("Insufficient permissions"))
		return
	}
	id, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil {
		response.BadRequest(c, "Invalid entry ID")
		return
	}
	entry, err := h.audit.Get(c.Request.Context(), id)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			response.NotFound(c, "Audit entry not found")
			return
		}
		response.InternalError(c, "Failed to load the audit entry")
		return
	}
	if scope == auditScopeOwn && (entry.ActorUserID == nil || *entry.ActorUserID != userID) {
		response.NotFound(c, "Audit entry not found")
		return
	}
	response.OK(c, h.withResources(c, []data.AuditEntry{*entry})[0])
}

type auditFacetsResponse struct {
	Scope      string                  `json:"scope"`
	Actions    []core.AuditAction      `json:"actions"`
	Categories []core.AuditCategory    `json:"categories"`
	Actors     []data.AuditActorOption `json:"actors"`
	CanExport  bool                    `json:"can_export"`
	Retention  int                     `json:"retention_days"`
	Enabled    bool                    `json:"enabled"`
}

// Facets answers GET /audit/facets: the action and category catalogs, and (audit:view) the
// users present in the log.
func (h *AuditHandler) Facets(c *gin.Context) {
	scope, _, ok := auditScope(c)
	if !ok {
		c.JSON(http.StatusForbidden, response.NewErrorResponse("Insufficient permissions"))
		return
	}
	resp := auditFacetsResponse{
		Scope:      scope,
		Actions:    core.AuditActions(),
		Categories: core.AuditCategories,
		Actors:     []data.AuditActorOption{},
		CanExport:  middleware.HasPermission(c, core.PermAuditExport),
		Retention:  h.audit.Config().RetentionDays,
		Enabled:    h.audit.Config().Enabled,
	}
	if scope == auditScopeAll {
		actors, err := h.audit.Actors(c.Request.Context())
		if err != nil {
			response.InternalError(c, "Failed to load the audit actors")
			return
		}
		resp.Actors = actors
	}
	response.OK(c, resp)
}

// Export answers GET /audit/export: the entries the caller can see (same filters as the
// list) as CSV, newest first, at most audit.export_max_rows rows.
func (h *AuditHandler) Export(c *gin.Context) {
	scope, userID, ok := auditScope(c)
	if !ok {
		c.JSON(http.StatusForbidden, response.NewErrorResponse("Insufficient permissions"))
		return
	}
	filter, err := auditFilterFromQuery(c, scope, userID)
	if err != nil {
		response.BadRequest(c, err.Error())
		return
	}
	name := "goonhub-audit-" + time.Now().UTC().Format("20060102-150405") + ".csv"
	c.Header("Content-Type", "text/csv; charset=utf-8")
	c.Header("Content-Disposition", `attachment; filename="`+name+`"`)
	c.Header("Cache-Control", "no-store")
	c.Status(http.StatusOK)
	if _, err := h.audit.ExportCSV(c.Request.Context(), filter, c.Writer); err != nil {
		// Headers are sent: the truncated file is all the client gets
		_ = c.Error(err)
	}
}
