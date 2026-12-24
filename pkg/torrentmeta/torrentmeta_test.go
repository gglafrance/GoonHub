package torrentmeta

import (
	"bytes"
	"crypto/sha1"
	"crypto/sha256"
	"encoding/hex"
	"strings"
	"testing"
	"time"

	"goonhub/pkg/bencode"
)

const pl16 = 16 * 1024

// encodeTorrent encodes a torrent from an info dict and extra top-level keys, returning the
// file and the raw info bytes (hashed independently of Parse).
func encodeTorrent(t *testing.T, info map[string]any, extra map[string]any) ([]byte, []byte) {
	t.Helper()
	infoBytes, err := bencode.Encode(info)
	if err != nil {
		t.Fatal(err)
	}
	top := map[string]any{"info": bencode.RawMessage(infoBytes)}
	for k, v := range extra {
		top[k] = v
	}
	data, err := bencode.Encode(top)
	if err != nil {
		t.Fatal(err)
	}
	return data, infoBytes
}

func sha1Hex(b []byte) string {
	s := sha1.Sum(b)
	return hex.EncodeToString(s[:])
}

func sha256Hex(b []byte) string {
	s := sha256.Sum256(b)
	return hex.EncodeToString(s[:])
}

func fakePieces(n int) string { return strings.Repeat("x", 20*n) }

// pattern returns n deterministic bytes, different per seed.
func pattern(n int, seed byte) []byte {
	b := make([]byte, n)
	for i := range b {
		b[i] = byte(i*31) ^ seed
	}
	return b
}

func mustParse(t *testing.T, data []byte) *Torrent {
	t.Helper()
	tor, err := Parse(data)
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	return tor
}

type wantFile struct {
	path        string
	size        int64
	offset      int64
	first, last int
}

func checkFiles(t *testing.T, tor *Torrent, want []wantFile) {
	t.Helper()
	if len(tor.Files) != len(want) {
		t.Fatalf("files = %d, want %d: %+v", len(tor.Files), len(want), tor.Files)
	}
	for i, w := range want {
		f := tor.Files[i]
		if f.Index != i || f.Path != w.path || f.Size != w.size || f.Offset != w.offset || f.FirstPiece != w.first || f.LastPiece != w.last {
			t.Fatalf("file %d = %+v, want %+v", i, f, w)
		}
	}
}

func TestParseV1SingleFile(t *testing.T) {
	info := map[string]any{"name": "a.bin", "piece length": pl16, "length": 40000, "pieces": fakePieces(3), "private": 1, "source": "SRC"}
	data, infoBytes := encodeTorrent(t, info, map[string]any{
		"announce":      "https://tracker.example.org:443/a1b2c3/announce",
		"comment":       "hello",
		"created by":    "test",
		"creation date": 1700000000,
		"url-list":      "http://seed.example/a.bin",
	})
	tor := mustParse(t, data)
	if tor.Version != V1 || tor.InfoHashV2 != "" {
		t.Fatalf("version %v v2 %q", tor.Version, tor.InfoHashV2)
	}
	if tor.InfoHashV1 != sha1Hex(infoBytes) || tor.ID() != tor.InfoHashV1 {
		t.Fatalf("hash %s, want %s", tor.InfoHashV1, sha1Hex(infoBytes))
	}
	if !bytes.Equal(tor.InfoBytes, infoBytes) || !bytes.Equal(tor.Raw, data) {
		t.Fatal("raw bytes not kept")
	}
	if tor.NumPieces != 3 || tor.PieceSize(0) != pl16 || tor.PieceSize(2) != 40000-2*pl16 || tor.PieceSize(3) != 0 || tor.PieceSize(-1) != 0 {
		t.Fatalf("pieces %d sizes %d %d", tor.NumPieces, tor.PieceSize(0), tor.PieceSize(2))
	}
	checkFiles(t, tor, []wantFile{{"a.bin", 40000, 0, 0, 2}})
	if tor.TotalSize != 40000 || !tor.Private || tor.Source != "SRC" || tor.Comment != "hello" || tor.CreatedBy != "test" {
		t.Fatalf("fields: %+v", tor)
	}
	if !tor.CreationDate.Equal(time.Unix(1700000000, 0)) {
		t.Fatalf("creation date %v", tor.CreationDate)
	}
	if len(tor.Trackers) != 1 || tor.Trackers[0][0] != "https://tracker.example.org:443/a1b2c3/announce" {
		t.Fatalf("trackers %v", tor.Trackers)
	}
	if tor.MainTrackerHost() != "tracker.example.org" {
		t.Fatalf("host %q", tor.MainTrackerHost())
	}
	if len(tor.WebSeeds) != 1 || tor.WebSeeds[0] != "http://seed.example/a.bin" {
		t.Fatalf("web seeds %v", tor.WebSeeds)
	}
}

func TestParseV1MultiFileOffsets(t *testing.T) {
	files := []any{
		map[string]any{"length": 10000, "path": []string{"dir", "a.mkv"}},
		map[string]any{"length": 30000, "path": []string{"b.mkv"}, "attr": "x"},
		map[string]any{"length": 0, "path": []string{"empty"}},
		map[string]any{"length": 5000, "path": []string{"pics", "c.jpg"}},
	}
	info := map[string]any{"name": "multi", "piece length": pl16, "files": files, "pieces": fakePieces(3)}
	data, _ := encodeTorrent(t, info, map[string]any{
		"announce":      "http://ignored/announce",
		"announce-list": []any{[]any{"udp://x.y:1337/announce", ""}, []any{}, []any{"http://b/announce"}},
		"url-list":      []any{"http://s1/", "http://s2/"},
	})
	tor := mustParse(t, data)
	checkFiles(t, tor, []wantFile{
		{"multi/dir/a.mkv", 10000, 0, 0, 0},
		{"multi/b.mkv", 30000, 10000, 0, 2},
		{"multi/empty", 0, 40000, 2, 2},
		{"multi/pics/c.jpg", 5000, 40000, 2, 2},
	})
	if tor.Files[1].Attr != "x" || tor.TotalSize != 45000 {
		t.Fatalf("attr %q total %d", tor.Files[1].Attr, tor.TotalSize)
	}
	if len(tor.Trackers) != 2 || tor.Trackers[0][0] != "udp://x.y:1337/announce" || len(tor.Trackers[0]) != 1 {
		t.Fatalf("trackers %v", tor.Trackers)
	}
	if tor.MainTrackerHost() != "x.y" || len(tor.WebSeeds) != 2 {
		t.Fatalf("host %q seeds %v", tor.MainTrackerHost(), tor.WebSeeds)
	}
}

func TestParseV1PaddingFiles(t *testing.T) {
	files := []any{
		map[string]any{"length": 10000, "path": []string{"a"}},
		map[string]any{"length": pl16 - 10000, "path": []string{".pad", "6384"}, "attr": "p"},
		map[string]any{"length": 20000, "path": []string{"b"}},
		map[string]any{"length": 3*pl16 - 36384, "path": []string{".____padding_file", "0"}},
		map[string]any{"length": 100, "path": []string{"c"}},
	}
	info := map[string]any{"name": "padded", "piece length": pl16, "files": files, "pieces": fakePieces(4)}
	data, _ := encodeTorrent(t, info, nil)
	tor := mustParse(t, data)
	checkFiles(t, tor, []wantFile{
		{"padded/a", 10000, 0, 0, 0},
		{"padded/b", 20000, pl16, 1, 2},
		{"padded/c", 100, 3 * pl16, 3, 3},
	})
	if tor.TotalSize != 30100 || tor.NumPieces != 4 || tor.PieceSize(3) != 100 {
		t.Fatalf("total %d pieces %d last %d", tor.TotalSize, tor.NumPieces, tor.PieceSize(3))
	}
}

func TestBuildV1VerifyPieces(t *testing.T) {
	a, b := pattern(10000, 1), pattern(40000, 2)
	data, err := Build(BuildOptions{
		Name:     "set",
		Files:    []BuildFile{{Path: "z/b.bin", Data: b}, {Path: "a.bin", Data: a}},
		Trackers: [][]string{{"https://t.example/pk/announce"}, {"udp://t2.example:80"}},
		Comment:  "c", CreatedBy: "goonhub test", Private: true, CreationDate: time.Unix(1600000000, 0),
	})
	if err != nil {
		t.Fatal(err)
	}
	tor := mustParse(t, data)
	// v1 keeps the given order
	checkFiles(t, tor, []wantFile{{"set/z/b.bin", 40000, 0, 0, 2}, {"set/a.bin", 10000, 40000, 2, 3}})
	stream := append(append([]byte{}, b...), a...)
	for i := 0; i < tor.NumPieces; i++ {
		start := int64(i) * pl16
		piece := stream[start : start+tor.PieceSize(i)]
		if !tor.VerifyPieceV1(i, piece) {
			t.Fatalf("piece %d does not verify", i)
		}
	}
	if tor.VerifyPieceV1(0, stream[1:pl16+1]) || tor.VerifyPieceV1(0, stream[:10]) || tor.VerifyPieceV1(9, nil) {
		t.Fatal("wrong data verified")
	}
	if _, ok := tor.PieceHashV1(tor.NumPieces); ok {
		t.Fatal("out of range hash")
	}
	if !tor.Private || tor.Comment != "c" || len(tor.Trackers) != 2 || tor.MainTrackerHost() != "t.example" || tor.CreationDate.Unix() != 1600000000 {
		t.Fatalf("meta %+v", tor)
	}
	// b covers pieces 0..1 fully; piece 2 is shared with a
	first, last, ok := tor.Files[0].FullPieces(pl16)
	if !ok || first != 0 || last != 1 {
		t.Fatalf("full pieces of b: %d %d %v", first, last, ok)
	}
	// a: [40000, 50000): piece 3 starts at 49152 and is the short last piece
	if _, _, ok := tor.Files[1].FullPieces(pl16); ok {
		t.Fatal("a has no full piece by FullPieces")
	}
	first, last, ok = tor.FullPiecesOf(tor.Files[1])
	if !ok || first != 3 || last != 3 {
		t.Fatalf("FullPiecesOf a: %d %d %v", first, last, ok)
	}
	if _, ok := tor.PieceLayer(tor.Files[0]); ok {
		t.Fatal("v1 torrent has no piece layer")
	}
}

func TestFullPieces(t *testing.T) {
	tests := []struct {
		offset, size int64
		first, last  int
		ok           bool
	}{
		{0, pl16, 0, 0, true},
		{0, pl16 - 1, 0, 0, false},
		{1, pl16, 0, 0, false},
		{1, 2 * pl16, 1, 1, true},
		{pl16, 3 * pl16, 1, 3, true},
		{100, 0, 0, 0, false},
	}
	for _, tt := range tests {
		first, last, ok := File{Offset: tt.offset, Size: tt.size}.FullPieces(pl16)
		if ok != tt.ok || (ok && (first != tt.first || last != tt.last)) {
			t.Fatalf("%+v: got %d %d %v", tt, first, last, ok)
		}
	}
}

func TestMerkleVectors(t *testing.T) {
	zeros := make([]byte, BlockSize)
	h0 := sha256.Sum256(zeros)
	root, err := PiecesRoot(bytes.NewReader(zeros), BlockSize)
	if err != nil || root != hex.EncodeToString(h0[:]) {
		t.Fatalf("16 KiB zeros: %s %v", root, err)
	}
	two := sha256.Sum256(append(h0[:], h0[:]...))
	root, _ = PiecesRoot(bytes.NewReader(make([]byte, 2*BlockSize)), 2*BlockSize)
	if root != hex.EncodeToString(two[:]) {
		t.Fatalf("32 KiB zeros: %s", root)
	}
	// 16 KiB + 1 byte: second leaf is the hash of the short block
	h1 := sha256.Sum256([]byte{0})
	want := sha256.Sum256(append(h0[:], h1[:]...))
	root, _ = PiecesRoot(bytes.NewReader(make([]byte, BlockSize+1)), BlockSize+1)
	if root != hex.EncodeToString(want[:]) {
		t.Fatalf("16 KiB + 1: %s", root)
	}
	// 3 blocks: padded to 4 leaves with a zero leaf
	left := sha256.Sum256(append(h0[:], h0[:]...))
	right := sha256.Sum256(append(h0[:], make([]byte, 32)...))
	want = sha256.Sum256(append(left[:], right[:]...))
	root, _ = PiecesRoot(bytes.NewReader(make([]byte, 3*BlockSize)), 3*BlockSize)
	if root != hex.EncodeToString(want[:]) {
		t.Fatalf("3 blocks: %s", root)
	}
	// small file: the root is the hash of the data
	small := pattern(100, 9)
	root, _ = PiecesRoot(bytes.NewReader(small), 100)
	if root != sha256Hex(small) {
		t.Fatalf("small: %s", root)
	}
	if root, err := PiecesRoot(bytes.NewReader(nil), 0); root != "" || err != nil {
		t.Fatalf("empty: %q %v", root, err)
	}
	if _, err := PiecesRoot(bytes.NewReader(small), 200); err == nil {
		t.Fatal("short read must fail")
	}
	// piece layer: root over the layer equals the leaf-level root
	data := pattern(5*pl16+300, 3)
	root, layer, err := V2PieceLayer(bytes.NewReader(data), int64(len(data)), pl16*2)
	if err != nil || len(layer) != 3 {
		t.Fatalf("layer %d %v", len(layer), err)
	}
	direct, _ := PiecesRoot(bytes.NewReader(data), int64(len(data)))
	if root != direct || hex.EncodeToString(rootFromLayer(layer, pl16*2)) != root {
		t.Fatalf("roots differ: %s %s", root, direct)
	}
	if _, _, err := V2PieceLayer(bytes.NewReader(data), 10, 1000); err == nil {
		t.Fatal("invalid piece length must fail")
	}
	if _, l, _ := V2PieceLayer(bytes.NewReader(data), 2*pl16, 2*pl16); l != nil {
		t.Fatal("one piece: no layer")
	}
}

func TestBuildV2(t *testing.T) {
	big := pattern(3*pl16, 1)   // exactly 3 pieces
	mid := pattern(pl16+100, 2) // 2 pieces, the last short
	small := pattern(500, 3)    // smaller than a block
	data, err := Build(BuildOptions{
		Name:    "v2set",
		Version: V2,
		Files: []BuildFile{
			{Path: "small.txt", Data: small},
			{Path: "dir/mid.bin", Data: mid},
			{Path: "big.bin", Data: big},
			{Path: "dir/empty", Data: []byte{}},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	tor := mustParse(t, data)
	raw, err := bencode.DecodeDictRaw(data)
	if err != nil {
		t.Fatal(err)
	}
	if tor.Version != V2 || tor.InfoHashV1 != "" || tor.InfoHashV2 != sha256Hex(raw["info"]) {
		t.Fatalf("version %v hashes %q %q", tor.Version, tor.InfoHashV1, tor.InfoHashV2)
	}
	if tor.ID() != tor.InfoHashV2[:40] || len(tor.ID()) != 40 {
		t.Fatalf("id %s", tor.ID())
	}
	// tree order: big.bin, dir/empty, dir/mid.bin, small.txt; padding after each file but the
	// last, empty files take the current offset
	checkFiles(t, tor, []wantFile{
		{"v2set/big.bin", 3 * pl16, 0, 0, 2},
		{"v2set/dir/empty", 0, 3 * pl16, 3, 3},
		{"v2set/dir/mid.bin", pl16 + 100, 3 * pl16, 3, 4},
		{"v2set/small.txt", 500, 5 * pl16, 5, 5},
	})
	if tor.NumPieces != 6 || tor.TotalSize != int64(len(big)+len(mid)+len(small)) {
		t.Fatalf("pieces %d total %d", tor.NumPieces, tor.TotalSize)
	}
	if tor.Files[1].PiecesRoot != "" || tor.Files[3].PiecesRoot != sha256Hex(small) {
		t.Fatalf("roots %q %q", tor.Files[1].PiecesRoot, tor.Files[3].PiecesRoot)
	}
	for i, content := range map[int][]byte{0: big, 2: mid} {
		f := tor.Files[i]
		want, _ := PiecesRoot(bytes.NewReader(content), int64(len(content)))
		if f.PiecesRoot != want {
			t.Fatalf("file %d root %s want %s", i, f.PiecesRoot, want)
		}
		layer, ok := tor.PieceLayer(f)
		n := (len(content) + pl16 - 1) / pl16
		if !ok || len(layer) != n {
			t.Fatalf("file %d layer %d ok %v", i, len(layer), ok)
		}
		for p := 0; p < n; p++ {
			end := (p + 1) * pl16
			if end > len(content) {
				end = len(content)
			}
			if !VerifyPieceV2(layer, pl16, p, content[p*pl16:end]) {
				t.Fatalf("file %d piece %d does not verify", i, p)
			}
		}
		if VerifyPieceV2(layer, pl16, 0, pattern(pl16, 77)) || VerifyPieceV2(layer, pl16, n, content[:10]) {
			t.Fatal("wrong piece verified")
		}
	}
	if _, ok := tor.PieceLayer(tor.Files[3]); ok {
		t.Fatal("small file has no layer")
	}
	if _, ok := tor.PieceHashV1(0); ok {
		t.Fatal("v2 torrent has no v1 hashes")
	}
}

func TestBuildV2SingleFile(t *testing.T) {
	content := pattern(2*pl16+7, 5)
	data, err := Build(BuildOptions{Name: "movie.mkv", SingleFile: true, Version: V2, Files: []BuildFile{{Path: "x", Data: content}}})
	if err != nil {
		t.Fatal(err)
	}
	tor := mustParse(t, data)
	checkFiles(t, tor, []wantFile{{"movie.mkv", int64(len(content)), 0, 0, 2}})
	if tor.Name != "movie.mkv" || tor.NumPieces != 3 {
		t.Fatalf("name %q pieces %d", tor.Name, tor.NumPieces)
	}
}

func TestBuildHybrid(t *testing.T) {
	a, b, c := pattern(10000, 1), pattern(2*pl16, 2), pattern(5, 3)
	data, err := Build(BuildOptions{
		Name:    "hy",
		Version: Hybrid,
		Files:   []BuildFile{{Path: "c.txt", Data: c}, {Path: "a.mkv", Data: a}, {Path: "b/b.mkv", Data: b}},
	})
	if err != nil {
		t.Fatal(err)
	}
	raw, _ := bencode.DecodeDictRaw(data)
	tor := mustParse(t, data)
	if tor.Version != Hybrid || tor.InfoHashV1 != sha1Hex(raw["info"]) || tor.InfoHashV2 != sha256Hex(raw["info"]) || tor.ID() != tor.InfoHashV2[:40] {
		t.Fatalf("hashes %+v", tor)
	}
	// sorted: a.mkv, b/b.mkv, c.txt; padding after a (to pl16), none after b (aligned)
	checkFiles(t, tor, []wantFile{
		{"hy/a.mkv", 10000, 0, 0, 0},
		{"hy/b/b.mkv", 2 * pl16, pl16, 1, 2},
		{"hy/c.txt", 5, 3 * pl16, 3, 3},
	})
	// the v1 list has a padding file
	info, _ := bencode.Decode(raw["info"])
	files := info.(map[string]any)["files"].([]any)
	if len(files) != 4 || files[1].(map[string]any)["attr"] != "p" {
		t.Fatalf("v1 files %v", files)
	}
	for i, content := range [][]byte{a, b, c} {
		want, _ := PiecesRoot(bytes.NewReader(content), int64(len(content)))
		if tor.Files[i].PiecesRoot != want {
			t.Fatalf("file %d root", i)
		}
	}
	stream := append(append(append(append([]byte{}, a...), make([]byte, pl16-10000)...), b...), c...)
	for i := 0; i < tor.NumPieces; i++ {
		start := int64(i) * pl16
		if !tor.VerifyPieceV1(i, stream[start:start+tor.PieceSize(i)]) {
			t.Fatalf("v1 piece %d", i)
		}
	}
	layer, ok := tor.PieceLayer(tor.Files[1])
	if !ok || len(layer) != 2 || !VerifyPieceV2(layer, pl16, 1, b[pl16:]) {
		t.Fatal("hybrid piece layer")
	}

	// single-file hybrid
	data, err = Build(BuildOptions{Name: "one.bin", SingleFile: true, Version: Hybrid, Files: []BuildFile{{Path: "one.bin", Data: b}}})
	if err != nil {
		t.Fatal(err)
	}
	tor = mustParse(t, data)
	checkFiles(t, tor, []wantFile{{"one.bin", 2 * pl16, 0, 0, 1}})
	if tor.Version != Hybrid || tor.Files[0].PiecesRoot == "" {
		t.Fatalf("single hybrid %+v", tor.Files[0])
	}
}

func TestParseInvalid(t *testing.T) {
	root32 := strings.Repeat("r", 32)
	leaf := func(n int) map[string]any {
		return map[string]any{"": map[string]any{"length": n, "pieces root": root32}}
	}
	cases := map[string]map[string]any{
		"no pieces nor tree":    {"name": "a", "piece length": pl16, "length": 1},
		"zero piece length":     {"name": "a", "piece length": 0, "length": 1, "pieces": fakePieces(1)},
		"bad pieces length":     {"name": "a", "piece length": pl16, "length": 1, "pieces": "abc"},
		"pieces count mismatch": {"name": "a", "piece length": pl16, "length": pl16 + 1, "pieces": fakePieces(1)},
		"missing length":        {"name": "a", "piece length": pl16, "pieces": fakePieces(1)},
		"empty name":            {"name": "", "piece length": pl16, "length": 1, "pieces": fakePieces(1)},
		"dotdot name":           {"name": "..", "piece length": pl16, "length": 1, "pieces": fakePieces(1)},
		"slash name":            {"name": "a/b", "piece length": pl16, "length": 1, "pieces": fakePieces(1)},
		"dotdot path": {"name": "a", "piece length": pl16, "pieces": fakePieces(1),
			"files": []any{map[string]any{"length": 1, "path": []string{"..", "x"}}}},
		"empty component": {"name": "a", "piece length": pl16, "pieces": fakePieces(1),
			"files": []any{map[string]any{"length": 1, "path": []string{"", "x"}}}},
		"backslash": {"name": "a", "piece length": pl16, "pieces": fakePieces(1),
			"files": []any{map[string]any{"length": 1, "path": []string{"a\\b"}}}},
		"nul": {"name": "a", "piece length": pl16, "pieces": fakePieces(1),
			"files": []any{map[string]any{"length": 1, "path": []string{"a\x00"}}}},
		"empty path": {"name": "a", "piece length": pl16, "pieces": fakePieces(1),
			"files": []any{map[string]any{"length": 1, "path": []string{}}}},
		"only padding": {"name": "a", "piece length": pl16, "pieces": fakePieces(1),
			"files": []any{map[string]any{"length": 1, "path": []string{"p"}, "attr": "p"}}},
		"v2 bad piece length":   {"name": "a", "piece length": 3 * BlockSize, "meta version": 2, "file tree": map[string]any{"a": leaf(10)}},
		"v2 small piece length": {"name": "a", "piece length": 8192, "meta version": 2, "file tree": map[string]any{"a": leaf(10)}},
		"meta version 3":        {"name": "a", "piece length": pl16, "meta version": 3, "file tree": map[string]any{"a": leaf(10)}},
		"v2 missing root": {"name": "a", "piece length": pl16, "meta version": 2,
			"file tree": map[string]any{"a": map[string]any{"": map[string]any{"length": 10}}}},
		"v2 file and dir": {"name": "a", "piece length": pl16, "meta version": 2,
			"file tree": map[string]any{"a": map[string]any{"": map[string]any{"length": 10, "pieces root": root32}, "b": leaf(1)}}},
		"v2 empty tree": {"name": "a", "piece length": pl16, "meta version": 2, "file tree": map[string]any{}},
		"v2 dotdot":     {"name": "a", "piece length": pl16, "meta version": 2, "file tree": map[string]any{"..": leaf(10)}},
		"v2 empty dir":  {"name": "a", "piece length": pl16, "meta version": 2, "file tree": map[string]any{"d": map[string]any{}}},
		"hybrid mismatch": {"name": "a", "piece length": pl16, "meta version": 2, "length": 100, "pieces": fakePieces(1),
			"file tree": map[string]any{"a": leaf(200)}},
		"hybrid count": {"name": "a", "piece length": pl16, "meta version": 2, "length": 100, "pieces": fakePieces(1),
			"file tree": map[string]any{"a": leaf(100), "b": leaf(1)}},
	}
	for name, info := range cases {
		data, _ := encodeTorrent(t, info, nil)
		if _, err := Parse(data); err == nil {
			t.Errorf("%s: expected an error", name)
		}
	}
	for name, data := range map[string]string{
		"not bencode": "hello",
		"no info":     "d8:announce1:xe",
		"info list":   "d4:infoli1eee",
	} {
		if _, err := Parse([]byte(data)); err == nil {
			t.Errorf("%s: expected an error", name)
		}
	}
}

func TestParseV2PieceLayerChecks(t *testing.T) {
	content := pattern(3*pl16, 4)
	data, err := Build(BuildOptions{Name: "f.bin", SingleFile: true, Version: V2, Files: []BuildFile{{Path: "f.bin", Data: content}}})
	if err != nil {
		t.Fatal(err)
	}
	top, _ := bencode.DecodeDictRaw(data)
	root, layer, _ := V2PieceLayer(bytes.NewReader(content), int64(len(content)), pl16)
	rawRoot, _ := hex.DecodeString(root)
	rebuild := func(layers map[string]any) []byte {
		m := map[string]any{"info": top["info"]}
		if layers != nil {
			m["piece layers"] = layers
		}
		out, err := bencode.Encode(m)
		if err != nil {
			t.Fatal(err)
		}
		return out
	}
	// without layers: parses, no layer
	tor := mustParse(t, rebuild(nil))
	if _, ok := tor.PieceLayer(tor.Files[0]); ok {
		t.Fatal("no layer expected")
	}
	// truncated layer
	if _, err := Parse(rebuild(map[string]any{string(rawRoot): string(bytes.Join(layer[:2], nil))})); err == nil {
		t.Fatal("truncated layer must fail")
	}
	// layer not matching the root
	bad := append([][]byte{}, layer...)
	bad[1] = make([]byte, 32)
	if _, err := Parse(rebuild(map[string]any{string(rawRoot): string(bytes.Join(bad, nil))})); err == nil {
		t.Fatal("mismatching layer must fail")
	}
	// a layer for an unknown root is ignored
	if _, err := Parse(rebuild(map[string]any{strings.Repeat("u", 32): "zz"})); err != nil {
		t.Fatalf("unknown root: %v", err)
	}
}

func TestBuildErrors(t *testing.T) {
	cases := map[string]BuildOptions{
		"no file":         {Name: "a"},
		"bad piece":       {Name: "a", PieceLength: 1000, Files: []BuildFile{{Path: "x", Data: []byte("1")}}},
		"duplicate":       {Name: "a", Files: []BuildFile{{Path: "x", Data: []byte("1")}, {Path: "x", Data: []byte("2")}}},
		"bad path":        {Name: "a", Files: []BuildFile{{Path: "../x", Data: []byte("1")}}},
		"bad name":        {Name: "", Files: []BuildFile{{Path: "x", Data: []byte("1")}}},
		"invalid utf8":    {Name: "\xff", Files: []BuildFile{{Path: "x", Data: []byte("1")}}},
		"two single":      {Name: "a", SingleFile: true, Files: []BuildFile{{Path: "x"}, {Path: "y"}}},
		"file and dir v2": {Name: "a", Version: V2, Files: []BuildFile{{Path: "x", Data: []byte("1")}, {Path: "x/y", Data: []byte("2")}}},
		"bad version":     {Name: "a", Version: 7, Files: []BuildFile{{Path: "x", Data: []byte("1")}}},
		"missing source":  {Name: "a", Files: []BuildFile{{Path: "x", SourcePath: "/nonexistent/file"}}},
	}
	for name, opts := range cases {
		if _, err := Build(opts); err == nil {
			t.Errorf("%s: expected an error", name)
		}
	}
}

func TestMagnet(t *testing.T) {
	v1 := "c12fe1c06bba254a9dc9f519b335aa7c1367a88a"
	v2 := "d8dd32ac93357c368556af3ac1d95c9d76bd0dff6fa9833ecdac3d53134efabb"
	m, err := ParseMagnet("magnet:?xt=urn:btih:" + strings.ToUpper(v1) + "&dn=My+Movie%20%281%29&tr=udp%3A%2F%2Fa%3A1%2Fannounce&tr=https://b/pk/announce&ws=http%3A%2F%2Fseed&x.pe=1.2.3.4:5")
	if err != nil {
		t.Fatal(err)
	}
	if m.InfoHashV1 != v1 || m.InfoHashV2 != "" || m.ID() != v1 || m.Name != "My Movie (1)" {
		t.Fatalf("magnet %+v", m)
	}
	if len(m.Trackers) != 2 || m.Trackers[0] != "udp://a:1/announce" || len(m.WebSeeds) != 1 || len(m.Peers) != 1 {
		t.Fatalf("lists %+v", m)
	}
	// base32 form of the same hash
	m, err = ParseMagnet("magnet:?xt=urn:btih:YEX6DQDLXISUVHOJ6UM3GNNKPQJWPKEK")
	if err != nil || m.InfoHashV1 != v1 {
		t.Fatalf("base32: %+v %v", m, err)
	}
	// v2 only and hybrid
	m, err = ParseMagnet("magnet:?xt=urn:btmh:1220" + strings.ToUpper(v2))
	if err != nil || m.InfoHashV2 != v2 || m.InfoHashV1 != "" || m.ID() != v2[:40] {
		t.Fatalf("btmh: %+v %v", m, err)
	}
	m, err = ParseMagnet("  MAGNET:?xt=urn:btih:" + v1 + "&xt=urn:btmh:1220" + v2 + "  ")
	if err != nil || m.InfoHashV1 != v1 || m.InfoHashV2 != v2 || m.ID() != v2[:40] {
		t.Fatalf("hybrid: %+v %v", m, err)
	}
	for _, bad := range []string{
		"http://example.com",
		"magnet:?dn=nohash",
		"magnet:?xt=urn:btih:1234",
		"magnet:?xt=urn:btih:" + strings.Repeat("z", 40),
		"magnet:?xt=urn:btih:" + strings.Repeat("1", 32),
		"magnet:?xt=urn:btmh:1120" + v2,
		"magnet:?xt=urn:btmh:1220abc",
		"magnet:?xt=urn:btih:" + v1 + "&dn=%zz",
	} {
		if _, err := ParseMagnet(bad); err == nil {
			t.Errorf("ParseMagnet(%q): expected an error", bad)
		}
	}
	if !IsMagnet("magnet:?xt=x") || IsMagnet("d8:announce") {
		t.Fatal("IsMagnet")
	}
}

func TestTrackerHost(t *testing.T) {
	tests := map[string]string{
		"https://tracker.example.org:443/a1b2c3/announce":     "tracker.example.org",
		"udp://x.y:1337/announce":                             "x.y",
		"http://Tracker.Example.COM/announce.php?passkey=abc": "tracker.example.com",
		"http://[2001:db8::1]:6969/announce":                  "2001:db8::1",
		"not a url":                                           "",
		"":                                                    "",
	}
	for in, want := range tests {
		if got := TrackerHost(in); got != want {
			t.Errorf("TrackerHost(%q) = %q, want %q", in, got, want)
		}
	}
	if (&Torrent{}).MainTrackerHost() != "" {
		t.Fatal("no tracker")
	}
}

func TestID(t *testing.T) {
	// libtorrent 2: a torrent with a v2 part (hybrid included) is identified by its truncated
	// v2 hash
	if ID("ABC", "") != "abc" || ID("", strings.Repeat("F", 64)) != strings.Repeat("f", 40) ||
		ID("abc", strings.Repeat("e", 64)) != strings.Repeat("e", 40) || ID("", "") != "" {
		t.Fatal("ID")
	}
	if V1.String() != "v1" || V2.String() != "v2" || Hybrid.String() != "hybrid" || Version(9).String() == "" {
		t.Fatal("Version.String")
	}
}
