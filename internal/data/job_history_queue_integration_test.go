package data

import (
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

// Integration tests of the job history lists, retries and pending jobs, on the disposable import
// test database (GOONHUB_TEST_IMPORT_POSTGRES_DSN). The jobs of the tests have their own phase:
// the other rows of the table are ignored.

func jobIDsOf(jobs []JobHistory, phase string) []uint {
	out := []uint{}
	for _, j := range jobs {
		if j.Phase == phase {
			out = append(out, j.ID)
		}
	}
	return out
}

func wantJobs(t *testing.T, what string, got []uint, want ...*JobHistory) {
	t.Helper()
	ids := []uint{}
	for _, j := range want {
		ids = append(ids, j.ID)
	}
	if !slices.Equal(got, ids) {
		t.Fatalf("%s = %v, want %v", what, got, ids)
	}
}

func TestJobHistoryLists(t *testing.T) {
	db := importTestDB(t)
	repo := NewJobHistoryRepository(db)
	phase := claimTestPhase()
	job := func(status string, age time.Duration) *JobHistory {
		return createBulkTestJob(t, db, phase, bulkTestJob{status: status, age: age, isRetryable: true})
	}
	// Started in the future: before any other row of the database
	running := job(JobStatusRunning, -50*time.Hour)
	completed := job(JobStatusCompleted, -49*time.Hour)
	failed := job(JobStatusFailed, -48*time.Hour)
	pending := job(JobStatusPending, -47*time.Hour)
	old := job(JobStatusFailed, 2*time.Hour)
	recent := job(JobStatusFailed, time.Minute)

	page, total, err := repo.ListAll(1, 2, "")
	if err != nil {
		t.Fatal(err)
	}
	wantJobs(t, "first page, without the running jobs", jobIDsOf(page, phase), completed, failed)
	if total < 5 {
		t.Fatalf("total = %d, want at least the 5 jobs that are not running", total)
	}
	second, _, err := repo.ListAll(2, 2, "")
	if err != nil {
		t.Fatal(err)
	}
	if ids := jobIDsOf(second, phase); len(ids) == 0 || ids[0] != pending.ID {
		t.Fatalf("second page = %v, want %d first", ids, pending.ID)
	}
	onlyFailed, _, err := repo.ListAll(1, 1, JobStatusFailed)
	if err != nil {
		t.Fatal(err)
	}
	wantJobs(t, "failed jobs", jobIDsOf(onlyFailed, phase), failed)
	active, err := repo.ListActive()
	if err != nil {
		t.Fatal(err)
	}
	wantJobs(t, "active jobs", jobIDsOf(active, phase), running)

	last, err := repo.ListRecentFailed(100, time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	wantJobs(t, "failures of the last hour", jobIDsOf(last, phase), failed, recent)
	counts, err := repo.CountRecentFailedByPhase(3 * time.Hour)
	if err != nil || counts[phase] != 3 {
		t.Fatalf("failures of the last 3 hours = %d, %v (%d)", counts[phase], err, old.ID)
	}
	all, err := repo.GetFailedJobs()
	if err != nil {
		t.Fatal(err)
	}
	wantJobs(t, "every failed job, last first", jobIDsOf(all, phase), failed, recent, old)
	waiting, err := repo.CountPendingByPhase()
	if err != nil || waiting[phase] != 1 {
		t.Fatalf("pending = %d, %v", waiting[phase], err)
	}
}

func TestJobHistoryStatusAndRetries(t *testing.T) {
	db := importTestDB(t)
	repo := NewJobHistoryRepository(db)
	phase := claimTestPhase()
	past, future := time.Now().Add(-time.Minute), time.Now().Add(time.Hour)
	earlier := past.Add(-time.Hour)

	due := createBulkTestJob(t, db, phase, bulkTestJob{status: JobStatusFailed, retryAt: &past, isRetryable: true})
	first := createBulkTestJob(t, db, phase, bulkTestJob{status: JobStatusFailed, retryAt: &earlier, isRetryable: true})
	stopped := createBulkTestJob(t, db, phase, bulkTestJob{status: JobStatusFailed, retryAt: &past, isRetryable: true})
	createBulkTestJob(t, db, phase, bulkTestJob{status: JobStatusFailed, retryAt: &future, isRetryable: true})
	createBulkTestJob(t, db, phase, bulkTestJob{status: JobStatusFailed, isRetryable: true})
	createBulkTestJob(t, db, phase, bulkTestJob{status: JobStatusCompleted, retryAt: &past, isRetryable: true})
	retryable := func() []uint {
		t.Helper()
		jobs, err := repo.GetRetryableJobs()
		if err != nil {
			t.Fatal(err)
		}
		return jobIDsOf(jobs, phase)
	}
	if err := repo.MarkNotRetryable(stopped.JobID); err != nil {
		t.Fatal(err)
	}
	wantJobs(t, "jobs to retry now, the oldest first", retryable(), first, due)

	// A retry is planned later, then given up
	if err := repo.UpdateRetryInfo(first.JobID, 2, 5, &future); err != nil {
		t.Fatal(err)
	}
	wantJobs(t, "after planning a retry", retryable(), due)
	if err := repo.UpdateRetryInfo(due.JobID, 5, 5, nil); err != nil {
		t.Fatal(err)
	}
	wantJobs(t, "after the last retry", retryable())
	if j, err := repo.GetByJobID(first.JobID); err != nil || j.RetryCount != 2 || j.MaxRetries != 5 || j.NextRetryAt == nil {
		t.Fatalf("planned = %+v, %v", j, err)
	}

	// The end of a job keeps the error of before unless there is another one
	message, end := "broken", time.Now().UTC().Truncate(time.Microsecond)
	if err := repo.UpdateStatus(due.JobID, JobStatusFailed, &message, &end); err != nil {
		t.Fatal(err)
	}
	if err := repo.UpdateStatus(due.JobID, JobStatusCancelled, nil, nil); err != nil {
		t.Fatal(err)
	}
	j, err := repo.GetByJobID(due.JobID)
	if err != nil || j.Status != JobStatusCancelled || j.ErrorMessage == nil || *j.ErrorMessage != message || !j.CompletedAt.Equal(end) {
		t.Fatalf("job = %+v, %v", j, err)
	}
	if _, err := repo.GetByJobID(uuid.NewString()); !errors.Is(err, gorm.ErrRecordNotFound) {
		t.Fatalf("unknown job: %v", err)
	}
}

func TestJobHistoryPendingJobs(t *testing.T) {
	db := importTestDB(t)
	repo := NewJobHistoryRepository(db)
	phase := claimTestPhase()
	t.Cleanup(func() { db.Where("phase = ?", phase).Delete(&JobHistory{}) })

	records := []*JobHistory{
		{JobID: uuid.NewString(), SceneID: 1_000_001, Phase: phase, Status: JobStatusCompleted},
		{JobID: uuid.NewString(), SceneID: 1_000_002, Phase: phase},
	}
	if err := repo.CreateBatch(records); err != nil {
		t.Fatal(err)
	}
	for _, r := range records {
		if exists, err := repo.ExistsPendingOrRunning(r.SceneID, phase); err != nil || !exists {
			t.Fatalf("scene %d: a job is pending = %v, %v", r.SceneID, exists, err)
		}
	}
	// One active job per scene and phase
	if err := repo.CreatePending(&JobHistory{JobID: uuid.NewString(), SceneID: 1_000_001, Phase: phase}); err == nil {
		t.Fatal("a second pending job was created for the same scene and phase")
	}

	if err := repo.CancelPendingJob(records[0].JobID); err != nil {
		t.Fatal(err)
	}
	if exists, err := repo.ExistsPendingOrRunning(records[0].SceneID, phase); err != nil || exists {
		t.Fatalf("after the cancel: %v, %v", exists, err)
	}
	if err := repo.CancelPendingJob(records[0].JobID); err == nil {
		t.Fatal("a job that is not pending anymore was cancelled")
	}
	if j, err := repo.GetByJobID(records[0].JobID); err != nil || j.Status != JobStatusCancelled || j.CompletedAt == nil {
		t.Fatalf("cancelled = %+v, %v", j, err)
	}
	// The scene can be queued again
	if err := repo.CreatePending(&JobHistory{JobID: uuid.NewString(), SceneID: 1_000_001, Phase: phase}); err != nil {
		t.Fatal(err)
	}

	claimed, err := repo.ClaimPendingJobs(phase, 1, ClaimOptions{})
	if err != nil || len(claimed) != 1 || claimed[0].Status != JobStatusRunning {
		t.Fatalf("claimed = %+v, %v", claimed, err)
	}
	if exists, err := repo.ExistsPendingOrRunning(claimed[0].SceneID, phase); err != nil || !exists {
		t.Fatalf("a running job counts: %v, %v", exists, err)
	}
	if err := repo.CancelPendingJob(claimed[0].JobID); err == nil {
		t.Fatal("a running job was cancelled as a pending one")
	}
}
