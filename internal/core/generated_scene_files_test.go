package core

import (
	"os"
	"path/filepath"
	"slices"
	"testing"

	"goonhub/internal/data"
)

func touchFiles(t *testing.T, dir string, names ...string) {
	t.Helper()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	for _, name := range names {
		if err := os.WriteFile(filepath.Join(dir, name), []byte("x"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

func fileNames(t *testing.T, dir string) []string {
	t.Helper()
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	names := []string{}
	for _, e := range entries {
		names = append(names, e.Name())
	}
	return names
}

func TestRemoveSpriteSheets(t *testing.T) {
	dir := t.TempDir()
	touchFiles(t, dir, "7_sheet_001.webp", "7_sheet_002.webp", "7_sheet_001.jpg", "7_sheet_002.jpg", "7_sheet_003.jpg",
		"77_sheet_001.jpg", "77_sheet_001.webp", "17_sheet_001.webp")
	fail := func(path string, err error) { t.Errorf("%s: %v", path, err) }
	removeSpriteSheets(dir, 7, fail)
	removeSpriteSheets(filepath.Join(dir, "missing"), 7, fail)
	if left := fileNames(t, dir); !slices.Equal(left, []string{"17_sheet_001.webp", "77_sheet_001.jpg", "77_sheet_001.webp"}) {
		t.Fatalf("left %v", left)
	}
}

func TestRemoveGeneratedSceneFiles(t *testing.T) {
	meta, other := t.TempDir(), t.TempDir()
	video := filepath.Join(other, "7.mp4")
	touchFiles(t, filepath.Join(meta, "thumbnails"), "7_thumb_sm.webp", "7_thumb_lg.webp", "7_thumb.webp", "70_thumb_sm.webp")
	touchFiles(t, filepath.Join(meta, "scene-previews"), "7_preview.mp4", "70_preview.mp4")
	touchFiles(t, filepath.Join(meta, "sprites"), "7_sheet_001.webp", "70_sheet_001.webp")
	touchFiles(t, filepath.Join(meta, "vtt"), "7_thumbnails.vtt", "70_thumbnails.vtt")
	touchFiles(t, other, "7.mp4", "7_sheet_001.webp")

	removeGeneratedSceneFiles(meta, &data.Scene{
		ID: 7, StoredPath: video,
		ThumbnailPath:   filepath.Join(meta, "thumbnails", "7_thumb_sm.webp"),
		SpriteSheetPath: filepath.Join(other, "7_sheet_001.webp"),
		VttPath:         filepath.Join(meta, "vtt", "7_thumbnails.vtt"),
	}, func(path string, err error) { t.Errorf("%s: %v", path, err) })

	for dir, want := range map[string]string{"thumbnails": "70_thumb_sm.webp", "scene-previews": "70_preview.mp4", "sprites": "70_sheet_001.webp", "vtt": "70_thumbnails.vtt"} {
		// a legacy thumbnail next to a current one is left as it was before
		left := slices.DeleteFunc(fileNames(t, filepath.Join(meta, dir)), func(n string) bool { return n == "7_thumb.webp" })
		if !slices.Equal(left, []string{want}) {
			t.Errorf("%s: left %v", dir, left)
		}
	}
	if left := fileNames(t, other); !slices.Equal(left, []string{"7.mp4"}) {
		t.Errorf("the video must stay and the sheets of a custom directory go: %v", left)
	}
	// a scene with nothing generated, without a metadata directory
	removeGeneratedSceneFiles("", &data.Scene{ID: 9}, func(path string, err error) { t.Errorf("%s: %v", path, err) })
}
