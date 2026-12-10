package core

import (
	"goonhub/internal/data"
	"sync"
	"sync/atomic"
	"time"

	"go.uber.org/zap"
)

// trashCleanupInterval is the time between two purges of the expired trash.
const trashCleanupInterval = 1 * time.Hour

// defaultTrashRetentionDays is used when the app settings cannot be read.
const defaultTrashRetentionDays = 7

// trashCleanupStopWait bounds how long Stop waits for the scene being deleted.
const trashCleanupStopWait = 30 * time.Second

// TrashCleanupWorker periodically and permanently deletes the scenes that stayed in the trash
// longer than the retention (app_settings.trash_retention_days). HardDeleteScene removes the
// scene and its files; the video of a scene under a read-only storage path is kept.
type TrashCleanupWorker struct {
	sceneService    *SceneService
	sceneRepo       data.SceneRepository
	appSettingsRepo data.AppSettingsRepository
	audit           AuditRecorder
	logger          *zap.Logger
	stopCh          chan struct{}
	stopOnce        sync.Once
	started         atomic.Bool
	done            chan struct{}
}

// NewTrashCleanupWorker creates a new trash cleanup worker.
func NewTrashCleanupWorker(
	sceneService *SceneService,
	sceneRepo data.SceneRepository,
	appSettingsRepo data.AppSettingsRepository,
	logger *zap.Logger,
) *TrashCleanupWorker {
	return &TrashCleanupWorker{
		sceneService:    sceneService,
		sceneRepo:       sceneRepo,
		appSettingsRepo: appSettingsRepo,
		logger:          logger.With(zap.String("component", "trash_cleanup_worker")),
		stopCh:          make(chan struct{}),
		done:            make(chan struct{}),
	}
}

// SetAuditor records each purge run in the audit log (one entry per run that deleted or
// failed to delete something).
func (w *TrashCleanupWorker) SetAuditor(a AuditRecorder) {
	w.audit = a
}

// Start purges the expired trash now, then every trashCleanupInterval until Stop.
func (w *TrashCleanupWorker) Start() {
	if !w.started.CompareAndSwap(false, true) {
		return
	}
	go func() {
		defer close(w.done)
		w.cleanup()

		ticker := time.NewTicker(trashCleanupInterval)
		defer ticker.Stop()
		for {
			select {
			case <-w.stopCh:
				w.logger.Info("Trash cleanup worker stopped")
				return
			case <-ticker.C:
				w.cleanup()
			}
		}
	}()
}

// Stop ends the loop and waits for a running purge to finish. Safe to call more than once,
// and does nothing when the worker was never started.
func (w *TrashCleanupWorker) Stop() {
	w.stopOnce.Do(func() { close(w.stopCh) })
	if !w.started.Load() {
		return
	}
	select {
	case <-w.done:
	case <-time.After(trashCleanupStopWait):
		w.logger.Warn("Trash cleanup worker did not stop in time", zap.Duration("wait", trashCleanupStopWait))
	}
}

// retentionDays returns the trash retention in days.
func (w *TrashCleanupWorker) retentionDays() int {
	if w.appSettingsRepo == nil {
		return defaultTrashRetentionDays
	}
	settings, err := w.appSettingsRepo.Get()
	if err != nil || settings == nil {
		return defaultTrashRetentionDays
	}
	return settings.TrashRetentionDays
}

// cleanup permanently deletes the trashed scenes older than the retention.
func (w *TrashCleanupWorker) cleanup() {
	retentionDays := w.retentionDays()
	// A retention below one day would purge the whole trash at once: never act on it.
	if retentionDays < 1 {
		w.logger.Warn("Trash retention below one day, skipping the trash cleanup",
			zap.Int("retention_days", retentionDays),
		)
		return
	}

	expiredScenes, err := w.sceneRepo.GetExpiredTrashScenes(retentionDays)
	if err != nil {
		w.logger.Error("Failed to get expired trash scenes", zap.Error(err))
		return
	}
	if len(expiredScenes) == 0 {
		w.logger.Debug("No expired trash scenes to clean up")
		return
	}

	w.logger.Info("Found expired trash scenes to clean up",
		zap.Int("count", len(expiredScenes)),
		zap.Int("retention_days", retentionDays),
	)

	deleted := 0
	var run trashPurgeRun
	defer func() { w.recordRun(&run, retentionDays, len(expiredScenes)) }()
	for _, scene := range expiredScenes {
		select {
		case <-w.stopCh:
			w.logger.Info("Trash cleanup interrupted by shutdown",
				zap.Int("deleted", deleted),
				zap.Int("total_expired", len(expiredScenes)),
			)
			run.interrupted = true
			return
		default:
		}
		if err := w.sceneService.HardDeleteScene(scene.ID); err != nil {
			w.logger.Warn("Failed to hard delete expired scene",
				zap.Uint("scene_id", scene.ID),
				zap.String("title", scene.Title),
				zap.Error(err),
			)
			run.failedIDs = append(run.failedIDs, scene.ID)
			continue
		}
		deleted++
		run.deletedIDs = append(run.deletedIDs, scene.ID)
		run.titles = append(run.titles, scene.Title)
		run.bytes += scene.Size
		w.logger.Info("Permanently deleted expired scene",
			zap.Uint("scene_id", scene.ID),
			zap.String("title", scene.Title),
			zap.String("path", scene.StoredPath),
		)
	}

	w.logger.Info("Trash cleanup completed",
		zap.Int("deleted", deleted),
		zap.Int("total_expired", len(expiredScenes)),
	)
}

// trashPurgeRun is what one purge did (audit log).
type trashPurgeRun struct {
	deletedIDs  []uint
	titles      []string
	failedIDs   []uint
	bytes       int64
	interrupted bool
}

// trashPurgeTitlesKept bounds the titles kept in the audit entry of a run.
const trashPurgeTitlesKept = 20

// recordRun writes the audit entry of a purge run that deleted or failed something.
func (w *TrashCleanupWorker) recordRun(run *trashPurgeRun, retentionDays, expired int) {
	if w.audit == nil || (len(run.deletedIDs) == 0 && len(run.failedIDs) == 0) {
		return
	}
	titles := run.titles
	if len(titles) > trashPurgeTitlesKept {
		titles = titles[:trashPurgeTitlesKept]
	}
	w.audit.Record(AuditRecord{
		Action:       AuditActionTrashAutoPurge,
		ResourceType: "scene",
		Failed:       len(run.failedIDs) > 0 && len(run.deletedIDs) == 0,
		Details: map[string]any{
			"deleted":        len(run.deletedIDs),
			"scene_ids":      run.deletedIDs,
			"titles":         titles,
			"failed":         len(run.failedIDs),
			"failed_ids":     run.failedIDs,
			"size_bytes":     run.bytes,
			"expired":        expired,
			"retention_days": retentionDays,
			"interrupted":    run.interrupted,
		},
	})
}
