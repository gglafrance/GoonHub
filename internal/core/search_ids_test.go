package core

import (
	"testing"

	"goonhub/internal/data"
)

func TestPageOf(t *testing.T) {
	ids := []uint{5, 4, 3, 2, 1}
	tests := []struct {
		page, limit int
		want        []uint
	}{
		{1, 2, []uint{5, 4}},
		{3, 2, []uint{1}},
		{4, 2, []uint{}},
		{1, 10, []uint{5, 4, 3, 2, 1}},
	}
	for _, tt := range tests {
		got := pageOf(ids, tt.page, tt.limit)
		if len(got) != len(tt.want) {
			t.Fatalf("page %d/%d = %v, want %v", tt.page, tt.limit, got, tt.want)
		}
		for i := range got {
			if got[i] != tt.want[i] {
				t.Fatalf("page %d/%d = %v, want %v", tt.page, tt.limit, got, tt.want)
			}
		}
	}
}

// The random page of IDs is the one handleRandomSort reads the scenes of: same IDs, same order.
func TestRandomSortPage(t *testing.T) {
	ids := make([]uint, 50)
	for i := range ids {
		ids[i] = uint(i + 1)
	}
	first := randomSortPage(ids, data.SceneSearchParams{Page: 1, Limit: 20, Seed: 7})
	whole := randomSortPage(ids, data.SceneSearchParams{Page: 1, Limit: 50, Seed: 7})
	if len(first.IDs) != 20 || first.Total != 50 || first.Seed != 7 {
		t.Fatalf("first page = %+v", first)
	}
	for i, id := range first.IDs {
		if whole.IDs[i] != id {
			t.Fatalf("a larger page must start with the same order: %v vs %v", first.IDs, whole.IDs[:20])
		}
	}
	if past := randomSortPage(ids, data.SceneSearchParams{Page: 4, Limit: 20, Seed: 7}); len(past.IDs) != 0 || past.Total != 50 {
		t.Fatalf("past the end = %+v", past)
	}
}

func TestSearchIDs_WithoutMeilisearch(t *testing.T) {
	svc := &SearchService{}
	if _, err := svc.SearchIDs(data.SceneSearchParams{Page: 1, Limit: 10}); err == nil {
		t.Fatal("expected an error without Meilisearch")
	}
	if svc.GetMaxTotalHits() != 0 {
		t.Fatal("unknown max hits without Meilisearch")
	}
}
