package core

import (
	"context"
	"strings"
	"testing"

	"goonhub/internal/config"
	"goonhub/internal/data"
	"goonhub/pkg/integrity"
)

type nopIntegrityStore struct{}

func (nopIntegrityStore) Upsert(*data.SceneIntegrityCheck) error { return nil }

type nopIntegrityChecker struct{}

func (nopIntegrityChecker) Check(context.Context, string, integrity.Options) (*integrity.Result, error) {
	return &integrity.Result{Status: integrity.StatusOK, Mode: integrity.ModeQuick}, nil
}

// The feeder builds integrity jobs for the integrity pool; a scene without metadata is fine
// (the check needs none).
func TestSubmitJobToPool_Integrity(t *testing.T) {
	feeder, _, _ := newTestFeeder(t)
	job := data.JobHistory{JobID: "integrity-1", SceneID: 1, Phase: "integrity", ForceTarget: "full"}
	scene := &data.Scene{ID: 1, Duration: 0, StoredPath: "/m/a.mp4"}

	if err := feeder.submitJobToPool(job, scene); err == nil || !strings.Contains(err.Error(), "not configured") {
		t.Fatalf("without a store and a checker: %v", err)
	}

	feeder.SetIntegrity(nopIntegrityStore{}, nopIntegrityChecker{})
	feeder.poolManager.Start()
	defer feeder.poolManager.Stop()
	feeder.poolManager.SetIntegrityConfig(config.IntegrityConfig{Workers: 2})
	if got := feeder.poolManager.GetBasePoolConfig().IntegrityWorkers; got != 2 {
		t.Fatalf("integrity workers = %d, want the configured 2", got)
	}
	if err := feeder.submitJobToPool(job, scene); err != nil {
		t.Fatalf("submit: %v", err)
	}
	// A second submission of the same scene is a duplicate of the job in the pool (queued or
	// already running)
	dup := data.JobHistory{JobID: "integrity-2", SceneID: 1, Phase: "integrity"}
	if err := feeder.submitJobToPool(dup, scene); err == nil {
		if _, ok := feeder.poolManager.GetJob("integrity-1"); ok {
			t.Fatal("duplicate integrity job accepted while the first one is in the pool")
		}
	}
}
