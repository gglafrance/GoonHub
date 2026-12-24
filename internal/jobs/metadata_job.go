package jobs

import (
	"context"
	"fmt"
	"goonhub/internal/data"
	"goonhub/pkg/ffmpeg"
	"time"

	"github.com/google/uuid"
	"go.uber.org/zap"
)

type MetadataResult struct {
	Duration        int
	Width           int
	Height          int
	TileWidth       int
	TileHeight      int
	TileWidthLarge  int
	TileHeightLarge int
	FrameRate       float64
	BitRate         int64
	VideoCodec      string
	AudioCodec      string
}

type MetadataJob struct {
	jobState
	scenePath              string
	maxFrameDimension      int
	maxFrameDimensionLarge int
	repo                   data.SceneRepository
	logger                 *zap.Logger
	result                 *MetadataResult
}

func NewMetadataJob(
	sceneID uint,
	scenePath string,
	maxFrameDimension int,
	maxFrameDimensionLarge int,
	repo data.SceneRepository,
	logger *zap.Logger,
) *MetadataJob {
	return NewMetadataJobWithID(uuid.New().String(), sceneID, scenePath, maxFrameDimension, maxFrameDimensionLarge, repo, logger)
}

// NewMetadataJobWithID creates a MetadataJob with a pre-assigned job ID.
// Used by JobQueueFeeder when creating jobs from pending DB records.
func NewMetadataJobWithID(
	jobID string,
	sceneID uint,
	scenePath string,
	maxFrameDimension int,
	maxFrameDimensionLarge int,
	repo data.SceneRepository,
	logger *zap.Logger,
) *MetadataJob {
	return &MetadataJob{
		jobState:               newJobState(jobID, sceneID),
		scenePath:              scenePath,
		maxFrameDimension:      maxFrameDimension,
		maxFrameDimensionLarge: maxFrameDimensionLarge,
		repo:                   repo,
		logger:                 logger,
	}
}

func (j *MetadataJob) GetPhase() string           { return "metadata" }
func (j *MetadataJob) GetResult() *MetadataResult { return j.result }
func (j *MetadataJob) GetScenePath() string       { return j.scenePath }

func (j *MetadataJob) Execute() error {
	return j.ExecuteWithContext(context.Background())
}

func (j *MetadataJob) ExecuteWithContext(ctx context.Context) error {
	defer j.begin(ctx)()

	startTime := time.Now()

	j.logger.Info("Starting metadata extraction job",
		zap.String("job_id", j.id),
		zap.Uint("scene_id", j.sceneID),
		zap.String("scene_path", j.scenePath),
	)

	if err := j.repo.UpdateProcessingStatus(j.sceneID, "processing", ""); err != nil {
		j.logger.Error("Failed to update processing status",
			zap.Uint("scene_id", j.sceneID),
			zap.Error(err),
		)
		return j.end(JobStatusFailed, err)
	}

	// Check for cancellation
	if j.stopRequested() {
		j.recordCancelled()
		return j.endCancelled()
	}

	// Integrity check: decode first/last 5 seconds to detect corruption
	isValid, integrityErr := ffmpeg.CheckVideoIntegrityWithContext(j.ctx, j.scenePath)
	if integrityErr != nil {
		if stopErr := j.endStoppedOnScene(j.repo, "integrity check timed out"); stopErr != nil {
			if j.status == JobStatusCancelled {
				j.recordCancelled()
			}
			return stopErr
		}
		j.logger.Error("Integrity check failed with system error",
			zap.Uint("scene_id", j.sceneID),
			zap.Error(integrityErr),
		)
		j.failOnScene(j.repo, fmt.Errorf("integrity check failed: %w", integrityErr))
		return integrityErr
	}

	if !isValid {
		j.logger.Warn("Video file is corrupted",
			zap.Uint("scene_id", j.sceneID),
			zap.String("scene_path", j.scenePath),
		)
		j.repo.UpdateIsCorrupted(j.sceneID, true)
		j.failOnScene(j.repo, fmt.Errorf("video file is corrupted"))
		return fmt.Errorf("video file is corrupted")
	}

	// Clear any previous corruption flag (supports re-processing)
	if err := j.repo.UpdateIsCorrupted(j.sceneID, false); err != nil {
		j.logger.Error("Failed to clear corruption flag",
			zap.Uint("scene_id", j.sceneID),
			zap.Error(err),
		)
	}

	metadata, err := ffmpeg.GetMetadataWithContext(j.ctx, j.scenePath)
	if err != nil {
		// Check if this was a timeout or cancellation
		if stopErr := j.endStoppedOnScene(j.repo, "metadata extraction timed out"); stopErr != nil {
			if j.status == JobStatusCancelled {
				j.recordCancelled()
			}
			return stopErr
		}
		j.logger.Error("Failed to get scene metadata",
			zap.Uint("scene_id", j.sceneID),
			zap.Error(err),
		)
		j.failOnScene(j.repo, fmt.Errorf("metadata extraction failed: %w", err))
		return err
	}

	tileWidth, tileHeight := ffmpeg.CalculateTileDimensions(metadata.Width, metadata.Height, j.maxFrameDimension)
	tileWidthLarge, tileHeightLarge := ffmpeg.CalculateTileDimensions(metadata.Width, metadata.Height, j.maxFrameDimensionLarge)

	duration := int(metadata.Duration)
	if err := j.repo.UpdateBasicMetadata(j.sceneID, duration, metadata.Width, metadata.Height, metadata.FrameRate, metadata.BitRate, metadata.VideoCodec, metadata.AudioCodec); err != nil {
		j.logger.Error("Failed to update basic metadata",
			zap.Uint("scene_id", j.sceneID),
			zap.Error(err),
		)
		j.failOnScene(j.repo, fmt.Errorf("failed to update metadata: %w", err))
		return err
	}

	j.result = &MetadataResult{
		Duration:        duration,
		Width:           metadata.Width,
		Height:          metadata.Height,
		TileWidth:       tileWidth,
		TileHeight:      tileHeight,
		TileWidthLarge:  tileWidthLarge,
		TileHeightLarge: tileHeightLarge,
		FrameRate:       metadata.FrameRate,
		BitRate:         metadata.BitRate,
		VideoCodec:      metadata.VideoCodec,
		AudioCodec:      metadata.AudioCodec,
	}

	j.status = JobStatusCompleted
	j.logger.Info("Metadata extraction completed",
		zap.String("job_id", j.id),
		zap.Uint("scene_id", j.sceneID),
		zap.Int("duration", duration),
		zap.Int("width", metadata.Width),
		zap.Int("height", metadata.Height),
		zap.Int("tile_width", tileWidth),
		zap.Int("tile_height", tileHeight),
		zap.Duration("elapsed", time.Since(startTime)),
	)

	return nil
}

// recordCancelled writes the cancellation on the scene (the later phases do not: the scene
// already has its metadata).
func (j *MetadataJob) recordCancelled() {
	j.repo.UpdateProcessingStatus(j.sceneID, string(JobStatusCancelled), "job was cancelled")
}
