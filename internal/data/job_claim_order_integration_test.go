package data

import (
	"math/rand/v2"
	"slices"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/lib/pq"
	"gorm.io/gorm"
)

// claimOrderFixture creates pending jobs of a fresh phase with random priorities, creation
// times and scenes (new, old or gone), and returns the phase, the claim query of the remote
// claim with a preferred scene set, and its preferred scenes.
func claimOrderFixture(t *testing.T, db *gorm.DB, rng *rand.Rand, jobs int) (string, claimQuery) {
	t.Helper()
	now := time.Now()
	phase := claimTestPhase()
	var scenes []*Scene
	for i := range 8 {
		created := now.Add(-time.Duration(30+i) * 24 * time.Hour)
		if i%2 == 0 {
			created = now.Add(-time.Duration(i+1) * time.Hour)
		}
		scenes = append(scenes, createClaimTestScene(t, db, "claim order", created))
	}
	usedScene := map[uint]bool{}
	for i := 0; i < jobs; i++ {
		var sceneID uint
		if i < len(scenes) {
			sceneID = scenes[i].ID
		} else {
			sceneID = uint(rng.IntN(1_000_000_000) + 2_000_000_000) // gone scene
		}
		if usedScene[sceneID] {
			continue
		}
		usedScene[sceneID] = true
		createClaimTestJob(t, db, sceneID, phase, rng.IntN(3), now.Add(-time.Duration(rng.IntN(100000))*time.Millisecond))
	}
	prefer := pq.Int64Array{int64(scenes[1].ID), int64(scenes[2].ID), int64(scenes[5].ID)}
	return phase, claimQuery{
		from:      "job_history jh LEFT JOIN scenes s ON s.id = jh.scene_id",
		where:     "jh.phase = ? AND jh.status = 'pending'",
		whereArgs: []any{phase},
		flags: []claimFlag{
			{sql: "jh.scene_id = ANY(?::bigint[])", args: []any{prefer}},
			{sql: "s.created_at IS NOT NULL AND s.created_at >= ?", args: []any{now.Add(-24 * time.Hour)}},
		},
	}
}

// claimInRolledBackTx runs fn in a transaction that is rolled back (the rows stay pending).
func claimInRolledBackTx(t *testing.T, db *gorm.DB, fn func(tx *gorm.DB) []uint) []uint {
	t.Helper()
	tx := db.Begin()
	defer tx.Rollback()
	return fn(tx)
}

// The branch claim returns exactly the rows (and order) of the single ORDER BY query it replaces.
func TestLockOrderedPendingMatchesSingleQuery(t *testing.T) {
	db := importTestDB(t)
	rng := rand.New(rand.NewPCG(7, 11))
	_, q := claimOrderFixture(t, db, rng, 40)

	for _, flags := range [][]claimFlag{q.flags, q.flags[:1], q.flags[1:], nil} {
		q := q
		q.flags = flags
		for _, limit := range []int{1, 3, 7, 25, 100} {
			want := claimInRolledBackTx(t, db, func(tx *gorm.DB) []uint {
				sql, args := q.fallbackSQL(pq.Int64Array{}, limit)
				var ids []uint
				if err := tx.Raw(sql, args...).Scan(&ids).Error; err != nil {
					t.Fatal(err)
				}
				return ids
			})
			got := claimInRolledBackTx(t, db, func(tx *gorm.DB) []uint {
				ids, err := lockOrderedPending(tx, q, limit)
				if err != nil {
					t.Fatal(err)
				}
				return ids
			})
			if !sameClaim(got, want) {
				t.Fatalf("flags %d, limit %d: got %v, want %v", len(flags), limit, got, want)
			}
		}
	}
}

// Rows locked by another claimer are skipped and the claim goes on past the first candidates.
func TestLockOrderedPendingSkipsLockedRows(t *testing.T) {
	db := importTestDB(t)
	rng := rand.New(rand.NewPCG(3, 5))
	_, q := claimOrderFixture(t, db, rng, 30)

	all := claimInRolledBackTx(t, db, func(tx *gorm.DB) []uint {
		ids, err := lockOrderedPending(tx, q, 100)
		if err != nil {
			t.Fatal(err)
		}
		return ids
	})
	if len(all) < 10 {
		t.Fatalf("fixture has %d jobs", len(all))
	}

	// another transaction holds the 1st and the 3rd job of the order
	other := db.Begin()
	defer other.Rollback()
	var held []uint
	if err := other.Raw("SELECT id FROM job_history WHERE id IN ? FOR UPDATE", []uint{all[0], all[2]}).Scan(&held).Error; err != nil || len(held) != 2 {
		t.Fatalf("lock: %v %v", held, err)
	}

	got := claimInRolledBackTx(t, db, func(tx *gorm.DB) []uint {
		ids, err := lockOrderedPending(tx, q, 4)
		if err != nil {
			t.Fatal(err)
		}
		return ids
	})
	want := []uint{all[1], all[3], all[4], all[5]}
	if !sameClaim(got, want) {
		t.Fatalf("got %v, want %v (the next jobs in order, past the locked ones)", got, want)
	}
}

// sameClaim compares two claims: same rows in the same order (the fixture has no ties).
func sameClaim(got, want []uint) bool {
	return slices.Equal(got, want)
}

func TestPendingPhases(t *testing.T) {
	db := importTestDB(t)
	repo := NewJobHistoryRepository(db)
	withPending, onlyRunning, empty := claimTestPhase(), claimTestPhase(), claimTestPhase()
	createBulkTestJob(t, db, withPending, bulkTestJob{status: JobStatusPending})
	createBulkTestJob(t, db, onlyRunning, bulkTestJob{status: JobStatusRunning})
	got, err := repo.PendingPhases([]string{withPending, onlyRunning, empty})
	if err != nil {
		t.Fatal(err)
	}
	if !got[withPending] || got[onlyRunning] || got[empty] || len(got) != 1 {
		t.Fatalf("PendingPhases = %v, want only %s", got, withPending)
	}
}

func TestCreatePendingIfNoActive(t *testing.T) {
	db := importTestDB(t)
	repo := NewJobHistoryRepository(db)
	phase := claimTestPhase()
	active := createBulkTestJob(t, db, phase, bulkTestJob{status: JobStatusRunning})
	finished := createBulkTestJob(t, db, phase, bulkTestJob{status: JobStatusFailed, age: time.Hour})
	fresh := uint(rand.IntN(1_000_000_000) + 1_000_000)

	now := time.Now().Truncate(time.Microsecond)
	records := []*JobHistory{
		{JobID: uuid.NewString(), SceneID: active.SceneID, Phase: phase, CreatedAt: now, IsRetryable: true},
		{JobID: uuid.NewString(), SceneID: finished.SceneID, Phase: phase, SceneTitle: "again", CreatedAt: now.Add(time.Microsecond), IsRetryable: true},
		{JobID: uuid.NewString(), SceneID: fresh, Phase: phase, SceneTitle: "fresh", CreatedAt: now.Add(2 * time.Microsecond), IsRetryable: true, ForceTarget: "markers"},
	}
	if err := repo.CreatePendingIfNoActive(records); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Where("phase = ? AND status = ?", phase, JobStatusPending).Delete(&JobHistory{}) })

	var rows []JobHistory
	if err := db.Where("phase = ? AND status = ?", phase, JobStatusPending).Order("created_at").Find(&rows).Error; err != nil {
		t.Fatal(err)
	}
	if len(rows) != 2 || rows[0].SceneID != finished.SceneID || rows[1].SceneID != fresh {
		t.Fatalf("pending rows %+v, want the finished scene and the fresh one (the active one skipped)", rows)
	}
	r := rows[1]
	if r.SceneTitle != "fresh" || r.ForceTarget != "markers" || !r.IsRetryable || r.Priority != 0 ||
		!r.CreatedAt.Equal(now.Add(2*time.Microsecond)) || time.Since(r.StartedAt) > time.Minute {
		t.Fatalf("row %+v: fields not stored like CreatePending", r)
	}
	// a second run creates nothing more (the jobs are active now)
	again := []*JobHistory{{JobID: uuid.NewString(), SceneID: fresh, Phase: phase, CreatedAt: now, IsRetryable: true}}
	if err := repo.CreatePendingIfNoActive(again); err != nil {
		t.Fatal(err)
	}
	var count int64
	db.Model(&JobHistory{}).Where("phase = ? AND status = ?", phase, JobStatusPending).Count(&count)
	if count != 2 {
		t.Fatalf("%d pending jobs after a second run, want 2", count)
	}
}
