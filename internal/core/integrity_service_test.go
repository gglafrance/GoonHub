package core

import (
	"errors"
	"testing"
	"time"

	"goonhub/internal/apperrors"
	"goonhub/internal/data"
	"goonhub/internal/mocks"

	"go.uber.org/mock/gomock"
	"go.uber.org/zap"
)

// fakeIntegrityQueuer records what the service queues.
type fakeIntegrityQueuer struct {
	targets     []data.Scene
	forceTarget string
	single      []uint
	priority    int
	err         error
}

func (q *fakeIntegrityQueuer) SubmitPhaseTargets(phase, forceTarget string, scenes []data.Scene) *BulkPhaseResult {
	q.targets = append(q.targets, scenes...)
	q.forceTarget = forceTarget
	return &BulkPhaseResult{Submitted: len(scenes)}
}

func (q *fakeIntegrityQueuer) SubmitPhaseWithForce(sceneID uint, phase string, priority int, forceTarget string) error {
	if phase != IntegrityPhase {
		return errors.New("wrong phase " + phase)
	}
	q.single = append(q.single, sceneID)
	q.priority = priority
	q.forceTarget = forceTarget
	return q.err
}

func newIntegrityTestService(t *testing.T) (*IntegrityService, *mocks.MockIntegrityRepository, *mocks.MockSceneRepository, *fakeIntegrityQueuer) {
	t.Helper()
	ctrl := gomock.NewController(t)
	repo := mocks.NewMockIntegrityRepository(ctrl)
	scenes := mocks.NewMockSceneRepository(ctrl)
	q := &fakeIntegrityQueuer{}
	return NewIntegrityService(repo, scenes, q, zap.NewNop()), repo, scenes, q
}

func TestIntegrityServiceRunValidation(t *testing.T) {
	svc, _, _, _ := newIntegrityTestService(t)
	for _, req := range []IntegrityRunRequest{
		{Mode: "deep"},
		{Mode: "quick", Scope: "everything"},
		{Mode: "quick", SceneIDs: make([]uint, integrityMaxSceneIDs+1)},
	} {
		if _, err := svc.Run(req); !apperrors.IsValidation(err) {
			t.Errorf("%+v: err = %v, want a validation error", req, err)
		}
	}
}

func TestIntegrityServiceRunScopes(t *testing.T) {
	svc, repo, _, q := newIntegrityTestService(t)

	// Library run: default scope missing, default mode quick
	repo.EXPECT().TargetScenes(data.IntegrityScopeMissing, nil).Return([]data.Scene{{ID: 1}, {ID: 2}}, nil)
	res, err := svc.Run(IntegrityRunRequest{})
	if err != nil {
		t.Fatal(err)
	}
	if res.Mode != "quick" || res.Scope != "missing" || res.Targets != 2 || res.Submitted != 2 || q.forceTarget != "quick" {
		t.Fatalf("library run: %+v (force target %q)", res, q.forceTarget)
	}

	// Selection: default scope all, full mode
	repo.EXPECT().TargetScenes(data.IntegrityScopeAll, []uint{5, 6}).Return([]data.Scene{{ID: 5}}, nil)
	res, err = svc.Run(IntegrityRunRequest{Mode: "full", SceneIDs: []uint{5, 6}})
	if err != nil {
		t.Fatal(err)
	}
	if res.Scope != "all" || res.Submitted != 1 || q.forceTarget != "full" {
		t.Fatalf("selection run: %+v", res)
	}

	// Nothing to check: nothing queued
	repo.EXPECT().TargetScenes(data.IntegrityScopeNonOK, nil).Return(nil, nil)
	before := len(q.targets)
	if res, err = svc.Run(IntegrityRunRequest{Scope: "non_ok"}); err != nil || res.Submitted != 0 || len(q.targets) != before {
		t.Fatalf("empty run: %+v, %v", res, err)
	}
}

func TestIntegrityServiceCheckScene(t *testing.T) {
	svc, _, scenes, q := newIntegrityTestService(t)
	scenes.EXPECT().GetByID(uint(3)).Return(&data.Scene{ID: 3}, nil)
	mode, err := svc.CheckScene(3, "")
	if err != nil || mode != "quick" || len(q.single) != 1 || q.single[0] != 3 || q.priority != integrityManualPriority {
		t.Fatalf("check scene: mode %q err %v queued %v priority %d", mode, err, q.single, q.priority)
	}
	scenes.EXPECT().GetByID(uint(4)).Return(nil, errors.New("record not found"))
	if _, err := svc.CheckScene(4, "full"); !apperrors.IsNotFound(err) {
		t.Fatalf("missing scene: %v", err)
	}
	if _, err := svc.CheckScene(3, "bogus"); !apperrors.IsValidation(err) {
		t.Fatalf("bad mode: %v", err)
	}
}

func TestIntegrityServiceListMarksChangedFiles(t *testing.T) {
	svc, repo, _, _ := newIntegrityTestService(t)
	mod := time.Date(2026, 5, 1, 12, 0, 0, 0, time.UTC)
	files := map[string]struct {
		size int64
		mod  time.Time
		err  error
	}{
		"/same.mp4":     {size: 100, mod: mod},
		"/touched.mp4":  {size: 100, mod: mod.Add(time.Hour)},
		"/gone.mp4":     {err: errors.New("no such file")},
		"/readable.mp4": {size: 50, mod: mod},
	}
	svc.stat = func(path string) (int64, time.Time, error) {
		f := files[path]
		return f.size, f.mod, f.err
	}
	rows := []data.IntegrityListRow{
		{SceneID: 1, StoredPath: "/same.mp4", SceneSize: 100, Status: ptr("ok"), FileSize: ptr(int64(100)), FileModTime: &mod},
		{SceneID: 2, StoredPath: "/touched.mp4", SceneSize: 100, Status: ptr("ok"), FileSize: ptr(int64(100)), FileModTime: &mod},
		{SceneID: 3, StoredPath: "/gone.mp4", SceneSize: 100, Status: ptr("ok"), FileSize: ptr(int64(100)), FileModTime: &mod},
		{SceneID: 4, StoredPath: "/readable.mp4", Status: ptr("unreadable")},
		{SceneID: 5, StoredPath: "/same.mp4", SceneSize: 200, Status: ptr("ok"), FileSize: ptr(int64(100)), FileModTime: &mod},
		{SceneID: 6, StoredPath: "/gone.mp4"}, // never checked
	}
	repo.EXPECT().List(data.IntegrityListFilter{Status: ""}, 1, integrityMaxPageLimit).Return(rows, int64(6), nil)
	list, err := svc.List(data.IntegrityListFilter{}, 0, 500)
	if err != nil {
		t.Fatal(err)
	}
	want := map[uint]bool{1: false, 2: true, 3: true, 4: true, 5: true, 6: false}
	for _, it := range list.Items {
		if it.FileChanged != want[it.SceneID] {
			t.Errorf("scene %d: file_changed = %v, want %v", it.SceneID, it.FileChanged, want[it.SceneID])
		}
	}
	if list.Limit != integrityMaxPageLimit || list.Page != 1 || list.Total != 6 {
		t.Fatalf("paging: %+v", list)
	}
	if _, err := svc.List(data.IntegrityListFilter{Status: "bogus"}, 1, 10); !apperrors.IsValidation(err) {
		t.Fatalf("bad filter: %v", err)
	}
}

func TestIntegrityServiceGetForScene(t *testing.T) {
	svc, repo, scenes, _ := newIntegrityTestService(t)
	svc.stat = func(string) (int64, time.Time, error) { return 10, time.Unix(0, 0), nil }
	scenes.EXPECT().GetByID(uint(9)).Return(&data.Scene{ID: 9, Title: "t", StoredPath: "/a.mp4", Size: 10}, nil).Times(2)
	repo.EXPECT().GetBySceneID(uint(9)).Return(nil, nil)
	item, err := svc.GetForScene(9)
	if err != nil || item.Status != nil || item.Title != "t" {
		t.Fatalf("unchecked: %+v, %v", item, err)
	}
	checked := time.Now()
	modTime := time.Unix(0, 0).UTC()
	repo.EXPECT().GetBySceneID(uint(9)).Return(&data.SceneIntegrityCheck{SceneID: 9, Status: "corrupt", Mode: "full", ErrorCount: 2, Summary: "s", FileSize: ptr(int64(10)), FileModTime: &modTime, CheckedAt: checked}, nil)
	item, err = svc.GetForScene(9)
	if err != nil || item.Status == nil || *item.Status != "corrupt" || *item.Mode != "full" || *item.ErrorCount != 2 || item.FileChanged {
		t.Fatalf("checked: %+v, %v", item, err)
	}
}
