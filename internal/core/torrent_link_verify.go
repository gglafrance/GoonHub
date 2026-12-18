package core

import (
	"context"
	"fmt"
	"io"
	"os"
	"sort"

	"goonhub/internal/data"
	"goonhub/pkg/torrentmeta"
)

// torrentVerifySamples is the number of pieces a sampled verification checks.
const torrentVerifySamples = 4

// TorrentVerifyResult is the outcome of checking a local file against a torrent file.
type TorrentVerifyResult struct {
	// Match: every checked piece (or the merkle root) is right
	Match bool
	// Level reached (data.TorrentLinkLevelSampled / Full), "" when nothing could be checked
	Level string
	// Method used: data.TorrentLinkPieces (v1 SHA-1 or v2 piece layer) or
	// data.TorrentLinkPiecesRoot (whole v2 merkle root)
	Method string
	// Checked is the number of pieces checked (1 for a merkle root)
	Checked int
	// Edges: the boundary pieces shared with the neighbouring files were checked too (v1 full
	// verification with the neighbours available; always true for a merkle root)
	Edges bool
	// Reason explains a mismatch or why nothing could be checked
	Reason string
}

// torrentNeighbourFunc returns the local path of another file of the torrent (by index), to
// check the pieces a file shares with its neighbours.
type torrentNeighbourFunc func(index int) (string, bool)

// VerifyTorrentFile checks a local file against file f of a torrent, reading only the file
// (and, for the boundary pieces of a full v1 check, its neighbours), never writing. full=false
// checks a few pieces lying entirely inside the file (sampled); full=true checks every such
// piece, or the whole v2 merkle root when the torrent has one for the file.
func VerifyTorrentFile(ctx context.Context, meta *torrentmeta.Torrent, f torrentmeta.File, localPath string, full bool, neighbour torrentNeighbourFunc) (TorrentVerifyResult, error) {
	res := TorrentVerifyResult{}
	file, err := os.Open(localPath)
	if err != nil {
		return res, fmt.Errorf("failed to open the library file: %w", err)
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil {
		return res, fmt.Errorf("failed to read the library file: %w", err)
	}
	if info.Size() != f.Size {
		res.Reason = "the sizes differ"
		return res, nil
	}
	if f.Size == 0 {
		res.Reason = "empty file"
		return res, nil
	}
	v1First, v1Last, v1OK := -1, -1, false
	if meta.HasV1() {
		v1First, v1Last, v1OK = meta.FullPiecesOf(f)
	}
	// whole merkle root: full checks of v2/hybrid files, and pure v2 files without a piece
	// layer (one piece or less)
	if f.PiecesRoot != "" && (full || (!v1OK && !meta.HasV1())) {
		if _, hasLayer := meta.PieceLayer(f); full || !hasLayer {
			return verifyPiecesRoot(ctx, file, f)
		}
	}
	if meta.HasV1() && v1OK {
		return verifyV1Pieces(ctx, meta, f, file, v1First, v1Last, full, localPath, neighbour)
	}
	if f.PiecesRoot != "" {
		layer, ok := meta.PieceLayer(f)
		if !ok {
			return verifyPiecesRoot(ctx, file, f)
		}
		return verifyV2Pieces(ctx, meta, f, file, layer)
	}
	if full && meta.HasV1() {
		// no piece lies entirely in the file: only its boundary pieces can tell
		return verifyV1Pieces(ctx, meta, f, file, 0, -1, true, localPath, neighbour)
	}
	res.Reason = "no piece lies entirely in this file"
	return res, nil
}

// samplePieces picks up to n pieces of [first, last]: the first, the last and evenly spaced
// ones between them.
func samplePieces(first, last, n int) []int {
	count := last - first + 1
	if count <= 0 {
		return nil
	}
	if count <= n {
		out := make([]int, 0, count)
		for p := first; p <= last; p++ {
			out = append(out, p)
		}
		return out
	}
	seen := map[int]bool{}
	var out []int
	for i := 0; i < n; i++ {
		p := first + int(int64(i)*int64(count-1)/int64(n-1))
		if !seen[p] {
			seen[p] = true
			out = append(out, p)
		}
	}
	sort.Ints(out)
	return out
}

func verifyV1Pieces(ctx context.Context, meta *torrentmeta.Torrent, f torrentmeta.File, file *os.File, first, last int, full bool, localPath string, neighbour torrentNeighbourFunc) (TorrentVerifyResult, error) {
	res := TorrentVerifyResult{Method: data.TorrentLinkPieces}
	var pieces []int
	if full {
		for p := first; p <= last; p++ {
			pieces = append(pieces, p)
		}
	} else {
		pieces = samplePieces(first, last, torrentVerifySamples)
	}
	buf := make([]byte, meta.PieceLength)
	for _, p := range pieces {
		if err := ctx.Err(); err != nil {
			return res, err
		}
		size := meta.PieceSize(p)
		off := int64(p)*meta.PieceLength - f.Offset
		if _, err := file.ReadAt(buf[:size], off); err != nil && err != io.EOF {
			return res, fmt.Errorf("failed to read the library file: %w", err)
		}
		res.Checked++
		if !meta.VerifyPieceV1(p, buf[:size]) {
			res.Reason = fmt.Sprintf("piece %d differs", p)
			return res, nil
		}
	}
	res.Match = res.Checked > 0
	if full {
		res.Level = data.TorrentLinkLevelFull
		edges, err := verifyV1Edges(ctx, meta, f, first, last, localPath, neighbour, buf)
		if err != nil {
			return res, err
		}
		switch edges {
		case edgesMismatch:
			res.Match, res.Reason = false, "a piece shared with a neighbouring file differs"
			return res, nil
		case edgesOK:
			res.Edges = true
			res.Match = true
		}
	} else if res.Checked > 0 {
		res.Level = data.TorrentLinkLevelSampled
	}
	if !res.Match {
		res.Level = ""
		res.Reason = "no piece could be checked"
	}
	return res, nil
}

type edgeOutcome int

const (
	edgesUnknown edgeOutcome = iota
	edgesOK
	edgesMismatch
)

// verifyV1Edges checks the pieces f shares with its neighbours (outside [first, last]),
// assembling them from the neighbours' local files and the padding (zeros). Unknown when a
// neighbour is not available.
func verifyV1Edges(ctx context.Context, meta *torrentmeta.Torrent, f torrentmeta.File, first, last int, localPath string, neighbour torrentNeighbourFunc, buf []byte) (edgeOutcome, error) {
	var edges []int
	for p := f.FirstPiece; p <= f.LastPiece; p++ {
		if last >= first && p >= first && p <= last {
			continue
		}
		edges = append(edges, p)
	}
	if len(edges) == 0 {
		return edgesOK, nil
	}
	for _, p := range edges {
		if err := ctx.Err(); err != nil {
			return edgesUnknown, err
		}
		ok, known, err := assembleV1Piece(meta, p, f.Index, localPath, neighbour, buf)
		if err != nil {
			return edgesUnknown, err
		}
		if !known {
			return edgesUnknown, nil
		}
		if !ok {
			return edgesMismatch, nil
		}
	}
	return edgesOK, nil
}

// assembleV1Piece reads piece p from the local files of the torrent (padding as zeros) and
// checks it. known is false when a file of the piece is not available locally.
func assembleV1Piece(meta *torrentmeta.Torrent, p, selfIndex int, selfPath string, neighbour torrentNeighbourFunc, buf []byte) (ok, known bool, err error) {
	start := int64(p) * meta.PieceLength
	size := meta.PieceSize(p)
	piece := buf[:size]
	clear(piece)
	for _, other := range meta.Files {
		if other.Size == 0 {
			continue
		}
		lo, hi := max(start, other.Offset), min(start+size, other.Offset+other.Size)
		if lo >= hi {
			continue
		}
		path := selfPath
		if other.Index != selfIndex {
			if neighbour == nil {
				return false, false, nil
			}
			var has bool
			if path, has = neighbour(other.Index); !has {
				return false, false, nil
			}
		}
		if err := readRange(path, other.Size, lo-other.Offset, piece[lo-start:hi-start]); err != nil {
			if os.IsNotExist(err) || err == errSizeDiffers {
				return false, false, nil
			}
			return false, false, err
		}
	}
	return meta.VerifyPieceV1(p, piece), true, nil
}

var errSizeDiffers = fmt.Errorf("size differs")

func readRange(path string, wantSize, off int64, dst []byte) error {
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		return err
	}
	if info.Size() != wantSize {
		return errSizeDiffers
	}
	if _, err := f.ReadAt(dst, off); err != nil && err != io.EOF {
		return err
	}
	return nil
}

func verifyV2Pieces(ctx context.Context, meta *torrentmeta.Torrent, f torrentmeta.File, file *os.File, layer [][]byte) (TorrentVerifyResult, error) {
	res := TorrentVerifyResult{Method: data.TorrentLinkPieces}
	buf := make([]byte, meta.PieceLength)
	for _, i := range samplePieces(0, len(layer)-1, torrentVerifySamples) {
		if err := ctx.Err(); err != nil {
			return res, err
		}
		off := int64(i) * meta.PieceLength
		n := min(meta.PieceLength, f.Size-off)
		if _, err := file.ReadAt(buf[:n], off); err != nil && err != io.EOF {
			return res, fmt.Errorf("failed to read the library file: %w", err)
		}
		res.Checked++
		if !torrentmeta.VerifyPieceV2(layer, meta.PieceLength, i, buf[:n]) {
			res.Reason = fmt.Sprintf("piece %d of the file differs", i)
			return res, nil
		}
	}
	res.Match, res.Level = res.Checked > 0, data.TorrentLinkLevelSampled
	return res, nil
}

// verifyPiecesRoot reads the whole file and compares its BEP 52 merkle root.
func verifyPiecesRoot(ctx context.Context, file *os.File, f torrentmeta.File) (TorrentVerifyResult, error) {
	res := TorrentVerifyResult{Method: data.TorrentLinkPiecesRoot, Checked: 1}
	if _, err := file.Seek(0, io.SeekStart); err != nil {
		return res, fmt.Errorf("failed to read the library file: %w", err)
	}
	root, err := torrentmeta.PiecesRoot(&ctxReader{ctx: ctx, r: file}, f.Size)
	if err != nil {
		if ctx.Err() != nil {
			return res, ctx.Err()
		}
		return res, fmt.Errorf("failed to read the library file: %w", err)
	}
	if root != f.PiecesRoot {
		res.Reason = "the merkle root differs"
		return res, nil
	}
	res.Match, res.Level, res.Edges = true, data.TorrentLinkLevelFull, true
	return res, nil
}

// ctxReader stops a long read when the context is cancelled.
type ctxReader struct {
	ctx context.Context
	r   io.Reader
}

func (c *ctxReader) Read(p []byte) (int, error) {
	if err := c.ctx.Err(); err != nil {
		return 0, err
	}
	return c.r.Read(p)
}
