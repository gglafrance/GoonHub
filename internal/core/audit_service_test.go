package core

import (
	"bytes"
	"context"
	"encoding/csv"
	"strings"
	"sync"
	"testing"
	"time"

	"goonhub/internal/config"
	"goonhub/internal/data"

	"go.uber.org/zap"
)

// fakeAuditRepo is an in-memory audit repository.
type fakeAuditRepo struct {
	mu       sync.Mutex
	entries  []data.AuditEntry
	nextID   uint64
	inserts  int
	purgedAt time.Time
	refs     map[string]map[string]data.AuditResourceRef
}

func (r *fakeAuditRepo) InsertBatch(_ context.Context, entries []data.AuditEntry) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.inserts++
	for i := range entries {
		r.nextID++
		entries[i].ID = r.nextID
		r.entries = append(r.entries, entries[i])
	}
	return nil
}

func (r *fakeAuditRepo) List(_ context.Context, _ data.AuditFilter, _, _ int) ([]data.AuditEntry, int64, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	return append([]data.AuditEntry(nil), r.entries...), int64(len(r.entries)), nil
}

func (r *fakeAuditRepo) Get(_ context.Context, id uint64) (*data.AuditEntry, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, e := range r.entries {
		if e.ID == id {
			return &e, nil
		}
	}
	return nil, context.Canceled
}

func (r *fakeAuditRepo) Iterate(_ context.Context, _ data.AuditFilter, batch, maxRows int, fn func([]data.AuditEntry) error) error {
	r.mu.Lock()
	all := append([]data.AuditEntry(nil), r.entries...)
	r.mu.Unlock()
	if maxRows > 0 && len(all) > maxRows {
		all = all[:maxRows]
	}
	for len(all) > 0 {
		n := batch
		if n > len(all) {
			n = len(all)
		}
		if err := fn(all[:n]); err != nil {
			return err
		}
		all = all[n:]
	}
	return nil
}

func (r *fakeAuditRepo) PurgeBefore(_ context.Context, cutoff time.Time, _ int) (int64, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.purgedAt = cutoff
	kept := r.entries[:0]
	var n int64
	for _, e := range r.entries {
		if e.CreatedAt.Before(cutoff) {
			n++
			continue
		}
		kept = append(kept, e)
	}
	r.entries = kept
	return n, nil
}

func (r *fakeAuditRepo) Actors(context.Context) ([]data.AuditActorOption, error) { return nil, nil }

func (r *fakeAuditRepo) ResourceRefs(_ context.Context, typ string, ids []string) (map[string]data.AuditResourceRef, error) {
	out := map[string]data.AuditResourceRef{}
	for _, id := range ids {
		if ref, ok := r.refs[typ][id]; ok {
			out[id] = ref
		}
	}
	return out, nil
}

func (r *fakeAuditRepo) all() []data.AuditEntry {
	r.mu.Lock()
	defer r.mu.Unlock()
	return append([]data.AuditEntry(nil), r.entries...)
}

func testAuditConfig() config.AuditConfig {
	return config.AuditConfig{Enabled: true, RetentionDays: 30, QueueSize: 16, BatchSize: 4, FlushInterval: time.Hour, ExportMaxRows: 100}
}

func TestAuditCatalogConsistent(t *testing.T) {
	cats := map[string]bool{}
	for _, c := range AuditCategories {
		if cats[c.Key] {
			t.Fatalf("category %s listed twice", c.Key)
		}
		cats[c.Key] = true
	}
	seen := map[string]bool{}
	for _, a := range auditActionList {
		if seen[a.Key] {
			t.Fatalf("action %s listed twice", a.Key)
		}
		seen[a.Key] = true
		if !cats[a.Category] {
			t.Errorf("action %s has unknown category %s", a.Key, a.Category)
		}
		if !ValidAuditSeverity(a.Severity) || a.Label == "" {
			t.Errorf("action %s: bad severity or label %+v", a.Key, a)
		}
	}
}

func TestAuditBuildEntryDefaults(t *testing.T) {
	s := NewAuditService(&fakeAuditRepo{}, testAuditConfig(), nil, zap.NewNop())
	uid := uint(7)
	e := s.buildEntry(AuditRecord{
		ActorID: &uid, ActorUsername: "alice", Action: "trash.delete_permanent",
		ResourceType: "scene", ResourceID: "12", HTTPStatus: 403, Failed: true,
		Details:   map[string]any{"password": "hunter2", "count": 3},
		UserAgent: strings.Repeat("u", 600),
	})
	if e.Category != "trash" || e.Severity != data.AuditSeverityCritical || e.Summary == "" {
		t.Fatalf("catalog defaults not applied: %+v", e)
	}
	if e.ActorKind != data.AuditActorUser || e.Status != data.AuditStatusFailure {
		t.Fatalf("kind/status: %+v", e)
	}
	if e.Details["password"] != AuditRedacted || e.Details["count"] != 3 {
		t.Fatalf("details not sanitized: %+v", e.Details)
	}
	if len(e.UserAgent) > 512 || e.HTTPStatus == nil || *e.HTTPStatus != 403 {
		t.Fatalf("columns: ua %d, status %v", len(e.UserAgent), e.HTTPStatus)
	}

	sys := s.buildEntry(AuditRecord{Action: "custom.thing"})
	if sys.ActorKind != data.AuditActorSystem || sys.Category != "custom" || sys.Severity != data.AuditSeverityInfo {
		t.Fatalf("unknown action defaults: %+v", sys)
	}
}

func TestAuditRecordFlushesOnStopAndNotifies(t *testing.T) {
	repo := &fakeAuditRepo{}
	s := NewAuditService(repo, testAuditConfig(), nil, zap.NewNop())
	var mu sync.Mutex
	var got []data.AuditEntry
	s.Subscribe(func(e data.AuditEntry) {
		mu.Lock()
		got = append(got, e)
		mu.Unlock()
	})
	s.Start()
	for i := 0; i < 6; i++ {
		s.Record(AuditRecord{Action: "tag.create"})
	}
	s.Stop(5 * time.Second)

	// system.started + 6 entries, in batches of 4
	entries := repo.all()
	if len(entries) != 7 {
		t.Fatalf("stored %d entries, want 7", len(entries))
	}
	if entries[0].Action != AuditActionSystemStarted {
		t.Fatalf("first entry %s", entries[0].Action)
	}
	mu.Lock()
	defer mu.Unlock()
	if len(got) != 7 || got[len(got)-1].ID == 0 {
		t.Fatalf("subscriber got %d entries (last ID %d)", len(got), got[len(got)-1].ID)
	}

	// after Stop: dropped silently
	s.Record(AuditRecord{Action: "tag.create"})
	if len(repo.all()) != 7 {
		t.Fatal("an entry recorded after Stop was stored")
	}
}

func TestAuditRecordNeverBlocksAndCountsDrops(t *testing.T) {
	repo := &fakeAuditRepo{}
	cfg := testAuditConfig()
	cfg.QueueSize = 2
	s := NewAuditService(repo, cfg, nil, zap.NewNop())
	// not started: the queue fills, then entries are dropped without blocking
	done := make(chan struct{})
	go func() {
		for i := 0; i < 10; i++ {
			s.Record(AuditRecord{Action: "tag.create"})
		}
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("Record blocked on a full queue")
	}
	if s.dropped.Load() != 8 {
		t.Fatalf("dropped = %d, want 8", s.dropped.Load())
	}
	s.Start()
	s.Stop(5 * time.Second)
	var droppedEntry *data.AuditEntry
	for _, e := range repo.all() {
		if e.Action == auditActionDropped {
			droppedEntry = &e
		}
	}
	// 8, or 9 when the start entry found the queue still full
	if droppedEntry == nil || droppedEntry.Details["dropped"].(int64) < 8 {
		t.Fatalf("no dropped entry: %+v", repo.all())
	}
}

func TestAuditDisabledRecordsNothing(t *testing.T) {
	repo := &fakeAuditRepo{}
	cfg := testAuditConfig()
	cfg.Enabled = false
	s := NewAuditService(repo, cfg, nil, zap.NewNop())
	s.Start()
	s.Record(AuditRecord{Action: "tag.create"})
	s.Stop(time.Second)
	if n := len(repo.all()); n != 0 {
		t.Fatalf("disabled audit stored %d entries", n)
	}
	var nilSvc *AuditService
	nilSvc.Record(AuditRecord{Action: "tag.create"}) // must not panic
	var rec AuditRecorder = nilSvc
	rec.Record(AuditRecord{Action: "tag.create"})
}

func TestAuditScanEventsBecomeEntries(t *testing.T) {
	repo := &fakeAuditRepo{}
	bus := NewEventBus(zap.NewNop())
	s := NewAuditService(repo, testAuditConfig(), bus, zap.NewNop())
	s.Start()
	start := time.Now().Add(-time.Minute)
	end := time.Now()
	bus.Publish(SceneEvent{Type: "scan:started", Data: &data.ScanHistory{ID: 4, StartedAt: start}})
	bus.Publish(SceneEvent{Type: "scan:progress", Data: map[string]any{"files_found": 1}})
	bus.Publish(SceneEvent{Type: "scan:failed", Data: &data.ScanHistory{ID: 4, StartedAt: start, CompletedAt: &end, VideosAdded: 3}})
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) && len(s.queue) < 3 {
		time.Sleep(10 * time.Millisecond)
	}
	s.Stop(5 * time.Second)

	var started, finished *data.AuditEntry
	for _, e := range repo.all() {
		switch e.Action {
		case AuditActionScanStarted:
			started = &e
		case AuditActionScanFinished:
			finished = &e
		}
	}
	if started == nil || started.ResourceID != "4" {
		t.Fatalf("scan.started missing: %+v", repo.all())
	}
	if finished == nil || finished.Status != data.AuditStatusFailure || finished.Severity != data.AuditSeverityWarning ||
		finished.Details["videos_added"] != 3 || finished.Details["status"] != "failed" {
		t.Fatalf("scan.finished wrong: %+v", finished)
	}
}

func TestAuditPurgeExpired(t *testing.T) {
	now := time.Date(2026, 12, 1, 12, 0, 0, 0, time.UTC)
	repo := &fakeAuditRepo{entries: []data.AuditEntry{
		{ID: 1, CreatedAt: now.AddDate(0, 0, -40)},
		{ID: 2, CreatedAt: now.AddDate(0, 0, -10)},
	}}
	s := NewAuditService(repo, testAuditConfig(), nil, zap.NewNop())
	s.now = func() time.Time { return now }
	n, err := s.PurgeExpired(context.Background())
	if err != nil || n != 1 {
		t.Fatalf("purged %d, err %v", n, err)
	}
	if !repo.purgedAt.Equal(now.AddDate(0, 0, -30)) {
		t.Fatalf("cutoff %v", repo.purgedAt)
	}
	// the purge itself is recorded
	select {
	case e := <-s.queue:
		if e.Action != AuditActionAuditPurge || e.Details["deleted"] != int64(1) {
			t.Fatalf("purge entry %+v", e)
		}
	default:
		t.Fatal("no purge entry queued")
	}

	cfg := testAuditConfig()
	cfg.RetentionDays = 0
	keep := NewAuditService(repo, cfg, nil, zap.NewNop())
	if n, _ := keep.PurgeExpired(context.Background()); n != 0 {
		t.Fatal("retention 0 purged entries")
	}
}

func TestAuditExportCSV(t *testing.T) {
	uid := uint(3)
	status := 200
	repo := &fakeAuditRepo{entries: []data.AuditEntry{
		{ID: 2, CreatedAt: time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC), ActorUserID: &uid, ActorUsername: "=cmd()", Action: "tag.create",
			Category: "tag", Severity: "info", Status: "success", ResourceLabel: "+bad", Summary: "Created a tag",
			HTTPStatus: &status, Details: data.AuditDetails{"name": "x"}},
		{ID: 1, CreatedAt: time.Date(2026, 11, 30, 0, 0, 0, 0, time.UTC), Action: "system.started", Category: "system", Details: data.AuditDetails{}},
	}}
	s := NewAuditService(repo, testAuditConfig(), nil, zap.NewNop())
	var buf bytes.Buffer
	n, err := s.ExportCSV(context.Background(), data.AuditFilter{}, &buf)
	if err != nil || n != 2 {
		t.Fatalf("exported %d rows, err %v", n, err)
	}
	rows, err := csv.NewReader(&buf).ReadAll()
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 3 || rows[0][0] != "id" || rows[1][0] != "2" {
		t.Fatalf("rows %v", rows)
	}
	if rows[1][3] != "'=cmd()" || rows[1][11] != "'+bad" {
		t.Fatalf("formulas not neutralized: %v", rows[1])
	}
	if rows[1][15] != "200" || rows[1][19] != `{"name":"x"}` {
		t.Fatalf("status/details columns: %v", rows[1])
	}
}

func TestAuditLabels(t *testing.T) {
	repo := &fakeAuditRepo{refs: map[string]map[string]data.AuditResourceRef{
		"scene": {"5": {Label: "Five", Path: "/watch/5"}},
	}}
	s := NewAuditService(repo, testAuditConfig(), nil, zap.NewNop())
	labels := s.Labels("scene", []string{"5", "6"})
	if len(labels) != 1 || labels["5"] != "Five" {
		t.Fatalf("labels %v", labels)
	}
	refs := s.ResourceRefs(context.Background(), []AuditResourceKey{{"scene", "5"}, {"scene", "5"}, {"", "1"}})
	if len(refs) != 1 || refs[AuditResourceKey{"scene", "5"}].Path != "/watch/5" {
		t.Fatalf("refs %v", refs)
	}
}

func TestTrashCleanupRecordRun(t *testing.T) {
	repo := &fakeAuditRepo{}
	audit := NewAuditService(repo, testAuditConfig(), nil, zap.NewNop())
	w := NewTrashCleanupWorker(nil, nil, nil, zap.NewNop())
	w.SetAuditor(audit)

	w.recordRun(&trashPurgeRun{}, 7, 0) // nothing done: no entry
	if len(audit.queue) != 0 {
		t.Fatal("an empty run was recorded")
	}
	w.recordRun(&trashPurgeRun{deletedIDs: []uint{1, 2}, titles: []string{"a", "b"}, failedIDs: []uint{3}, bytes: 2048}, 7, 3)
	e := <-audit.queue
	if e.Action != AuditActionTrashAutoPurge || e.ActorKind != data.AuditActorSystem || e.Status != data.AuditStatusSuccess {
		t.Fatalf("entry %+v", e)
	}
	if e.Details["deleted"] != 2 || e.Details["failed"] != 1 || e.Details["size_bytes"] != int64(2048) {
		t.Fatalf("details %+v", e.Details)
	}
}
