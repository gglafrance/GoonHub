package processing

import "goonhub/internal/data"

// PoolConfig holds the worker pool configuration
type PoolConfig struct {
	MetadataWorkers           int  `json:"metadata_workers"`
	ThumbnailWorkers          int  `json:"thumbnail_workers"`
	SpritesWorkers            int  `json:"sprites_workers"`
	AnimatedThumbnailsWorkers int  `json:"animated_thumbnails_workers"`
	FingerprintWorkers        int  `json:"fingerprint_workers"`
	IntegrityWorkers          int  `json:"integrity_workers"`
	DuplicationEnabled        bool `json:"duplication_enabled"`
}

// workers returns the pool size field of a phase (nil for an unknown phase)
func (c *PoolConfig) workers(phase string) *int {
	switch phase {
	case data.PhaseMetadata:
		return &c.MetadataWorkers
	case data.PhaseThumbnail:
		return &c.ThumbnailWorkers
	case data.PhaseSprites:
		return &c.SpritesWorkers
	case data.PhaseAnimatedThumbnails:
		return &c.AnimatedThumbnailsWorkers
	case data.PhaseFingerprint:
		return &c.FingerprintWorkers
	case data.PhaseIntegrity:
		return &c.IntegrityWorkers
	}
	return nil
}

// Workers returns the pool size of a phase (0 for an unknown phase)
func (c PoolConfig) Workers(phase string) int {
	if n := c.workers(phase); n != nil {
		return *n
	}
	return 0
}

// QualityConfig holds the processing quality configuration
type QualityConfig struct {
	MaxFrameDimensionSm         int     `json:"max_frame_dimension_sm"`
	MaxFrameDimensionLg         int     `json:"max_frame_dimension_lg"`
	FrameQualitySm              int     `json:"frame_quality_sm"`
	FrameQualityLg              int     `json:"frame_quality_lg"`
	FrameQualitySprites         int     `json:"frame_quality_sprites"`
	SpritesConcurrency          int     `json:"sprites_concurrency"`
	MarkerThumbnailType         string  `json:"marker_thumbnail_type"`
	MarkerAnimatedDuration      int     `json:"marker_animated_duration"`
	ScenePreviewEnabled         bool    `json:"scene_preview_enabled"`
	ScenePreviewSegments        int     `json:"scene_preview_segments"`
	ScenePreviewSegmentDuration float64 `json:"scene_preview_segment_duration"`
	MarkerPreviewCRF            int     `json:"marker_preview_crf"`
	ScenePreviewCRF             int     `json:"scene_preview_crf"`
}

// QueueStatus holds the current queue status for all pools
type QueueStatus struct {
	MetadataQueued           int `json:"metadata_queued"`
	ThumbnailQueued          int `json:"thumbnail_queued"`
	SpritesQueued            int `json:"sprites_queued"`
	AnimatedThumbnailsQueued int `json:"animated_thumbnails_queued"`
	MetadataActive           int `json:"metadata_active"`
	ThumbnailActive          int `json:"thumbnail_active"`
	SpritesActive            int `json:"sprites_active"`
	AnimatedThumbnailsActive int `json:"animated_thumbnails_active"`
	FingerprintQueued        int `json:"fingerprint_queued"`
	FingerprintActive        int `json:"fingerprint_active"`
	IntegrityQueued          int `json:"integrity_queued"`
	IntegrityActive          int `json:"integrity_active"`
}

// phase returns the counter fields of a phase (nil for an unknown phase)
func (q *QueueStatus) phase(phase string) (queued, active *int) {
	switch phase {
	case data.PhaseMetadata:
		return &q.MetadataQueued, &q.MetadataActive
	case data.PhaseThumbnail:
		return &q.ThumbnailQueued, &q.ThumbnailActive
	case data.PhaseSprites:
		return &q.SpritesQueued, &q.SpritesActive
	case data.PhaseAnimatedThumbnails:
		return &q.AnimatedThumbnailsQueued, &q.AnimatedThumbnailsActive
	case data.PhaseFingerprint:
		return &q.FingerprintQueued, &q.FingerprintActive
	case data.PhaseIntegrity:
		return &q.IntegrityQueued, &q.IntegrityActive
	}
	return nil, nil
}

// Phase returns the queued and the running jobs of a phase (0 for an unknown phase)
func (q QueueStatus) Phase(phase string) (queued, active int) {
	if queuedField, activeField := q.phase(phase); queuedField != nil {
		return *queuedField, *activeField
	}
	return 0, 0
}

// BulkPhaseResult contains the results of a bulk phase submission
type BulkPhaseResult struct {
	Submitted      int `json:"submitted"`
	Skipped        int `json:"skipped"`
	SkippedFailing int `json:"skipped_failing"` // failing scenes left out of a "missing" run
	Errors         int `json:"errors"`
}
