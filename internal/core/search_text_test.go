package core

import (
	"reflect"
	"testing"

	"goonhub/internal/searchquery"
)

func TestResolveTextSearch_Scope(t *testing.T) {
	ts := ResolveTextSearch("men", "", nil, false)
	if !ts.AllFields || !reflect.DeepEqual(ts.Scope, searchquery.AllFields) || ts.Mode != searchquery.ModeSmart {
		t.Fatalf("default = %+v", ts)
	}
	// Without files:view_paths the file field is never searched
	ts = ResolveTextSearch("men", "", nil, true)
	for _, f := range ts.Scope {
		if f == searchquery.FieldFile {
			t.Fatalf("file searched without permission: %v", ts.Scope)
		}
	}
	if !ts.AllFields || len(ts.Scope) != len(searchquery.AllFields)-1 {
		t.Fatalf("hidden files scope = %+v", ts)
	}
	ts = ResolveTextSearch("men", "exact", []string{"file", "title"}, true)
	if !reflect.DeepEqual(ts.Scope, []searchquery.Field{searchquery.FieldTitle}) || ts.AllFields {
		t.Fatalf("file removed from the scope: %+v", ts)
	}
	// Only file asked without the permission: the content fields
	ts = ResolveTextSearch("men", "", []string{"file"}, true)
	if !ts.AllFields || len(ts.Scope) != len(searchquery.AllFields)-1 {
		t.Fatalf("file-only scope without permission = %+v", ts)
	}
	// file: terms are ignored without the permission, and said so
	ts = ResolveTextSearch("file:secret OR title:x men", "", nil, true)
	if len(ts.Ignored) != 1 || ts.Ignored[0] != "file:secret" {
		t.Fatalf("ignored = %v", ts.Ignored)
	}
	if len(ts.Query.Clauses) != 2 || len(ts.Query.Clauses[0].Terms) != 1 || ts.Query.Clauses[0].Terms[0].Field != searchquery.FieldTitle {
		t.Fatalf("clauses = %+v", ts.Query.Clauses)
	}
	// With the permission they are searched
	ts = ResolveTextSearch("file:secret", "", nil, false)
	if len(ts.Ignored) != 0 || ts.Query.Clauses[0].Terms[0].Field != searchquery.FieldFile {
		t.Fatalf("file term with permission = %+v", ts)
	}
}

func TestResolveTextSearch_Hint(t *testing.T) {
	cases := []struct {
		raw, mode string
		want      *TextHint
	}{
		{"[MEN]", "", &TextHint{Kind: TextHintExact, Text: "[MEN]"}},
		{"big [MEN]", "words", &TextHint{Kind: TextHintExact, Text: "[MEN]"}},
		{"men", "", nil},
		{"S01E02", "", nil},
		{"men -[x]", "", nil}, // an exclusion is not a hint
		{"[MEN]", "exact", nil},
		{"-HD", "exact", &TextHint{Kind: TextHintQuote, Text: "-HD", Query: `"-HD"`}},
		{"x -HD", "exact", nil},
	}
	for _, tc := range cases {
		got := ResolveTextSearch(tc.raw, tc.mode, nil, false).Hint
		if !reflect.DeepEqual(got, tc.want) {
			t.Fatalf("hint(%q, %q) = %+v, want %+v", tc.raw, tc.mode, got, tc.want)
		}
	}
}

func TestMeiliTerm(t *testing.T) {
	w := func(text string, quoted bool) searchquery.Term { return searchquery.Term{Text: text, Quoted: quoted} }
	cases := []struct {
		term    searchquery.Term
		mode    searchquery.Mode
		exclude bool
		want    string
	}{
		{w("men", false), searchquery.ModeSmart, false, "men"},
		{w("[MEN]", false), searchquery.ModeSmart, false, "[MEN]"},
		{w("men", false), searchquery.ModeWords, false, `"men"`},
		{w("big party", true), searchquery.ModeSmart, false, `"big party"`},
		{w("trailer", false), searchquery.ModeSmart, true, `-"trailer"`},
		{w(`12" vinyl`, true), searchquery.ModeWords, false, `"12 vinyl"`},
		{w("[]", false), searchquery.ModeWords, false, ""},
		{w("-x", false), searchquery.ModeSmart, false, "x"},
	}
	for _, tc := range cases {
		if got := meiliTerm(tc.term, tc.mode, tc.exclude); got != tc.want {
			t.Fatalf("meiliTerm(%+v, %s, %v) = %q, want %q", tc.term, tc.mode, tc.exclude, got, tc.want)
		}
	}
}

func TestPlanMeili(t *testing.T) {
	plan := func(raw, mode string, scope []string, hide bool) meiliPlan {
		return planMeili(ResolveTextSearch(raw, mode, scope, hide))
	}

	p := plan("big party", "", nil, false)
	if p.Query != "big party" || p.Attrs != nil || p.Strategy != "last" || len(p.Sets) != 0 {
		t.Fatalf("smart = %+v", p)
	}
	p = plan("[MEN] big", "strict", nil, false)
	if p.Query != `"[MEN]" "big"` || p.Strategy != "all" {
		t.Fatalf("words = %+v", p)
	}
	p = plan("men", "", []string{"title", "tags"}, false)
	if !reflect.DeepEqual(p.Attrs, []string{"title", "tag_names"}) {
		t.Fatalf("scope attrs = %v", p.Attrs)
	}
	p = plan("men", "", nil, true)
	if len(p.Attrs) == 0 {
		t.Fatal("without files:view_paths the attributes must be explicit")
	}
	for _, a := range p.Attrs {
		if a == "path" || a == "original_filename" || a == "alternative_titles" {
			t.Fatalf("file attribute searched: %v", p.Attrs)
		}
	}

	// Every positive term has a prefix: the first field is the main query, the scope
	// exclusion becomes a set
	p = plan(`title:"[MEN]" -trailer`, "words", nil, false)
	if p.Query != `"[MEN]"` || !reflect.DeepEqual(p.Attrs, []string{"title"}) || len(p.Sets) != 1 ||
		!p.Sets[0].Exclude || p.Sets[0].Alts[0].Query != `"trailer"` || p.Sets[0].Alts[0].Attrs != nil {
		t.Fatalf("prefixed plan = %+v", p)
	}
	// Scope terms are the main query, prefixed ones and OR clauses are sets
	p = plan(`men -trailer tag:gay blonde OR brunette`, "", nil, false)
	if p.Query != `men -"trailer"` || p.Attrs != nil || len(p.Sets) != 2 {
		t.Fatalf("mixed plan = %+v", p)
	}
	if p.Sets[0].Exclude || !reflect.DeepEqual(p.Sets[0].Alts, []meiliAlt{{Query: "gay", Attrs: []string{"tag_names"}}}) {
		t.Fatalf("tag set = %+v", p.Sets[0])
	}
	if len(p.Sets[1].Alts) != 2 || p.Sets[1].Alts[1].Query != "brunette" {
		t.Fatalf("or set = %+v", p.Sets[1])
	}
	// Excluded prefixed term
	p = plan(`men -tag:solo`, "", nil, false)
	if p.Query != "men" || len(p.Sets) != 1 || !p.Sets[0].Exclude || p.Sets[0].Alts[0].Query != `"solo"` {
		t.Fatalf("excluded field = %+v", p)
	}
	// Symbols only: nothing to search
	if p = plan("[]", "words", nil, false); p.Query != "" || len(p.Sets) != 0 {
		t.Fatalf("symbols only = %+v", p)
	}
}

func TestRankPage(t *testing.T) {
	rank := []uint{9, 3, 7, 1}
	// Meilisearch kept 3, 1, 7 (9 filtered out), in its own order; 5 is unknown to the rank
	got := rankPage([]uint{1, 5, 7, 3}, rank, 1, 2)
	if !reflect.DeepEqual(got.IDs, []uint{3, 7}) || got.Total != 4 {
		t.Fatalf("page 1 = %+v", got)
	}
	got = rankPage([]uint{1, 5, 7, 3}, rank, 2, 2)
	if !reflect.DeepEqual(got.IDs, []uint{1, 5}) {
		t.Fatalf("page 2 = %+v", got)
	}
}
