package core

import (
	"encoding/json"
	"fmt"
	"sort"
	"strings"
	"unicode/utf8"

	"goonhub/internal/data"
)

// Limits of the details of an audit entry: the log keeps small facts, never documents.
const (
	auditMaxDepth       = 4
	auditMaxString      = 300
	auditMaxListItems   = 200
	auditMaxMapKeys     = 50
	auditMaxDetailsSize = 16 << 10
)

// AuditRedacted replaces the value of a sensitive key.
const AuditRedacted = "[redacted]"

// auditSecretKeyParts are the key fragments whose values are never stored (passwords,
// tokens, webhook URLs, API keys...).
var auditSecretKeyParts = []string{
	"password", "passwd", "secret", "token", "apikey", "api_key", "authorization",
	"cookie", "credential", "webhook", "url", "signature", "private",
}

// isAuditSecretKey reports whether a details key may hold a secret.
func isAuditSecretKey(key string) bool {
	k := strings.ToLower(key)
	if k == "key" || strings.HasSuffix(k, "_key") || strings.HasSuffix(k, "-key") {
		return true
	}
	for _, part := range auditSecretKeyParts {
		if strings.Contains(k, part) {
			return true
		}
	}
	return false
}

// SanitizeAuditDetails returns a copy of the details safe to store: secret keys redacted,
// strings, lists and maps truncated, nesting bounded, and the whole object kept under
// auditMaxDetailsSize (else only its keys are kept).
func SanitizeAuditDetails(in map[string]any) map[string]any {
	if len(in) == 0 {
		return map[string]any{}
	}
	out, _ := sanitizeAuditValue(in, 0).(map[string]any)
	if out == nil {
		out = map[string]any{}
	}
	if raw, err := json.Marshal(out); err != nil || len(raw) > auditMaxDetailsSize {
		keys := make([]string, 0, len(out))
		for k := range out {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		return map[string]any{"truncated": true, "keys": keys}
	}
	return out
}

func truncateAuditString(s string, max int) string {
	if len(s) <= max {
		return s
	}
	cut := max
	for cut > 0 && !utf8.RuneStart(s[cut]) {
		cut--
	}
	return s[:cut] + "..."
}

func sanitizeAuditValue(v any, depth int) any {
	if depth > auditMaxDepth {
		return "..."
	}
	switch t := v.(type) {
	case nil, bool, int, int8, int16, int32, int64, uint, uint8, uint16, uint32, uint64, float32, float64, json.Number:
		return t
	case string:
		return truncateAuditString(t, auditMaxString)
	case map[string]any:
		keys := make([]string, 0, len(t))
		for k := range t {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		out := make(map[string]any, len(keys))
		for i, k := range keys {
			if i >= auditMaxMapKeys {
				out["_more_keys"] = len(keys) - auditMaxMapKeys
				break
			}
			if isAuditSecretKey(k) {
				out[k] = AuditRedacted
				continue
			}
			val := t[k]
			if list, ok := asAuditList(val); ok && len(list) > auditMaxListItems {
				out[k+"_total"] = len(list)
			}
			out[k] = sanitizeAuditValue(val, depth+1)
		}
		return out
	case data.AuditDetails:
		return sanitizeAuditValue(map[string]any(t), depth)
	default:
		if list, ok := asAuditList(v); ok {
			n := len(list)
			if n > auditMaxListItems {
				n = auditMaxListItems
			}
			out := make([]any, n)
			for i := 0; i < n; i++ {
				out[i] = sanitizeAuditValue(list[i], depth+1)
			}
			return out
		}
		// Structs and other values: through JSON, as the API would show them
		raw, err := json.Marshal(v)
		if err != nil {
			return fmt.Sprintf("%v", v)
		}
		var generic any
		if err := json.Unmarshal(raw, &generic); err != nil {
			return truncateAuditString(string(raw), auditMaxString)
		}
		if _, isMap := generic.(map[string]any); isMap {
			return sanitizeAuditValue(generic, depth)
		}
		if _, isList := generic.([]any); isList {
			return sanitizeAuditValue(generic, depth)
		}
		return generic
	}
}

// asAuditList returns the items of the common list types.
func asAuditList(v any) ([]any, bool) {
	switch t := v.(type) {
	case []any:
		return t, true
	case []string:
		out := make([]any, len(t))
		for i, x := range t {
			out[i] = x
		}
		return out, true
	case []uint:
		out := make([]any, len(t))
		for i, x := range t {
			out[i] = x
		}
		return out, true
	case []int:
		out := make([]any, len(t))
		for i, x := range t {
			out[i] = x
		}
		return out, true
	case []int64:
		out := make([]any, len(t))
		for i, x := range t {
			out[i] = x
		}
		return out, true
	case []uint64:
		out := make([]any, len(t))
		for i, x := range t {
			out[i] = x
		}
		return out, true
	}
	return nil, false
}
