package workers

import (
	"context"
	"net/http/httptest"
	"testing"
	"time"

	"goonhub/internal/data"
	"goonhub/pkg/workerproto"
)

// countingLeases counts the reads of the loops.
type countingLeases struct {
	data.JobLeaseRepository
	counts, lists, claims int
}

func (c *countingLeases) RemoteLeaseCounts(now time.Time) (int64, int64, error) {
	c.counts++
	return c.JobLeaseRepository.RemoteLeaseCounts(now)
}

func (c *countingLeases) ListRemoteRunning(id uint) ([]data.JobHistory, error) {
	c.lists++
	return c.JobLeaseRepository.ListRemoteRunning(id)
}

func (c *countingLeases) ClaimForWorker(f data.LeaseClaimFilter, now time.Time) ([]data.JobHistory, error) {
	c.claims++
	return c.JobLeaseRepository.ClaimForWorker(f, now)
}

// countingWorkers counts the lists of the push dispatcher.
type countingWorkers struct {
	data.WorkerRepository
	lists int
}

func (c *countingWorkers) List() ([]data.Worker, error) {
	c.lists++
	return c.WorkerRepository.List()
}

func (e *testEnv) endRemoteJobs() {
	e.t.Helper()
	if err := e.db.Exec(`UPDATE job_history SET status = 'cancelled' WHERE status IN ('pending', 'running')`).Error; err != nil {
		e.t.Fatal(err)
	}
}

// The expiry sweep reads nothing while no job is leased, and sees a lease taken later.
func TestSweepReadsNothingWithoutLeases(t *testing.T) {
	e := newTestEnv(t)
	e.endRemoteJobs()
	leases := &countingLeases{JobLeaseRepository: e.svc.Leases}
	e.svc.Leases = leases
	for range 5 {
		e.svc.SweepExpired()
	}
	if leases.counts != 1 {
		t.Fatalf("%d reads without a lease", leases.counts)
	}
	w, _ := e.worker(workerproto.Capabilities{})
	// nothing pending: one probe, no claim
	leases.lists = 0
	if out, err := e.svc.ClaimFor(w, map[workerproto.Phase]int{"sprites": 1, "fingerprint": 1}); err != nil || len(out) != 0 || leases.claims != 0 || leases.lists != 0 {
		t.Fatalf("idle claim: %v %v, %d claims, %d lists", out, err, leases.claims, leases.lists)
	}
	j := e.pending(e.scene(""), workerproto.PhaseSprites)
	e.claimJob(w, j)
	e.svc.SweepExpired()
	e.svc.SweepExpired()
	if leases.counts != 3 {
		t.Fatalf("%d reads with a lease", leases.counts)
	}
	e.clock.Advance(2 * time.Minute)
	if requeued, _ := e.svc.SweepExpired(); requeued != 1 || e.job(j.JobID).Status != data.JobStatusPending {
		t.Fatalf("expired lease not requeued (%d)", requeued)
	}
	// a server started with leases in the database sees them
	e.claimJob(w, j)
	restarted := e.newService(e.svc.Settings())
	e.clock.Advance(2 * time.Minute)
	if requeued, _ := restarted.SweepExpired(); requeued != 1 {
		t.Fatalf("lease of the previous run not requeued (%d)", requeued)
	}
}

// The push dispatcher reads nothing while no worker is a push worker, and sees one registered later.
func TestPushDispatcherReadsNothingWithoutPushWorkers(t *testing.T) {
	e := newTestEnv(t)
	if err := e.db.Exec(`UPDATE workers SET enabled = FALSE`).Error; err != nil {
		t.Fatal(err)
	}
	workers := &countingWorkers{WorkerRepository: e.svc.Workers}
	e.svc.Workers = workers
	d := NewPushDispatcher(e.svc, nil)
	pull, _ := e.worker(workerproto.Capabilities{})
	for range 5 {
		d.DispatchOnce(context.Background())
		e.svc.touch(pull, nil)
	}
	if workers.lists != 1 {
		t.Fatalf("%d reads without a push worker", workers.lists)
	}
	fake := &fakePushWorker{token: "push-secret", accepting: true, assignOK: true, free: map[workerproto.Phase]int{"sprites": 1}}
	srv := httptest.NewServer(fake)
	defer srv.Close()
	e.pushWorker(fake, srv.URL)
	j := e.pending(e.scene(""), workerproto.PhaseSprites)
	for i := 0; i < 5 && e.job(j.JobID).Status == data.JobStatusPending; i++ {
		d.DispatchOnce(context.Background())
	}
	if got := e.job(j.JobID); got.Status != data.JobStatusRunning {
		t.Fatalf("push worker registered later not served: %+v", got)
	}
}
