package data

import (
	"context"
	"fmt"
	"slices"
	"sort"
	"strconv"
	"testing"
	"time"

	"github.com/lib/pq"
)

// Integration test of the library map (docs/LIBRARY_MAP.md), on the disposable import test
// database (GOONHUB_TEST_IMPORT_POSTGRES_DSN). Every count is read inside a storage path of the
// test, whose folder names hold an accent and LIKE wildcards.
func TestLibraryMapRepository(t *testing.T) {
	db := importTestDB(t)
	f := newImportFixture(t, db)
	repo := NewLibraryMapRepository(db)
	ctx := context.Background()
	base := "/import-test/" + f.user.Username[len("import-test-"):] + "/"

	sp := StoragePath{Name: "Map " + base, Path: base + "vidéos_1"}
	if err := db.Create(&sp).Error; err != nil {
		t.Fatalf("create storage path: %v", err)
	}
	t.Cleanup(func() {
		db.Unscoped().Where("storage_path_id = ?", sp.ID).Delete(&Scene{})
		db.Delete(&sp)
	})
	gone := Actor{Name: "Map gone actor"}
	if err := db.Create(&gone).Error; err != nil {
		t.Fatalf("create actor: %v", err)
	}
	t.Cleanup(func() { db.Unscoped().Delete(&gone) })

	date := time.Date(2020, 12, 31, 0, 0, 0, 0, time.UTC)
	now := time.Now().UTC()
	type def struct {
		file     string
		duration int
		tags     []Tag
		actors   []Actor
		mut      func(*Scene)
	}
	both, one := f.tags, f.tags[:1]
	defs := map[string]def{
		"both": {"été/a/1.mp4", 100, both, []Actor{f.actor}, func(s *Scene) {
			s.StudioID, s.ReleaseDate, s.SourceURL = &f.studio.ID, &date, "https://user:pw@WWW.Example.com:8443/x?a=1"
		}},
		"one":     {"été/2.mp4", 59, one, nil, func(s *Scene) { s.SourceURL = "https://example.com/y" }},
		"bare":    {"100%_x/3.mp4", 60, nil, []Actor{gone}, nil},
		"decoy":   {"100zyx/4.mp4", 3600, nil, nil, nil},
		"unknown": {"5.mp4", 0, nil, nil, func(s *Scene) { s.ThumbnailPath = "" }},
		"trashed": {"été/6.mp4", 100, both, []Actor{f.actor}, func(s *Scene) { s.TrashedAt = &now }},
		"broken":  {"7.mp4", 100, nil, nil, func(s *Scene) { s.IsCorrupted = true }},
	}
	ids := map[string]uint{}
	for name, d := range defs {
		s := &Scene{Title: name, StoredPath: sp.Path + "/" + d.file, StoragePathID: &sp.ID, Duration: d.duration,
			ThumbnailPath: "t.webp", Tags: pq.StringArray{}, Actors: pq.StringArray{}}
		if d.mut != nil {
			d.mut(s)
		}
		if err := db.Create(s).Error; err != nil {
			t.Fatalf("create scene %s: %v", name, err)
		}
		ids[name] = s.ID
		for _, tag := range d.tags {
			db.Create(&SceneTag{SceneID: s.ID, TagID: tag.ID})
		}
		for _, a := range d.actors {
			db.Create(&SceneActor{SceneID: s.ID, ActorID: a.ID})
		}
	}
	if err := db.Delete(&gone).Error; err != nil {
		t.Fatalf("delete actor: %v", err)
	}

	prefix, err := repo.FolderPrefix(ctx, sp.ID, "")
	if err != nil || prefix != sp.Path+"/" {
		t.Fatalf("prefix = %q, %v", prefix, err)
	}
	inside := func(folder string, direct bool) LibraryMapFilter {
		p, err := repo.FolderPrefix(ctx, sp.ID, folder)
		if err != nil {
			t.Fatalf("prefix: %v", err)
		}
		return LibraryMapFilter{By: LibraryMapByFolder, ID: sp.ID, FolderPrefix: p, Direct: direct}
	}
	scope := LibraryMapScope{inside("", false)}
	id := func(n uint) string { return strconv.FormatUint(uint64(n), 10) }

	zones := func(by LibraryMapGrouping, scope LibraryMapScope, only []int64) string {
		t.Helper()
		rows, err := repo.Zones(ctx, by, scope, only)
		if err != nil {
			t.Fatalf("zones by %s: %v", by, err)
		}
		var out []string
		for _, z := range rows {
			out = append(out, fmt.Sprintf("%s=%d/%d", z.Key, z.Scenes, z.Duration))
		}
		sort.Strings(out)
		return fmt.Sprint(out)
	}
	want := func(entries ...string) string { sort.Strings(entries); return fmt.Sprint(entries) }

	// Trashed scenes count in nothing; overlapping tags count a scene in each; a scene whose
	// only actor was deleted has no actor
	total, err := repo.Total(ctx, scope, nil)
	if err != nil || total != (LibraryMapCount{Scenes: 6, Duration: 100 + 59 + 60 + 3600 + 100}) {
		t.Fatalf("total = %+v, %v", total, err)
	}
	for _, tc := range []struct {
		by   LibraryMapGrouping
		want string
	}{
		{LibraryMapByTag, want(id(f.tags[0].ID)+"=2/159", id(f.tags[1].ID)+"=1/100", "=4/3760")},
		{LibraryMapByActor, want(id(f.actor.ID)+"=1/100", "=5/3819")},
		{LibraryMapByStudio, want(id(f.studio.ID)+"=1/100", "=5/3819")},
		{LibraryMapBySite, want("www.example.com=1/100", "example.com=1/59", "=4/3760")},
		{LibraryMapByYear, want("2020=1/100", "=5/3819")},
		{LibraryMapByLength, want("=1/0", "0=1/59", "1=3/260", "6=1/3600")},
		{LibraryMapByFolder, want("été=2/159", "100%_x=1/60", "100zyx=1/3600", "=2/100")},
	} {
		if got := zones(tc.by, scope, nil); got != tc.want {
			t.Errorf("by %s = %s, want %s", tc.by, got, tc.want)
		}
	}
	// A zone filter gives the scenes its zone counts
	for _, tc := range []struct {
		filter LibraryMapFilter
		want   int64
	}{
		{LibraryMapFilter{By: LibraryMapByTag, ID: f.tags[0].ID}, 2},
		{LibraryMapFilter{By: LibraryMapByTag, None: true}, 4},
		{LibraryMapFilter{By: LibraryMapByActor, ID: f.actor.ID}, 1},
		{LibraryMapFilter{By: LibraryMapByActor, None: true}, 5},
		{LibraryMapFilter{By: LibraryMapByActor, ID: gone.ID}, 0},
		{LibraryMapFilter{By: LibraryMapByStudio, ID: f.studio.ID}, 1},
		{LibraryMapFilter{By: LibraryMapByStudio, None: true}, 5},
		{LibraryMapFilter{By: LibraryMapBySite, Hosts: []string{"www.example.com", "example.com"}}, 2},
		{LibraryMapFilter{By: LibraryMapBySite, None: true}, 4},
		{LibraryMapFilter{By: LibraryMapByYear, Number: 2020}, 1},
		{LibraryMapFilter{By: LibraryMapByYear, Number: 2021}, 0},
		{LibraryMapFilter{By: LibraryMapByYear, None: true}, 5},
		{LibraryMapFilter{By: LibraryMapByLength, Number: 0}, 1},
		{LibraryMapFilter{By: LibraryMapByLength, Number: 1}, 3},
		{LibraryMapFilter{By: LibraryMapByLength, Number: 6}, 1},
		{LibraryMapFilter{By: LibraryMapByLength, None: true}, 1},
	} {
		got, err := repo.Total(ctx, append(slices.Clone(scope), tc.filter), nil)
		if err != nil || got.Scenes != tc.want {
			t.Errorf("filter %+v = %+v, %v, want %d", tc.filter, got, err, tc.want)
		}
	}
	// Folders: subfolders, the files directly inside, no wildcard from the names
	if got := zones(LibraryMapByFolder, LibraryMapScope{inside("été", false)}, nil); got != want("a=1/100", "=1/59") {
		t.Errorf("subfolders = %s", got)
	}
	for _, tc := range []struct {
		folder string
		direct bool
		want   int64
	}{{"100%_x", false, 1}, {"été", true, 1}, {"été", false, 2}, {"", true, 2}, {"nope", false, 0}} {
		got, err := repo.Total(ctx, LibraryMapScope{inside(tc.folder, tc.direct)}, nil)
		if err != nil || got.Scenes != tc.want {
			t.Errorf("folder %q direct=%v = %+v, %v, want %d", tc.folder, tc.direct, got, err, tc.want)
		}
	}
	// Among a set of scenes; the empty set is not "every scene"
	only := []int64{int64(ids["both"]), int64(ids["trashed"])}
	if got := zones(LibraryMapByTag, scope, only); got != want(id(f.tags[0].ID)+"=1/100", id(f.tags[1].ID)+"=1/100") {
		t.Errorf("tags among a set = %s", got)
	}
	if got, err := repo.Total(ctx, scope, []int64{}); err != nil || got.Scenes != 0 {
		t.Errorf("total of nothing = %+v, %v", got, err)
	}

	// Watched: threshold, sessions added up, short scenes by share, imported views
	watch := func(scene string, seconds int, completed bool, ago time.Duration) {
		w := &UserSceneWatch{UserID: f.user.ID, SceneID: ids[scene], WatchedAt: now.Add(-ago), WatchDuration: seconds, Completed: completed}
		if err := db.Create(w).Error; err != nil {
			t.Fatalf("create watch: %v", err)
		}
	}
	t.Cleanup(func() { db.Where("user_id = ?", f.user.ID).Delete(&UserSceneWatch{}) })
	rule := LibraryMapWatchRule{MinSeconds: 30, MinPercent: 20, CountUntimed: true}
	watched := func(rule LibraryMapWatchRule) []string {
		t.Helper()
		rows, err := repo.Watched(ctx, f.user.ID, rule)
		if err != nil {
			t.Fatalf("watched: %v", err)
		}
		out := []string{}
		for _, row := range rows {
			for name, sceneID := range ids {
				if sceneID == row.SceneID {
					out = append(out, name)
				}
			}
		}
		return out
	}
	check := func(what string, rule LibraryMapWatchRule, want ...string) {
		t.Helper()
		if got := watched(rule); !slices.Equal(got, want) {
			t.Errorf("%s: watched = %v, want %v", what, got, want)
		}
	}
	watch("decoy", 2, true, 9*time.Hour) // skipped to the end: not watched
	watch("one", 11, false, 8*time.Hour) // 12 s needed (20 % of 59)
	watch("unknown", 29, false, 7*time.Hour)
	watch("trashed", 100, true, 6*time.Hour)
	check("below the threshold", rule)
	watch("one", 1, false, time.Hour)
	watch("unknown", 1, false, time.Hour)
	watch("decoy", 28, false, time.Hour)
	check("sessions added up, discovered last first", rule, "unknown", "one", "decoy")
	watch("both", 0, false, 2*time.Hour)
	check("imported view", rule, "both", "unknown", "one", "decoy")
	rule.CountUntimed = false
	check("imported views off", rule, "unknown", "one", "decoy")

	// Covers: watched scenes with a thumbnail, among the zones asked for
	seen := []int64{int64(ids["both"]), int64(ids["one"]), int64(ids["unknown"])}
	covers, err := repo.Covers(ctx, LibraryMapByTag, scope, []string{id(f.tags[0].ID), ""}, seen, 1)
	if err != nil || len(covers) != 1 || len(covers[id(f.tags[0].ID)]) != 1 {
		t.Errorf("covers = %v, %v", covers, err)
	}
	covers, err = repo.Covers(ctx, LibraryMapByFolder, scope, []string{"été"}, seen, 4)
	if err != nil || len(covers["été"]) != 2 {
		t.Errorf("folder covers = %v, %v", covers, err)
	}
	info, err := repo.ZoneInfo(ctx, LibraryMapByActor, []string{id(f.actor.ID), id(gone.ID)})
	if err != nil || len(info) != 1 || info[id(f.actor.ID)].Name != f.actor.Name || info[id(f.actor.ID)].UUID == "" {
		t.Errorf("actor names = %v, %v", info, err)
	}

	// Draw: playable scenes outside of the excluded ones
	for range 5 {
		got, err := repo.Draw(ctx, scope, seen, 10)
		slices.Sort(got)
		playable := []uint{ids["bare"], ids["decoy"]}
		slices.Sort(playable)
		if err != nil || !slices.Equal(got, playable) {
			t.Fatalf("draw = %v, %v, want %v", got, err, playable)
		}
	}
	if got, err := repo.Draw(ctx, scope, nil, 2); err != nil || len(got) != 2 {
		t.Errorf("draw without exclusion = %v, %v", got, err)
	}

	page, err := repo.Scenes(ctx, scope, nil, seen, 2, 1)
	if err != nil || len(page) != 2 || page[0].ID < page[1].ID {
		t.Errorf("page = %d scenes, %v", len(page), err)
	}
	page, err = repo.Scenes(ctx, scope, seen, nil, 10, 0)
	if err != nil || len(page) != 3 {
		t.Errorf("explored = %d scenes, %v", len(page), err)
	}
	live, err := repo.LiveScenes(ctx, []uint{ids["one"], ids["trashed"], ids["both"]})
	if err != nil || len(live) != 2 || live[0].ID != ids["one"] {
		t.Errorf("live = %+v, %v", live, err)
	}
}

func TestLibraryMapSettingsRepository(t *testing.T) {
	db := importTestDB(t)
	f := newImportFixture(t, db)
	repo := NewLibraryMapRepository(db)
	t.Cleanup(func() { db.Exec("UPDATE library_map_settings SET settings = '{}'") })
	if err := repo.SaveSettings([]byte(`{"enabled": false}`), f.user.ID); err != nil {
		t.Fatalf("save: %v", err)
	}
	row, err := repo.GetSettings()
	if err != nil || row == nil || string(row.Settings) != `{"enabled": false}` {
		t.Fatalf("settings = %+v, %v", row, err)
	}
}
