package changelog

import (
	"strings"
	"testing"
	"testing/fstest"
)

// The embedded changelog must always parse: a broken file would hide every entry.
func TestLoadEmbedded(t *testing.T) {
	cl, err := Load()
	if err != nil {
		t.Fatalf("embedded changelog: %v", err)
	}
	if len(cl.Releases) == 0 {
		t.Fatal("no release")
	}
	for i := 1; i < len(cl.Releases); i++ {
		if cl.Releases[i].Day().After(cl.Releases[i-1].Day()) {
			t.Fatalf("releases not newest first: %s before %s", cl.Releases[i-1].Date, cl.Releases[i].Date)
		}
	}
}

func fsWith(files map[string]string) fstest.MapFS {
	m := fstest.MapFS{}
	for name, body := range files {
		m["releases/"+name] = &fstest.MapFile{Data: []byte(body)}
	}
	return m
}

const validRelease = `
id: r1
date: 2026-12-01
title: First
entries:
  - id: a
    title: Entry A
    description: Text
`

func TestParse_DefaultsAndOrder(t *testing.T) {
	cl, err := Parse(fsWith(map[string]string{
		"a.yaml": validRelease,
		"b.yaml": `
id: r0
date: "2026-11-02"
title: "  Older  "
history: true
entries:
  - id: b
    category: fixed
    title: Entry B
    icon: " heroicons:play-circle "
    description: |
      Line one
      Line two
    link: /settings?tab=app
    link_label: Open
    permissions: [jobs:manage, users:manage]
`,
	}), "releases")
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	if len(cl.Releases) != 2 || cl.Releases[0].ID != "r1" || cl.Releases[1].ID != "r0" {
		t.Fatalf("unexpected order: %+v", cl.Releases)
	}
	a := cl.Releases[0].Entries[0]
	if a.Category != CategoryNew {
		t.Fatalf("default category: %q", a.Category)
	}
	old := cl.Releases[1]
	if !old.History || old.Title != "Older" || old.Date != "2026-11-02" {
		t.Fatalf("release fields: %+v", old)
	}
	if old.Entries[0].Icon != "heroicons:play-circle" || a.Icon != "" {
		t.Fatalf("icons: %q, %q", old.Entries[0].Icon, a.Icon)
	}
	if old.Entries[0].Description != "Line one\nLine two" {
		t.Fatalf("description: %q", old.Entries[0].Description)
	}
	if got := cl.Permissions(); strings.Join(got, ",") != "jobs:manage,users:manage" {
		t.Fatalf("permissions: %v", got)
	}
}

func TestParse_Invalid(t *testing.T) {
	entry := func(extra string) string {
		return "id: r\ndate: 2026-12-01\ntitle: T\nentries:\n  - id: e\n    title: T\n    description: D\n" + extra
	}
	tests := []struct {
		name string
		body string
		want string
	}{
		{"unknown key", entry("    color: red\n"), "field color not found"},
		{"bad date", "id: r\ndate: 01/12/2026\ntitle: T\nentries:\n  - id: e\n    title: T\n    description: D\n", "not YYYY-MM-DD"},
		{"no entries", "id: r\ndate: 2026-12-01\ntitle: T\n", "no entries"},
		{"bad id", "id: R_1\ndate: 2026-12-01\ntitle: T\nentries:\n  - id: e\n    title: T\n    description: D\n", "id must match"},
		{"bad category", entry("    category: breaking\n"), "category"},
		{"missing title", "id: r\ndate: 2026-12-01\ntitle: T\nentries:\n  - id: e\n    description: D\n", "title: required"},
		{"missing description", "id: r\ndate: 2026-12-01\ntitle: T\nentries:\n  - id: e\n    title: T\n", "description: required"},
		{"external link", entry("    link: https://example.com\n    link_label: Go\n"), "app path"},
		{"protocol relative link", entry("    link: //evil.example\n    link_label: Go\n"), "app path"},
		{"link without label", entry("    link: /playlists\n"), "link_label: required"},
		{"label without link", entry("    link_label: Go\n"), "without a link"},
		{"bad permission", entry("    permissions: [admin]\n"), "not a permission name"},
		{"bad icon", entry("    icon: play-circle\n"), "heroicons name"},
		{"icon of another set", entry("    icon: mdi:play\n"), "heroicons name"},
		{"too long title", strings.Replace(entry(""), "title: T\n    description", "title: "+strings.Repeat("x", MaxTitleLength+1)+"\n    description", 1), "at most"},
		{"two documents", entry("---\nid: other\n"), "one release per file"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := Parse(fsWith(map[string]string{"x.yaml": tt.body}), "releases")
			if err == nil || !strings.Contains(err.Error(), tt.want) {
				t.Fatalf("got %v, want an error containing %q", err, tt.want)
			}
		})
	}
}

func TestParse_DuplicateIDs(t *testing.T) {
	other := strings.Replace(validRelease, "id: r1", "id: r2", 1)
	if _, err := Parse(fsWith(map[string]string{"a.yaml": validRelease, "b.yaml": other}), "releases"); err == nil || !strings.Contains(err.Error(), "already used") {
		t.Fatalf("duplicate entry id: %v", err)
	}
	same := strings.Replace(validRelease, "id: a", "id: b", 1)
	if _, err := Parse(fsWith(map[string]string{"a.yaml": validRelease, "b.yaml": same}), "releases"); err == nil || !strings.Contains(err.Error(), "duplicate release id") {
		t.Fatalf("duplicate release id: %v", err)
	}
}

func TestEntryVisible(t *testing.T) {
	has := func(p string) bool { return p == "jobs:manage" }
	if !(Entry{}).Visible(has) {
		t.Fatal("an entry without permissions is visible to everyone")
	}
	if !(Entry{Permissions: []string{"users:manage", "jobs:manage"}}).Visible(has) {
		t.Fatal("one of the permissions is enough")
	}
	if (Entry{Permissions: []string{"users:manage"}}).Visible(has) {
		t.Fatal("hidden without the permission")
	}
}

func TestIsAppPath(t *testing.T) {
	for link, want := range map[string]bool{
		"/":                   true,
		"/settings?tab=app":   true,
		"//host":              false,
		"https://x":           false,
		"javascript:alert(1)": false,
		"/a b":                false,
		"relative":            false,
		"/\\evil.example":     false,
	} {
		if got := IsAppPath(link); got != want {
			t.Errorf("%q: got %v, want %v", link, got, want)
		}
	}
}
