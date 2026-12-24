package meilisearch

import (
	"context"
	"fmt"
	"os"
	"reflect"
	"slices"
	"testing"
	"time"

	meili "github.com/meilisearch/meilisearch-go"
	"go.uber.org/zap"
)

func TestSplitIDRanges(t *testing.T) {
	tests := []struct {
		min, max uint64
		parts    int
		want     []idRange
	}{
		{1, 10, 1, []idRange{{1, 10}}},
		{1, 10, 3, []idRange{{1, 4}, {5, 7}, {8, 10}}},
		{5, 6, 4, []idRange{{5, 5}, {6, 6}}}, // never more ranges than ids
		{7, 7, 8, []idRange{{7, 7}}},
		{0, 99, 0, []idRange{{0, 99}}},
	}
	for _, tt := range tests {
		got := splitIDRanges(tt.min, tt.max, tt.parts)
		if !reflect.DeepEqual(got, tt.want) {
			t.Fatalf("splitIDRanges(%d, %d, %d) = %v, want %v", tt.min, tt.max, tt.parts, got, tt.want)
		}
	}
}

func TestRangeCount(t *testing.T) {
	tests := []struct {
		count       int64
		parallelism int
		want        int
	}{
		{0, 8, 1},
		{1, 8, 1},
		{minIDsPerRange, 8, 1},
		{minIDsPerRange + 1, 8, 2},
		{95000, 8, 8},
		{95000, 1, 1},
	}
	for _, tt := range tests {
		if got := rangeCount(tt.count, tt.parallelism); got != tt.want {
			t.Fatalf("rangeCount(%d, %d) = %d, want %d", tt.count, tt.parallelism, got, tt.want)
		}
	}
}

func TestJoinFilters(t *testing.T) {
	if got := joinFilters(nil); got != "" {
		t.Fatalf("no filter: %q", got)
	}
	if got := joinFilters([]string{"tag_ids = 1"}); got != "tag_ids = 1" {
		t.Fatalf("one filter: %q", got)
	}
	got := joinFilters([]string{"tag_ids = 1", "(actors = \"a\" OR actors = \"b\")"})
	if want := "(tag_ids = 1) AND ((actors = \"a\" OR actors = \"b\"))"; got != want {
		t.Fatalf("got %q, want %q", got, want)
	}
}

// TestAllIDs_Integration checks that the IDs of a FetchAllIDs search (documents fetch, by id
// ranges or not, and the search fallback) are exactly the hits of the plain search, against a
// real Meilisearch. Set GOONHUB_TEST_MEILISEARCH_URL (and GOONHUB_TEST_MEILISEARCH_KEY) to run
// it; it uses a throwaway index.
func TestAllIDs_Integration(t *testing.T) {
	host := os.Getenv("GOONHUB_TEST_MEILISEARCH_URL")
	if host == "" {
		t.Skip("GOONHUB_TEST_MEILISEARCH_URL not set")
	}
	indexName := fmt.Sprintf("test_all_ids_%d", time.Now().UnixNano())
	client, err := NewClient(host, os.Getenv("GOONHUB_TEST_MEILISEARCH_KEY"), indexName, 1000, zap.NewNop())
	if err != nil {
		t.Fatalf("NewClient: %v", err)
	}
	t.Cleanup(func() {
		if _, err := client.client.DeleteIndex(indexName); err != nil {
			t.Logf("failed to delete test index: %v", err)
		}
	})

	// 60 scenes with gaps in the ids
	var docs []SceneDocument
	for i := 1; i <= 60; i++ {
		id := uint(i * 7)
		doc := SceneDocument{ID: id, Title: fmt.Sprintf("scene %d", i), Duration: float64(i * 10), TagIDs: []uint{}}
		if i%3 == 0 {
			doc.TagIDs = []uint{1}
			doc.Title = fmt.Sprintf("special scene %d", i)
		}
		docs = append(docs, doc)
	}
	task, err := client.client.Index(indexName).AddDocuments(docs, "id")
	if err != nil {
		t.Fatalf("add documents: %v", err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	done, err := client.client.WaitForTask(task.TaskUID, meili.WaitParams{Context: ctx, Interval: 50 * time.Millisecond})
	if err != nil || done.Status != meili.TaskStatusSucceeded {
		t.Fatalf("task %d: %v %+v", task.TaskUID, err, done)
	}

	// Reference: the plain search (one page holding everything up to limit)
	searchIDs := func(params SearchParams, limit int) []uint {
		t.Helper()
		params.Limit = limit
		result, err := client.Search(params)
		if err != nil {
			t.Fatalf("Search(%+v): %v", params, err)
		}
		return result.IDs
	}
	allIDs := func(params SearchParams) []uint {
		t.Helper()
		params.FetchAllIDs = true
		result, err := client.Search(params)
		if err != nil {
			t.Fatalf("Search(FetchAllIDs, %+v): %v", params, err)
		}
		if result.TotalCount != int64(len(result.IDs)) {
			t.Fatalf("total %d for %d ids", result.TotalCount, len(result.IDs))
		}
		return result.IDs
	}
	sorted := func(ids []uint) []uint {
		out := slices.Clone(ids)
		slices.Sort(out)
		return out
	}

	minDur := 200.0
	cases := []SearchParams{
		{},
		{TagIDs: []uint{1}},
		{MinDuration: &minDur},
		{ExcludeSceneIDs: []uint{7, 14, 21, 420}},
		{SceneIDs: []uint{7, 70, 140, 141, 9999}},
		{Query: "special"},
		{Query: "special", MinDuration: &minDur},
		{TagIDs: []uint{2}}, // nothing matches
	}
	oldMin := minIDsPerRange
	t.Cleanup(func() { minIDsPerRange = oldMin })
	for _, parallelism := range []int{1, 4, 8} {
		client.SetIDFetchParallelism(parallelism)
		minIDsPerRange = 5 // several ranges on 60 documents
		for _, params := range cases {
			want := sorted(searchIDs(params, 1000))
			got := allIDs(params)
			if !slices.Equal(sorted(got), want) {
				t.Fatalf("parallelism %d, %+v: got %v, want %v", parallelism, params, sorted(got), want)
			}
			if len(got) != len(want) {
				t.Fatalf("parallelism %d, %+v: duplicates in %v", parallelism, params, got)
			}
		}
	}

	// More matches than maxTotalHits: the search keeps only maxTotalHits of them, so must the
	// FetchAllIDs path
	client.maxTotalHits = 25
	client.SetIDFetchParallelism(4)
	for _, params := range []SearchParams{{}, {MinDuration: &minDur}} {
		want := searchIDs(params, 25)
		if len(want) != 25 {
			t.Fatalf("expected the search to be capped: %d", len(want))
		}
		if got := allIDs(params); !slices.Equal(sorted(got), sorted(want)) {
			t.Fatalf("capped %+v: got %v, want %v", params, sorted(got), sorted(want))
		}
	}
}
