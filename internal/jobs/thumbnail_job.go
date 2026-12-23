package jobs

import (
	"context"
	"fmt"
	"goonhub/internal/data"
	"goonhub/internal/scenethumb"
	"goonhub/pkg/ffmpeg"
	"os"
	"path/filepath"
	"strconv"
	"sync/atomic"
	"time"

	"github.com/google/uuid"
	"go.uber.org/zap"
)

// MarkerThumbnailGenerator generates thumbnails for scene markers that don't have one yet.
// Defined here to avoid circular imports between jobs and core packages.
type MarkerThumbnailGenerator interface {
	GenerateMissingForScene(ctx context.Context, sceneID uint) (int, error)
}

type ThumbnailResult struct {
	ThumbnailPath        string
	ThumbnailWidth       int
	ThumbnailHeight      int
	ThumbnailPathLarge   string
	ThumbnailWidthLarge  int
	ThumbnailHeightLarge int
}

type ThumbnailJob struct {
	id              string
	sceneID         uint
	scenePath       string
	thumbnailDir    string
	tileWidth       int
	tileHeight      int
	tileWidthLarge  int
	tileHeightLarge int
	duration        int
	frameQualitySm  int
	frameQualityLg  int
	repo            data.SceneRepository
	logger          *zap.Logger
	status          JobStatus
	error           error
	cancelled       atomic.Bool
	result          *ThumbnailResult
	ctx             context.Context
	cancelFn        context.CancelFunc

	// Marker thumbnail support (optional)
	markerThumbGen MarkerThumbnailGenerator
}

func NewThumbnailJob(
	sceneID uint,
	scenePath string,
	thumbnailDir string,
	tileWidth int,
	tileHeight int,
	tileWidthLarge int,
	tileHeightLarge int,
	duration int,
	frameQualitySm int,
	frameQualityLg int,
	repo data.SceneRepository,
	logger *zap.Logger,
	markerThumbGen MarkerThumbnailGenerator,
) *ThumbnailJob {
	return &ThumbnailJob{
		id:             uuid.New().String(),
		sceneID:        sceneID,
		scenePath:      scenePath,
		thumbnailDir:   thumbnailDir,
		tileWidth:      tileWidth,
		tileHeight:     tileHeight,
		tileWidthLarge: tileWidthLarge,
		tileHeightLarge: tileHeightLarge,
		duration:       duration,
		frameQualitySm: frameQualitySm,
		frameQualityLg: frameQualityLg,
		repo:           repo,
		logger:         logger,
		status:         JobStatusPending,
		markerThumbGen: markerThumbGen,
	}
}

// NewThumbnailJobWithID creates a ThumbnailJob with a pre-assigned job ID.
// Used by JobQueueFeeder when creating jobs from pending DB records.
func NewThumbnailJobWithID(
	jobID string,
	sceneID uint,
	scenePath string,
	thumbnailDir string,
	tileWidth int,
	tileHeight int,
	tileWidthLarge int,
	tileHeightLarge int,
	duration int,
	frameQualitySm int,
	frameQualityLg int,
	repo data.SceneRepository,
	logger *zap.Logger,
	markerThumbGen MarkerThumbnailGenerator,
) *ThumbnailJob {
	return &ThumbnailJob{
		id:             jobID,
		sceneID:        sceneID,
		scenePath:      scenePath,
		thumbnailDir:   thumbnailDir,
		tileWidth:      tileWidth,
		tileHeight:     tileHeight,
		tileWidthLarge: tileWidthLarge,
		tileHeightLarge: tileHeightLarge,
		duration:       duration,
		frameQualitySm: frameQualitySm,
		frameQualityLg: frameQualityLg,
		repo:           repo,
		logger:         logger,
		status:         JobStatusPending,
		markerThumbGen: markerThumbGen,
	}
}

func (j *ThumbnailJob) GetID() string      { return j.id }
func (j *ThumbnailJob) GetSceneID() uint    { return j.sceneID }
func (j *ThumbnailJob) GetPhase() string    { return "thumbnail" }
func (j *ThumbnailJob) GetStatus() JobStatus { return j.status }
func (j *ThumbnailJob) GetError() error     { return j.error }
func (j *ThumbnailJob) GetResult() *ThumbnailResult { return j.result }

func (j *ThumbnailJob) Cancel() {
	j.cancelled.Store(true)
	if j.cancelFn != nil {
		j.cancelFn()
	}
}

func (j *ThumbnailJob) Execute() error {
	return j.ExecuteWithContext(context.Background())
}

func (j *ThumbnailJob) ExecuteWithContext(ctx context.Context) error {
	// Create a cancellable context for this execution
	j.ctx, j.cancelFn = context.WithCancel(ctx)
	defer j.cancelFn()

	startTime := time.Now()
	j.status = JobStatusRunning

	j.logger.Info("Starting thumbnail extraction job",
		zap.String("job_id", j.id),
		zap.Uint("scene_id", j.sceneID),
		zap.String("scene_path", j.scenePath),
		zap.Int("tile_width", j.tileWidth),
		zap.Int("tile_height", j.tileHeight),
	)

	// Check for cancellation
	if j.cancelled.Load() || j.ctx.Err() != nil {
		j.status = JobStatusCancelled
		return fmt.Errorf("job cancelled")
	}

	if err := os.MkdirAll(j.thumbnailDir, 0755); err != nil {
		j.logger.Error("Failed to create thumbnail directory",
			zap.String("dir", j.thumbnailDir),
			zap.Error(err),
		)
		j.handleError(fmt.Errorf("failed to create thumbnail directory: %w", err))
		return err
	}

	thumbnailPathSmall := filepath.Join(j.thumbnailDir, fmt.Sprintf("%d_thumb_sm.webp", j.sceneID))
	thumbnailPathLarge := filepath.Join(j.thumbnailDir, fmt.Sprintf("%d_thumb_lg.webp", j.sceneID))
	// a thumbnail of an older version is renamed before it is replaced, never after
	_, _ = scenethumb.AdoptLegacy(j.thumbnailDir, strconv.FormatUint(uint64(j.sceneID), 10))

	// Extract small thumbnail
	thumbnailSeek, err := j.extractFirstReadable(func(seek string) error {
		return ffmpeg.ExtractThumbnailWithContext(j.ctx, j.scenePath, thumbnailPathSmall, seek, j.tileWidth, j.tileHeight, j.frameQualitySm)
	})
	if err != nil {
		if j.ctx.Err() == context.DeadlineExceeded {
			j.status = JobStatusTimedOut
			j.error = fmt.Errorf("thumbnail extraction timed out")
			j.repo.UpdateProcessingStatus(j.sceneID, string(JobStatusTimedOut), "thumbnail extraction timed out")
			return j.error
		}
		if j.ctx.Err() == context.Canceled || j.cancelled.Load() {
			j.status = JobStatusCancelled
			return fmt.Errorf("job cancelled")
		}
		j.logger.Error("Failed to extract small thumbnail",
			zap.Uint("scene_id", j.sceneID),
			zap.Error(err),
		)
		j.handleError(fmt.Errorf("small thumbnail extraction failed: %w", err))
		return err
	}

	// Check for cancellation before large thumbnail
	if j.cancelled.Load() || j.ctx.Err() != nil {
		j.status = JobStatusCancelled
		return fmt.Errorf("job cancelled")
	}

	// Extract large thumbnail
	if err := ffmpeg.ExtractThumbnailWithContext(j.ctx, j.scenePath, thumbnailPathLarge, thumbnailSeek, j.tileWidthLarge, j.tileHeightLarge, j.frameQualityLg); err != nil {
		if j.ctx.Err() == context.DeadlineExceeded {
			j.status = JobStatusTimedOut
			j.error = fmt.Errorf("thumbnail extraction timed out")
			j.repo.UpdateProcessingStatus(j.sceneID, string(JobStatusTimedOut), "thumbnail extraction timed out")
			return j.error
		}
		if j.ctx.Err() == context.Canceled || j.cancelled.Load() {
			j.status = JobStatusCancelled
			return fmt.Errorf("job cancelled")
		}
		j.logger.Error("Failed to extract large thumbnail",
			zap.Uint("scene_id", j.sceneID),
			zap.Error(err),
		)
		j.handleError(fmt.Errorf("large thumbnail extraction failed: %w", err))
		return err
	}

	if err := j.repo.UpdateThumbnail(j.sceneID, thumbnailPathSmall, j.tileWidth, j.tileHeight); err != nil {
		j.logger.Error("Failed to update thumbnail in database",
			zap.Uint("scene_id", j.sceneID),
			zap.Error(err),
		)
		j.handleError(fmt.Errorf("failed to update thumbnail: %w", err))
		return err
	}

	j.result = &ThumbnailResult{
		ThumbnailPath:        thumbnailPathSmall,
		ThumbnailWidth:       j.tileWidth,
		ThumbnailHeight:      j.tileHeight,
		ThumbnailPathLarge:   thumbnailPathLarge,
		ThumbnailWidthLarge:  j.tileWidthLarge,
		ThumbnailHeightLarge: j.tileHeightLarge,
	}

	// Generate missing marker thumbnails (best-effort)
	j.generateMissingMarkerThumbnails()

	j.status = JobStatusCompleted
	j.logger.Info("Thumbnail extraction completed",
		zap.String("job_id", j.id),
		zap.Uint("scene_id", j.sceneID),
		zap.String("thumbnail_path_small", thumbnailPathSmall),
		zap.String("thumbnail_path_large", thumbnailPathLarge),
		zap.Duration("elapsed", time.Since(startTime)),
	)

	return nil
}

// thumbnailPositions are the positions tried for the thumbnail, in seconds: the middle, then
// closer and closer to the start, for the truncated files that end before the middle.
func thumbnailPositions(duration int) []int {
	positions := []int{duration / 2}
	for _, p := range []int{duration / 4, duration / 10, 0} {
		if p != positions[len(positions)-1] {
			positions = append(positions, p)
		}
	}
	return positions
}

// extractFirstReadable calls extract with each position until one gives an image, and returns
// that position. When none does, it returns the error of the first one.
func (j *ThumbnailJob) extractFirstReadable(extract func(seek string) error) (string, error) {
	var firstErr error
	for _, position := range thumbnailPositions(j.duration) {
		seek := strconv.Itoa(position)
		err := extract(seek)
		if err == nil {
			if firstErr != nil {
				j.logger.Warn("No thumbnail in the middle of the video, used an earlier frame",
					zap.Uint("scene_id", j.sceneID),
					zap.Int("position", position),
					zap.Int("duration", j.duration),
				)
			}
			return seek, nil
		}
		if firstErr == nil {
			firstErr = err
		}
		if j.cancelled.Load() || j.ctx.Err() != nil {
			return "", err
		}
	}
	return "", firstErr
}

func (j *ThumbnailJob) handleError(err error) {
	j.error = err
	j.status = JobStatusFailed
	j.repo.UpdateProcessingStatus(j.sceneID, string(JobStatusFailed), err.Error())
}

// generateMissingMarkerThumbnails delegates to the MarkerThumbnailGenerator to
// generate thumbnails for scene markers that don't have one yet.
// This is best-effort: failures are logged but do not fail the overall thumbnail job.
func (j *ThumbnailJob) generateMissingMarkerThumbnails() {
	if j.markerThumbGen == nil {
		return
	}

	if j.cancelled.Load() {
		return
	}

	// Use background context so marker thumbnails are not constrained by the job timeout.
	generated, err := j.markerThumbGen.GenerateMissingForScene(context.Background(), j.sceneID)
	if err != nil {
		j.logger.Warn("Failed to generate missing marker thumbnails",
			zap.Uint("scene_id", j.sceneID),
			zap.Error(err))
		return
	}

	if generated > 0 {
		j.logger.Info("Generated missing marker thumbnails",
			zap.Uint("scene_id", j.sceneID),
			zap.Int("generated", generated))
	}
}
