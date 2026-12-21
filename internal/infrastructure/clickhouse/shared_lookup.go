package clickhouse

import (
	"context"
	"fmt"
	"time"

	"goonhub/internal/core/matching"

	ch "github.com/ClickHouse/clickhouse-go/v2"
	"github.com/ClickHouse/clickhouse-go/v2/ext"
	"go.uber.org/zap"
)

// Lookups of the fingerprint analyses (docs/TRACKLISTS.md). The hashes of many scenes go in one
// query, as an external table: a query reads most of the index anyway, so its cost barely
// depends on how many hashes it looks up.

// LookupLimits bounds a lookup.
type LookupLimits = matching.LookupLimits

const (
	sharedLookupTimeout = 5 * time.Minute
	// Rows kept per hash and other scene on average (a sound repeated within a scene)
	hitsPerScene = 8
	// The visual index is read by 16-bit chunks. A chunk value present in many more frames than
	// the average identifies nothing (dark or flat pictures) and costs the most to read; a frame
	// is still found by its three other chunks.
	commonChunkFactor = 5
	commonChunkFloor  = 500
	commonChunkTTL    = 6 * time.Hour
)

func (c *Client) sharedContext(ctx context.Context, threads int, tables ...*ext.Table) context.Context {
	return ch.Context(ctx,
		ch.WithExternalTable(tables...),
		ch.WithSettings(ch.Settings{
			"max_threads":                    max(1, threads),
			"max_execution_time":             int(sharedLookupTimeout / time.Second),
			"optimize_aggregation_in_order":  1,
			"max_bytes_before_external_sort": 256 << 20,
		}))
}

// LookupSharedAudio returns the positions of the hashes that several scenes have, at most
// limits.MaxScenes of them.
func (c *Client) LookupSharedAudio(ctx context.Context, hashes []int32, limits LookupLimits) (map[int32][]matching.AudioHit, error) {
	out := make(map[int32][]matching.AudioHit)
	if len(hashes) == 0 {
		return out, nil
	}
	table, err := ext.NewTable("query_hashes", ext.Column("h", "Int32"))
	if err != nil {
		return nil, fmt.Errorf("failed to prepare the audio lookup: %w", err)
	}
	for _, h := range hashes {
		if err := table.Append(h); err != nil {
			return nil, fmt.Errorf("failed to prepare the audio lookup: %w", err)
		}
	}
	// uniqUpTo is exact up to its parameter (100 at most)
	n := min(max(limits.MaxScenes, 2), 100)
	rows, err := c.conn.Query(c.sharedContext(ctx, limits.Threads, table), fmt.Sprintf(`
		SELECT sub_hash, groupArray(%d)(scene_id) AS scenes, groupArray(%d)(offset) AS offsets
		FROM audio_fingerprint_index WHERE sub_hash IN (SELECT h FROM query_hashes)
		GROUP BY sub_hash HAVING uniqUpTo(%d)(scene_id) BETWEEN 2 AND %d`, n*hitsPerScene, n*hitsPerScene, n, n))
	if err != nil {
		return nil, fmt.Errorf("failed to look up the audio hashes: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var hash int32
		var scenes []uint64
		var offsets []uint32
		if err := rows.Scan(&hash, &scenes, &offsets); err != nil {
			return nil, fmt.Errorf("failed to read an audio hash: %w", err)
		}
		hits := make([]matching.AudioHit, len(scenes))
		for i := range scenes {
			hits[i] = matching.AudioHit{SceneID: uint(scenes[i]), Offset: offsets[i]}
		}
		out[hash] = hits
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("failed to read the audio hashes: %w", err)
	}
	return out, nil
}

// LookupNearFrames returns, for each frame hash, the frames of the index within
// limits.MaxDistance bits.
func (c *Client) LookupNearFrames(ctx context.Context, hashes []uint64, limits LookupLimits) (map[uint64][]matching.VisualHit, error) {
	out := make(map[uint64][]matching.VisualHit)
	if len(hashes) == 0 {
		return out, nil
	}
	common, err := c.commonChunks(ctx, limits.Threads)
	if err != nil {
		return nil, err
	}
	table, err := ext.NewTable("query_frames", ext.Column("ci", "UInt8"), ext.Column("cv", "UInt16"), ext.Column("qh", "UInt64"))
	if err != nil {
		return nil, fmt.Errorf("failed to prepare the visual lookup: %w", err)
	}
	size := 0
	for _, h := range hashes {
		for i := uint8(0); i < 4; i++ {
			chunk := uint16(h >> (i * 16))
			if _, skip := common[chunkKey(i, chunk)]; skip {
				continue
			}
			if err := table.Append(i, chunk, h); err != nil {
				return nil, fmt.Errorf("failed to prepare the visual lookup: %w", err)
			}
			size++
		}
	}
	if size == 0 {
		return out, nil
	}
	rows, err := c.conn.Query(c.sharedContext(ctx, limits.Threads, table), `
		SELECT DISTINCT q.qh, v.scene_id, v.frame_offset, v.full_hash
		FROM (SELECT chunk_index, chunk_value, scene_id, frame_offset, full_hash FROM visual_fingerprint_index
			WHERE (chunk_index, chunk_value) IN (SELECT ci, cv FROM query_frames)) AS v
		INNER JOIN query_frames AS q ON v.chunk_index = q.ci AND v.chunk_value = q.cv
		WHERE bitCount(bitXor(v.full_hash, q.qh)) <= ?`, max(0, limits.MaxDistance))
	if err != nil {
		return nil, fmt.Errorf("failed to look up the frames: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var query, scene, full uint64
		var offset uint32
		if err := rows.Scan(&query, &scene, &offset, &full); err != nil {
			return nil, fmt.Errorf("failed to read a frame: %w", err)
		}
		out[query] = append(out[query], matching.VisualHit{SceneID: uint(scene), FrameOffset: offset, FullHash: full})
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("failed to read the frames: %w", err)
	}
	return out, nil
}

func chunkKey(index uint8, value uint16) uint32 { return uint32(index)<<16 | uint32(value) }

// commonChunks returns the chunk values that identify nothing, computed every few hours.
func (c *Client) commonChunks(ctx context.Context, threads int) (map[uint32]struct{}, error) {
	c.commonMu.Lock()
	defer c.commonMu.Unlock()
	if c.common != nil && time.Since(c.commonAt) < commonChunkTTL {
		return c.common, nil
	}
	rows, err := c.conn.Query(c.sharedContext(ctx, threads), fmt.Sprintf(`
		SELECT chunk_index, chunk_value FROM visual_fingerprint_index GROUP BY chunk_index, chunk_value
		HAVING count() > greatest(%d, %d * (SELECT count() FROM visual_fingerprint_index) / 262144)`, commonChunkFloor, commonChunkFactor))
	if err != nil {
		return nil, fmt.Errorf("failed to list the common frame chunks: %w", err)
	}
	defer rows.Close()
	common := make(map[uint32]struct{})
	for rows.Next() {
		var index uint8
		var value uint16
		if err := rows.Scan(&index, &value); err != nil {
			return nil, fmt.Errorf("failed to read a common frame chunk: %w", err)
		}
		common[chunkKey(index, value)] = struct{}{}
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("failed to read the common frame chunks: %w", err)
	}
	c.common, c.commonAt = common, time.Now()
	c.logger.Debug("Listed the frame chunks too common to be looked up", zap.Int("chunks", len(common)))
	return common, nil
}
