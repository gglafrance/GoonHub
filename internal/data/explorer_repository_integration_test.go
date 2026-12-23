package data

import (
	"path"
	"slices"
	"testing"

	"github.com/lib/pq"
)

// Folder names with accents and LIKE wildcards, on the disposable import test database
// (GOONHUB_TEST_IMPORT_POSTGRES_DSN).
func TestExplorerRepository_SpecialFolderNames(t *testing.T) {
	db := importTestDB(t)
	f := newImportFixture(t, db)
	repo := NewExplorerRepository(db)
	base := "/import-test/" + f.user.Username[len("import-test-"):] + "/"

	sp := StoragePath{Name: "Explorer " + base, Path: base + "vidéos_été"}
	if err := db.Create(&sp).Error; err != nil {
		t.Fatalf("create storage path: %v", err)
	}
	t.Cleanup(func() {
		db.Unscoped().Where("storage_path_id = ?", sp.ID).Delete(&Scene{})
		db.Delete(&sp)
	})
	ids := map[string]uint{}
	for _, file := range []string{"0.mp4", "a_b/1.mp4", "a_b/sub/2.mp4", "a-b/3.mp4", "a-b/other/4.mp4", "été/日本/5.mp4", "été/100%/6.mp4", "été/100 x/7.mp4"} {
		scene := Scene{Tags: pq.StringArray{}, Actors: pq.StringArray{}, Title: file, StoredPath: path.Join(sp.Path, file), StoragePathID: &sp.ID, Duration: 1, Size: 1}
		if err := db.Create(&scene).Error; err != nil {
			t.Fatalf("create scene: %v", err)
		}
		ids[file] = scene.ID
	}

	for parent, want := range map[string][]string{
		"":       {"a_b", "a-b", "été"},
		"a_b":    {"sub"},
		"a-b":    {"other"},
		"été":    {"100 x", "100%", "日本"},
		"été/日本": {},
	} {
		folders, err := repo.GetSubfolders(sp.ID, parent)
		if err != nil {
			t.Fatal(err)
		}
		got := []string{}
		for _, folder := range folders {
			got = append(got, folder.Name)
			if folder.Path != path.Join(parent, folder.Name) {
				t.Errorf("%q: path %q of %q", parent, folder.Path, folder.Name)
			}
		}
		slices.Sort(got)
		slices.Sort(want)
		if !slices.Equal(got, want) {
			t.Errorf("subfolders of %q: got %q, want %q", parent, got, want)
		}
	}

	for _, tc := range []struct {
		folder    string
		recursive bool
		want      []string
	}{
		{"a_b", false, []string{"a_b/1.mp4"}},
		{"a_b", true, []string{"a_b/1.mp4", "a_b/sub/2.mp4"}},
		{"été/100%", true, []string{"été/100%/6.mp4"}},
		{"", false, []string{"0.mp4"}},
	} {
		want := []uint{}
		for _, file := range tc.want {
			want = append(want, ids[file])
		}
		slices.Sort(want)
		got, err := repo.GetSceneIDsByFolder(sp.ID, tc.folder, tc.recursive)
		if err != nil {
			t.Fatal(err)
		}
		slices.Sort(got)
		if !slices.Equal(got, want) {
			t.Errorf("scenes of %q (recursive %v): got %v, want %v", tc.folder, tc.recursive, got, want)
		}
		if tc.recursive {
			continue
		}
		if _, total, err := repo.GetScenesByFolder(sp.ID, tc.folder, 1, 10); err != nil || total != int64(len(want)) {
			t.Errorf("page of %q: total %d, err %v, want %d", tc.folder, total, err, len(want))
		}
	}
}
