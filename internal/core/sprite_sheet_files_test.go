package core

import (
	"os"
	"path/filepath"
	"testing"
)

func TestRemoveJPEGSpriteSheets(t *testing.T) {
	dir := t.TempDir()
	for _, name := range []string{"7_sheet_001.jpg", "7_sheet_002.jpg", "7_sheet_003.jpg", "77_sheet_001.jpg", "7_sheet_001.webp"} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte("x"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	fail := func(path string, err error) { t.Errorf("%s: %v", path, err) }
	removeJPEGSpriteSheets(dir, 7, fail)
	removeJPEGSpriteSheets(filepath.Join(dir, "missing"), 7, fail)
	left, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(left) != 2 || left[0].Name() != "77_sheet_001.jpg" || left[1].Name() != "7_sheet_001.webp" {
		t.Fatalf("left %v", left)
	}
}
