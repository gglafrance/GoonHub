package core

import (
	"errors"
	"testing"
	"time"

	"goonhub/internal/data"

	"go.uber.org/mock/gomock"
)

func TestFeederPendingProbe(t *testing.T) {
	feeder, repo, _ := newTestFeeder(t)
	now := time.Unix(1_000_000, 0)
	feeder.now = func() time.Time { return now }
	phases := []string{"metadata", "sprites"}

	if !feeder.mayHavePending("sprites") {
		t.Fatal("without a probe every phase claims")
	}

	repo.EXPECT().PendingPhases(phases).Return(map[string]bool{"metadata": true}, nil)
	feeder.probePending(phases)
	if !feeder.mayHavePending("metadata") || feeder.mayHavePending("sprites") {
		t.Fatal("the probe of the poll decides")
	}

	// a feeder that runs late (busy with the previous poll) does not trust an old probe
	now = now.Add(feeder.pollInterval/4 + time.Millisecond)
	if !feeder.mayHavePending("sprites") {
		t.Fatal("a stale probe must not skip a claim")
	}

	repo.EXPECT().PendingPhases(phases).Return(nil, errors.New("db down"))
	feeder.probePending(phases)
	if !feeder.mayHavePending("sprites") {
		t.Fatal("a failed probe must not skip a claim")
	}
}

func TestFeedPhaseSkipsClaimWhenProbeFoundNothing(t *testing.T) {
	feeder, repo, _ := newTestFeeder(t)
	phases := []string{"metadata", "thumbnail"}
	repo.EXPECT().PendingPhases(phases).Return(map[string]bool{"thumbnail": true}, nil)
	feeder.probePending(phases)

	// metadata: nothing pending, no claim (gomock fails on an unexpected ClaimPendingJobs)
	feeder.feedPhase("metadata")

	repo.EXPECT().ClaimPendingJobs("thumbnail", gomock.Any(), gomock.Any()).Return([]data.JobHistory{}, nil)
	feeder.feedPhase("thumbnail")
}
