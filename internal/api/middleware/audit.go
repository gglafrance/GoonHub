package middleware

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"

	"goonhub/internal/core"
	"goonhub/internal/data"

	"github.com/gin-gonic/gin"
)

// AuditRoute says how a route is recorded in the audit log (docs/AUDIT_LOG.md).
type AuditRoute struct {
	// Action is the action key (core action catalog)
	Action string
	// Resource is the resource type ("scene", "user", "tag"...): its name is snapshot
	// before the request (a deleted resource keeps its name in the log)
	Resource string
	// IDParam is the path parameter holding the resource ID
	IDParam string
	// IDsField is the JSON body field holding the resource ID or IDs (number, string or list)
	IDsField string
	// Fields are the JSON body fields copied into the details (secret-looking keys are
	// redacted anyway)
	Fields []string
}

const auditActionKey = "audit_action"

// SetAuditAction makes the audit log record the request as this action (core action catalog)
// instead of the one of its route, when the body changes what the route does.
func SetAuditAction(c *gin.Context, action string) {
	c.Set(auditActionKey, action)
}

// AuditSink receives the entries (core.AuditService).
type AuditSink interface {
	Record(r core.AuditRecord)
	Labels(resourceType string, ids []string) map[string]string
}

// AuditOptions configures the audit middleware.
type AuditOptions struct {
	// Routes maps "METHOD /api/v1/pattern" to its recording. A GET route is only recorded
	// when listed (e.g. an export); every other mutating route is recorded generically.
	Routes map[string]AuditRoute
	// Excluded are the routes never recorded (noisy ones: progress, likes, presence...)
	Excluded map[string]bool
	// MaxBodyBytes bounds the JSON body read for the IDs and fields (default 64 KiB)
	MaxBodyBytes int64
}

// auditMaxIDs bounds the IDs kept in an entry (and the labels looked up).
const auditMaxIDs = 100

// auditMaxErrorBytes bounds the error response kept for a failed request.
const auditMaxErrorBytes = 2048

// AuditRouteKey is the catalog key of a route.
func AuditRouteKey(method, route string) string {
	return strings.ToUpper(method) + " " + route
}

func isMutatingMethod(m string) bool {
	switch m {
	case http.MethodPost, http.MethodPut, http.MethodPatch, http.MethodDelete:
		return true
	}
	return false
}

// genericAuditAction is the action of a route missing from the catalog.
func genericAuditAction(method string) string {
	switch method {
	case http.MethodPost:
		return core.AuditActionAPICreate
	case http.MethodDelete:
		return core.AuditActionAPIDelete
	default:
		return core.AuditActionAPIUpdate
	}
}

// genericAuditCategory is the first segment of the route after /api/v1 (and /admin).
func genericAuditCategory(route string) string {
	parts := strings.Split(strings.Trim(strings.TrimPrefix(route, "/api/v1"), "/"), "/")
	for _, p := range parts {
		if p == "" || p == "admin" || strings.HasPrefix(p, ":") || strings.HasPrefix(p, "*") {
			continue
		}
		return strings.ReplaceAll(p, "-", "_")
	}
	return "api"
}

// bodyReadCloser gives back the part of the body read by the middleware, then the rest.
type bodyReadCloser struct {
	io.Reader
	io.Closer
}

// peekJSONBody reads a JSON object body (at most max bytes) and puts it back for the handler.
func peekJSONBody(c *gin.Context, max int64) map[string]any {
	if c.Request.Body == nil || c.ContentType() != "application/json" {
		return nil
	}
	orig := c.Request.Body
	buf, err := io.ReadAll(io.LimitReader(orig, max+1))
	c.Request.Body = bodyReadCloser{Reader: io.MultiReader(bytes.NewReader(buf), orig), Closer: orig}
	if err != nil || int64(len(buf)) > max {
		return nil
	}
	dec := json.NewDecoder(bytes.NewReader(buf))
	dec.UseNumber()
	var m map[string]any
	if err := dec.Decode(&m); err != nil {
		return nil
	}
	return m
}

// idStrings turns an ID value of a body (number, string or list) into strings.
func idStrings(v any) []string {
	switch t := v.(type) {
	case json.Number:
		return []string{t.String()}
	case string:
		if t == "" {
			return nil
		}
		return []string{t}
	case float64:
		return []string{strconv.FormatFloat(t, 'f', -1, 64)}
	case []any:
		out := make([]string, 0, len(t))
		for _, x := range t {
			out = append(out, idStrings(x)...)
		}
		return out
	}
	return nil
}

// auditCapture keeps the start of an error response (its "error" message goes into the
// details of a failed request).
type auditCapture struct {
	gin.ResponseWriter
	buf bytes.Buffer
}

func (w *auditCapture) Write(b []byte) (int, error) {
	if w.Status() >= 400 && w.buf.Len() < auditMaxErrorBytes {
		room := auditMaxErrorBytes - w.buf.Len()
		if room > len(b) {
			room = len(b)
		}
		w.buf.Write(b[:room])
	}
	return w.ResponseWriter.Write(b)
}

func (w *auditCapture) WriteString(s string) (int, error) {
	return w.Write([]byte(s))
}

// errorMessage returns the "error" of a JSON error response.
func (w *auditCapture) errorMessage() string {
	if w.buf.Len() == 0 {
		return ""
	}
	var body struct {
		Error string `json:"error"`
	}
	if err := json.Unmarshal(w.buf.Bytes(), &body); err != nil {
		return ""
	}
	return body.Error
}

// auditActor returns the authenticated user of the request.
func auditActor(c *gin.Context) (*uint, string) {
	if u, err := GetUserFromContext(c); err == nil && u != nil {
		id := u.UserID
		return &id, u.Username
	}
	return nil, ""
}

// Audit records the mutating requests of the routes it wraps (after the auth middleware):
// catalog routes with their action, resource and details, other mutating routes generically,
// failures (4xx/5xx) flagged. Excluded routes pass untouched. Recording never blocks the
// request (the sink queues).
func Audit(sink AuditSink, opts AuditOptions) gin.HandlerFunc {
	if opts.MaxBodyBytes <= 0 {
		opts.MaxBodyBytes = 64 << 10
	}
	return func(c *gin.Context) {
		if sink == nil {
			c.Next()
			return
		}
		method := c.Request.Method
		route := c.FullPath()
		key := AuditRouteKey(method, route)
		spec, known := opts.Routes[key]
		if route == "" || opts.Excluded[key] || (!known && !isMutatingMethod(method)) {
			c.Next()
			return
		}

		var body map[string]any
		if known && (spec.IDsField != "" || len(spec.Fields) > 0) {
			body = peekJSONBody(c, opts.MaxBodyBytes)
		}

		var ids []string
		if known {
			if spec.IDParam != "" {
				if v := c.Param(spec.IDParam); v != "" {
					ids = append(ids, v)
				}
			}
			if spec.IDsField != "" && body != nil {
				ids = append(ids, idStrings(body[spec.IDsField])...)
			}
		} else if len(c.Params) > 0 {
			ids = append(ids, c.Params[0].Value)
		}
		total := len(ids)
		if len(ids) > auditMaxIDs {
			ids = ids[:auditMaxIDs]
		}

		var labels map[string]string
		if known && spec.Resource != "" && len(ids) > 0 {
			labels = sink.Labels(spec.Resource, ids)
		}

		capture := &auditCapture{ResponseWriter: c.Writer}
		c.Writer = capture
		c.Next()
		c.Writer = capture.ResponseWriter

		status := capture.Status()
		actorID, actorName := auditActor(c)
		rec := core.AuditRecord{
			ActorID:       actorID,
			ActorUsername: actorName,
			Failed:        status >= 400,
			HTTPMethod:    method,
			HTTPRoute:     route,
			HTTPStatus:    status,
			IP:            c.ClientIP(),
			UserAgent:     c.Request.UserAgent(),
			RequestID:     c.GetString("RequestID"),
			Details:       map[string]any{},
		}
		if actorID == nil {
			rec.ActorKind = data.AuditActorAnonymous
		}
		if known {
			rec.Action = spec.Action
			if action := c.GetString(auditActionKey); action != "" {
				rec.Action = action
			}
			rec.ResourceType = spec.Resource
			for _, f := range spec.Fields {
				if v, ok := body[f]; ok {
					rec.Details[f] = v
				}
			}
		} else {
			rec.Action = genericAuditAction(method)
			rec.Category = genericAuditCategory(route)
			rec.Summary = fmt.Sprintf("%s %s", method, route)
		}
		switch {
		case total == 1:
			rec.ResourceID = ids[0]
			rec.ResourceLabel = labels[ids[0]]
		case total > 1:
			rec.Details["ids"] = ids
			rec.Details["count"] = total
			if len(labels) > 0 {
				rec.Details["labels"] = orderedLabels(ids, labels)
			}
			if a, ok := core.LookupAuditAction(rec.Action); ok {
				rec.Summary = fmt.Sprintf("%s (%d)", a.Label, total)
			}
		}
		if rec.Failed {
			if msg := capture.errorMessage(); msg != "" {
				rec.Details["error"] = msg
			}
		}
		sink.Record(rec)
	}
}

// orderedLabels lists the labels found, in the order of the IDs ("id: label").
func orderedLabels(ids []string, labels map[string]string) []string {
	out := make([]string, 0, len(labels))
	for _, id := range ids {
		if l, ok := labels[id]; ok {
			out = append(out, id+": "+l)
		}
	}
	return out
}

// LockoutChecker tells whether sign-ins of a username are locked (core.AuthService).
type LockoutChecker interface {
	IsLockedOut(username string) bool
}

// UserLookup finds the account of a username (ID and exact username).
type UserLookup func(username string) (uint, string, bool)

// AuditLogin records the sign-ins: success (when enabled), failure, attempt on a locked
// account, and the failure that locks the account. Rate-limited attempts (429) are not
// recorded (the limiter logs them). The password is never read.
func AuditLogin(sink AuditSink, lockout LockoutChecker, lookup UserLookup, recordSuccess bool) gin.HandlerFunc {
	return func(c *gin.Context) {
		if sink == nil {
			c.Next()
			return
		}
		var username string
		if body := peekJSONBody(c, 4<<10); body != nil {
			if s, ok := body["username"].(string); ok {
				username = strings.TrimSpace(s)
			}
		}
		lockedBefore := username != "" && lockout != nil && lockout.IsLockedOut(username)
		c.Next()

		status := c.Writer.Status()
		if status == http.StatusTooManyRequests || (status < 400 && !recordSuccess) {
			return
		}
		rec := core.AuditRecord{
			ActorUsername: username,
			ActorKind:     data.AuditActorAnonymous,
			HTTPMethod:    c.Request.Method,
			HTTPRoute:     c.FullPath(),
			HTTPStatus:    status,
			IP:            c.ClientIP(),
			UserAgent:     c.Request.UserAgent(),
			RequestID:     c.GetString("RequestID"),
		}
		var userID uint
		var known bool
		if lookup != nil && username != "" {
			var exact string
			userID, exact, known = lookup(username)
			if known {
				rec.ResourceType, rec.ResourceID, rec.ResourceLabel = "user", strconv.FormatUint(uint64(userID), 10), exact
			}
		}
		switch {
		case status < 400:
			rec.Action = core.AuditActionLogin
			if known {
				rec.ActorID, rec.ActorKind, rec.ActorUsername = &userID, data.AuditActorUser, rec.ResourceLabel
			}
		case lockedBefore:
			rec.Action, rec.Failed = core.AuditActionLoginBlocked, true
		case lockout != nil && username != "" && lockout.IsLockedOut(username):
			rec.Action, rec.Failed = core.AuditActionLockout, true
		default:
			rec.Action, rec.Failed = core.AuditActionLoginFailed, true
			if !known && username != "" {
				rec.Details = map[string]any{"unknown_user": true}
			}
		}
		sink.Record(rec)
	}
}

// BuildAuditExclusions returns the excluded routes: the defaults, minus include, plus
// exclude (entries "METHOD /api/v1/pattern", method case-insensitive).
func BuildAuditExclusions(defaults, include, exclude []string) map[string]bool {
	norm := func(s string) string {
		fields := strings.Fields(s)
		if len(fields) != 2 {
			return ""
		}
		return AuditRouteKey(fields[0], fields[1])
	}
	out := map[string]bool{}
	for _, d := range defaults {
		if k := norm(d); k != "" {
			out[k] = true
		}
	}
	for _, i := range include {
		delete(out, norm(i))
	}
	for _, e := range exclude {
		if k := norm(e); k != "" {
			out[k] = true
		}
	}
	return out
}
