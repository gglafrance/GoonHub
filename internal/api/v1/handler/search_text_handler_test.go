package handler

import (
	"encoding/json"
	"reflect"
	"testing"

	"goonhub/internal/api/v1/request"
	"goonhub/internal/api/v1/response"
	"goonhub/internal/core"
	"goonhub/internal/data"
	"goonhub/internal/searchquery"
)

// The text options of GET /scenes: match_type (current and legacy values) and search_in.
func TestSearchParamsFromRequest_TextOptions(t *testing.T) {
	tests := []struct {
		query    string
		mode     searchquery.Mode
		searchIn []string
	}{
		{"q=men", searchquery.ModeSmart, nil},
		{"q=men&match_type=smart", searchquery.ModeSmart, nil},
		{"q=men&match_type=words", searchquery.ModeWords, nil},
		{"q=men&match_type=exact&search_in=title,file", searchquery.ModeExact, []string{"title", "file"}},
		// links and saved data from before the search modes
		{"q=men&match_type=broad", searchquery.ModeSmart, nil},
		{"q=men&match_type=strict", searchquery.ModeWords, nil},
		{"q=men&match_type=frequency", searchquery.ModeSmart, nil},
	}
	for _, tt := range tests {
		req := bindSearchQuery(t, tt.query)
		params := searchParamsFromRequest(&req, 1)
		if got := searchquery.ParseMode(params.MatchMode); got != tt.mode {
			t.Fatalf("%s: mode %s, want %s", tt.query, got, tt.mode)
		}
		if !reflect.DeepEqual(params.SearchIn, tt.searchIn) {
			t.Fatalf("%s: search_in %v, want %v", tt.query, params.SearchIn, tt.searchIn)
		}
		if params.Query != "men" {
			t.Fatalf("%s: query %q", tt.query, params.Query)
		}
	}
}

// Saved searches store the current mode names, and old ones are given back as current ones.
func TestSavedSearchTextOptions(t *testing.T) {
	f := requestFiltersToData(request.SavedSearchFilters{Query: "x", MatchType: "strict", SearchIn: []string{"tags", "bogus", "title"}})
	if f.MatchType != "words" || !reflect.DeepEqual(f.SearchIn, []string{"title", "tags"}) {
		t.Fatalf("stored = %q %v", f.MatchType, f.SearchIn)
	}
	if f = requestFiltersToData(request.SavedSearchFilters{MatchType: "broad"}); f.MatchType != "" || f.SearchIn != nil {
		t.Fatalf("smart is stored as the default: %q %v", f.MatchType, f.SearchIn)
	}
	for stored, want := range map[string]string{"strict": "words", "frequency": "", "broad": "", "exact": "exact", "": ""} {
		out := response.NewSavedSearchResponse(&data.SavedSearch{Filters: data.Filters{MatchType: stored}})
		if out.Filters.MatchType != want {
			t.Fatalf("stored %q given back as %q, want %q", stored, out.Filters.MatchType, want)
		}
	}
}

// The text_query of the response: clauses, hint, ignored terms.
func TestTextQueryInfo(t *testing.T) {
	ts := core.ResolveTextSearch(`title:"[MEN]" -trailer file:x`, "words", nil, true)
	raw, err := json.Marshal(response.NewTextQueryInfo(&ts))
	if err != nil {
		t.Fatal(err)
	}
	var got map[string]any
	if err := json.Unmarshal(raw, &got); err != nil {
		t.Fatal(err)
	}
	if got["mode"] != "words" || got["uses_syntax"] != true || got["all_fields"] != true {
		t.Fatalf("info = %s", raw)
	}
	clauses := got["clauses"].([]any)
	if len(clauses) != 2 {
		t.Fatalf("clauses = %s", raw)
	}
	first := clauses[0].(map[string]any)["terms"].([]any)[0].(map[string]any)
	if first["field"] != "title" || first["text"] != "[MEN]" || first["quoted"] != true {
		t.Fatalf("first clause = %v", first)
	}
	if clauses[1].(map[string]any)["exclude"] != true {
		t.Fatalf("second clause = %v", clauses[1])
	}
	if ignored := got["ignored"].([]any); len(ignored) != 1 || ignored[0] != "file:x" {
		t.Fatalf("ignored = %v", got["ignored"])
	}
	hint := got["hint"].(map[string]any)
	if hint["kind"] != "exact" || hint["text"] != "[MEN]" {
		t.Fatalf("hint = %v", hint)
	}
	// without file permission, the fields never include file
	for _, f := range got["search_in"].([]any) {
		if f == "file" {
			t.Fatalf("search_in = %v", got["search_in"])
		}
	}
}
