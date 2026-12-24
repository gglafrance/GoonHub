// Package torrentmeta parses .torrent files (BitTorrent v1, v2 and hybrid) and magnet links,
// and builds .torrent files from local data (the builder is used by tests).
//
// File layout follows libtorrent (and therefore qBittorrent):
//   - v1: files in the order of the "files" list, offsets cumulative in the v1 piece space.
//     BEP 47 padding files (attr containing 'p', or a legacy ".____padding_file" path) count
//     in the offsets but are not files: they get no index.
//   - pure v2: files in file tree order (keys sorted bytewise, depth first); each file except
//     the last one is followed by implicit padding up to the next piece boundary, so every
//     non-empty file starts on a piece boundary. Empty files take the current offset.
//   - hybrid: the v1 "files" list (with its explicit padding) gives the order, offsets and
//     indexes; the v2 pieces roots are matched by path.
//
// File paths are "/"-joined as qBittorrent names them with the "Original" content layout: the
// file name for a single-file torrent, "<torrent name>/<dir>/<file>" for a multi-file one.
package torrentmeta

import (
	"bytes"
	"crypto/sha1"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"sort"
	"strings"
	"time"

	"goonhub/pkg/bencode"
)

// Version is the BitTorrent protocol version of a torrent.
type Version int

const (
	V1     Version = 1
	V2     Version = 2
	Hybrid Version = 3
)

func (v Version) String() string {
	switch v {
	case V1:
		return "v1"
	case V2:
		return "v2"
	case Hybrid:
		return "hybrid"
	}
	return fmt.Sprintf("Version(%d)", int(v))
}

// BlockSize is the v2 merkle tree leaf size (16 KiB).
const BlockSize = 16 * 1024

// Torrent is a parsed .torrent file.
type Torrent struct {
	Version Version
	// InfoHashV1 is the SHA-1 of the raw info dict (40 lowercase hex), "" for pure v2.
	InfoHashV1 string
	// InfoHashV2 is the SHA-256 of the raw info dict (64 lowercase hex), "" for pure v1.
	InfoHashV2 string
	Name       string
	// PieceLength in bytes.
	PieceLength int64
	// NumPieces in the v1 piece space (for pure v2: computed from the aligned layout).
	NumPieces int
	// TotalSize is the sum of the real files (padding excluded).
	TotalSize int64
	// Files are the real files (padding skipped), in qBittorrent index order.
	Files   []File
	Private bool
	// Trackers are the announce tiers: announce-list, or [[announce]] when only announce.
	Trackers     [][]string
	WebSeeds     []string
	Comment      string
	CreatedBy    string
	Source       string
	CreationDate time.Time
	// Raw is the whole .torrent file.
	Raw []byte
	// InfoBytes is the raw info dict.
	InfoBytes []byte

	// spaceSize is the size of the v1 piece space (padding included).
	spaceSize int64
	// pieces are the concatenated 20-byte v1 piece hashes.
	pieces []byte
	// layers are the v2 piece layers keyed by hex pieces root.
	layers map[string][]byte
}

// File is one real file of a torrent.
type File struct {
	// Index is the qBittorrent file index: the position among the real (non padding) files.
	Index int
	// Path is "/"-joined as qBittorrent names it with the Original layout.
	Path string
	Size int64
	// Offset in the v1 piece space (padding accounted for).
	Offset int64
	// FirstPiece and LastPiece are the pieces the file touches. For an empty file both are
	// the piece at Offset (clamped to NumPieces-1, 0 when the torrent has no piece).
	FirstPiece int
	LastPiece  int
	// PiecesRoot is the hex SHA-256 v2 pieces root, "" for v1-only torrents and empty files.
	PiecesRoot string
	// Attr is the BEP 47 attribute string ("x", "h", "l"...).
	Attr string
}

// ID returns the qBittorrent torrent id: InfoHashV1, else the first 40 hex digits of
// InfoHashV2.
func (t *Torrent) ID() string { return ID(t.InfoHashV1, t.InfoHashV2) }

// ID returns the qBittorrent id for a pair of info hashes (lowercased). qBittorrent with
// libtorrent 2 identifies every torrent that has a v2 part (pure v2 and hybrid) by its v2 info
// hash truncated to 40 hex digits, and pure v1 torrents by their v1 hash (checked against
// qBittorrent 5.2.3 / libtorrent 2.0).
func ID(infoHashV1, infoHashV2 string) string {
	if len(infoHashV2) >= 40 {
		return strings.ToLower(infoHashV2[:40])
	}
	if infoHashV2 != "" {
		return strings.ToLower(infoHashV2)
	}
	return strings.ToLower(infoHashV1)
}

// HasV1 tells whether the torrent has v1 metadata (v1 or hybrid).
func (t *Torrent) HasV1() bool { return t.Version == V1 || t.Version == Hybrid }

// HasV2 tells whether the torrent has v2 metadata (v2 or hybrid).
func (t *Torrent) HasV2() bool { return t.Version == V2 || t.Version == Hybrid }

// PieceSize returns the size of piece i in the v1 piece space (the last piece may be
// shorter), 0 when i is out of range.
func (t *Torrent) PieceSize(i int) int64 {
	if i < 0 || i >= t.NumPieces {
		return 0
	}
	if i < t.NumPieces-1 {
		return t.PieceLength
	}
	return t.spaceSize - int64(t.NumPieces-1)*t.PieceLength
}

// PieceHashV1 returns the SHA-1 hash of piece i (v1 and hybrid torrents).
func (t *Torrent) PieceHashV1(i int) ([]byte, bool) {
	if i < 0 || (i+1)*sha1.Size > len(t.pieces) {
		return nil, false
	}
	return t.pieces[i*sha1.Size : (i+1)*sha1.Size], true
}

// VerifyPieceV1 tells whether data is piece i (size and SHA-1).
func (t *Torrent) VerifyPieceV1(i int, data []byte) bool {
	want, ok := t.PieceHashV1(i)
	if !ok || int64(len(data)) != t.PieceSize(i) {
		return false
	}
	sum := sha1.Sum(data)
	return bytes.Equal(sum[:], want)
}

// PieceLayer returns the v2 piece-level SHA-256 hashes of a file (the "piece layers" of the
// .torrent). Files of at most one piece have none (their PiecesRoot is the hash to check).
func (t *Torrent) PieceLayer(f File) ([][]byte, bool) {
	if f.PiecesRoot == "" || f.Size <= t.PieceLength {
		return nil, false
	}
	raw, ok := t.layers[f.PiecesRoot]
	if !ok {
		return nil, false
	}
	out := make([][]byte, 0, len(raw)/sha256.Size)
	for i := 0; i+sha256.Size <= len(raw); i += sha256.Size {
		out = append(out, raw[i:i+sha256.Size])
	}
	return out, true
}

// FullPieces returns the pieces lying entirely inside the file, for a piece length (ok false
// when there is none). A shorter last piece of the torrent is not counted: see
// Torrent.FullPiecesOf.
func (f File) FullPieces(pieceLength int64) (first, last int, ok bool) {
	if f.Size <= 0 || pieceLength <= 0 {
		return 0, 0, false
	}
	start := (f.Offset + pieceLength - 1) / pieceLength
	end := (f.Offset+f.Size)/pieceLength - 1
	if end < start {
		return 0, 0, false
	}
	return int(start), int(end), true
}

// FullPiecesOf is FullPieces that also counts the torrent's last piece when it is shorter
// and lies entirely inside the file.
func (t *Torrent) FullPiecesOf(f File) (first, last int, ok bool) {
	first, last, ok = f.FullPieces(t.PieceLength)
	if f.Size <= 0 || t.NumPieces == 0 {
		return first, last, ok
	}
	lastPiece := t.NumPieces - 1
	lastStart := int64(lastPiece) * t.PieceLength
	if f.Offset+f.Size == t.spaceSize && lastStart >= f.Offset && t.PieceSize(lastPiece) < t.PieceLength {
		if !ok {
			return lastPiece, lastPiece, true
		}
		return first, lastPiece, true
	}
	return first, last, ok
}

// MainTrackerHost returns the host of the first tracker (no scheme, port, path nor passkey),
// "" when there is none.
func (t *Torrent) MainTrackerHost() string {
	for _, tier := range t.Trackers {
		for _, u := range tier {
			if h := TrackerHost(u); h != "" {
				return h
			}
		}
	}
	return ""
}

// errorf builds a parse error.
func errorf(format string, args ...any) error {
	return fmt.Errorf("torrentmeta: "+format, args...)
}

// Parse parses a .torrent file.
func Parse(data []byte) (*Torrent, error) {
	top, err := bencode.DecodeDictRaw(data)
	if err != nil {
		return nil, errorf("invalid bencode: %w", err)
	}
	infoRaw, ok := top["info"]
	if !ok {
		return nil, errorf("missing info dictionary")
	}
	infoVal, err := bencode.Decode(infoRaw)
	if err != nil {
		return nil, errorf("invalid info dictionary: %w", err)
	}
	info, ok := infoVal.(map[string]any)
	if !ok {
		return nil, errorf("info is not a dictionary")
	}
	t := &Torrent{Raw: data, InfoBytes: []byte(infoRaw)}

	// Version
	_, hasPieces := info["pieces"]
	metaVersion, _ := info["meta version"].(int64)
	hasV2 := metaVersion == 2
	if metaVersion != 0 && metaVersion != 2 {
		return nil, errorf("unsupported meta version %d", metaVersion)
	}
	switch {
	case hasPieces && hasV2:
		t.Version = Hybrid
	case hasV2:
		t.Version = V2
	case hasPieces:
		t.Version = V1
	default:
		return nil, errorf("info has neither pieces nor a v2 file tree")
	}
	if t.HasV1() {
		sum := sha1.Sum(infoRaw)
		t.InfoHashV1 = hex.EncodeToString(sum[:])
	}
	if t.HasV2() {
		sum := sha256.Sum256(infoRaw)
		t.InfoHashV2 = hex.EncodeToString(sum[:])
	}

	// Name
	name, ok := stringField(info, "name.utf-8")
	if !ok {
		name, ok = stringField(info, "name")
	}
	if !ok || !validComponent(name) {
		return nil, errorf("missing or invalid name")
	}
	t.Name = name

	pl, ok := info["piece length"].(int64)
	if !ok || pl <= 0 {
		return nil, errorf("missing or invalid piece length")
	}
	if t.HasV2() && (pl < BlockSize || pl&(pl-1) != 0) {
		return nil, errorf("v2 piece length must be a power of two of at least 16 KiB")
	}
	t.PieceLength = pl

	if p, ok := info["private"].(int64); ok && p == 1 {
		t.Private = true
	}
	t.Source, _ = stringField(info, "source")

	var v2Files []v2File
	if t.HasV2() {
		tree, ok := info["file tree"].(map[string]any)
		if !ok || len(tree) == 0 {
			return nil, errorf("missing v2 file tree")
		}
		if err := walkFileTree(tree, nil, &v2Files, 0); err != nil {
			return nil, err
		}
		if len(v2Files) == 0 {
			return nil, errorf("empty v2 file tree")
		}
	}

	switch t.Version {
	case V1:
		if err := t.layoutV1(info); err != nil {
			return nil, err
		}
	case V2:
		t.layoutV2(v2Files)
	case Hybrid:
		if err := t.layoutV1(info); err != nil {
			return nil, err
		}
		if err := t.matchV2(v2Files); err != nil {
			return nil, err
		}
	}

	if t.HasV1() {
		pieces, _ := info["pieces"].(string)
		if len(pieces)%sha1.Size != 0 {
			return nil, errorf("pieces length is not a multiple of 20")
		}
		t.pieces = []byte(pieces)
		if len(pieces)/sha1.Size != t.NumPieces {
			return nil, errorf("pieces count %d does not match the size (%d pieces)", len(pieces)/sha1.Size, t.NumPieces)
		}
	}

	if t.HasV2() {
		if err := t.parseLayers(top); err != nil {
			return nil, err
		}
	}

	if err := t.parseTopLevel(top); err != nil {
		return nil, err
	}
	return t, nil
}

// parseTopLevel reads trackers, web seeds and the descriptive fields.
func (t *Torrent) parseTopLevel(top map[string]bencode.RawMessage) error {
	get := func(key string) any {
		raw, ok := top[key]
		if !ok {
			return nil
		}
		v, err := bencode.Decode(raw)
		if err != nil {
			return nil
		}
		return v
	}
	if list, ok := get("announce-list").([]any); ok {
		for _, tierVal := range list {
			tierList, ok := tierVal.([]any)
			if !ok {
				continue
			}
			var tier []string
			for _, u := range tierList {
				if s, ok := u.(string); ok && strings.TrimSpace(s) != "" {
					tier = append(tier, strings.TrimSpace(s))
				}
			}
			if len(tier) > 0 {
				t.Trackers = append(t.Trackers, tier)
			}
		}
	}
	if len(t.Trackers) == 0 {
		if s, ok := get("announce").(string); ok && strings.TrimSpace(s) != "" {
			t.Trackers = [][]string{{strings.TrimSpace(s)}}
		}
	}
	switch ws := get("url-list").(type) {
	case string:
		if ws != "" {
			t.WebSeeds = []string{ws}
		}
	case []any:
		for _, u := range ws {
			if s, ok := u.(string); ok && s != "" {
				t.WebSeeds = append(t.WebSeeds, s)
			}
		}
	}
	if s, ok := get("comment.utf-8").(string); ok {
		t.Comment = s
	} else if s, ok := get("comment").(string); ok {
		t.Comment = s
	}
	if s, ok := get("created by").(string); ok {
		t.CreatedBy = s
	}
	if n, ok := get("creation date").(int64); ok && n > 0 {
		t.CreationDate = time.Unix(n, 0).UTC()
	}
	return nil
}

// layoutV1 builds the files from the v1 "files" list (or "length" for a single file).
func (t *Torrent) layoutV1(info map[string]any) error {
	var offset int64
	filesVal, multi := info["files"]
	if !multi {
		length, ok := info["length"].(int64)
		if !ok || length < 0 {
			return errorf("missing or invalid length")
		}
		attr, _ := stringField(info, "attr")
		t.Files = []File{{Index: 0, Path: t.Name, Size: length, Offset: 0, Attr: attr}}
		offset = length
	} else {
		list, ok := filesVal.([]any)
		if !ok || len(list) == 0 {
			return errorf("invalid files list")
		}
		for i, fv := range list {
			fd, ok := fv.(map[string]any)
			if !ok {
				return errorf("file %d is not a dictionary", i)
			}
			length, ok := fd["length"].(int64)
			if !ok || length < 0 {
				return errorf("file %d: missing or invalid length", i)
			}
			pathVal, ok := fd["path.utf-8"].([]any)
			if !ok {
				pathVal, ok = fd["path"].([]any)
			}
			if !ok || len(pathVal) == 0 {
				return errorf("file %d: missing path", i)
			}
			parts := make([]string, 0, len(pathVal))
			for _, pv := range pathVal {
				s, ok := pv.(string)
				if !ok {
					return errorf("file %d: invalid path", i)
				}
				parts = append(parts, s)
			}
			attr, _ := stringField(fd, "attr")
			if strings.Contains(attr, "p") || strings.HasPrefix(parts[0], ".____padding_file") {
				offset += length
				continue
			}
			for _, p := range parts {
				if !validComponent(p) {
					return errorf("file %d: invalid path component %q", i, p)
				}
			}
			t.Files = append(t.Files, File{
				Index:  len(t.Files),
				Path:   t.Name + "/" + strings.Join(parts, "/"),
				Size:   length,
				Offset: offset,
				Attr:   attr,
			})
			offset += length
		}
		if len(t.Files) == 0 {
			return errorf("torrent has only padding files")
		}
	}
	t.finishLayout(offset)
	return nil
}

// v2File is a file of the v2 file tree.
type v2File struct {
	parts []string
	size  int64
	root  string // hex
}

func walkFileTree(node map[string]any, prefix []string, out *[]v2File, depth int) error {
	if depth > 64 {
		return errorf("v2 file tree too deep")
	}
	keys := make([]string, 0, len(node))
	for k := range node {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		if !validComponent(k) {
			return errorf("invalid v2 path component %q", k)
		}
		child, ok := node[k].(map[string]any)
		if !ok {
			return errorf("v2 file tree entry %q is not a dictionary", k)
		}
		parts := append(append([]string{}, prefix...), k)
		if leafVal, isFile := child[""]; isFile {
			if len(child) != 1 {
				return errorf("v2 file tree entry %q is both a file and a directory", k)
			}
			leaf, ok := leafVal.(map[string]any)
			if !ok {
				return errorf("v2 file %q: invalid properties", k)
			}
			length, ok := leaf["length"].(int64)
			if !ok || length < 0 {
				return errorf("v2 file %q: missing or invalid length", k)
			}
			f := v2File{parts: parts, size: length}
			if length > 0 {
				root, ok := leaf["pieces root"].(string)
				if !ok || len(root) != sha256.Size {
					return errorf("v2 file %q: missing or invalid pieces root", k)
				}
				f.root = hex.EncodeToString([]byte(root))
			}
			*out = append(*out, f)
			continue
		}
		if len(child) == 0 {
			return errorf("v2 directory %q is empty", k)
		}
		if err := walkFileTree(child, parts, out, depth+1); err != nil {
			return err
		}
	}
	return nil
}

// layoutV2 lays the pure v2 files out in the v1 piece space with implicit padding.
func (t *Torrent) layoutV2(files []v2File) {
	single := len(files) == 1 && len(files[0].parts) == 1
	var offset int64
	for i, f := range files {
		path := t.Name + "/" + strings.Join(f.parts, "/")
		if single {
			// A single-file v2 torrent: the file tree key is the file name (normally the
			// torrent name).
			path = f.parts[0]
		}
		t.Files = append(t.Files, File{Index: i, Path: path, Size: f.size, Offset: offset, PiecesRoot: f.root})
		offset += f.size
		if i < len(files)-1 && f.size%t.PieceLength != 0 {
			offset += t.PieceLength - f.size%t.PieceLength
		}
	}
	t.finishLayout(offset)
}

// matchV2 takes the pieces roots of a hybrid torrent from its v2 file tree.
func (t *Torrent) matchV2(files []v2File) error {
	if len(files) != len(t.Files) {
		return errorf("hybrid torrent: v1 has %d files, v2 has %d", len(t.Files), len(files))
	}
	byPath := make(map[string]v2File, len(files))
	for _, f := range files {
		byPath[strings.Join(f.parts, "/")] = f
	}
	singleV1 := len(t.Files) == 1 && t.Files[0].Path == t.Name
	for i := range t.Files {
		var f v2File
		var ok bool
		if singleV1 {
			f, ok = files[0], len(files[0].parts) == 1
		} else {
			f, ok = byPath[strings.TrimPrefix(t.Files[i].Path, t.Name+"/")]
		}
		if !ok {
			return errorf("hybrid torrent: file %q missing from the v2 file tree", t.Files[i].Path)
		}
		if f.size != t.Files[i].Size {
			return errorf("hybrid torrent: file %q has size %d in v1 and %d in v2", t.Files[i].Path, t.Files[i].Size, f.size)
		}
		t.Files[i].PiecesRoot = f.root
	}
	return nil
}

// finishLayout computes the piece counts and ranges once the offsets are known.
func (t *Torrent) finishLayout(spaceSize int64) {
	t.spaceSize = spaceSize
	t.NumPieces = int((spaceSize + t.PieceLength - 1) / t.PieceLength)
	t.TotalSize = 0
	for i := range t.Files {
		f := &t.Files[i]
		t.TotalSize += f.Size
		if f.Size > 0 {
			f.FirstPiece = int(f.Offset / t.PieceLength)
			f.LastPiece = int((f.Offset + f.Size - 1) / t.PieceLength)
			continue
		}
		p := int(f.Offset / t.PieceLength)
		if p > t.NumPieces-1 {
			p = t.NumPieces - 1
		}
		if p < 0 {
			p = 0
		}
		f.FirstPiece, f.LastPiece = p, p
	}
}

// parseLayers reads and checks the v2 "piece layers" (absent for a torrent made from a
// magnet before the layers are known: then PieceLayer reports nothing).
func (t *Torrent) parseLayers(top map[string]bencode.RawMessage) error {
	t.layers = map[string][]byte{}
	raw, ok := top["piece layers"]
	if !ok {
		return nil
	}
	v, err := bencode.Decode(raw)
	if err != nil {
		return errorf("invalid piece layers: %w", err)
	}
	dict, ok := v.(map[string]any)
	if !ok {
		return errorf("piece layers is not a dictionary")
	}
	expected := map[string]int64{}
	for _, f := range t.Files {
		if f.PiecesRoot != "" && f.Size > t.PieceLength {
			expected[f.PiecesRoot] = f.Size
		}
	}
	for k, lv := range dict {
		layer, ok := lv.(string)
		if !ok || len(k) != sha256.Size {
			return errorf("invalid piece layer entry")
		}
		root := hex.EncodeToString([]byte(k))
		size, known := expected[root]
		if !known {
			continue // layer of a file we do not have, or of a small file: ignored
		}
		n := (size + t.PieceLength - 1) / t.PieceLength
		if int64(len(layer)) != n*sha256.Size {
			return errorf("piece layer of %s has %d bytes, want %d", root, len(layer), n*sha256.Size)
		}
		hashes := make([][]byte, n)
		for i := range hashes {
			hashes[i] = []byte(layer[i*sha256.Size : (i+1)*sha256.Size])
		}
		if got := hex.EncodeToString(rootFromLayer(hashes, t.PieceLength)); got != root {
			return errorf("piece layer of %s does not match its pieces root", root)
		}
		t.layers[root] = []byte(layer)
	}
	return nil
}

func stringField(m map[string]any, key string) (string, bool) {
	s, ok := m[key].(string)
	return s, ok
}

// validComponent tells whether s is a safe path component.
func validComponent(s string) bool {
	return s != "" && s != "." && s != ".." && !strings.ContainsAny(s, "/\\\x00")
}
