package core

import (
	"context"
	"math/rand"
	"os"
	"path/filepath"
	"testing"

	"goonhub/internal/data"
	"goonhub/pkg/torrentmeta"
)

// randomBytes returns deterministic pseudo-random content.
func randomBytes(seed int64, n int) []byte {
	b := make([]byte, n)
	rand.New(rand.NewSource(seed)).Read(b)
	return b
}

// verifyFixture is a built torrent with its files written on disk (one directory per file
// index, so neighbours are found by index).
type verifyFixture struct {
	meta  *torrentmeta.Torrent
	paths map[int]string
	data  map[int][]byte
}

func newVerifyFixture(t *testing.T, version torrentmeta.Version, sizes ...int) *verifyFixture {
	t.Helper()
	dir := t.TempDir()
	var files []torrentmeta.BuildFile
	content := map[string][]byte{}
	for i, n := range sizes {
		name := string(rune('a'+i)) + ".mkv"
		b := randomBytes(int64(i+1), n)
		content[name] = b
		files = append(files, torrentmeta.BuildFile{Path: name, Data: b})
	}
	raw, err := torrentmeta.Build(torrentmeta.BuildOptions{Name: "fixture", Files: files, PieceLength: 16 << 10, Version: version})
	if err != nil {
		t.Fatalf("build: %v", err)
	}
	meta, err := torrentmeta.Parse(raw)
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	fx := &verifyFixture{meta: meta, paths: map[int]string{}, data: map[int][]byte{}}
	for _, f := range meta.Files {
		b := content[filepath.Base(f.Path)]
		p := filepath.Join(dir, "lib", filepath.Base(f.Path))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, b, 0o644); err != nil {
			t.Fatal(err)
		}
		fx.paths[f.Index], fx.data[f.Index] = p, b
	}
	return fx
}

func (fx *verifyFixture) neighbour(index int) (string, bool) {
	p, ok := fx.paths[index]
	return p, ok
}

// corrupt writes a copy of file index with one byte flipped at off and returns its path.
func (fx *verifyFixture) corrupt(t *testing.T, index, off int) string {
	t.Helper()
	b := append([]byte(nil), fx.data[index]...)
	b[off] ^= 0xFF
	p := filepath.Join(t.TempDir(), "corrupt.mkv")
	if err := os.WriteFile(p, b, 0o644); err != nil {
		t.Fatal(err)
	}
	return p
}

func TestVerifyTorrentFileV1MultiFileBoundaries(t *testing.T) {
	ctx := context.Background()
	// a: pieces 0-1 inside, 2 shared with b; b: 3-4 inside, 5 shared with c; c: 6 inside, 7 last
	fx := newVerifyFixture(t, torrentmeta.V1, 40000, 60000, 30000)
	for _, f := range fx.meta.Files {
		res, err := VerifyTorrentFile(ctx, fx.meta, f, fx.paths[f.Index], false, nil)
		if err != nil || !res.Match || res.Level != data.TorrentLinkLevelSampled || res.Method != data.TorrentLinkPieces || res.Checked == 0 {
			t.Fatalf("sampled %s: %+v %v", f.Path, res, err)
		}
		res, err = VerifyTorrentFile(ctx, fx.meta, f, fx.paths[f.Index], true, fx.neighbour)
		if err != nil || !res.Match || res.Level != data.TorrentLinkLevelFull || !res.Edges {
			t.Fatalf("full with neighbours %s: %+v %v", f.Path, res, err)
		}
		res, err = VerifyTorrentFile(ctx, fx.meta, f, fx.paths[f.Index], true, nil)
		if err != nil || !res.Match || res.Level != data.TorrentLinkLevelFull || res.Edges {
			t.Fatalf("full without neighbours %s: %+v %v", f.Path, res, err)
		}
	}

	b := fx.meta.Files[1]
	// a byte inside the first full piece of b: sampled and full see it
	first, _, _ := fx.meta.FullPiecesOf(b)
	inner := int(int64(first)*fx.meta.PieceLength-b.Offset) + 10
	bad := fx.corrupt(t, 1, inner)
	if res, _ := VerifyTorrentFile(ctx, fx.meta, b, bad, false, nil); res.Match || res.Reason == "" {
		t.Fatalf("sampled should catch an inner difference: %+v", res)
	}
	if res, _ := VerifyTorrentFile(ctx, fx.meta, b, bad, true, fx.neighbour); res.Match {
		t.Fatalf("full should catch an inner difference: %+v", res)
	}
	// the first byte of b lies in the piece shared with a: only the edges check sees it
	edge := fx.corrupt(t, 1, 0)
	if res, _ := VerifyTorrentFile(ctx, fx.meta, b, edge, true, nil); !res.Match || res.Edges {
		t.Fatalf("an edge difference is invisible without the neighbours: %+v", res)
	}
	if res, _ := VerifyTorrentFile(ctx, fx.meta, b, edge, true, fx.neighbour); res.Match {
		t.Fatalf("the edges check should catch it: %+v", res)
	}
	// a different size is never a match
	short := filepath.Join(t.TempDir(), "short.mkv")
	if err := os.WriteFile(short, fx.data[1][:1000], 0o644); err != nil {
		t.Fatal(err)
	}
	if res, _ := VerifyTorrentFile(ctx, fx.meta, b, short, false, nil); res.Match || res.Reason != "the sizes differ" {
		t.Fatalf("size: %+v", res)
	}
	if _, err := VerifyTorrentFile(ctx, fx.meta, b, filepath.Join(t.TempDir(), "missing"), false, nil); err == nil {
		t.Fatal("a missing file is an error")
	}
}

func TestVerifyTorrentFileSmallerThanAPiece(t *testing.T) {
	ctx := context.Background()
	// b (5000 bytes) lies inside piece 1, shared with a and c
	fx := newVerifyFixture(t, torrentmeta.V1, 20000, 5000, 20000)
	b := fx.meta.Files[1]
	if res, _ := VerifyTorrentFile(ctx, fx.meta, b, fx.paths[1], false, nil); res.Match || res.Reason == "" {
		t.Fatalf("no piece lies inside b: %+v", res)
	}
	res, err := VerifyTorrentFile(ctx, fx.meta, b, fx.paths[1], true, fx.neighbour)
	if err != nil || !res.Match || !res.Edges || res.Level != data.TorrentLinkLevelFull {
		t.Fatalf("b verified through its neighbours: %+v %v", res, err)
	}
	if res, _ := VerifyTorrentFile(ctx, fx.meta, b, fx.paths[1], true, nil); res.Match {
		t.Fatalf("without neighbours nothing can be checked: %+v", res)
	}
}

func TestVerifyTorrentFileHybridAndV2(t *testing.T) {
	ctx := context.Background()
	for _, version := range []torrentmeta.Version{torrentmeta.Hybrid, torrentmeta.V2} {
		// a: 3.5 pieces, b: smaller than a piece (padding / aligned layout)
		fx := newVerifyFixture(t, version, 57000, 9000)
		for _, f := range fx.meta.Files {
			if f.PiecesRoot == "" {
				t.Fatalf("%v: %s has no pieces root", version, f.Path)
			}
			res, err := VerifyTorrentFile(ctx, fx.meta, f, fx.paths[f.Index], false, nil)
			if err != nil || !res.Match || res.Level == "" {
				t.Fatalf("%v sampled %s: %+v %v", version, f.Path, res, err)
			}
			res, err = VerifyTorrentFile(ctx, fx.meta, f, fx.paths[f.Index], true, nil)
			if err != nil || !res.Match || res.Method != data.TorrentLinkPiecesRoot || res.Level != data.TorrentLinkLevelFull || !res.Edges {
				t.Fatalf("%v full %s: %+v %v", version, f.Path, res, err)
			}
		}
		a := fx.meta.Files[0]
		if a.Size < 16<<10 {
			t.Fatalf("fixture: %+v", a)
		}
		bad := fx.corrupt(t, a.Index, len(fx.data[a.Index])-1) // last byte: only the full root sees it in v2 sampling
		if res, _ := VerifyTorrentFile(ctx, fx.meta, a, bad, true, nil); res.Match {
			t.Fatalf("%v: the merkle root should catch the difference: %+v", version, res)
		}
	}
	// pure v2 sampled checks use the piece layer
	fx := newVerifyFixture(t, torrentmeta.V2, 57000)
	f := fx.meta.Files[0]
	res, err := VerifyTorrentFile(ctx, fx.meta, f, fx.paths[f.Index], false, nil)
	if err != nil || !res.Match || res.Method != data.TorrentLinkPieces || res.Level != data.TorrentLinkLevelSampled || res.Checked < 2 {
		t.Fatalf("v2 sampled: %+v %v", res, err)
	}
	bad := fx.corrupt(t, f.Index, 100)
	if res, _ := VerifyTorrentFile(ctx, fx.meta, f, bad, false, nil); res.Match {
		t.Fatalf("v2 sampled should catch a difference in the first piece: %+v", res)
	}
}

func TestVerifyTorrentFileCancelled(t *testing.T) {
	fx := newVerifyFixture(t, torrentmeta.V1, 100000)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := VerifyTorrentFile(ctx, fx.meta, fx.meta.Files[0], fx.paths[0], true, nil); err == nil {
		t.Fatal("a cancelled verification returns the context error")
	}
}

func TestSamplePieces(t *testing.T) {
	cases := []struct {
		first, last, n int
		want           []int
	}{
		{0, 2, 4, []int{0, 1, 2}},
		{3, 3, 4, []int{3}},
		{0, 99, 4, []int{0, 33, 66, 99}},
		{10, 13, 4, []int{10, 11, 12, 13}},
		{5, 4, 4, nil},
	}
	for _, c := range cases {
		got := samplePieces(c.first, c.last, c.n)
		if len(got) != len(c.want) {
			t.Fatalf("samplePieces(%d,%d,%d) = %v, want %v", c.first, c.last, c.n, got, c.want)
		}
		for i := range got {
			if got[i] != c.want[i] {
				t.Fatalf("samplePieces(%d,%d,%d) = %v, want %v", c.first, c.last, c.n, got, c.want)
			}
		}
	}
}
