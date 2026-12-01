package core

import (
	"testing"

	"goonhub/internal/data"
)

type fakeTagResolver map[string]uint

func (f fakeTagResolver) GetIDsByNames(names []string) ([]uint, error) {
	var ids []uint
	for _, n := range names {
		if id, ok := f[n]; ok {
			ids = append(ids, id)
		}
	}
	return ids, nil
}

func TestSceneSearchParamsFromFilters(t *testing.T) {
	tags := fakeTagResolver{"a": 1, "b": 2}
	unwatched := false
	f := data.Filters{
		Query: "beach", MatchType: "strict", SelectedTags: []string{"a", "b"}, Resolution: "1080p",
		MinDate: "2024-01-02", MaxDate: "2024-03-04", MinDuration: intPtr(60), MinSize: intPtr(100),
		Watched: &unwatched, Sort: "random",
	}
	viewer := NewUserAccess(7, "user", false, PermScenesView)
	p, ok, err := sceneSearchParamsFromFilters(f, 7, viewer, tags, 1, 20)
	if err != nil || !ok {
		t.Fatalf("ok %v err %v", ok, err)
	}
	if p.UserID != 7 || p.MatchingStrategy != "all" || len(p.TagIDs) != 2 || p.MinHeight != 1080 || p.MaxHeight != 1439 ||
		p.MinDuration != 60 || p.Sort != "random" || p.Limit != 20 || p.Watched == nil || *p.Watched {
		t.Fatalf("params = %+v", p)
	}
	if p.MinDate == nil || p.MinDate.Format("2006-01-02") != "2024-01-02" || p.MaxDate == nil || p.MaxDate.Format("15:04:05") != "23:59:59" {
		t.Fatalf("dates = %v %v", p.MinDate, p.MaxDate)
	}
	// Without files:view_size the size criteria are dropped, without files:view_paths the
	// query does not match paths
	if p.MinSizeMB != 0 || !p.HideFilePaths {
		t.Fatalf("file criteria = %+v", p)
	}
	withFiles := NewUserAccess(7, "user", false, PermFilesViewSize, PermFilesViewPaths)
	if p, _, _ := sceneSearchParamsFromFilters(f, 7, withFiles, tags, 1, 20); p.MinSizeMB != 100 || p.HideFilePaths {
		t.Fatalf("file criteria with permissions = %+v", p)
	}

	// A tag that does not exist anymore matches nothing (rather than widening)
	f.SelectedTags = []string{"a", "gone"}
	if _, ok, err := sceneSearchParamsFromFilters(f, 7, viewer, tags, 1, 20); ok || err != nil {
		t.Fatalf("missing tag: ok %v err %v", ok, err)
	}
	f.SelectedTags = []string{"a", "a"}
	if _, ok, _ := sceneSearchParamsFromFilters(f, 7, viewer, tags, 1, 20); !ok {
		t.Fatal("a tag named twice still matches")
	}
}

func TestValidateSceneFilters(t *testing.T) {
	user := NewUserAccess(1, "user", false)
	if _, err := validateSceneFilters(data.Filters{Sort: "bogus"}, user); err == nil {
		t.Fatal("unknown sort")
	}
	if _, err := validateSceneFilters(data.Filters{Resolution: "8k"}, user); err == nil {
		t.Fatal("unknown resolution")
	}
	if _, err := validateSceneFilters(data.Filters{MinDate: "yesterday"}, user); err == nil {
		t.Fatal("bad date")
	}
	got, err := validateSceneFilters(data.Filters{Query: "  x  ", Sort: SortMyRatingDesc}, user)
	if err != nil || got.Query != "x" {
		t.Fatalf("got %+v, %v", got, err)
	}
}
