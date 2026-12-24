package matching

import (
	"math/bits"
	"slices"
)

// VisualHit represents a hit from the visual fingerprint index
type VisualHit struct {
	SceneID     uint
	FrameOffset uint32
	FullHash    uint64
}

// VisualQuery holds the frames to look up in one bit-partition: for each chunk value, the
// distinct full hashes of the query frames that have it.
type VisualQuery map[uint16][]uint64

// VisualLookupFn is a function that looks up visual chunk candidates from the index. A
// candidate farther than the maximum Hamming distance from every query hash of its chunk value
// may be left out: it is ignored anyway, and most of the frames of a chunk value are.
type VisualLookupFn func(query VisualQuery, chunkIdx uint8) ([]VisualHit, error)

// FindVisualMatches finds duplicate visual matches using bit-partition + diagonal alignment.
// querySceneID is excluded from results.
// minSpan requires a minimum aligned duration before accepting a match (0 = disabled).
func FindVisualMatches(
	querySceneID uint,
	queryHashes []uint64,
	lookupFn VisualLookupFn,
	hammingMax int,
	minFrames int,
	densityThreshold float64,
	deltaTolerance int,
	minSpan int,
) ([]MatchResult, error) {
	if len(queryHashes) == 0 || lookupFn == nil {
		return nil, nil
	}

	// For each chunk index (0-3), collect unique chunk values and their query frame offsets
	type queryInfo struct {
		frameOffset int
		fullHash    uint64
	}

	// Hits verified by their Hamming distance
	aligned := newAlignments(deltaTolerance)

	// Ignore frames whose exact hash repeats within the query (black screens, still images):
	// like silence for audio, they would align with any other video containing such frames.
	frameCounts := make(map[uint64]int, len(queryHashes))
	for _, hash := range queryHashes {
		frameCounts[hash]++
	}

	// Process each of the 4 bit-partitions
	for chunkIdx := uint8(0); chunkIdx < 4; chunkIdx++ {
		// Collect unique chunks for this partition
		chunkMap := make(map[uint16][]queryInfo)
		for frameIdx, hash := range queryHashes {
			if frameCounts[hash] > MaxQueryHashRepeats {
				continue
			}
			chunkValue := uint16((hash >> (chunkIdx * 16)) & 0xFFFF)
			chunkMap[chunkValue] = append(chunkMap[chunkValue], queryInfo{
				frameOffset: frameIdx,
				fullHash:    hash,
			})
		}

		// Batch lookup
		query := make(VisualQuery, len(chunkMap))
		for c, infos := range chunkMap {
			for _, qi := range infos {
				if !slices.Contains(query[c], qi.fullHash) {
					query[c] = append(query[c], qi.fullHash)
				}
			}
		}

		candidates, err := lookupFn(query, chunkIdx)
		if err != nil {
			return nil, err
		}

		// For each candidate, verify Hamming distance
		for _, candidate := range candidates {
			if candidate.SceneID == querySceneID {
				continue
			}

			candidateChunk := uint16((candidate.FullHash >> (chunkIdx * 16)) & 0xFFFF)
			queryInfos, ok := chunkMap[candidateChunk]
			if !ok {
				continue
			}

			for _, qi := range queryInfos {
				if bits.OnesCount64(qi.fullHash^candidate.FullHash) <= hammingMax {
					aligned.add(candidate.SceneID, qi.frameOffset, int(candidate.FrameOffset))
				}
			}
		}
	}

	return aligned.matches("visual", minFrames, densityThreshold, minSpan), nil
}
