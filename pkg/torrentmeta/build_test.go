package torrentmeta

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"
)

func TestBuildFromPath(t *testing.T) {
	root := t.TempDir()
	dir := filepath.Join(root, "Show Name")
	if err := os.MkdirAll(filepath.Join(dir, "sub"), 0o755); err != nil {
		t.Fatal(err)
	}
	a, b := pattern(20000, 1), pattern(7000, 2)
	if err := os.WriteFile(filepath.Join(dir, "sub", "b.jpg"), b, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "a.mkv"), a, 0o644); err != nil {
		t.Fatal(err)
	}

	for _, v := range []Version{V1, V2, Hybrid} {
		data, err := BuildFromPath(dir, BuildOptions{Version: v, Trackers: [][]string{{"http://t/announce"}}})
		if err != nil {
			t.Fatalf("%v: %v", v, err)
		}
		tor := mustParse(t, data)
		if tor.Name != "Show Name" || tor.Version != v || len(tor.Files) != 2 {
			t.Fatalf("%v: %+v", v, tor)
		}
		if tor.Files[0].Path != "Show Name/a.mkv" || tor.Files[1].Path != "Show Name/sub/b.jpg" {
			t.Fatalf("%v: paths %q %q", v, tor.Files[0].Path, tor.Files[1].Path)
		}
		// the files can be found on disk under the parent directory (the save path)
		for _, f := range tor.Files {
			got, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(f.Path)))
			if err != nil || int64(len(got)) != f.Size {
				t.Fatalf("%v: %s: %v", v, f.Path, err)
			}
		}
	}

	// a single file
	data, err := BuildFromPath(filepath.Join(dir, "a.mkv"), BuildOptions{})
	if err != nil {
		t.Fatal(err)
	}
	tor := mustParse(t, data)
	if tor.Name != "a.mkv" || len(tor.Files) != 1 || tor.Files[0].Path != "a.mkv" || tor.Files[0].Size != 20000 {
		t.Fatalf("single: %+v", tor)
	}
	stream := a
	for i := 0; i < tor.NumPieces; i++ {
		start := int64(i) * tor.PieceLength
		if !tor.VerifyPieceV1(i, stream[start:start+tor.PieceSize(i)]) {
			t.Fatalf("piece %d", i)
		}
	}

	// a name override, and errors
	data, err = BuildFromPath(dir, BuildOptions{Name: "Other"})
	if err != nil || !bytes.Contains(data, []byte("5:Other")) {
		t.Fatalf("override: %v", err)
	}
	if _, err := BuildFromPath(filepath.Join(root, "missing"), BuildOptions{}); err == nil {
		t.Fatal("missing path must fail")
	}
	empty := filepath.Join(root, "empty")
	if err := os.Mkdir(empty, 0o755); err != nil {
		t.Fatal(err)
	}
	if _, err := BuildFromPath(empty, BuildOptions{}); err == nil {
		t.Fatal("empty directory must fail")
	}
}
