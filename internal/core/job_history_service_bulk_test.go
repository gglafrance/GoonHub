package core

import (
	"testing"
	"time"

	"goonhub/internal/config"
	"goonhub/internal/core/processing"
	"goonhub/internal/data"
	"goonhub/internal/mocks"

	"go.uber.org/mock/gomock"
	"go.uber.org/zap"
)

func TestCreatePendingJobs_RecordsLikeCreatePendingJob(t *testing.T) {
	repo := mocks.NewMockJobHistoryRepository(gomock.NewController(t))
	svc := NewJobHistoryService(repo, config.ProcessingConfig{}, zap.NewNop())

	var batches [][]*data.JobHistory
	repo.EXPECT().CreatePendingIfNoActive(gomock.Any()).DoAndReturn(func(records []*data.JobHistory) error {
		batches = append(batches, records)
		return nil
	}).Times(2)

	specs := make([]processing.PendingJobSpec, 500)
	for i := range specs {
		specs[i] = processing.PendingJobSpec{JobID: "j", SceneID: uint(i + 1), SceneTitle: "t", Phase: "sprites", ForceTarget: "f"}
	}
	if err := svc.CreatePendingJobs(specs); err != nil {
		t.Fatal(err)
	}
	if err := svc.CreatePendingJobs(specs[:10]); err != nil {
		t.Fatal(err)
	}

	var prev time.Time
	for _, batch := range batches {
		for _, r := range batch {
			if r.Status != data.JobStatusPending || !r.IsRetryable || r.Priority != 0 || r.SceneTitle != "t" ||
				r.Phase != "sprites" || r.ForceTarget != "f" || r.JobID != "j" {
				t.Fatalf("record %+v", r)
			}
			if !r.CreatedAt.After(prev) || r.CreatedAt.Truncate(time.Microsecond) != r.CreatedAt {
				t.Fatalf("creation times must strictly increase at microsecond precision: %v after %v", r.CreatedAt, prev)
			}
			prev = r.CreatedAt
		}
	}
	if time.Since(prev) > time.Minute || time.Until(prev) > time.Second {
		t.Fatalf("creation time %v is not now", prev)
	}
}
