package clickhouse

import (
	"context"
	"os"
	"strings"
	"testing"

	"goonhub/internal/config"
	"goonhub/internal/core/matching"

	"go.uber.org/zap"
)

// These tests need a ClickHouse server they can create a database on:
// GOONHUB_TEST_CLICKHOUSE_HOST (native port 9000, user default without password).
func newTestClient(t *testing.T) *Client {
	t.Helper()
	host := os.Getenv("GOONHUB_TEST_CLICKHOUSE_HOST")
	if host == "" {
		t.Skip("GOONHUB_TEST_CLICKHOUSE_HOST is not set")
	}
	const database = "goonhub_lookup_test"
	open := func(db string) *Client {
		c, err := NewClient(config.ClickHouseConfig{Host: host, Port: 9000, Database: db, User: "default"}, zap.NewNop())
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
