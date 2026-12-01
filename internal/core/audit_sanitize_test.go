package core

import (
	"strings"
	"testing"
)

func TestIsAuditSecretKey(t *testing.T) {
	cases := map[string]bool{
		"password": true, "new_password": true, "token": true, "api_key": true, "apiKey": true,
		"key": true, "webhook_url": true, "url": true, "Authorization": true, "client_secret": true,
		"name": false, "scene_ids": false, "monkey": false, "keyboard": false, "role": false,
	}
	for k, want := range cases {
		if got := isAuditSecretKey(k); got != want {
			t.Errorf("isAuditSecretKey(%q) = %v, want %v", k, got, want)
		}
	}
}

func TestSanitizeAuditDetails(t *testing.T) {
	ids := make([]uint, 250)
	for i := range ids {
		ids[i] = uint(i + 1)
	}
	in := map[string]any{
		"name":   strings.Repeat("é", 400),
		"ids":    ids,
		"nested": map[string]any{"token": "abc", "ok": true, "deep": map[string]any{"a": map[string]any{"b": map[string]any{"c": map[string]any{"d": 1}}}}},
		"struct": struct {
			A int    `json:"a"`
			B string `json:"secret"`
		}{1, "s"},
	}
	out := SanitizeAuditDetails(in)
	name := out["name"].(string)
	if len(name) > auditMaxString+3 || !strings.HasSuffix(name, "...") {
		t.Fatalf("string not truncated: %d", len(name))
	}
	if list := out["ids"].([]any); len(list) != auditMaxListItems || out["ids_total"] != 250 {
		t.Fatalf("list not truncated: %d, total %v", len(list), out["ids_total"])
	}
	nested := out["nested"].(map[string]any)
	if nested["token"] != AuditRedacted || nested["ok"] != true {
		t.Fatalf("nested: %+v", nested)
	}
	st := out["struct"].(map[string]any)
	if st["secret"] != AuditRedacted || st["a"] != float64(1) {
		t.Fatalf("struct: %+v", st)
	}
	if len(SanitizeAuditDetails(nil)) != 0 {
		t.Fatal("nil details not empty")
	}
}

func TestSanitizeAuditDetailsTooBig(t *testing.T) {
	in := map[string]any{}
	for i := 0; i < 49; i++ {
		in[strings.Repeat("k", 5)+string(rune('a'+i%26))+string(rune('a'+i/26))] = strings.Repeat("x", 299)
	}
	in["list"] = func() []string {
		out := make([]string, 200)
		for i := range out {
			out[i] = strings.Repeat("y", 200)
		}
		return out
	}()
	out := SanitizeAuditDetails(in)
	if out["truncated"] != true {
		t.Fatalf("oversized details kept: %d keys", len(out))
	}
}
