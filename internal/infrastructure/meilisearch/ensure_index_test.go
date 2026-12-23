package meilisearch

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	"go.uber.org/zap"
)

// fakeMeili keeps the settings of one index and records the writes.
type fakeMeili struct {
	exists   bool
	settings map[string]any
	writes   []string
}

func (f *fakeMeili) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	answer := func(code int, v any) {
		w.WriteHeader(code)
		_ = json.NewEncoder(w).Encode(v)
	}
	task := map[string]any{"taskUid": 1, "status": "enqueued"}
	switch path := strings.TrimPrefix(r.URL.Path, "/indexes/scenes/settings"); {
	case strings.HasPrefix(r.URL.Path, "/tasks/"):
		answer(http.StatusOK, map[string]any{"uid": 1, "status": "succeeded"})
	case r.URL.Path == "/indexes" && r.Method == http.MethodPost:
		f.exists = true
		f.writes = append(f.writes, "create")
		answer(http.StatusAccepted, task)
	case path == "" && r.Method == http.MethodGet:
		if !f.exists {
			answer(http.StatusNotFound, map[string]any{"code": "index_not_found", "message": "not found"})
			return
		}
		answer(http.StatusOK, f.settings)
	default:
		name := map[string]string{"searchable-attributes": "searchableAttributes", "filterable-attributes": "filterableAttributes",
			"sortable-attributes": "sortableAttributes", "faceting": "faceting", "pagination": "pagination"}[strings.TrimPrefix(path, "/")]
		raw, _ := io.ReadAll(r.Body)
		var v any
		if name == "" || json.Unmarshal(raw, &v) != nil {
			answer(http.StatusBadRequest, map[string]any{"code": "bad_request"})
			return
		}
		if list, ok := v.([]any); ok && name != "searchableAttributes" { // sets come back sorted
			slices.SortFunc(list, func(a, b any) int { return strings.Compare(a.(string), b.(string)) })
		}
		f.settings[name] = v
		f.writes = append(f.writes, name)
		answer(http.StatusAccepted, task)
	}
}

func TestEnsureIndexSendsOnlyWhatChanged(t *testing.T) {
	fake := &fakeMeili{settings: map[string]any{}}
	srv := httptest.NewServer(fake)
	defer srv.Close()
	ensure := func(maxHits int64) []string {
		t.Helper()
		fake.writes = nil
		c, err := NewClient(srv.URL, "", "scenes", maxHits, zap.NewNop())
		if err != nil {
			t.Fatal(err)
		}
		if err := c.EnsureIndex(); err != nil {
			t.Fatal(err)
		}
		return fake.writes
	}
	all := []string{"create", "searchableAttributes", "filterableAttributes", "sortableAttributes", "faceting", "pagination"}
	if got := ensure(5000); !slices.Equal(got, all) {
		t.Fatalf("new index: %v", got)
	}
	if got := ensure(5000); len(got) != 0 {
		t.Fatalf("configured index written again: %v", got)
	}
	if got := ensure(6000); !slices.Equal(got, []string{"pagination"}) {
		t.Fatalf("new limit: %v", got)
	}
	fake.settings["filterableAttributes"] = []string{"studio", "tag_ids"}
	if got := ensure(6000); !slices.Equal(got, []string{"filterableAttributes"}) {
		t.Fatalf("older version: %v", got)
	}
	// the order of the searchable attributes is their weight
	reversed := slices.Clone(SearchableAttributes)
	slices.Reverse(reversed)
	fake.settings["searchableAttributes"] = reversed
	if got := ensure(6000); !slices.Equal(got, []string{"searchableAttributes"}) {
		t.Fatalf("other order: %v", got)
	}
}
