package data

import (
	"testing"
	"time"

	"github.com/google/uuid"
)

// Integration test of the integrity check results (migration 132) on the disposable import
// test database (GOONHUB_TEST_IMPORT_POSTGRES_DSN). Other tests share the database: counts are
// compared before and after, lists are narrowed by a unique title.

func TestIntegrityRepository(t *testing.T) {
	db := importTestDB(t)
	repo := NewIntegrityRepository(db)
	tag := "integ-" + uuid.NewString()[:8]

	mk := func(name string, size int64) *Scene {
		s := createClaimTestScene(t, db, tag+" "+name, time.Now())
		if err := db.Model(&Scene{}).Where("id = ?", s.ID).Update("size", size).Error; err != nil {
			t.Fatal(err)
		}
		s.Size = size
		return s
	}
	okScene := mk("ok", 1000)
	corrupt := mk("corrupt", 2000)
	changed := mk("changed", 3000)
	unchecked := mk("unchecked", 4000)
	suspect := mk("suspect", 5000)
	trashed := mk("trashed", 6000)

	if err := db.Model(&Scene{}).Where("id = ?", trashed.ID).Update("trashed_at", time.Now()).Error; err != nil {
		t.Fatal(err)
	}

	before, err := repo.Summary()
	if err != nil {
		t.Fatal(err)
	}

	now := time.Now().UTC().Truncate(time.Microsecond)
	save := func(s *Scene, status string, size int64, at time.Time) {
		t.Helper()
		rec := &SceneIntegrityCheck{SceneID: s.ID, Status: status, Mode: "quick", FileSize: &size, FileModTime: &now, CheckedAt: at, Summary: status + " summary"}
		if err := repo.Upsert(rec); err != nil {
			t.Fatalf("upsert %s: %v", status, err)
		}
	}
	save(okScene, IntegrityStatusWarning, 1000, now.Add(-3*time.Minute))
	// Upsert replaces the previous result
	save(okScene, IntegrityStatusOK, 1000, now.Add(-2*time.Minute))
	save(corrupt, IntegrityStatusCorrupt, 2000, now.Add(-time.Minute))
	save(changed, IntegrityStatusCorrupt, 2999, now) // the library size differs: changed
	save(trashed, IntegrityStatusCorrupt, 6000, now)
	if err := db.Create(&ScenePhaseFailure{SceneID: suspect.ID, Phase: "metadata", Failures: 1, LastError: "Video file is CORRUPTED", LastFailedAt: time.Now()}).Error; err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Where("scene_id = ?", suspect.ID).Delete(&ScenePhaseFailure{}) })

	got, err := repo.GetBySceneID(okScene.ID)
	if err != nil || got == nil || got.Status != IntegrityStatusOK || got.Mode != "quick" || got.FileSize == nil || *got.FileSize != 1000 {
		t.Fatalf("get: %+v, %v", got, err)
	}
	if none, err := repo.GetBySceneID(unchecked.ID); err != nil || none != nil {
		t.Fatalf("unchecked scene: %+v, %v", none, err)
	}

	after, err := repo.Summary()
	if err != nil {
		t.Fatal(err)
	}
	delta := func(key string) int64 { return after.Counts[key] - before.Counts[key] }
	if delta(IntegrityStatusOK) != 1 || delta(IntegrityStatusCorrupt) != 1 || delta(IntegrityStatusWarning) != 0 {
		t.Fatalf("counts: before %+v after %+v", before.Counts, after.Counts)
	}
	// before: 5 live unchecked of ours (ok, corrupt, changed, unchecked, suspect); after: changed,
	// unchecked, suspect
	if after.Unchecked-before.Unchecked != -2 || after.Changed-before.Changed != 1 {
		t.Fatalf("unchecked/changed: before %+v after %+v", before, after)
	}
	// the failure row of the suspect scene was created between the two summaries
	if after.Suspect-before.Suspect != 1 {
		t.Fatalf("suspect: before %d after %d", before.Suspect, after.Suspect)
	}

	list := func(status string) []IntegrityListRow {
		t.Helper()
		rows, total, err := repo.List(IntegrityListFilter{Status: status, Query: tag}, 1, 50)
		if err != nil {
			t.Fatalf("list %q: %v", status, err)
		}
		if int(total) != len(rows) {
			t.Fatalf("list %q: total %d, rows %d", status, total, len(rows))
		}
		return rows
	}
	ids := func(rows []IntegrityListRow) []uint {
		out := make([]uint, len(rows))
		for i, r := range rows {
			out[i] = r.SceneID
		}
		return out
	}
	same := func(name string, got []uint, want ...uint) {
		t.Helper()
		if len(got) != len(want) {
			t.Fatalf("%s: got %v, want %v", name, got, want)
		}
		for i := range got {
			if got[i] != want[i] {
				t.Fatalf("%s: got %v, want %v", name, got, want)
			}
		}
	}
	// Every checked live scene, most recent check first (the trashed one left out)
	same("all checked", ids(list("")), changed.ID, corrupt.ID, okScene.ID)
	same("corrupt (changed excluded)", ids(list(IntegrityStatusCorrupt)), corrupt.ID)
	same("non ok", ids(list(IntegrityFilterNonOK)), corrupt.ID)
	same("changed", ids(list(IntegrityFilterChanged)), changed.ID)
	same("unchecked", ids(list(IntegrityFilterUnchecked)), changed.ID, suspect.ID, unchecked.ID)
	suspects := list(IntegrityFilterSuspect)
	same("suspect", ids(suspects), suspect.ID)
	if suspects[0].SuspectError == nil || *suspects[0].SuspectError != "Video file is CORRUPTED" || suspects[0].Status != nil {
		t.Fatalf("suspect row: %+v", suspects[0])
	}
	corruptRows := list(IntegrityStatusCorrupt)
	if corruptRows[0].Summary == nil || *corruptRows[0].Summary != "corrupt summary" || corruptRows[0].StoredPath == "" {
		t.Fatalf("corrupt row: %+v", corruptRows[0])
	}
	if _, _, err := repo.List(IntegrityListFilter{Status: "bogus"}, 1, 10); err == nil {
		t.Fatal("expected an error for an unknown filter")
	}

	ours := []uint{okScene.ID, corrupt.ID, changed.ID, unchecked.ID, suspect.ID, trashed.ID}
	target := func(scope string) []uint {
		t.Helper()
		scenes, err := repo.TargetScenes(scope, ours)
		if err != nil {
			t.Fatalf("targets %q: %v", scope, err)
		}
		out := make([]uint, len(scenes))
		for i, s := range scenes {
			out[i] = s.ID
		}
		return out
	}
	same("scope all", target(IntegrityScopeAll), okScene.ID, corrupt.ID, changed.ID, unchecked.ID, suspect.ID)
	same("scope missing", target(IntegrityScopeMissing), changed.ID, unchecked.ID, suspect.ID)
	same("scope non ok", target(IntegrityScopeNonOK), corrupt.ID, changed.ID)
	same("scope suspect", target(IntegrityScopeSuspect), suspect.ID)

	// A pending integrity job keeps its scene out of a new run
	createClaimTestJob(t, db, unchecked.ID, "integrity", 0, time.Now())
	same("scope missing with a pending job", target(IntegrityScopeMissing), changed.ID, suspect.ID)

	// The "missing" bulk run of the job system selects the same scenes
	var needing []Scene
	if err := scenesNeedingPhaseQuery(db, "integrity").Where("scenes.id IN ?", ours).Select("scenes.id").Order("scenes.id").Find(&needing).Error; err != nil {
		t.Fatal(err)
	}
	needIDs := make([]uint, len(needing))
	for i, s := range needing {
		needIDs[i] = s.ID
	}
	same("scenes needing the phase", needIDs, changed.ID, suspect.ID)

	// Deleting a scene deletes its result
	if err := db.Unscoped().Delete(&Scene{}, okScene.ID).Error; err != nil {
		t.Fatal(err)
	}
	if gone, err := repo.GetBySceneID(okScene.ID); err != nil || gone != nil {
		t.Fatalf("result kept after the scene was deleted: %+v, %v", gone, err)
	}
}
