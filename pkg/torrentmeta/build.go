package torrentmeta

import (
	"bytes"
	"crypto/sha1"
	"encoding/hex"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"goonhub/pkg/bencode"
)

// DefaultPieceLength is the piece length of Build when none is given.
const DefaultPieceLength = 16 * 1024

// BuildFile is one file of a torrent to build.
type BuildFile struct {
	// Path is "/"-separated, relative to the torrent root (multi-file torrents).
	Path string
	// Data is the content; when nil, SourcePath is read.
	Data       []byte
	SourcePath string
}

// BuildOptions describe a torrent to build.
type BuildOptions struct {
	Name  string
	Files []BuildFile
	// SingleFile builds a single-file torrent from exactly one file, named Name (or the base
	// name of the file's Path).
	SingleFile bool
	// Version defaults to V1.
	Version Version
	// PieceLength is a power of two of at least 16 KiB (0 = DefaultPieceLength).
	PieceLength  int64
	Private      bool
	Trackers     [][]string
	WebSeeds     []string
	Comment      string
	CreatedBy    string
	Source       string
	CreationDate time.Time
}

type buildEntry struct {
	parts []string
	data  []byte
}

// Build creates a .torrent file. v1 keeps the order of opts.Files; v2 and hybrid torrents
// sort the files by path (the v2 file tree order) and a hybrid torrent gets BEP 47 padding
// files (".pad/<size>", attr "p") so that every file starts on a piece boundary. Meant for
// tests: the data is held in memory. A v2 file tree cannot tell a single-file torrent from a
// multi-file torrent holding one file at its root: such a pure v2 torrent parses as a
// single-file one (Path = the file name), as libtorrent reads it.
func Build(opts BuildOptions) ([]byte, error) {
	version := opts.Version
	if version == 0 {
		version = V1
	}
	if version != V1 && version != V2 && version != Hybrid {
		return nil, fmt.Errorf("torrentmeta: unknown version %d", version)
	}
	pl := opts.PieceLength
	if pl == 0 {
		pl = DefaultPieceLength
	}
	if pl < BlockSize || pl&(pl-1) != 0 {
		return nil, fmt.Errorf("torrentmeta: piece length must be a power of two of at least 16 KiB")
	}
	if len(opts.Files) == 0 {
		return nil, fmt.Errorf("torrentmeta: no file")
	}

	entries := make([]buildEntry, 0, len(opts.Files))
	seen := map[string]bool{}
	for _, f := range opts.Files {
		parts := strings.Split(strings.Trim(f.Path, "/"), "/")
		for _, p := range parts {
			if !validComponent(p) {
				return nil, fmt.Errorf("torrentmeta: invalid path %q", f.Path)
			}
		}
		key := strings.Join(parts, "/")
		if seen[key] {
			return nil, fmt.Errorf("torrentmeta: duplicate path %q", f.Path)
		}
		seen[key] = true
		data := f.Data
		if data == nil && f.SourcePath != "" {
			var err error
			if data, err = os.ReadFile(f.SourcePath); err != nil {
				return nil, fmt.Errorf("torrentmeta: read %s: %w", f.SourcePath, err)
			}
		}
		if data == nil {
			data = []byte{}
		}
		entries = append(entries, buildEntry{parts: parts, data: data})
	}

	name := opts.Name
	if opts.SingleFile {
		if len(entries) != 1 {
			return nil, fmt.Errorf("torrentmeta: a single-file torrent needs exactly one file")
		}
		if name == "" {
			name = entries[0].parts[len(entries[0].parts)-1]
		}
		entries[0].parts = []string{name}
	}
	if !validComponent(name) || !utf8.ValidString(name) {
		return nil, fmt.Errorf("torrentmeta: invalid name %q", name)
	}
	if version != V1 {
		sort.Slice(entries, func(i, j int) bool { return lessParts(entries[i].parts, entries[j].parts) })
		for i := 1; i < len(entries); i++ {
			if isPrefix(entries[i-1].parts, entries[i].parts) {
				return nil, fmt.Errorf("torrentmeta: %q is both a file and a directory", strings.Join(entries[i-1].parts, "/"))
			}
		}
	}

	info := map[string]any{"name": name, "piece length": pl}
	if opts.Private {
		info["private"] = 1
	}
	if opts.Source != "" {
		info["source"] = opts.Source
	}

	layers := map[string]any{}
	if version != V1 {
		tree := map[string]any{}
		for _, e := range entries {
			leaf := map[string]any{"length": int64(len(e.data))}
			root, layer, err := V2PieceLayer(bytes.NewReader(e.data), int64(len(e.data)), pl)
			if err != nil {
				return nil, err
			}
			if root != "" {
				rawRoot, _ := hex.DecodeString(root)
				leaf["pieces root"] = string(rawRoot)
				if layer != nil {
					layers[string(rawRoot)] = string(bytes.Join(layer, nil))
				}
			}
			node := tree
			for _, p := range e.parts[:len(e.parts)-1] {
				child, ok := node[p].(map[string]any)
				if !ok {
					child = map[string]any{}
					node[p] = child
				}
				node = child
			}
			node[e.parts[len(e.parts)-1]] = map[string]any{"": leaf}
		}
		info["meta version"] = 2
		info["file tree"] = tree
	}

	if version != V2 {
		var stream bytes.Buffer
		if opts.SingleFile {
			info["length"] = int64(len(entries[0].data))
			stream.Write(entries[0].data)
		} else {
			var files []any
			for i, e := range entries {
				files = append(files, map[string]any{"length": int64(len(e.data)), "path": e.parts})
				stream.Write(e.data)
				if version == Hybrid && i < len(entries)-1 {
					if rem := int64(len(e.data)) % pl; rem != 0 {
						pad := pl - rem
						files = append(files, map[string]any{
							"attr":   "p",
							"length": pad,
							"path":   []string{".pad", strconv.FormatInt(pad, 10)},
						})
						stream.Write(make([]byte, pad))
					}
				}
			}
			info["files"] = files
		}
		data := stream.Bytes()
		var pieces bytes.Buffer
		for off := 0; off < len(data); off += int(pl) {
			end := off + int(pl)
			if end > len(data) {
				end = len(data)
			}
			sum := sha1.Sum(data[off:end])
			pieces.Write(sum[:])
		}
		info["pieces"] = pieces.String()
	}

	infoBytes, err := bencode.Encode(info)
	if err != nil {
		return nil, err
	}
	top := map[string]any{"info": bencode.RawMessage(infoBytes)}
	if len(layers) > 0 {
		top["piece layers"] = layers
	}
	if len(opts.Trackers) > 0 && len(opts.Trackers[0]) > 0 {
		top["announce"] = opts.Trackers[0][0]
		top["announce-list"] = opts.Trackers
	}
	if len(opts.WebSeeds) > 0 {
		top["url-list"] = opts.WebSeeds
	}
	if opts.Comment != "" {
		top["comment"] = opts.Comment
	}
	if opts.CreatedBy != "" {
		top["created by"] = opts.CreatedBy
	}
	if !opts.CreationDate.IsZero() {
		top["creation date"] = opts.CreationDate.Unix()
	}
	return bencode.Encode(top)
}

// BuildFromPath builds a torrent from disk: a file gives a single-file torrent named after it,
// a directory a multi-file torrent named after it (or opts.Name) with every regular file under
// it, sorted by path. opts.Files and opts.SingleFile are ignored.
func BuildFromPath(path string, opts BuildOptions) ([]byte, error) {
	st, err := os.Stat(path)
	if err != nil {
		return nil, fmt.Errorf("torrentmeta: %w", err)
	}
	if !st.IsDir() {
		opts.SingleFile = true
		opts.Files = []BuildFile{{Path: filepath.Base(path), SourcePath: path}}
		if opts.Name == "" {
			opts.Name = filepath.Base(path)
		}
		return Build(opts)
	}
	opts.SingleFile = false
	opts.Files = nil
	if opts.Name == "" {
		opts.Name = filepath.Base(filepath.Clean(path))
	}
	err = filepath.WalkDir(path, func(p string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if !d.Type().IsRegular() {
			return nil
		}
		rel, err := filepath.Rel(path, p)
		if err != nil {
			return err
		}
		opts.Files = append(opts.Files, BuildFile{Path: filepath.ToSlash(rel), SourcePath: p})
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("torrentmeta: walk %s: %w", path, err)
	}
	if len(opts.Files) == 0 {
		return nil, fmt.Errorf("torrentmeta: no file under %s", path)
	}
	sort.Slice(opts.Files, func(i, j int) bool {
		return lessParts(strings.Split(opts.Files[i].Path, "/"), strings.Split(opts.Files[j].Path, "/"))
	})
	return Build(opts)
}

// lessParts orders paths component by component (bytewise), as the v2 file tree.
func lessParts(a, b []string) bool {
	for i := 0; i < len(a) && i < len(b); i++ {
		if a[i] != b[i] {
			return a[i] < b[i]
		}
	}
	return len(a) < len(b)
}

func isPrefix(prefix, parts []string) bool {
	if len(prefix) >= len(parts) {
		return false
	}
	for i := range prefix {
		if prefix[i] != parts[i] {
			return false
		}
	}
	return true
}
