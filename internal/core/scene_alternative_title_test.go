package core

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"goonhub/internal/data"
	"goonhub/pkg/oshash"

	"go.uber.org/zap"
)

func TestAlternativeTitleOf(t *testing.T) {
	tests := []struct {
		path, want string
	}{
		{"/media/a/Liam Moore - Baby I made you breakfast.mp4", "Liam Moore - Baby I made you breakfast"},
		{"/media/a/VID_20220215_041127_491.mp4.mov", "VID_20220215_041127_491.mp4"},
		{"/media/a/no-extension", "no-extension"},
		{"/media/a/.hidden", ".hidden"},
		{"/media/a/ spaced .mp4", "spaced"},
		{"/media/a/caf\xe9.mp4", "caf�"},
		{"", ""},
	}
	for _, tt := range tests {
		if got := alternativeTitleOf(tt.path); got != tt.want {
			t.Errorf("alternativeTitleOf(%q) = %q, want %q", tt.path, got, tt.want)
		}
	}
}

// The copy's name is recorded on the scene before its file is deleted.
func TestSceneCopyDeleteFileKeepsTheCopyNameAsAlternativeTitle(t *testing.T) {
	env := newCopyTestEnv(t)
	content := copyContent(120*1024, 11)
	mainPath := filepath.Join(env.rw, "0gunt902slpghm090ex6u_source.mp4")
	copyPath := filepath.Join(env.rw, "Liam Moore OnlyFans", "Baby I made you breakfast.mp4")
	writeCopyFile(t, mainPath, content)
	writeCopyFile(t, copyPath, content)

	env.expectCopy(data.SceneCopy{ID: 4, SceneID: 9, StoredPath: copyPath, StoragePathID: uintPtr(1)}, mainPath, uintPtr(1))
	record := env.copies.EXPECT().RecordAlternativeTitle(uint(9), "Baby I made you breakfast").Return(uint(1), true, nil)
	env.copies.EXPECT().Delete(uint(4)).Return(nil).After(record)

	if _, err := env.svc.DeleteFile(4); err != nil {
		t.Fatalf("DeleteFile: %v", err)
	}
	if _, err := os.Stat(copyPath); !os.IsNotExist(err) {
		t.Fatalf("copy file still there (%v)", err)
	}
	assertFileContent(t, mainPath, content)
}

// A name the scene already has is not an error: the file is deleted.
func TestSceneCopyDeleteFileWithAnAlreadyKnownName(t *testing.T) {
	env := newCopyTestEnv(t)
	content := copyContent(120*1024, 12)
	mainPath := filepath.Join(env.rw, "main.mp4")
	copyPath := filepath.Join(env.rw, "known.mp4")
	writeCopyFile(t, mainPath, content)
	writeCopyFile(t, copyPath, content)

	env.expectCopy(data.SceneCopy{ID: 4, SceneID: 9, StoredPath: copyPath, StoragePathID: uintPtr(1)}, mainPath, uintPtr(1))
	env.copies.EXPECT().RecordAlternativeTitle(uint(9), "known").Return(uint(0), false, nil)
	env.copies.EXPECT().Delete(uint(4)).Return(nil)

	if _, err := env.svc.DeleteFile(4); err != nil {
		t.Fatalf("DeleteFile: %v", err)
	}
	if _, err := os.Stat(copyPath); !os.IsNotExist(err) {
		t.Fatalf("copy file still there (%v)", err)
	}
}

// When the name cannot be recorded, nothing is deleted.
func TestSceneCopyDeleteFileRefusedWhenTheNameCannotBeKept(t *testing.T) {
	env := newCopyTestEnv(t)
	content := copyContent(120*1024, 13)
	mainPath := filepath.Join(env.rw, "main.mp4")
	copyPath := filepath.Join(env.rw, "informative name.mp4")
	writeCopyFile(t, mainPath, content)
	writeCopyFile(t, copyPath, content)

	env.expectCopy(data.SceneCopy{ID: 4, SceneID: 9, StoredPath: copyPath, StoragePathID: uintPtr(1)}, mainPath, uintPtr(1))
	env.copies.EXPECT().RecordAlternativeTitle(uint(9), "informative name").Return(uint(0), false, errors.New("db down"))

	if _, err := env.svc.DeleteFile(4); err == nil {
		t.Fatal("DeleteFile succeeded without keeping the name")
	}
	assertFileContent(t, copyPath, content)
	assertFileContent(t, mainPath, content)
}

// When the file cannot be removed after the name was recorded, the new title is taken back.
func TestSceneCopyDeleteFileFailureRemovesTheNewTitle(t *testing.T) {
	env := newCopyTestEnv(t)
	content := copyContent(120*1024, 14)
	mainPath := filepath.Join(env.rw, "main.mp4")
	copyPath := filepath.Join(env.rw, "copy name.mp4")
	writeCopyFile(t, mainPath, content)
	writeCopyFile(t, copyPath, content)
	// Once both files are hashed, the copy path becomes a non-empty directory: removing it fails
	env.svc.hashFile = func(path string) (string, error) {
		h, err := oshash.FromFile(path)
		if path == mainPath {
			if rerr := os.Remove(copyPath); rerr != nil {
				t.Fatal(rerr)
			}
			writeCopyFile(t, filepath.Join(copyPath, "inside"), []byte("x"))
		}
		return h, err
	}

	env.expectCopy(data.SceneCopy{ID: 4, SceneID: 9, StoredPath: copyPath, StoragePathID: uintPtr(1)}, mainPath, uintPtr(1))
	env.copies.EXPECT().RecordAlternativeTitle(uint(9), "copy name").Return(uint(33), true, nil)
	env.copies.EXPECT().DeleteAlternativeTitle(uint(33)).Return(nil)

	if _, err := env.svc.DeleteFile(4); err == nil {
		t.Fatal("DeleteFile succeeded")
	}
	assertFileContent(t, mainPath, content)
}

// Forgetting a copy (the file stays on disk) records no alternative title.
func TestSceneCopyForgetRecordsNoAlternativeTitle(t *testing.T) {
	env := newCopyTestEnv(t)
	env.copies.EXPECT().Delete(uint(4)).Return(nil)
	if err := env.svc.Forget(4); err != nil {
		t.Fatalf("Forget: %v", err)
	}
}

func TestSceneCopyListAlternativeTitles(t *testing.T) {
	env := newCopyTestEnv(t)
	want := []data.SceneAlternativeTitle{{ID: 1, SceneID: 9, Title: "a"}, {ID: 2, SceneID: 9, Title: "b"}}
	env.copies.EXPECT().ListAlternativeTitles(uint(9)).Return(want, nil)
	got, err := env.svc.ListAlternativeTitles(9)
	if err != nil || len(got) != 2 || got[1].Title != "b" {
		t.Fatalf("got %+v, %v", got, err)
	}
}

type fakeAltTitleSource struct {
	titles map[uint][]string
	err    error
}

func (f fakeAltTitleSource) ListAlternativeTitlesOfScenes([]uint) (map[uint][]string, error) {
	return f.titles, f.err
}

func TestSearchServiceAlternativeTitlesOf(t *testing.T) {
	s := &SearchService{logger: zap.NewNop()}
	if got := s.alternativeTitlesOf([]uint{1}); len(got) != 0 {
		t.Fatalf("no source: %v", got)
	}
	s.SetAlternativeTitleSource(fakeAltTitleSource{titles: map[uint][]string{1: {"x"}}})
	if got := s.alternativeTitlesOf([]uint{1}); len(got[1]) != 1 || got[1][0] != "x" {
		t.Fatalf("got %v", got)
	}
	s.SetAlternativeTitleSource(fakeAltTitleSource{err: errors.New("db down")})
	if got := s.alternativeTitlesOf([]uint{1}); len(got) != 0 {
		t.Fatalf("error: %v", got)
	}
}

func TestBuildSceneDocumentAlternativeTitles(t *testing.T) {
	scene := &data.Scene{ID: 3, Title: "t"}
	if doc := buildSceneDocument(scene, nil, nil, nil); doc.AlternativeTitles == nil || len(doc.AlternativeTitles) != 0 {
		t.Fatalf("nil titles must be sent as an empty list: %#v", doc.AlternativeTitles)
	}
	doc := buildSceneDocument(scene, nil, nil, []string{"old name"})
	if len(doc.AlternativeTitles) != 1 || doc.AlternativeTitles[0] != "old name" {
		t.Fatalf("got %v", doc.AlternativeTitles)
	}
}
