package data

import (
	"testing"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

// Integration tests of the tracklist and fingerprint analysis repositories (migration 146) on
// the disposable import test database (GOONHUB_TEST_IMPORT_POSTGRES_DSN).

func fingerprintedScene(t *testing.T, db *gorm.DB, name string, at time.Time) uint {
	t.Helper()
	s := createClaimTestScene(t, db, "seg-"+uuid.NewString()[:8]+" "+name, time.Now())
	setFingerprint(t, db, s.ID, at)
	return s.ID
}

func setFingerprint(t *testing.T, db *gorm.DB, id uint, at time.Time) {
	t.Helper()
	if err := db.Exec(`UPDATE scenes SET duration = 60, fingerprint_type = 'dual', fingerprint_at = ?, audio_fingerprint = ?, visual_fingerprint = ? WHERE id = ?`,
		at, []byte{1, 0, 0, 0, 2, 0, 0, 0, 3, 0, 0, 0}, []byte{9, 0, 0, 0, 0, 0, 0, 0}, id).Error; err != nil {
		t.Fatal(err)
	}
}

func sceneUpdate(t *testing.T, db *gorm.DB, id uint, column string, value any) {
	t.Helper()
	if err := db.Exec(`UPDATE scenes SET `+column+` = ? WHERE id = ?`, value, id).Error; err != nil {
		t.Fatal(err)
	}
}

func TestSegmentRepository(t *testing.T) {
	db := importTestDB(t)
	repo := NewSegmentRepository(db)
	now := time.Now()
	a, b, c, d := fingerprintedScene(t, db, "a", now), fingerprintedScene(t, db, "b", now), fingerprintedScene(t, db, "c", now), fingerprintedScene(t, db, "d", now)
	user := segmentTestUser(t, db)

	seg := func(x, y uint, at float64) SceneSegment {
		return SceneSegment{SceneAID: x, SceneBID: y, AStart: at, AEnd: at + 10, BStart: at + 100, BEnd: at + 110, MatchType: "audio", Confidence: 0.9}
	}
	list := func(ids ...uint) []SceneSegment {
		t.Helper()
		out, err := repo.ListTouching(ids, 100)
		if err != nil {
			t.Fatal(err)
		}
		return out
	}
	replace := func(id uint, want int, segments ...SceneSegment) {
		t.Helper()
		if n, err := repo.ReplaceSceneSegments(id, segments); err != nil || n != want {
			t.Fatalf("replace: %d, %v, want %d", n, err, want)
		}
	}

	replace(b, 3, seg(a, b, 0), seg(a, b, 30), seg(b, c, 50))
	replace(d, 1, seg(a, d, 5))
	if got := list(b); len(got) != 3 {
		t.Fatalf("b: %+v", got)
	}
	if got := list(a, b); len(got) != 4 { // a passage between both scenes is given once
		t.Fatalf("a and b: %+v", got)
	}
	// Replacing the passages of a scene removes the old ones from both sides
	replace(b, 2, seg(a, b, 0), seg(a, b, 30))
	if len(list(c)) != 0 || len(list(a)) != 3 {
		t.Fatalf("after replace: c %+v, a %+v", list(c), list(a))
	}

	// Hidden: gone, and not added again by an analysis finding nearly the same passage
	var hide uint
	for _, s := range list(b) {
		if s.AStart == 30 {
			hide = s.ID
		}
	}
	if n, err := repo.HideSegments([]uint{hide}, true, user); err != nil || n != 1 {
		t.Fatalf("hide: %d, %v", n, err)
	}
	if n, _ := repo.HideSegments([]uint{hide}, true, user); n != 0 {
		t.Error("hidden twice")
	}
	replace(b, 1, seg(a, b, 0), seg(a, b, 32))
	if got := list(b); len(got) != 1 || got[0].AStart != 0 {
		t.Fatalf("after hiding: %+v", got)
	}
	rows, total, err := repo.ListHidden(1, 100)
	if err != nil || total < 1 || len(rows) == 0 || rows[0].ID != hide || rows[0].HiddenByName == "" || rows[0].TitleA == "" {
		t.Fatalf("hidden list: %+v, %d, %v", rows, total, err)
	}
	if n, err := repo.HideSegments([]uint{hide}, false, user); err != nil || n != 1 || len(list(b)) != 2 {
		t.Fatalf("restore: %d, %v", n, err)
	}

	// Pairs marked as unrelated, trashed and deleted scenes are left out, and come back
	lo, hi := min(a, d), max(a, d)
	if err := db.Create(&DuplicateExclusion{SceneIDA: lo, SceneIDB: hi}).Error; err != nil {
		t.Fatal(err)
	}
	if len(list(d)) != 0 {
		t.Error("an excluded pair is listed")
	}
	db.Where("scene_id_a = ? AND scene_id_b = ?", lo, hi).Delete(&DuplicateExclusion{})
	sceneUpdate(t, db, a, "trashed_at", now)
	if len(list(d)) != 0 || len(list(b)) != 0 {
		t.Error("the passages of a trashed scene are listed")
	}
	if got, err := repo.GetScenes([]uint{a, b}); err != nil || len(got) != 1 || got[0].ID != b || got[0].Duration != 60 {
		t.Errorf("cards: %+v, %v", got, err)
	}
	yes, no := true, false
	for _, want := range []*bool{&yes, &no, nil} {
		if err := repo.SetCompilation(b, want, user); err != nil {
			t.Fatal(err)
		}
		got, err := repo.GetScenes([]uint{b})
		if err != nil || len(got) != 1 || (got[0].IsCompilation == nil) != (want == nil) || want != nil && *got[0].IsCompilation != *want {
			t.Errorf("compilation flag: %+v, %v", got, err)
		}
	}
	sceneUpdate(t, db, a, "trashed_at", nil)
	if len(list(d)) != 1 {
		t.Error("restored scenes must get their passages back")
	}
	if segments, scenes, err := repo.CountSegments(); err != nil || segments < 3 || scenes < 3 {
		t.Errorf("counts: %d, %d, %v", segments, scenes, err)
	}
}

func segmentTestUser(t *testing.T, db *gorm.DB) uint {
	t.Helper()
	u := &User{Username: "seg-" + uuid.NewString()[:8], Password: "x", Role: "user"}
	if err := db.Create(u).Error; err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Unscoped().Delete(&User{}, u.ID) })
	return u.ID
}

func TestSegmentSettingsRepository(t *testing.T) {
	db := importTestDB(t)
	repo := NewSegmentRepository(db)
	got, err := repo.GetSettings()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = repo.SaveSettings(got) })
	want := DefaultSegmentSettings()
	want.UpdatedAt = got.UpdatedAt
	if got != want {
		t.Errorf("the migration and the code have different defaults:\n%+v\n%+v", got, want)
	}
	changed := got
	changed.Enabled, changed.PauseMs, changed.MarkerLabel = false, 0, ""
	if err := repo.SaveSettings(changed); err != nil {
		t.Fatal(err)
	}
	if again, err := repo.GetSettings(); err != nil || again.Enabled || again.PauseMs != 0 || again.MarkerLabel != "" || again.MinAudioSeconds != want.MinAudioSeconds {
		t.Errorf("saved %+v, %v", again, err)
	}
}

func TestFingerprintAnalysisRepository(t *testing.T) {
	db := importTestDB(t)
	repo := NewFingerprintAnalysisRepository(db)
	const kind = "test-kind"
	at := time.Now().UTC().Truncate(time.Microsecond)
	a := fingerprintedScene(t, db, "a", at)
	b := fingerprintedScene(t, db, "b", at)
	plain := createClaimTestScene(t, db, "seg-plain-"+uuid.NewString()[:8], time.Now()).ID
	trashed := fingerprintedScene(t, db, "trashed", at)
	sceneUpdate(t, db, trashed, "trashed_at", at)
	t.Cleanup(func() { db.Exec(`DELETE FROM fingerprint_analysis_states WHERE kind = ?`, kind) })

	run := func(scope string, after uint) []uint {
		t.Helper()
		rows, err := repo.NextForRun(kind, scope, after, 1000)
		if err != nil {
			t.Fatal(err)
		}
		if n, err := repo.CountForRun(kind, scope, after); err != nil || n != len(rows) {
			t.Errorf("count = %d, %v for %d rows", n, err, len(rows))
		}
		var ids []uint
		for _, r := range rows {
			ids = append(ids, r.ID)
			if r.ID == a && (r.AudioItems != 3 || r.VisualItems != 1 || r.Duration != 60) {
				t.Errorf("sizes = %+v", r)
			}
		}
		return ids
	}
	status := func(id uint) string {
		t.Helper()
		s, err := repo.SceneStatus(kind, id)
		if err != nil {
			t.Fatal(err)
		}
		return s
	}
	sameIDs := func(got []uint, want ...uint) bool {
		if len(got) != len(want) {
			return false
		}
		for i := range got {
			if got[i] != want[i] {
				return false
			}
		}
		return true
	}

	// Without a fingerprint or in the trash: never analyzed
	if got := run(AnalysisScopeMissing, a-1); !sameIDs(got, a, b) {
		t.Fatalf("missing = %v, want %d %d", got, a, b)
	}
	if status(a) != AnalysisSceneNone || status(plain) != AnalysisSceneNoFingerprint {
		t.Errorf("status = %s, %s", status(a), status(plain))
	}

	rows, _ := repo.NextForRun(kind, AnalysisScopeAll, a-1, 1)
	if err := repo.SetDone(kind, rows); err != nil {
		t.Fatal(err)
	}
	if got := run(AnalysisScopeMissing, a-1); !sameIDs(got, b) || status(a) != AnalysisDone {
		t.Errorf("after done: missing %v, status %s", got, status(a))
	}
	if got := run(AnalysisScopeAll, a-1); !sameIDs(got, a, b) {
		t.Errorf("all = %v", got)
	}

	// Fingerprinted again: to do again, also when it happens during the analysis
	setFingerprint(t, db, a, at.Add(time.Minute))
	if got := run(AnalysisScopeMissing, a-1); !sameIDs(got, a, b) || status(a) != AnalysisSceneNone {
		t.Errorf("after a new fingerprint: missing %v, status %s", got, status(a))
	}
	if err := repo.SetDone(kind, rows); err != nil {
		t.Fatal(err)
	}
	if status(a) != AnalysisPending {
		t.Errorf("a stale analysis is recorded as %s", status(a))
	}

	// Queue, with failures
	if err := repo.MarkPending(kind, b); err != nil {
		t.Fatal(err)
	}
	pending, err := repo.NextPending(kind, 10)
	if err != nil || len(pending) != 2 {
		t.Fatalf("pending = %+v, %v", pending, err)
	}
	for i := 0; i < 2; i++ {
		if err := repo.SetFailed(kind, []AnalysisScene{{ID: b}}, "boom", 2); err != nil {
			t.Fatal(err)
		}
		if want := []string{AnalysisPending, AnalysisFailed}[i]; status(b) != want {
			t.Errorf("after %d failures: %s, want %s", i+1, status(b), want)
		}
	}
	counts, err := repo.Counts(kind)
	if err != nil || counts.Pending != 1 || counts.Failed != 1 || counts.Done != 0 || counts.Total < 2 {
		t.Errorf("counts = %+v, %v", counts, err)
	}
	if err := repo.MarkPending(kind, b); err != nil || status(b) != AnalysisPending {
		t.Errorf("queued again: %s, %v", status(b), err)
	}

	fps, err := repo.LoadFingerprints([]uint{a, trashed, plain})
	if err != nil || len(fps) != 3 {
		t.Fatalf("fingerprints = %+v, %v", fps, err)
	}
	for _, f := range fps {
		if f.ID == a && (len(f.Audio) != 12 || len(f.Visual) != 8) || f.ID == plain && len(f.Audio)+len(f.Visual) != 0 {
			t.Errorf("fingerprint = %+v", f)
		}
	}
}

func TestFingerprintAnalysisRuns(t *testing.T) {
	db := importTestDB(t)
	repo := NewFingerprintAnalysisRepository(db)
	const kind = "test-runs"
	t.Cleanup(func() { db.Exec(`DELETE FROM fingerprint_analysis_runs WHERE kind = ?`, kind) })
	if run, err := repo.GetRun(kind); err != nil || run != nil {
		t.Fatalf("no run yet: %+v, %v", run, err)
	}
	user := segmentTestUser(t, db)
	run := &AnalysisRun{Kind: kind, Status: AnalysisRunRunning, Scope: AnalysisScopeAll, Total: 10, StartedBy: &user, StartedAt: time.Now()}
	for _, processed := range []int{0, 4} {
		run.Processed = processed
		if err := repo.SaveRun(run); err != nil {
			t.Fatal(err)
		}
	}
	if got, err := repo.GetRun(kind); err != nil || got.Processed != 4 || got.Status != AnalysisRunRunning || got.StartedBy == nil {
		t.Errorf("run = %+v, %v", got, err)
	}
}
