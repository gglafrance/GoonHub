package data

import (
	"testing"
	"time"
)

// A heartbeat and a hand-over apply the compare-and-set of every lease in one statement.
func TestLeaseBatches(t *testing.T) {
	db := importTestDB(t)
	repo := NewJobLeaseRepository(db)
	w, other := leaseTestWorker(t, db), leaseTestWorker(t, db)
	phase := leaseTestPhase()
	now := time.Now().Truncate(time.Millisecond)

	first, second := leaseTestJob(t, db, phase, 0, now), leaseTestJob(t, db, phase, 0, now)
	if pending, err := repo.PendingPhases([]string{phase, phase + "-none"}); err != nil || len(pending) != 1 || !pending[phase] {
		t.Fatalf("pending %v %v", pending, err)
	}
	if _, err := repo.ClaimForWorker(claimFilter(phase, w, 2), now); err != nil {
		t.Fatal(err)
	}
	theirs := leaseTestJob(t, db, phase, 0, now)
	if _, err := repo.ClaimForWorker(claimFilter(phase, other, 1), now); err != nil {
		t.Fatal(err)
	}

	expires := now.Add(5 * time.Minute)
	set, err := repo.HandOverLeases(w.ID, now, expires, []LeaseHandOver{
		{JobID: first.JobID, Generation: 1, Params: []byte(`{"a": 1}`)},
		{JobID: second.JobID, Generation: 2, Params: []byte(`{"a": 2}`)},
		{JobID: theirs.JobID, Generation: 1, Params: []byte(`{"a": 3}`)},
	})
	if err != nil || len(set) != 1 || !set.Has(first.JobID, 1) {
		t.Fatalf("handed over %v %v", set, err)
	}
	if got := reloadJob(t, db, first.ID); got.LeaseParams == nil || got.LeaseExpiresAt == nil || !got.LeaseExpiresAt.Equal(expires) {
		t.Fatalf("handed over job %+v", got)
	}
	for _, id := range []uint{second.ID, theirs.ID} {
		if got := reloadJob(t, db, id); got.LeaseParams != nil || got.LeaseExpiresAt.Equal(expires) {
			t.Fatalf("a lost lease was changed: %+v", got)
		}
	}
	if set, err := repo.HandOverLeases(w.ID, now, expires, nil); err != nil || len(set) != 0 {
		t.Fatalf("nothing to hand over: %v %v", set, err)
	}

	beat := func(at time.Time, notBefore time.Time, jobs ...LeaseProgress) LeaseSet {
		t.Helper()
		set, err := repo.RenewLeases(LeaseRenewals{WorkerID: w.ID, Now: at, ExpiresAt: at.Add(time.Minute), NotBefore: notBefore, Jobs: jobs})
		if err != nil {
			t.Fatal(err)
		}
		return set
	}
	at := now.Add(10 * time.Second)
	set = beat(at, now.Add(-time.Hour),
		LeaseProgress{JobID: first.JobID, Generation: 1, Progress: 140, Stage: "computing", InputMode: "indirect"},
		LeaseProgress{JobID: second.JobID, Generation: 1, Progress: 10},
		LeaseProgress{JobID: second.JobID, Generation: 1, Progress: 30, Stage: "uploading"},
		LeaseProgress{JobID: second.JobID, Generation: 7},
		LeaseProgress{JobID: theirs.JobID, Generation: 1},
		LeaseProgress{JobID: "unknown", Generation: 1})
	if len(set) != 2 || !set.Has(first.JobID, 1) || !set.Has(second.JobID, 1) {
		t.Fatalf("renewed %v", set)
	}
	a, b := reloadJob(t, db, first.ID), reloadJob(t, db, second.ID)
	if a.Progress != 100 || *a.WorkerStage != "computing" || *a.InputMode != "indirect" || !a.LeaseExpiresAt.Equal(at.Add(time.Minute)) || !a.LastHeartbeatAt.Equal(at) {
		t.Fatalf("first %+v", a)
	}
	if b.Progress != 30 || *b.WorkerStage != "uploading" || b.InputMode != nil {
		t.Fatalf("second %+v", b)
	}
	// empty values keep what is stored
	beat(at.Add(time.Second), now.Add(-time.Hour), LeaseProgress{JobID: first.JobID, Generation: 1})
	if a := reloadJob(t, db, first.ID); a.Progress != 100 || *a.WorkerStage != "computing" || *a.InputMode != "indirect" {
		t.Fatalf("values lost: %+v", a)
	}
	if set := beat(at, now.Add(time.Hour), LeaseProgress{JobID: first.JobID, Generation: 1}); len(set) != 0 {
		t.Fatal("renewed a job older than the maximum age")
	}

	running, expired, err := repo.RemoteLeaseCounts(at.Add(2 * time.Minute))
	if err != nil || running < 3 || expired < 3 {
		t.Fatalf("running %d expired %d %v", running, expired, err)
	}
	if _, expired, _ := repo.RemoteLeaseCounts(now.Add(-time.Hour)); expired != 0 {
		t.Fatalf("%d leases expired an hour ago", expired)
	}
}
