package processing

import (
	"cmp"
	"context"
	"fmt"
	"goonhub/internal/config"
	"goonhub/internal/data"
	"goonhub/internal/jobs"
	"goonhub/internal/scenethumb"
	"os"
	"strings"
	"sync"
	"time"

	"go.uber.org/zap"
)

// phasePool is the worker pool of one phase
type phasePool struct {
	phase string
	*jobs.WorkerPool
}

// name is the phase as written in the logs
func (p phasePool) name() string {
	return strings.ReplaceAll(p.phase, "_", " ")
}

// PoolManager manages the worker pools for scene processing phases
type PoolManager struct {
	// pools holds one pool per phase, in the order they are started, stopped and searched. It
	// never changes after the creation; fingerprint is only there with duplication detection.
	pools                 []phasePool
	integrityConfig       config.IntegrityConfig
	integrityWorkersSaved bool // the integrity pool size comes from pool_config
	duplicationEnabled    bool
	mu                    sync.RWMutex
	config                config.ProcessingConfig
	qualityConfig         QualityConfig
	logger                *zap.Logger

	// resultHandler is called when a job completes
	resultHandler func(*jobs.WorkerPool)

	// fingerprintCommitter is the commit step of the fingerprint phase, shared by every
	// fingerprint job (local) and the remote complete handler
	fingerprintCommitter *jobs.FingerprintCommitter

	// Job scheduling: configured pool sizes (pool_config), per-phase worker overrides set by
	// the scheduler (quiet hours), and the limiter shared by all pools (global cap).
	baseWorkers     map[string]int
	workerOverrides map[string]int
	slotLimiter     *jobs.SlotLimiter

	// stopMigration ends the background rename of the old thumbnails (nil before Start)
	stopMigration context.CancelFunc
}

// NewPoolManager creates a new PoolManager with the given configuration
func NewPoolManager(
	cfg config.ProcessingConfig,
	logger *zap.Logger,
	poolConfigRepo data.PoolConfigRepository,
	processingConfigRepo data.ProcessingConfigRepository,
	duplicationCfg *config.DuplicationConfig,
) *PoolManager {
	metadataWorkers := cfg.MetadataWorkers
	thumbnailWorkers := cfg.ThumbnailWorkers
	spritesWorkers := cfg.SpritesWorkers
	animatedThumbnailsWorkers := positiveOr(cfg.AnimatedThumbnailsWorkers, 1)
	duplicationEnabled := duplicationCfg != nil && duplicationCfg.Enabled
	fingerprintWorkers := 0
	if duplicationEnabled {
		fingerprintWorkers = positiveOr(duplicationCfg.FingerprintWorkers, 1)
	}
	// Integrity check pool (docs/INTEGRITY_CHECK.md): 1 worker unless saved in pool_config;
	// SetIntegrityConfig applies the timeout and the configured size.
	integrityWorkers := 1
	integrityWorkersSaved := false

	// Check DB for persisted pool config overrides
	if poolConfigRepo != nil {
		if dbConfig, err := poolConfigRepo.Get(); err == nil && dbConfig != nil {
			metadataWorkers = dbConfig.MetadataWorkers
			thumbnailWorkers = dbConfig.ThumbnailWorkers
			spritesWorkers = dbConfig.SpritesWorkers
			animatedThumbnailsWorkers = positiveOr(dbConfig.AnimatedThumbnailsWorkers, animatedThumbnailsWorkers)
			fingerprintWorkers = positiveOr(dbConfig.FingerprintWorkers, fingerprintWorkers)
			integrityWorkers = positiveOr(dbConfig.IntegrityWorkers, integrityWorkers)
			integrityWorkersSaved = dbConfig.IntegrityWorkers > 0
			logger.Info("Loaded pool config from database",
				zap.Int("metadata_workers", metadataWorkers),
				zap.Int("thumbnail_workers", thumbnailWorkers),
				zap.Int("sprites_workers", spritesWorkers),
				zap.Int("animated_thumbnails_workers", animatedThumbnailsWorkers),
			)
		}
	}

	qualityConfig := loadQualityConfig(cfg, processingConfigRepo, logger)

	logger.Info("Initializing pool manager",
		zap.Int("metadata_workers", metadataWorkers),
		zap.Int("thumbnail_workers", thumbnailWorkers),
		zap.Int("sprites_workers", spritesWorkers),
		zap.Int("frame_interval", cfg.FrameInterval),
		zap.Int("max_frame_dimension_sm", qualityConfig.MaxFrameDimensionSm),
		zap.Int("max_frame_dimension_lg", qualityConfig.MaxFrameDimensionLg),
		zap.Int("frame_quality_sm", qualityConfig.FrameQualitySm),
		zap.Int("frame_quality_lg", qualityConfig.FrameQualityLg),
		zap.Int("frame_quality_sprites", qualityConfig.FrameQualitySprites),
		zap.Int("grid_cols", cfg.GridCols),
		zap.Int("grid_rows", cfg.GridRows),
		zap.String("sprite_dir", cfg.SpriteDir),
		zap.String("vtt_dir", cfg.VttDir),
		zap.String("thumbnail_dir", cfg.ThumbnailDir),
	)

	const queueBufferSize = 1000

	// One limiter shared by all pools enforces the optional global cap on running jobs.
	slotLimiter := jobs.NewSlotLimiter(0)
	baseWorkers := map[string]int{}
	var pools []phasePool
	addPool := func(phase string, workers int, timeout time.Duration) {
		pool := jobs.NewWorkerPool(workers, queueBufferSize)
		pool.SetLogger(logger.With(zap.String("pool", phase)))
		pool.SetSlotLimiter(slotLimiter)
		if timeout > 0 {
			pool.SetTimeout(timeout)
		}
		pools = append(pools, phasePool{phase, pool})
		baseWorkers[phase] = workers
	}
	addPool(data.PhaseMetadata, metadataWorkers, cfg.MetadataTimeout)
	addPool(data.PhaseThumbnail, thumbnailWorkers, cfg.ThumbnailTimeout)
	addPool(data.PhaseSprites, spritesWorkers, cfg.SpritesTimeout)
	addPool(data.PhaseAnimatedThumbnails, animatedThumbnailsWorkers, cfg.AnimatedThumbnailsTimeout)
	for _, p := range pools {
		if timeout := p.GetTimeout(); timeout > 0 {
			name := p.name()
			logger.Info(strings.ToUpper(name[:1])+name[1:]+" pool timeout set", zap.Duration("timeout", timeout))
		}
	}
	addPool(data.PhaseIntegrity, integrityWorkers, 0)
	if duplicationEnabled {
		addPool(data.PhaseFingerprint, fingerprintWorkers, duplicationCfg.FingerprintTimeout)
	}

	// Create output directories
	createDirIfNotExists(cfg.SpriteDir, logger)
	createDirIfNotExists(cfg.VttDir, logger)
	createDirIfNotExists(cfg.ThumbnailDir, logger)
	createDirIfNotExists(cfg.MarkerThumbnailDir, logger)
	createDirIfNotExists(cfg.ScenePreviewDir, logger)

	return &PoolManager{
		pools:                 pools,
		integrityWorkersSaved: integrityWorkersSaved,
		duplicationEnabled:    duplicationEnabled,
		config:                cfg,
		qualityConfig:         qualityConfig,
		logger:                logger,
		baseWorkers:           baseWorkers,
		workerOverrides:       map[string]int{},
		slotLimiter:           slotLimiter,
	}
}

// positiveOr returns v when it is set (above 0), def otherwise.
func positiveOr[T int | float64](v, def T) T {
	if v > 0 {
		return v
	}
	return def
}

// loadQualityConfig returns the processing quality from the configuration file, overridden by
// the settings saved in the database.
func loadQualityConfig(cfg config.ProcessingConfig, repo data.ProcessingConfigRepository, logger *zap.Logger) QualityConfig {
	qc := QualityConfig{
		MaxFrameDimensionSm:         cfg.MaxFrameDimension,
		MaxFrameDimensionLg:         cfg.MaxFrameDimensionLarge,
		FrameQualitySm:              cfg.FrameQuality,
		FrameQualityLg:              cfg.FrameQualityLg,
		FrameQualitySprites:         cfg.FrameQualitySprites,
		SpritesConcurrency:          cfg.SpritesConcurrency,
		MarkerThumbnailType:         cmp.Or(cfg.MarkerThumbnailType, "static"),
		MarkerAnimatedDuration:      positiveOr(cfg.MarkerAnimatedDuration, 10),
		ScenePreviewEnabled:         cfg.ScenePreviewEnabled,
		ScenePreviewSegments:        positiveOr(cfg.ScenePreviewSegments, 12),
		ScenePreviewSegmentDuration: positiveOr(cfg.ScenePreviewSegmentDuration, 1.0),
		MarkerPreviewCRF:            positiveOr(cfg.MarkerPreviewCRF, 32),
		ScenePreviewCRF:             positiveOr(cfg.ScenePreviewCRF, 27),
	}
	if repo == nil {
		return qc
	}
	saved, err := repo.Get()
	if err != nil || saved == nil {
		return qc
	}
	qc = QualityConfig{
		MaxFrameDimensionSm:         saved.MaxFrameDimensionSm,
		MaxFrameDimensionLg:         saved.MaxFrameDimensionLg,
		FrameQualitySm:              saved.FrameQualitySm,
		FrameQualityLg:              saved.FrameQualityLg,
		FrameQualitySprites:         saved.FrameQualitySprites,
		SpritesConcurrency:          saved.SpritesConcurrency,
		MarkerThumbnailType:         cmp.Or(saved.MarkerThumbnailType, qc.MarkerThumbnailType),
		MarkerAnimatedDuration:      positiveOr(saved.MarkerAnimatedDuration, qc.MarkerAnimatedDuration),
		ScenePreviewEnabled:         saved.ScenePreviewEnabled,
		ScenePreviewSegments:        positiveOr(saved.ScenePreviewSegments, qc.ScenePreviewSegments),
		ScenePreviewSegmentDuration: positiveOr(saved.ScenePreviewSegmentDuration, qc.ScenePreviewSegmentDuration),
		MarkerPreviewCRF:            positiveOr(saved.MarkerPreviewCRF, qc.MarkerPreviewCRF),
		ScenePreviewCRF:             positiveOr(saved.ScenePreviewCRF, qc.ScenePreviewCRF),
	}
	logger.Info("Loaded processing config from database", qualityFields(qc)...)
	return qc
}

func qualityFields(cfg QualityConfig) []zap.Field {
	return []zap.Field{
		zap.Int("max_frame_dimension_sm", cfg.MaxFrameDimensionSm),
		zap.Int("max_frame_dimension_lg", cfg.MaxFrameDimensionLg),
		zap.Int("frame_quality_sm", cfg.FrameQualitySm),
		zap.Int("frame_quality_lg", cfg.FrameQualityLg),
		zap.Int("frame_quality_sprites", cfg.FrameQualitySprites),
		zap.Int("sprites_concurrency", cfg.SpritesConcurrency),
		zap.String("marker_thumbnail_type", cfg.MarkerThumbnailType),
		zap.Int("marker_animated_duration", cfg.MarkerAnimatedDuration),
		zap.Bool("scene_preview_enabled", cfg.ScenePreviewEnabled),
		zap.Int("scene_preview_segments", cfg.ScenePreviewSegments),
		zap.Float64("scene_preview_segment_duration", cfg.ScenePreviewSegmentDuration),
		zap.Int("marker_preview_crf", cfg.MarkerPreviewCRF),
		zap.Int("scene_preview_crf", cfg.ScenePreviewCRF),
	}
}

func createDirIfNotExists(dir string, logger *zap.Logger) {
	if err := os.MkdirAll(dir, 0755); err != nil {
		logger.Error("Failed to create directory",
			zap.String("directory", dir),
			zap.Error(err),
		)
	} else {
		logger.Info("Directory ready", zap.String("directory", dir))
	}
}

// SetIntegrityConfig applies the integrity check settings: the job timeout, and the pool size
// when none was saved in Settings > Jobs. Call before Start.
func (pm *PoolManager) SetIntegrityConfig(cfg config.IntegrityConfig) {
	pm.mu.Lock()
	defer pm.mu.Unlock()
	pm.integrityConfig = cfg
	if cfg.Timeout > 0 {
		pm.poolForPhaseLocked(data.PhaseIntegrity).SetTimeout(cfg.Timeout)
	}
	if !pm.integrityWorkersSaved && cfg.Workers > 0 {
		pm.baseWorkers[data.PhaseIntegrity] = min(cfg.Workers, 10)
		pm.applyWorkersLocked()
	}
}

// IntegrityConfig returns the integrity check settings.
func (pm *PoolManager) IntegrityConfig() config.IntegrityConfig {
	pm.mu.RLock()
	defer pm.mu.RUnlock()
	return pm.integrityConfig
}

// SetFingerprintCommitter sets the commit step of the fingerprint phase.
func (pm *PoolManager) SetFingerprintCommitter(c *jobs.FingerprintCommitter) {
	pm.mu.Lock()
	defer pm.mu.Unlock()
	pm.fingerprintCommitter = c
}

// FingerprintCommitter returns the commit step of the fingerprint phase (nil if not set).
func (pm *PoolManager) FingerprintCommitter() *jobs.FingerprintCommitter {
	pm.mu.RLock()
	defer pm.mu.RUnlock()
	return pm.fingerprintCommitter
}

// SetResultHandler sets the function to be called for processing results from each pool
func (pm *PoolManager) SetResultHandler(handler func(*jobs.WorkerPool)) {
	pm.resultHandler = handler
}

// SetOnJobExecuting sets a callback invoked when a worker picks up a job for execution.
// Used to update started_at in the DB to reflect actual execution start time.
func (pm *PoolManager) SetOnJobExecuting(fn func(jobID string)) {
	for _, p := range pm.pools {
		p.SetOnJobExecuting(fn)
	}
}

// Start starts all worker pools and their result handlers
func (pm *PoolManager) Start() {
	ctx, cancel := context.WithCancel(context.Background())
	pm.stopMigration = cancel
	go pm.migrateOldThumbnails(ctx)

	var logFields []zap.Field
	for _, p := range pm.pools {
		p.Start()
		if pm.resultHandler != nil {
			go pm.resultHandler(p.WorkerPool)
		}
		logFields = append(logFields, zap.Int(p.phase+"_workers", p.ActiveWorkers()))
	}
	pm.logger.Info("Pool manager started", logFields...)
}

// Stop stops all worker pools
func (pm *PoolManager) Stop() {
	pm.logger.Info("Stopping pool manager")
	pm.cancelMigration()
	for _, p := range pm.pools {
		p.Stop()
	}
}

func (pm *PoolManager) cancelMigration() {
	if pm.stopMigration != nil {
		pm.stopMigration()
	}
}

// GracefulStop performs graceful shutdown of all worker pools.
// It waits for in-flight jobs to complete (up to timeout) and returns
// a map of phase -> buffered job IDs that were never executed.
func (pm *PoolManager) GracefulStop(timeout time.Duration) map[string][]string {
	pm.logger.Info("Starting graceful shutdown of pool manager",
		zap.Duration("timeout", timeout),
	)
	pm.cancelMigration()

	pm.mu.Lock()
	defer pm.mu.Unlock()

	// The pools stop in parallel: each one gets the full timeout
	reclaimed := make([][]string, len(pm.pools))
	var wg sync.WaitGroup
	for i, p := range pm.pools {
		wg.Add(1)
		go func() {
			defer wg.Done()
			reclaimed[i] = p.GracefulStop(timeout)
		}()
	}
	wg.Wait()

	result := make(map[string][]string)
	total := 0
	logFields := make([]zap.Field, 1, len(pm.pools)+1)
	for i, p := range pm.pools {
		if len(reclaimed[i]) > 0 {
			result[p.phase] = reclaimed[i]
		}
		total += len(reclaimed[i])
		logFields = append(logFields, zap.Int(p.phase+"_reclaimed", len(reclaimed[i])))
	}
	logFields[0] = zap.Int("total_jobs_reclaimed", total)
	pm.logger.Info("Pool manager graceful shutdown complete", logFields...)

	return result
}

// migrateOldThumbnails renames the legacy {id}_thumb.webp files to {id}_thumb_sm.webp, once per
// thumbnail directory (scenethumb). It runs in the background: a file needed before its turn
// is renamed by whoever needs it.
func (pm *PoolManager) migrateOldThumbnails(ctx context.Context) {
	start, renamed := time.Now(), 0
	scanned, err := scenethumb.MigrateLegacy(ctx, pm.config.ThumbnailDir, func(id string, err error) {
		if err != nil {
			pm.logger.Error("Failed to migrate old thumbnail", zap.String("scene_id", id), zap.Error(err))
			return
		}
		renamed++
		pm.logger.Info("Migrated old thumbnail", zap.String("scene_id", id))
	})
	switch {
	case ctx.Err() != nil:
	case err != nil:
		pm.logger.Warn("The search of old thumbnails did not end, it will run again at the next start", zap.Error(err))
	case scanned:
		pm.logger.Info("Searched old thumbnails", zap.Int("renamed", renamed), zap.Duration("duration", time.Since(start)))
	}
}

// GetPoolConfig returns the effective pool sizes (including the scheduler overrides).
func (pm *PoolManager) GetPoolConfig() PoolConfig {
	pm.mu.RLock()
	defer pm.mu.RUnlock()
	cfg := PoolConfig{DuplicationEnabled: pm.duplicationEnabled}
	for _, p := range pm.pools {
		*cfg.workers(p.phase) = p.ActiveWorkers()
	}
	return cfg
}

// GetBasePoolConfig returns the configured pool sizes (pool_config), without the scheduler
// overrides applied during quiet hours.
func (pm *PoolManager) GetBasePoolConfig() PoolConfig {
	pm.mu.RLock()
	defer pm.mu.RUnlock()
	cfg := PoolConfig{DuplicationEnabled: pm.duplicationEnabled}
	for phase, workers := range pm.baseWorkers {
		*cfg.workers(phase) = workers
	}
	return cfg
}

// GetQueueStatus returns the current queue status
func (pm *PoolManager) GetQueueStatus() QueueStatus {
	pm.mu.RLock()
	defer pm.mu.RUnlock()
	var qs QueueStatus
	for _, p := range pm.pools {
		queued, active := qs.phase(p.phase)
		*queued, *active = p.QueueSize(), p.ActiveJobCount()
	}
	return qs
}

// GetQualityConfig returns the current quality configuration
func (pm *PoolManager) GetQualityConfig() QualityConfig {
	pm.mu.RLock()
	defer pm.mu.RUnlock()
	return pm.qualityConfig
}

// GetConfig returns the processing config
func (pm *PoolManager) GetConfig() config.ProcessingConfig {
	return pm.config
}

var validDimensionsSm = map[int]bool{160: true, 240: true, 320: true, 480: true}
var validDimensionsLg = map[int]bool{640: true, 720: true, 960: true, 1280: true, 1920: true}

var validMarkerThumbnailTypes = map[string]bool{"static": true, "animated": true}

// UpdateQualityConfig updates the quality configuration
func (pm *PoolManager) UpdateQualityConfig(cfg QualityConfig) error {
	if !validDimensionsSm[cfg.MaxFrameDimensionSm] {
		return fmt.Errorf("max_frame_dimension_sm must be one of: 160, 240, 320, 480")
	}
	if !validDimensionsLg[cfg.MaxFrameDimensionLg] {
		return fmt.Errorf("max_frame_dimension_lg must be one of: 640, 720, 960, 1280, 1920")
	}
	if cfg.FrameQualitySm < 1 || cfg.FrameQualitySm > 100 {
		return fmt.Errorf("frame_quality_sm must be between 1 and 100")
	}
	if cfg.FrameQualityLg < 1 || cfg.FrameQualityLg > 100 {
		return fmt.Errorf("frame_quality_lg must be between 1 and 100")
	}
	if cfg.FrameQualitySprites < 1 || cfg.FrameQualitySprites > 100 {
		return fmt.Errorf("frame_quality_sprites must be between 1 and 100")
	}
	if cfg.SpritesConcurrency < 0 || cfg.SpritesConcurrency > 64 {
		return fmt.Errorf("sprites_concurrency must be between 0 and 64 (0 = auto)")
	}
	if cfg.MarkerThumbnailType != "" && !validMarkerThumbnailTypes[cfg.MarkerThumbnailType] {
		return fmt.Errorf("marker_thumbnail_type must be one of: static, animated")
	}
	if cfg.MarkerAnimatedDuration != 0 && (cfg.MarkerAnimatedDuration < 3 || cfg.MarkerAnimatedDuration > 15) {
		return fmt.Errorf("marker_animated_duration must be between 3 and 15")
	}
	if cfg.ScenePreviewSegments != 0 && (cfg.ScenePreviewSegments < 2 || cfg.ScenePreviewSegments > 24) {
		return fmt.Errorf("scene_preview_segments must be between 2 and 24")
	}
	if cfg.ScenePreviewSegmentDuration != 0 && (cfg.ScenePreviewSegmentDuration < 0.75 || cfg.ScenePreviewSegmentDuration > 30.0) {
		return fmt.Errorf("scene_preview_segment_duration must be between 0.75 and 30.0")
	}
	if cfg.MarkerPreviewCRF != 0 && (cfg.MarkerPreviewCRF < 18 || cfg.MarkerPreviewCRF > 40) {
		return fmt.Errorf("marker_preview_crf must be between 18 and 40")
	}
	if cfg.ScenePreviewCRF != 0 && (cfg.ScenePreviewCRF < 18 || cfg.ScenePreviewCRF > 40) {
		return fmt.Errorf("scene_preview_crf must be between 18 and 40")
	}

	pm.mu.Lock()
	pm.qualityConfig = cfg
	pm.mu.Unlock()

	pm.logger.Info("Updated processing quality config", qualityFields(cfg)...)

	return nil
}

// UpdatePoolConfig updates the pool sizes and resizes pools as needed
func (pm *PoolManager) UpdatePoolConfig(cfg PoolConfig) error {
	required := []string{data.PhaseMetadata, data.PhaseThumbnail, data.PhaseSprites, data.PhaseAnimatedThumbnails}
	if pm.duplicationEnabled {
		required = append(required, data.PhaseFingerprint)
	}
	for _, phase := range required {
		if n := cfg.Workers(phase); n < 1 || n > 10 {
			return fmt.Errorf("%s_workers must be between 1 and 10", phase)
		}
	}
	// 0 keeps the current size (clients from before the integrity phase do not send it)
	if cfg.IntegrityWorkers < 0 || cfg.IntegrityWorkers > 10 {
		return fmt.Errorf("integrity_workers must be between 1 and 10")
	}

	pm.mu.Lock()
	defer pm.mu.Unlock()

	for _, phase := range required {
		pm.baseWorkers[phase] = cfg.Workers(phase)
	}
	if cfg.IntegrityWorkers > 0 {
		pm.baseWorkers[data.PhaseIntegrity] = cfg.IntegrityWorkers
		pm.integrityWorkersSaved = true
	}
	pm.applyWorkersLocked()

	return nil
}

// poolForPhaseLocked returns the pool of a phase (nil when unknown or disabled).
func (pm *PoolManager) poolForPhaseLocked(phase string) *jobs.WorkerPool {
	for _, p := range pm.pools {
		if p.phase == phase {
			return p.WorkerPool
		}
	}
	return nil
}

// applyWorkersLocked resizes each pool to its effective size: the scheduler override when set,
// the configured size otherwise. Resizing never interrupts running jobs.
func (pm *PoolManager) applyWorkersLocked() {
	for phase, base := range pm.baseWorkers {
		pool := pm.poolForPhaseLocked(phase)
		if pool == nil {
			continue
		}
		target := base
		if override := pm.workerOverrides[phase]; override > 0 {
			target = override
		}
		if target < 1 {
			target = 1
		}
		if pool.ActiveWorkers() != target {
			pool.Resize(target)
			pm.logger.Info("Resized worker pool",
				zap.String("phase", phase),
				zap.Int("workers", target),
				zap.Int("configured_workers", base),
			)
		}
	}
}

// ScheduleSettings is what the job scheduler applies to the pools.
type ScheduleSettings struct {
	// WorkerOverrides replaces the configured pool size of a phase (0 or absent = configured size).
	WorkerOverrides map[string]int
	// Priorities orders the phases when they wait for a slot of the global cap (higher first).
	Priorities map[string]int
	// MaxConcurrentJobs caps the jobs running at the same time across all pools (0 = no cap).
	MaxConcurrentJobs int
}

// ApplySchedule applies the scheduler settings. It is idempotent: pools are only resized when
// their size changes, and running jobs are never interrupted.
func (pm *PoolManager) ApplySchedule(settings ScheduleSettings) {
	pm.mu.Lock()
	defer pm.mu.Unlock()

	overrides := make(map[string]int, len(settings.WorkerOverrides))
	for phase, n := range settings.WorkerOverrides {
		if n > 0 {
			overrides[phase] = n
		}
	}
	pm.workerOverrides = overrides
	pm.applyWorkersLocked()

	for phase := range pm.baseWorkers {
		if pool := pm.poolForPhaseLocked(phase); pool != nil {
			pool.SetSlotPriority(settings.Priorities[phase])
		}
	}

	if pm.slotLimiter.Limit() != settings.MaxConcurrentJobs {
		pm.slotLimiter.SetLimit(settings.MaxConcurrentJobs)
		pm.logger.Info("Set global limit on running jobs", zap.Int("max_concurrent_jobs", settings.MaxConcurrentJobs))
	}
}

// MaxConcurrentJobs returns the global cap on running jobs (0 = no cap).
func (pm *PoolManager) MaxConcurrentJobs() int {
	return pm.slotLimiter.Limit()
}

// RunningJobCount returns the number of jobs executing across all pools.
func (pm *PoolManager) RunningJobCount() int {
	return pm.slotLimiter.InUse()
}

// DrainQueued takes back the jobs of a phase still waiting in its pool queue (claimed but not
// started) and returns their IDs. Running jobs are not affected.
func (pm *PoolManager) DrainQueued(phase string) []string {
	pm.mu.RLock()
	defer pm.mu.RUnlock()
	pool := pm.poolForPhaseLocked(phase)
	if pool == nil {
		return nil
	}
	return pool.DrainQueued()
}

// CancelRegistered cancels the jobs of a phase taken from its queue but not started yet and,
// with includeExecuting, its running jobs. Returns how many waiting and running jobs were
// cancelled. Queued jobs are not affected: take them out with DrainQueued first.
func (pm *PoolManager) CancelRegistered(phase string, includeExecuting bool) (waiting, executing int) {
	pm.mu.RLock()
	defer pm.mu.RUnlock()
	pool := pm.poolForPhaseLocked(phase)
	if pool == nil {
		return 0, 0
	}
	return pool.CancelRegistered(includeExecuting)
}

// CancelJob cancels a running job by its ID. It searches all pools.
func (pm *PoolManager) CancelJob(jobID string) error {
	pm.mu.RLock()
	defer pm.mu.RUnlock()

	for _, p := range pm.pools {
		if err := p.CancelJob(jobID); err == nil {
			pm.logger.Info("Job cancelled in "+p.name()+" pool", zap.String("job_id", jobID))
			return nil
		}
	}

	return fmt.Errorf("job not found: %s", jobID)
}

// GetJob retrieves a job by its ID from any pool
func (pm *PoolManager) GetJob(jobID string) (jobs.Job, bool) {
	pm.mu.RLock()
	defer pm.mu.RUnlock()

	for _, p := range pm.pools {
		if job, ok := p.GetJob(jobID); ok {
			return job, true
		}
	}
	return nil, false
}

// GetExecutingJob retrieves a job by its ID only if it is actively being executed by a worker.
// Unlike GetJob, this excludes jobs sitting in channel buffers waiting to be picked up.
func (pm *PoolManager) GetExecutingJob(jobID string) (jobs.Job, bool) {
	pm.mu.RLock()
	defer pm.mu.RUnlock()

	for _, p := range pm.pools {
		if job, ok := p.GetExecutingJob(jobID); ok {
			return job, true
		}
	}
	return nil, false
}

// SubmitToMetadataPool submits a job to the metadata pool
func (pm *PoolManager) SubmitToMetadataPool(job jobs.Job) error {
	return pm.submit(data.PhaseMetadata, job)
}

// SubmitToThumbnailPool submits a job to the thumbnail pool
func (pm *PoolManager) SubmitToThumbnailPool(job jobs.Job) error {
	return pm.submit(data.PhaseThumbnail, job)
}

// SubmitToSpritesPool submits a job to the sprites pool
func (pm *PoolManager) SubmitToSpritesPool(job jobs.Job) error {
	return pm.submit(data.PhaseSprites, job)
}

// SubmitToAnimatedThumbnailsPool submits a job to the animated thumbnails pool
func (pm *PoolManager) SubmitToAnimatedThumbnailsPool(job jobs.Job) error {
	return pm.submit(data.PhaseAnimatedThumbnails, job)
}

// SubmitToIntegrityPool submits a job to the integrity check pool
func (pm *PoolManager) SubmitToIntegrityPool(job jobs.Job) error {
	return pm.submit(data.PhaseIntegrity, job)
}

// SubmitToFingerprintPool submits a job to the fingerprint pool
func (pm *PoolManager) SubmitToFingerprintPool(job jobs.Job) error {
	return pm.submit(data.PhaseFingerprint, job)
}

func (pm *PoolManager) submit(phase string, job jobs.Job) error {
	pm.mu.RLock()
	defer pm.mu.RUnlock()
	pool := pm.poolForPhaseLocked(phase)
	if pool == nil {
		return fmt.Errorf("%s pool not enabled: duplication detection is disabled", phase)
	}
	return pool.Submit(job)
}

// IsDuplicationEnabled returns whether duplication detection is enabled
func (pm *PoolManager) IsDuplicationEnabled() bool {
	return pm.duplicationEnabled
}

// LogStatus logs the status of all pools
func (pm *PoolManager) LogStatus() {
	pm.logger.Info("Pool manager status")
	pm.mu.RLock()
	defer pm.mu.RUnlock()
	for _, p := range pm.pools {
		p.LogStatus()
	}
}
