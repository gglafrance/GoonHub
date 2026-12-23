package clickhouse

import (
	"context"
	"os"
	"strings"
	"testing"
	"time"

	"goonhub/internal/config"
	"goonhub/internal/core/matching"

	"go.uber.org/zap"
)

// These tests need a ClickHouse server they can create a database on:
// GOONHUB_TEST_CLICKHOUSE_HOST (native port 9000, user default, password GOONHUB_TEST_CLICKHOUSE_PASSWORD if any).
func newTestClient(t *testing.T) *Client {
	t.Helper()
	host := os.Getenv("GOONHUB_TEST_CLICKHOUSE_HOST")
	if host == "" {
		t.Skip("GOONHUB_TEST_CLICKHOUSE_HOST is not set")
	}
	const database = "goonhub_lookup_test"
	open := func(db string) *Client {
		c, err := NewClient(config.ClickHouseConfig{Host: host, Port: 9000, Database: db, User: "default", Password: os.Getenv("GOONHUB_TEST_CLICKHOUSE_PASSWORD")}, zap.NewNop())
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = c.conn.Close() })
		return c
	}
	admin := open("default")
	ctx := context.Background()
	schema, err := os.ReadFile("../../../docker/clickhouse/init.sql")
	if err != nil {
		t.Fatal(err)
	}
	statements := "DROP DATABASE IF EXISTS goonhub;" + string(schema)
	for _, sql := range strings.Split(strings.ReplaceAll(statements, "goonhub", database), ";") {
		if strings.TrimSpace(sql) == "" {
			continue
		}
		if err := admin.conn.Exec(ctx, sql); err != nil {
			t.Fatalf("%s: %v", sql, err)
		}
	}
	t.Cleanup(func() { _ = admin.conn.Exec(ctx, "DROP DATABASE IF EXISTS "+database) })
	return open(database)
}

func TestLookupSharedAudio(t *testing.T) {
	c := newTestClient(t)
	ctx := context.Background()
	// 7 is in scenes 1 and 2, 8 only in scene 1, -9 in ten scenes
	insert := func(scene uint, hashes ...int32) {
		if err := c.InsertAudioFingerprints(ctx, scene, hashes); err != nil {
			t.Fatal(err)
		}
	}
	insert(1, 7, 8, -9)
	insert(2, 5, 6, 7, -9)
	for id := uint(3); id <= 10; id++ {
		insert(id, -9)
	}
	got, err := c.LookupSharedAudio(ctx, []int32{7, 8, -9, 1234}, LookupLimits{MaxScenes: 5, Threads: 1})
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || len(got[7]) != 2 {
		t.Fatalf("hits = %+v", got)
	}
	offsets := map[uint]uint32{}
	for _, h := range got[7] {
		offsets[h.SceneID] = h.Offset
	}
	if offsets[1] != 0 || offsets[2] != 2 {
		t.Errorf("offsets = %v", offsets)
	}
	if got, err = c.LookupSharedAudio(ctx, []int32{-9}, LookupLimits{MaxScenes: 10}); err != nil || len(got[-9]) != 10 {
		t.Errorf("under the limit: %+v, %v", got, err)
	}
	if got, err = c.LookupSharedAudio(ctx, nil, LookupLimits{MaxScenes: 10}); err != nil || len(got) != 0 {
		t.Errorf("nothing to look up: %+v, %v", got, err)
	}
}

func TestLookupNearFrames(t *testing.T) {
	c := newTestClient(t)
	ctx := context.Background()
	const frame = uint64(0x0123456789abcdef)
	if err := c.InsertVisualFingerprints(ctx, 1, []uint64{^frame, frame ^ 0b111}); err != nil {
		t.Fatal(err)
	}
	if err := c.InsertVisualFingerprints(ctx, 2, []uint64{frame}); err != nil {
		t.Fatal(err)
	}
	// A chunk value present everywhere is skipped, the other chunks still find the frame
	flat := make([]uint64, commonChunkFloor+10)
	for i := range flat {
		flat[i] = frame&0xffff | uint64(i+1)*0x9e3779b97f4a0000
	}
	if err := c.InsertVisualFingerprints(ctx, 3, flat); err != nil {
		t.Fatal(err)
	}
	got, err := c.LookupNearFrames(ctx, []uint64{frame}, LookupLimits{MaxDistance: 3, Threads: 1})
	if err != nil {
		t.Fatal(err)
	}
	want := map[matching.VisualHit]bool{{SceneID: 1, FrameOffset: 1, FullHash: frame ^ 0b111}: true, {SceneID: 2, FullHash: frame}: true}
	if len(got[frame]) != 2 || !want[got[frame][0]] || !want[got[frame][1]] {
		t.Errorf("hits = %+v", got)
	}
	if len(c.common) != 1 {
		t.Errorf("common chunks = %v", c.common)
	}
	if got, err = c.LookupNearFrames(ctx, []uint64{frame}, LookupLimits{MaxDistance: 2}); err != nil || len(got[frame]) != 1 {
		t.Errorf("closer limit: %+v, %v", got, err)
	}
}

func TestLookupAudioHashesFiltered(t *testing.T) {
	c := newTestClient(t)
	ctx := context.Background()
	for scene := uint(1); scene <= 5; scene++ {
		hashes := []int32{100, int32(scene), int32(scene)} // 100 is in five scenes
		if scene <= 2 {
			hashes = append(hashes, -7) // -7 in two
		}
		if err := c.InsertAudioFingerprints(ctx, scene, hashes); err != nil {
			t.Fatal(err)
		}
	}
	// A hash with more positions than returned at once, in a single scene
	long := make([]int32, maxGroupedHits+10)
	for i := range long {
		long[i] = 55
	}
	if err := c.InsertAudioFingerprints(ctx, 9, long); err != nil {
		t.Fatal(err)
	}
	query := []int32{100, 1, -7, 55, 12345}
	for _, tt := range []struct {
		maxScenes int
		want      map[int32]int
	}{
		{4, map[int32]int{1: 2, -7: 2, 55: len(long)}},
		{5, map[int32]int{100: 5, 1: 2, -7: 2, 55: len(long)}},
		{500, map[int32]int{100: 5, 1: 2, -7: 2, 55: len(long)}}, // above uniqUpTo's limit
		{0, map[int32]int{100: 5, 1: 2, -7: 2, 55: len(long)}},   // no filter
	} {
		got, err := c.LookupAudioHashesFiltered(ctx, query, tt.maxScenes)
		if err != nil {
			t.Fatal(err)
		}
		if len(got) != len(tt.want) {
			t.Fatalf("max %d: got %d hashes, want %d", tt.maxScenes, len(got), len(tt.want))
		}
		for hash, n := range tt.want {
			if len(got[hash]) != n {
				t.Fatalf("max %d: hash %d has %d positions, want %d", tt.maxScenes, hash, len(got[hash]), n)
			}
		}
	}
}

func TestLookupVisualChunksAndDelete(t *testing.T) {
	c := newTestClient(t)
	ctx := context.Background()
	const h = uint64(0x4444333322221111)
	frames := map[uint][]uint64{
		1: {h, h ^ 0x10000},              // the frame and one bit away
		2: {h ^ 0xFFFF0000, h ^ 0x30000}, // same first chunk 16 bits away, and 2 bits away
	}
	for scene, hashes := range frames {
		if err := c.InsertVisualFingerprints(ctx, scene, hashes); err != nil {
			t.Fatal(err)
		}
		if err := c.InsertAudioFingerprints(ctx, scene, []int32{1}); err != nil {
			t.Fatal(err)
		}
	}
	count := func(distance int) int {
		hits, err := c.LookupVisualChunks(ctx, matching.VisualQuery{0x1111: {h, 0x1111}, 0x9999: {0x9999}}, 0, distance)
		if err != nil {
			t.Fatal(err)
		}
		return len(hits)
	}
	for distance, want := range map[int]int{0: 1, 1: 2, 5: 3, 16: 4} {
		if got := count(distance); got != want {
			t.Fatalf("distance %d: %d frames, want %d", distance, got, want)
		}
	}

	if err := c.DeleteSceneFingerprints(ctx, 1); err != nil {
		t.Fatal(err)
	}
	// The scene is indexed again right after: the queued deletion must not remove the new rows
	if err := c.InsertVisualFingerprints(ctx, 1, []uint64{h}); err != nil {
		t.Fatal(err)
	}
	for i := 0; count(16) != 3; i++ {
		if i == 50 {
			t.Fatalf("%d frames after the deletion, want 3", count(16))
		}
		time.Sleep(100 * time.Millisecond)
	}
	audio, err := c.LookupAudioHashes(ctx, []int32{1})
	if err != nil {
		t.Fatal(err)
	}
	if len(audio[1]) != 1 || audio[1][0].SceneID != 2 {
		t.Fatalf("audio hits after the deletion: %+v", audio[1])
	}
}
