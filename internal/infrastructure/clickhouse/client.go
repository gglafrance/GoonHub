package clickhouse

import (
	"context"
	"fmt"
	"goonhub/internal/config"
	"goonhub/internal/core/matching"
	"slices"
	"sync"
	"time"

	"go.uber.org/zap"

	ch "github.com/ClickHouse/clickhouse-go/v2"
	"github.com/ClickHouse/clickhouse-go/v2/ext"
	"github.com/ClickHouse/clickhouse-go/v2/lib/driver"
)

// Client wraps ClickHouse connection for fingerprint index operations
type Client struct {
	conn   driver.Conn
	logger *zap.Logger

	// Visual chunk values too common to be looked up (shared_lookup.go)
	commonMu sync.Mutex
	common   map[uint32]struct{}
	commonAt time.Time
}

// NewClient creates a new ClickHouse client. Returns nil if host is empty (feature disabled).
func NewClient(cfg config.ClickHouseConfig, logger *zap.Logger) (*Client, error) {
	if cfg.Host == "" {
		return nil, nil
	}

	conn, err := ch.Open(&ch.Options{
		Addr: []string{fmt.Sprintf("%s:%d", cfg.Host, cfg.Port)},
		Auth: ch.Auth{
			Database: cfg.Database,
			Username: cfg.User,
			Password: cfg.Password,
		},
		Settings: ch.Settings{
			"max_execution_time": 60,
		},
		DialTimeout: 5 * time.Second,
		Compression: &ch.Compression{
			Method: ch.CompressionLZ4,
		},
	})
	if err != nil {
		return nil, fmt.Errorf("failed to open clickhouse connection: %w", err)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	if err := conn.Ping(ctx); err != nil {
		return nil, fmt.Errorf("failed to ping clickhouse: %w", err)
	}

	logger.Info("Connected to ClickHouse",
		zap.String("host", cfg.Host),
		zap.Int("port", cfg.Port),
		zap.String("database", cfg.Database),
	)

	return &Client{conn: conn, logger: logger}, nil
}

// InsertAudioFingerprints batch-inserts audio sub-fingerprint hashes
func (c *Client) InsertAudioFingerprints(ctx context.Context, sceneID uint, hashes []int32) error {
	if len(hashes) == 0 {
		return nil
	}

	batch, err := c.conn.PrepareBatch(ctx, "INSERT INTO audio_fingerprint_index (sub_hash, scene_id, offset)")
	if err != nil {
		return fmt.Errorf("failed to prepare audio batch: %w", err)
	}

	for i, hash := range hashes {
		if err := batch.Append(hash, uint64(sceneID), uint32(i)); err != nil {
			return fmt.Errorf("failed to append audio hash: %w", err)
		}
	}

	return batch.Send()
}

// InsertVisualFingerprints batch-inserts visual dHash fingerprints split into 4x16-bit chunks
func (c *Client) InsertVisualFingerprints(ctx context.Context, sceneID uint, hashes []uint64) error {
	if len(hashes) == 0 {
		return nil
	}

	batch, err := c.conn.PrepareBatch(ctx, "INSERT INTO visual_fingerprint_index (chunk_value, chunk_index, scene_id, frame_offset, full_hash)")
	if err != nil {
		return fmt.Errorf("failed to prepare visual batch: %w", err)
	}

	for frameIdx, hash := range hashes {
		for chunkIdx := uint8(0); chunkIdx < 4; chunkIdx++ {
			chunkValue := uint16((hash >> (chunkIdx * 16)) & 0xFFFF)
			if err := batch.Append(chunkValue, chunkIdx, uint64(sceneID), uint32(frameIdx), hash); err != nil {
				return fmt.Errorf("failed to append visual chunk: %w", err)
			}
		}
	}

	return batch.Send()
}

const (
	// Hashes per query of the duplicate lookups
	lookupBatch = 50000
	// Positions returned per hash; a hash with more of them is read again without limit. Bounds
	// the memory the server spends on hashes it ends up excluding.
	maxGroupedHits = 65536
	// uniqUpTo is exact up to its parameter, 100 at most
	maxUniqUpTo = 100
)

// LookupAudioHashes looks up sub-fingerprint hashes and returns scene matches.
func (c *Client) LookupAudioHashes(ctx context.Context, hashes []int32) (map[int32][]matching.AudioHit, error) {
	result := make(map[int32][]matching.AudioHit)
	for batch := range slices.Chunk(hashes, lookupBatch) {
		if err := c.readAudioHits(ctx, batch, result); err != nil {
			return nil, err
		}
	}
	return result, nil
}

func (c *Client) readAudioHits(ctx context.Context, hashes []int32, result map[int32][]matching.AudioHit) error {
	table, err := audioHashTable(hashes)
	if err != nil {
		return err
	}
	rows, err := c.conn.Query(ch.Context(ctx, ch.WithExternalTable(table)), `
		SELECT sub_hash, scene_id, offset FROM audio_fingerprint_index
		WHERE sub_hash IN (SELECT h FROM query_hashes)`)
	if err != nil {
		return fmt.Errorf("failed to lookup audio hashes: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var subHash int32
		var sceneID uint64
		var offset uint32
		if err := rows.Scan(&subHash, &sceneID, &offset); err != nil {
			return fmt.Errorf("failed to scan audio hit: %w", err)
		}
		result[subHash] = append(result[subHash], matching.AudioHit{SceneID: uint(sceneID), Offset: offset})
	}
	if err := rows.Err(); err != nil {
		return fmt.Errorf("failed to read audio hits: %w", err)
	}
	return nil
}

// LookupAudioHashesFiltered looks up sub-fingerprint hashes, leaving out the popular ones: the
// hashes found in more than maxSceneFreq distinct scenes. When maxSceneFreq <= 0, delegates
// directly to LookupAudioHashes (no filtering). The index is read once: the server groups the
// positions of each hash and drops the popular ones.
func (c *Client) LookupAudioHashesFiltered(ctx context.Context, hashes []int32, maxSceneFreq int) (map[int32][]matching.AudioHit, error) {
	if maxSceneFreq <= 0 {
		return c.LookupAudioHashes(ctx, hashes)
	}
	distinctScenes := "uniqExact(scene_id)"
	if maxSceneFreq <= maxUniqUpTo {
		distinctScenes = fmt.Sprintf("uniqUpTo(%d)(scene_id)", maxSceneFreq)
	}
	query := fmt.Sprintf(`
		SELECT sub_hash, groupArray(%[1]d)(scene_id), groupArray(%[1]d)(offset), count()
		FROM audio_fingerprint_index WHERE sub_hash IN (SELECT h FROM query_hashes)
		GROUP BY sub_hash HAVING %[2]s <= %[3]d`, maxGroupedHits, distinctScenes, maxSceneFreq)

	result := make(map[int32][]matching.AudioHit)
	var truncated []int32
	for batch := range slices.Chunk(hashes, lookupBatch) {
		table, err := audioHashTable(batch)
		if err != nil {
			return nil, err
		}
		rows, err := c.conn.Query(ch.Context(ctx, ch.WithExternalTable(table)), query)
		if err != nil {
			return nil, fmt.Errorf("failed to lookup filtered audio hashes: %w", err)
		}
		var scenes []uint64
		var offsets []uint32
		for rows.Next() {
			var subHash int32
			var count uint64
			if err := rows.Scan(&subHash, &scenes, &offsets, &count); err != nil {
				rows.Close()
				return nil, fmt.Errorf("failed to scan filtered audio hits: %w", err)
			}
			if count > uint64(len(scenes)) {
				truncated = append(truncated, subHash)
				continue
			}
			hits := make([]matching.AudioHit, len(scenes))
			for i := range scenes {
				hits[i] = matching.AudioHit{SceneID: uint(scenes[i]), Offset: offsets[i]}
			}
			result[subHash] = hits
		}
		err = rows.Err()
		rows.Close()
		if err != nil {
			return nil, fmt.Errorf("failed to read filtered audio hits: %w", err)
		}
	}
	if len(truncated) > 0 {
		if err := c.readAudioHits(ctx, truncated, result); err != nil {
			return nil, err
		}
	}
	return result, nil
}

func audioHashTable(hashes []int32) (*ext.Table, error) {
	table, err := ext.NewTable("query_hashes", ext.Column("h", "Int32"))
	if err != nil {
		return nil, fmt.Errorf("failed to prepare the audio lookup: %w", err)
	}
	for _, h := range hashes {
		if err := table.Append(h); err != nil {
			return nil, fmt.Errorf("failed to prepare the audio lookup: %w", err)
		}
	}
	return table, nil
}

// LookupVisualChunks looks up bit-partition chunks for approximate dHash matching: the frames
// that share a chunk value with a query frame and are within maxDistance bits of it. The
// distance is checked by the server: a chunk value has up to millions of frames, almost all of
// them farther than that.
func (c *Client) LookupVisualChunks(ctx context.Context, query matching.VisualQuery, chunkIndex uint8, maxDistance int) ([]matching.VisualHit, error) {
	if len(query) == 0 {
		return nil, nil
	}
	table, err := ext.NewTable("query_chunks", ext.Column("cv", "UInt16"), ext.Column("hashes", "Array(UInt64)"))
	if err != nil {
		return nil, fmt.Errorf("failed to prepare the visual lookup: %w", err)
	}
	for chunk, hashes := range query {
		if err := table.Append(chunk, hashes); err != nil {
			return nil, fmt.Errorf("failed to prepare the visual lookup: %w", err)
		}
	}

	// One row per chunk value in query_chunks: the join never repeats a frame
	rows, err := c.conn.Query(ch.Context(ctx, ch.WithExternalTable(table)), `
		SELECT v.scene_id, v.frame_offset, v.full_hash
		FROM visual_fingerprint_index AS v INNER JOIN query_chunks AS q ON q.cv = v.chunk_value
		WHERE v.chunk_index = ? AND v.chunk_value IN (SELECT cv FROM query_chunks)
		AND arrayExists(h -> bitCount(bitXor(h, v.full_hash)) <= ?, q.hashes)`,
		chunkIndex, max(0, maxDistance),
	)
	if err != nil {
		return nil, fmt.Errorf("failed to lookup visual chunks: %w", err)
	}
	defer rows.Close()

	var hits []matching.VisualHit
	for rows.Next() {
		var sceneID uint64
		var frameOffset uint32
		var fullHash uint64
		if err := rows.Scan(&sceneID, &frameOffset, &fullHash); err != nil {
			return nil, fmt.Errorf("failed to scan visual hit: %w", err)
		}
		hits = append(hits, matching.VisualHit{SceneID: uint(sceneID), FrameOffset: frameOffset, FullHash: fullHash})
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("failed to read visual hits: %w", err)
	}

	return hits, nil
}

// DeleteSceneFingerprints removes all fingerprint data for a scene. Lightweight deletes: the
// rows are masked (and dropped by a later merge), where ALTER TABLE ... DELETE rewrites every
// data part that holds one of them, gigabytes for a few thousand rows. As the mutation was, it
// is queued, not waited for.
func (c *Client) DeleteSceneFingerprints(ctx context.Context, sceneID uint) error {
	ctx = ch.Context(ctx, ch.WithSettings(ch.Settings{"lightweight_deletes_sync": 0}))
	if err := c.conn.Exec(ctx, "DELETE FROM audio_fingerprint_index WHERE scene_id = ?", uint64(sceneID)); err != nil {
		return fmt.Errorf("failed to delete audio fingerprints: %w", err)
	}
	if err := c.conn.Exec(ctx, "DELETE FROM visual_fingerprint_index WHERE scene_id = ?", uint64(sceneID)); err != nil {
		return fmt.Errorf("failed to delete visual fingerprints: %w", err)
	}
	return nil
}

// Health checks if ClickHouse is reachable
func (c *Client) Health(ctx context.Context) error {
	return c.conn.Ping(ctx)
}

// Close closes the ClickHouse connection
func (c *Client) Close() error {
	return c.conn.Close()
}
