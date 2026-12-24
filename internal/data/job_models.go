package data

import (
	"time"
)

// Job status constants
const (
	JobStatusPending   = "pending"
	JobStatusRunning   = "running"
	JobStatusCompleted = "completed"
	JobStatusFailed    = "failed"
	JobStatusCancelled = "cancelled"
	JobStatusTimedOut  = "timed_out"
)

// Phases of the processing of a scene (job_history.phase and the per-phase settings)
const (
	PhaseMetadata           = "metadata"
	PhaseThumbnail          = "thumbnail"
	PhaseSprites            = "sprites"
	PhaseAnimatedThumbnails = "animated_thumbnails"
	PhaseFingerprint        = "fingerprint"
	PhaseIntegrity          = "integrity"
)

// Dead letter queue statuses: pending_review -> retrying (back to pending_review when the retry
// cannot be queued) or abandoned (by hand, or after a while without review)
const (
	DLQStatusPendingReview = "pending_review"
	DLQStatusRetrying      = "retrying"
	DLQStatusAbandoned     = "abandoned"
)

// Error messages of the jobs the server itself interrupted. RequeueInterruptedJobs looks for them
// at startup: these failures are not failures of the job and never count against the scene.
const (
	JobErrorInterruptedByShutdown = "Job interrupted by server shutdown"
	JobErrorOrphanRecovered       = "Orphaned job recovered after server restart"
	JobErrorStuckPendingRecovered = "Stuck pending job recovered after server restart"
)

type JobHistory struct {
	ID           uint       `gorm:"primarykey" json:"id"`
	JobID        string     `gorm:"uniqueIndex;not null;size:36" json:"job_id"`
	SceneID      uint       `gorm:"not null;column:scene_id" json:"scene_id"`
	SceneTitle   string     `gorm:"not null;size:255;default:'';column:scene_title" json:"scene_title"`
	Phase        string     `gorm:"not null;size:20" json:"phase"`
	Status       string     `gorm:"not null;size:20;default:'pending'" json:"status"`
	ErrorMessage *string    `gorm:"type:text" json:"error_message,omitempty"`
	StartedAt    time.Time  `gorm:"not null;default:now()" json:"started_at"`
	CompletedAt  *time.Time `json:"completed_at,omitempty"`
	CreatedAt    time.Time  `gorm:"not null;default:now()" json:"created_at"`
	RetryCount   int        `gorm:"not null;default:0" json:"retry_count"`
	MaxRetries   int        `gorm:"not null;default:0" json:"max_retries"`
	NextRetryAt  *time.Time `json:"next_retry_at,omitempty"`
	Progress     int        `gorm:"not null;default:0" json:"progress"`
	IsRetryable  bool       `gorm:"not null;default:true" json:"is_retryable"`
	Priority     int        `gorm:"not null;default:0" json:"priority"`
	ForceTarget  string     `gorm:"not null;size:20;default:''" json:"force_target"`

	// Remote worker lease (docs/REMOTE_WORKERS.md). WorkerID is NULL for local jobs.
	WorkerID                *uint      `gorm:"column:worker_id" json:"worker_id,omitempty"`
	LeaseGeneration         int64      `gorm:"not null;default:0" json:"lease_generation"`
	LeaseExpiresAt          *time.Time `json:"lease_expires_at,omitempty"`
	LastHeartbeatAt         *time.Time `json:"last_heartbeat_at,omitempty"`
	CommittedGeneration     *int64     `json:"committed_generation,omitempty"`
	CommitStartedGeneration *int64     `json:"-"`
	InputMode               *string    `gorm:"size:10" json:"input_mode,omitempty"`
	WorkerStage             *string    `gorm:"size:20" json:"worker_stage,omitempty"`
	LeaseParams             []byte     `gorm:"type:jsonb" json:"-"`
}

func (JobHistory) TableName() string {
	return "job_history"
}

type DLQEntry struct {
	ID            uint       `gorm:"primarykey" json:"id"`
	JobID         string     `gorm:"uniqueIndex;not null;size:36" json:"job_id"`
	SceneID       uint       `gorm:"not null;column:scene_id" json:"scene_id"`
	SceneTitle    string     `gorm:"not null;size:255;default:'';column:scene_title" json:"scene_title"`
	Phase         string     `gorm:"not null;size:20" json:"phase"`
	OriginalError string     `gorm:"type:text;not null" json:"original_error"`
	FailureCount  int        `gorm:"not null;default:1" json:"failure_count"`
	LastError     string     `gorm:"type:text;not null" json:"last_error"`
	Status        string     `gorm:"not null;size:20;default:'pending_review'" json:"status"`
	CreatedAt     time.Time  `gorm:"not null;default:now()" json:"created_at"`
	UpdatedAt     time.Time  `gorm:"not null;default:now()" json:"updated_at"`
	AbandonedAt   *time.Time `json:"abandoned_at,omitempty"`
}

func (DLQEntry) TableName() string {
	return "dead_letter_queue"
}

type RetryConfigRecord struct {
	ID                  int       `gorm:"primaryKey" json:"id"`
	Phase               string    `gorm:"uniqueIndex;not null;size:20" json:"phase"`
	MaxRetries          int       `gorm:"not null;default:3" json:"max_retries"`
	InitialDelaySeconds int       `gorm:"not null;default:30" json:"initial_delay_seconds"`
	MaxDelaySeconds     int       `gorm:"not null;default:3600" json:"max_delay_seconds"`
	BackoffFactor       float64   `gorm:"type:decimal(3,1);not null;default:2.0" json:"backoff_factor"`
	UpdatedAt           time.Time `json:"updated_at"`
}

func (RetryConfigRecord) TableName() string {
	return "retry_config"
}
