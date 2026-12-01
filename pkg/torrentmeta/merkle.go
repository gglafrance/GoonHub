package torrentmeta

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
)

// blockLeaves reads size bytes from r and returns the SHA-256 of each 16 KiB block (the last
// block may be shorter).
func blockLeaves(r io.Reader, size int64) ([][]byte, error) {
	if size < 0 {
		return nil, fmt.Errorf("torrentmeta: negative size")
	}
	n := (size + BlockSize - 1) / BlockSize
	leaves := make([][]byte, 0, n)
	buf := make([]byte, BlockSize)
	remaining := size
	for remaining > 0 {
		chunk := int64(BlockSize)
		if remaining < chunk {
			chunk = remaining
		}
		if _, err := io.ReadFull(r, buf[:chunk]); err != nil {
			return nil, fmt.Errorf("torrentmeta: read: %w", err)
		}
		sum := sha256.Sum256(buf[:chunk])
		leaves = append(leaves, sum[:])
		remaining -= chunk
	}
	return leaves, nil
}

// merkleRoot hashes a layer up to its root, padding it with pad to a power of two length of
// at least minLeaves. pad is the hash of an empty subtree at that layer.
func merkleRoot(layer [][]byte, pad []byte, minLeaves int) []byte {
	n := 1
	for n < len(layer) || n < minLeaves {
		n <<= 1
	}
	cur := make([][]byte, n)
	copy(cur, layer)
	for i := len(layer); i < n; i++ {
		cur[i] = pad
	}
	for len(cur) > 1 {
		next := make([][]byte, len(cur)/2)
		for i := range next {
			h := sha256.New()
			h.Write(cur[2*i])
			h.Write(cur[2*i+1])
			next[i] = h.Sum(nil)
		}
		cur = next
	}
	return cur[0]
}

// zeroLeaf is the hash of a padding leaf (BEP 52: all zero).
var zeroLeaf = make([]byte, sha256.Size)

// padPieceHash is the root of a piece-sized subtree of padding leaves.
func padPieceHash(pieceLength int64) []byte {
	h := zeroLeaf
	for n := pieceLength / BlockSize; n > 1; n >>= 1 {
		s := sha256.New()
		s.Write(h)
		s.Write(h)
		h = s.Sum(nil)
	}
	return h
}

// rootFromLayer computes a pieces root from a piece layer.
func rootFromLayer(layer [][]byte, pieceLength int64) []byte {
	return merkleRoot(layer, padPieceHash(pieceLength), 1)
}

// PiecesRoot computes the BEP 52 pieces root of size bytes read from r: the merkle root over
// the SHA-256 of 16 KiB blocks, leaves padded with zero hashes to a power of two. Returns ""
// for an empty file (which has no pieces root).
func PiecesRoot(r io.Reader, size int64) (string, error) {
	if size == 0 {
		return "", nil
	}
	leaves, err := blockLeaves(r, size)
	if err != nil {
		return "", err
	}
	return hex.EncodeToString(merkleRoot(leaves, zeroLeaf, 1)), nil
}

// V2PieceLayer computes the pieces root (hex) and the piece layer (one SHA-256 per piece) of
// size bytes read from r. The layer is nil when the file fits in one piece. pieceLength must
// be a power of two of at least 16 KiB.
func V2PieceLayer(r io.Reader, size, pieceLength int64) (string, [][]byte, error) {
	if pieceLength < BlockSize || pieceLength&(pieceLength-1) != 0 {
		return "", nil, fmt.Errorf("torrentmeta: invalid v2 piece length %d", pieceLength)
	}
	if size == 0 {
		return "", nil, nil
	}
	leaves, err := blockLeaves(r, size)
	if err != nil {
		return "", nil, err
	}
	root := hex.EncodeToString(merkleRoot(leaves, zeroLeaf, 1))
	if size <= pieceLength {
		return root, nil, nil
	}
	perPiece := int(pieceLength / BlockSize)
	var layer [][]byte
	for i := 0; i < len(leaves); i += perPiece {
		end := i + perPiece
		if end > len(leaves) {
			end = len(leaves)
		}
		layer = append(layer, merkleRoot(leaves[i:end], zeroLeaf, perPiece))
	}
	return root, layer, nil
}

// VerifyPieceV2 tells whether data is piece i of a file, given the file's piece layer
// (Torrent.PieceLayer). The last piece of a file may be shorter.
func VerifyPieceV2(layer [][]byte, pieceLength int64, i int, data []byte) bool {
	if i < 0 || i >= len(layer) || int64(len(data)) > pieceLength || len(data) == 0 {
		return false
	}
	if i < len(layer)-1 && int64(len(data)) != pieceLength {
		return false
	}
	leaves, err := blockLeaves(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return false
	}
	got := merkleRoot(leaves, zeroLeaf, int(pieceLength/BlockSize))
	return string(got) == string(layer[i])
}
