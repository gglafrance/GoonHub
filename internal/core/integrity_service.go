package core

import (
	"fmt"
	"sync"
	"time"

	"goonhub/internal/apperrors"
	"goonhub/internal/data"

	"go.uber.org/zap"
)

// IntegrityPhase is the job phase of the integrity check (docs/INTEGRITY_CHECK.md).
const IntegrityPhase = "integrity"

const (
	// integrityMaxPageLimit caps the page size of the integrity list
	integrityMaxPageLimit = 100
	// integrityMaxSceneIDs caps the scenes of a selection run
	integrityMaxSceneIDs = 5000
	// integrityStatWorkers bounds the parallel stats of a listed page (NFS round trips)
	integrityStatWorkers = 8
	// integrityManualPriority is the priority of a check launched for one scene (like the
	// per-scene phase triggers): it goes before the bulk runs
	integrityManualPriority = 1
)

// IntegrityQueuer queues integrity jobs (SceneProcessingService).
type IntegrityQueuer interface {
	SubmitPhaseTargets(phase, forceTarget string, scenes []data.Scene) *BulkPhaseResult
	SubmitPhaseWithForce(sceneID uint, phase string, priority int, forceTarget string) error
}

// IntegrityItem is a scene of the integrity list or the integrity of one scene. The check
// fields are nil for a scene never checked.
type IntegrityItem struct {
	data.IntegrityListRow
	// FileChanged: the file on disk no longer has the size or modification time it had when
	// checked (the result is stale, the scene counts as unchecked for a "missing" run)
	FileChanged bool `json:"file_changed"`
}

// IntegrityList is a page of the integrity list.
type IntegrityList struct {
	Items []IntegrityItem `json:"items"`
	Total int64           `json:"total"`
	Page  int             `json:"page"`
	Limit int             `json:"limit"`
}

// IntegrityRunRequest launches checks: on SceneIDs (a selection) or the library, the scenes of
// Scope (missing, all, non_ok, suspect), in Mode (quick, full).
type IntegrityRunRequest struct {
	Mode     string `json:"mode"`
	Scope    string `json:"scope"`
	SceneIDs []uint `json:"scene_ids"`
}

// IntegrityRunResult tells how many checks were queued.
type IntegrityRunResult struct {
	Mode      string `json:"mode"`
	Scope     string `json:"scope"`
	Targets   int    `json:"targets"`
	Submitted int    `json:"submitted"`
	Errors    int    `json:"errors"`
}

// IntegrityService reads the integrity check results and queues checks. It never touches a
// media file other than to stat it (list pages, one scene): the checks themselves run in the
// integrity job phase, which only reads the files.
type IntegrityService struct {
	repo      data.IntegrityRepository
	sceneRepo data.SceneRepository
	queuer    IntegrityQueuer
	logger    *zap.Logger
	// stat returns the size and modification time of a file (osStat; replaced in tests)
	stat func(path string) (int64, time.Time, error)
}

// NewIntegrityService creates the integrity service.
func NewIntegrityService(repo data.IntegrityRepository, sceneRepo data.SceneRepository, queuer IntegrityQueuer, logger *zap.Logger) *IntegrityService {
	return &IntegrityService{
		repo:      repo,
		sceneRepo: sceneRepo,
		queuer:    queuer,
		logger:    logger.With(zap.String("component", "integrity")),
		stat:      osStat,
	}
}

// Summary counts the live scenes per integrity status.
func (s *IntegrityService) Summary() (*data.IntegritySummary, error) {
	sum, err := s.repo.Summary()
	if err != nil {
		return nil, apperrors.NewInternalError("failed to count the integrity checks", err)
	}
	return sum, nil
}

// validIntegrityFilter reports whether f is a filter of the integrity list.
func validIntegrityFilter(f string) bool {
	switch f {
	case "", data.IntegrityFilterNonOK, data.IntegrityFilterUnchecked, data.IntegrityFilterChanged, data.IntegrityFilterSuspect:
		return true
	}
	for _, st := range data.IntegrityStatuses {
		if f == st {
			return true
		}
	}
	return false
}

// List returns a page of the integrity list, each checked row compared with its file on disk.
func (s *IntegrityService) List(filter data.IntegrityListFilter, page, limit int) (*IntegrityList, error) {
	if !validIntegrityFilter(filter.Status) {
		return nil, apperrors.NewValidationErrorWithField("status", "status must be ok, warning, corrupt, unreadable, non_ok, unchecked, changed or suspect")
	}
	if page < 1 {
		page = 1
	}
	if limit < 1 {
		limit = 20
	}
	if limit > integrityMaxPageLimit {
		limit = integrityMaxPageLimit
	}
	rows, total, err := s.repo.List(filter, page, limit)
	if err != nil {
		return nil, apperrors.NewInternalError("failed to list the integrity checks", err)
	}
	items := make([]IntegrityItem, len(rows))
	for i := range rows {
		items[i] = IntegrityItem{IntegrityListRow: rows[i]}
	}
	s.markChanged(items)
	return &IntegrityList{Items: items, Total: total, Page: page, Limit: limit}, nil
}

// markChanged stats the files of the checked items (bounded parallelism) and flags those that
// changed since their check.
func (s *IntegrityService) markChanged(items []IntegrityItem) {
	var wg sync.WaitGroup
	jobs := make(chan int)
	for w := 0; w < min(integrityStatWorkers, len(items)); w++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := range jobs {
				items[i].FileChanged = s.fileChanged(&items[i].IntegrityListRow)
			}
		}()
	}
	for i := range items {
		if items[i].Status != nil {
			jobs <- i
		}
	}
	close(jobs)
	wg.Wait()
}

// fileChanged compares a checked row with its file: a different size or modification time (or
// a file now missing while it was readable) means the result is stale.
func (s *IntegrityService) fileChanged(row *data.IntegrityListRow) bool {
	if row.Status == nil {
		return false
	}
	if row.SceneSize > 0 && row.FileSize != nil && *row.FileSize != row.SceneSize {
		return true
	}
	if row.StoredPath == "" || s.stat == nil {
		return false
	}
	size, mod, err := s.stat(row.StoredPath)
	if err != nil {
		// Unreadable before and still unreadable: not a change
		return row.FileSize != nil
	}
	if row.FileSize == nil {
		return true // it can be read now
	}
	if size != *row.FileSize {
		return true
	}
	return row.FileModTime != nil && !mod.UTC().Truncate(time.Microsecond).Equal(row.FileModTime.UTC().Truncate(time.Microsecond))
}

// GetForScene returns the integrity of one scene (check fields nil when never checked).
func (s *IntegrityService) GetForScene(sceneID uint) (*IntegrityItem, error) {
	scene, err := s.sceneRepo.GetByID(sceneID)
	if err != nil {
		return nil, apperrors.NewNotFoundErrorWithCause("scene", sceneID, err)
	}
	item := &IntegrityItem{IntegrityListRow: data.IntegrityListRow{
		SceneID:    scene.ID,
		Title:      scene.Title,
		StoredPath: scene.StoredPath,
		SceneSize:  scene.Size,
		Duration:   scene.Duration,
	}}
	rec, err := s.repo.GetBySceneID(sceneID)
	if err != nil {
		return nil, apperrors.NewInternalError("failed to read the integrity check", err)
	}
	if rec != nil {
		status, mode := rec.Status, rec.Mode
		errorCount := rec.ErrorCount
		summary, excerpt := rec.Summary, rec.ErrorExcerpt
		decoded, expected := rec.DecodedSeconds, rec.ExpectedSeconds
		checkedAt, took := rec.CheckedAt, rec.CheckDurationMs
		item.Status, item.Mode, item.ErrorCount = &status, &mode, &errorCount
		item.Summary, item.ErrorExcerpt = &summary, &excerpt
		item.DecodedSeconds, item.ExpectedSeconds = &decoded, &expected
		item.FileSize, item.FileModTime = rec.FileSize, rec.FileModTime
		item.CheckedAt, item.CheckDurationMs = &checkedAt, &took
		item.FileChanged = s.fileChanged(&item.IntegrityListRow)
	}
	return item, nil
}

// normalizeIntegrityMode validates a check mode ("" = quick).
func normalizeIntegrityMode(mode string) (string, error) {
	switch mode {
	case "", "quick":
		return "quick", nil
	case "full":
		return "full", nil
	}
	return "", apperrors.NewValidationErrorWithField("mode", "mode must be quick or full")
}

// CheckScene queues a check of one scene, before the bulk runs.
func (s *IntegrityService) CheckScene(sceneID uint, mode string) (string, error) {
	mode, err := normalizeIntegrityMode(mode)
	if err != nil {
		return "", err
	}
	if _, err := s.sceneRepo.GetByID(sceneID); err != nil {
		return "", apperrors.NewNotFoundErrorWithCause("scene", sceneID, err)
	}
	if err := s.queuer.SubmitPhaseWithForce(sceneID, IntegrityPhase, integrityManualPriority, mode); err != nil {
		return "", apperrors.NewInternalError("failed to queue the integrity check", err)
	}
	s.logger.Info("Integrity check queued", zap.Uint("scene_id", sceneID), zap.String("mode", mode))
	return mode, nil
}

// Run queues the checks of a scope, on a selection or the library. Nothing is ever queued
// automatically: this is called by an admin action only.
func (s *IntegrityService) Run(req IntegrityRunRequest) (*IntegrityRunResult, error) {
	mode, err := normalizeIntegrityMode(req.Mode)
	if err != nil {
		return nil, err
	}
	scope := req.Scope
	switch scope {
	case "":
		scope = data.IntegrityScopeMissing
		if len(req.SceneIDs) > 0 {
			scope = data.IntegrityScopeAll
		}
	case data.IntegrityScopeMissing, data.IntegrityScopeAll, data.IntegrityScopeNonOK, data.IntegrityScopeSuspect:
	default:
		return nil, apperrors.NewValidationErrorWithField("scope", "scope must be missing, all, non_ok or suspect")
	}
	if len(req.SceneIDs) > integrityMaxSceneIDs {
		return nil, apperrors.NewValidationErrorWithField("scene_ids", fmt.Sprintf("scene_ids must not exceed %d items", integrityMaxSceneIDs))
	}
	var ids []uint
	if req.SceneIDs != nil {
		ids = req.SceneIDs
	}
	targets, err := s.repo.TargetScenes(scope, ids)
	if err != nil {
		return nil, apperrors.NewInternalError("failed to list the scenes to check", err)
	}
	res := &IntegrityRunResult{Mode: mode, Scope: scope, Targets: len(targets)}
	if len(targets) > 0 {
		bulk := s.queuer.SubmitPhaseTargets(IntegrityPhase, mode, targets)
		res.Submitted, res.Errors = bulk.Submitted, bulk.Errors
	}
	s.logger.Info("Integrity checks queued",
		zap.String("mode", mode),
		zap.String("scope", scope),
		zap.Int("selected", len(req.SceneIDs)),
		zap.Int("submitted", res.Submitted),
		zap.Int("errors", res.Errors),
	)
	return res, nil
}
