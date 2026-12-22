package data

import (
	"errors"
	"fmt"
	"time"

	"github.com/lib/pq"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// Kinds of fingerprint analysis (docs/TRACKLISTS.md).
const AnalysisKindSegments = "segments"

// Status of a scene in an analysis.
const (
	AnalysisPending = "pending"
	AnalysisDone    = "done"
	AnalysisFailed  = "failed"
)

// Other answers of SceneStatus.
const (
	AnalysisSceneNone          = "none"           // not analyzed yet
	AnalysisSceneNoFingerprint = "no_fingerprint" // nothing to analyze
	AnalysisSceneOff           = "off"            // the analysis is not available
)

// Status and scope of a library run.
const (
	AnalysisRunRunning   = "running"
	AnalysisRunPaused    = "paused"
	AnalysisRunCancelled = "cancelled"
	AnalysisRunCompleted = "completed"

	AnalysisScopeMissing = "missing" // never analyzed, failed, or fingerprinted again since
	AnalysisScopeAll     = "all"
)

// AnalysisState is the state of an analysis for one scene.
type AnalysisState struct {
	Kind          string     `gorm:"primaryKey"`
	SceneID       uint       `gorm:"primaryKey;autoIncrement:false"`
	Status        string     `gorm:"not null"`
	FingerprintAt *time.Time `gorm:"column:fingerprint_at"`
	Attempts      int        `gorm:"not null"`
	Error         string     `gorm:"not null"`
	UpdatedAt     time.Time
}

func (AnalysisState) TableName() string { return "fingerprint_analysis_states" }

// AnalysisRun is the last library run of a kind.
type AnalysisRun struct {
	Kind        string     `gorm:"primaryKey" json:"kind"`
	Status      string     `gorm:"not null" json:"status"`
	Scope       string     `gorm:"not null" json:"scope"`
	LastSceneID uint       `gorm:"not null" json:"-"`
	Total       int        `gorm:"not null" json:"total"`
	Processed   int        `gorm:"not null" json:"processed"`
	Failed      int        `gorm:"not null" json:"failed"`
	Found       int        `gorm:"not null" json:"found"`
	ActiveMs    int64      `gorm:"column:active_ms;not null" json:"active_ms"`
	Message     string     `gorm:"not null" json:"message"`
	StartedBy   *uint      `json:"-"`
	StartedAt   time.Time  `json:"started_at"`
	UpdatedAt   time.Time  `json:"updated_at"`
	FinishedAt  *time.Time `json:"finished_at"`
}

func (AnalysisRun) TableName() string { return "fingerprint_analysis_runs" }

// AnalysisScene is a scene to analyze, with the size of its fingerprints.
type AnalysisScene struct {
	ID            uint
	Duration      int
	FingerprintAt *time.Time
	AudioItems    int
	VisualItems   int
}

// SceneFingerprint is the stored fingerprint of a scene (raw little-endian items).
type SceneFingerprint struct {
	ID       uint
	Duration int
	Audio    []byte
	Visual   []byte
}

// AnalysisCounts counts the scenes of an analysis.
type AnalysisCounts struct {
	// Total is the number of living scenes with a fingerprint
	Total   int64 `json:"total"`
	Done    int64 `json:"done"`
	Pending int64 `json:"pending"`
	Failed  int64 `json:"failed"`
}

// FingerprintAnalysisRepository stores the progress of the analyses of the fingerprints and
// reads the fingerprints they need.
type FingerprintAnalysisRepository interface {
	// MarkPending queues a scene (its fingerprint just completed, or an administrator asks).
	MarkPending(kind string, sceneID uint) error
	// NextPending returns the queued living scenes, oldest first.
	NextPending(kind string, limit int) ([]AnalysisScene, error)
	// NextForRun returns the living fingerprinted scenes of a scope after a scene ID, by ID.
	NextForRun(kind, scope string, afterID uint, limit int) ([]AnalysisScene, error)
	CountForRun(kind, scope string, afterID uint) (int, error)
	// SetDone records an analysis. A scene fingerprinted again meanwhile stays queued.
	SetDone(kind string, scenes []AnalysisScene) error
	// SetFailed counts a failed attempt; the scene stays queued under maxAttempts.
	SetFailed(kind string, scenes []AnalysisScene, message string, maxAttempts int) error
	Counts(kind string) (AnalysisCounts, error)
	// SceneStatus returns the state of a scene: pending, done, failed, or an AnalysisScene*.
	SceneStatus(kind string, sceneID uint) (string, error)

	GetRun(kind string) (*AnalysisRun, error)
	SaveRun(run *AnalysisRun) error

	// LoadFingerprints returns the fingerprints of scenes, trashed ones included, deleted ones
	// left out.
	LoadFingerprints(ids []uint) ([]SceneFingerprint, error)
	// ListExclusions returns the pairs marked "not duplicates" with one of the scenes.
	ListExclusions(ids []uint) ([]DuplicateExclusion, error)
}

type fingerprintAnalysisRepository struct{ db *gorm.DB }

func NewFingerprintAnalysisRepository(db *gorm.DB) FingerprintAnalysisRepository {
	return &fingerprintAnalysisRepository{db: db}
}

// octet_length reads the size from the TOAST pointer, not the fingerprint itself.
const analysisSceneColumns = `s.id, s.duration, s.fingerprint_at,
	COALESCE(octet_length(s.audio_fingerprint), 0) / 4 AS audio_items,
	COALESCE(octet_length(s.visual_fingerprint), 0) / 8 AS visual_items`

const analysisLiveSQL = "s.deleted_at IS NULL AND s.trashed_at IS NULL AND s.fingerprint_type IS NOT NULL"

// analysisMissingSQL keeps the scenes without an up to date analysis of the kind (1 parameter).
const analysisMissingSQL = `NOT EXISTS (SELECT 1 FROM fingerprint_analysis_states st
	WHERE st.kind = ? AND st.scene_id = s.id AND st.status = 'done'
	AND st.fingerprint_at IS NOT DISTINCT FROM s.fingerprint_at)`

func (r *fingerprintAnalysisRepository) MarkPending(kind string, sceneID uint) error {
	err := r.db.Exec(`INSERT INTO fingerprint_analysis_states (kind, scene_id, status) VALUES (?, ?, 'pending')
		ON CONFLICT (kind, scene_id) DO UPDATE SET status = 'pending', attempts = 0, error = '', updated_at = NOW()`, kind, sceneID).Error
	if err != nil {
		return fmt.Errorf("failed to queue the %s analysis of scene %d: %w", kind, sceneID, err)
	}
	return nil
}

func (r *fingerprintAnalysisRepository) NextPending(kind string, limit int) ([]AnalysisScene, error) {
	var out []AnalysisScene
	err := r.db.Raw(`SELECT `+analysisSceneColumns+`
		FROM fingerprint_analysis_states st JOIN scenes s ON s.id = st.scene_id
		WHERE st.kind = ? AND st.status = 'pending' AND `+analysisLiveSQL+`
		ORDER BY st.updated_at, st.scene_id LIMIT ?`, kind, limit).Scan(&out).Error
	if err != nil {
		return nil, fmt.Errorf("failed to list the scenes waiting for the %s analysis: %w", kind, err)
	}
	return out, nil
}

func (r *fingerprintAnalysisRepository) runScope(kind, scope string, afterID uint) (string, []any) {
	where, args := analysisLiveSQL+" AND s.id > ?", []any{afterID}
	if scope == AnalysisScopeMissing {
		where += " AND " + analysisMissingSQL
		args = append(args, kind)
	}
	return where, args
}

func (r *fingerprintAnalysisRepository) NextForRun(kind, scope string, afterID uint, limit int) ([]AnalysisScene, error) {
	where, args := r.runScope(kind, scope, afterID)
	var out []AnalysisScene
	err := r.db.Raw(`SELECT `+analysisSceneColumns+` FROM scenes s WHERE `+where+` ORDER BY s.id LIMIT ?`,
		append(args, limit)...).Scan(&out).Error
	if err != nil {
		return nil, fmt.Errorf("failed to list the scenes of the %s run: %w", kind, err)
	}
	return out, nil
}

func (r *fingerprintAnalysisRepository) CountForRun(kind, scope string, afterID uint) (int, error) {
	where, args := r.runScope(kind, scope, afterID)
	var n int64
	if err := r.db.Raw(`SELECT COUNT(*) FROM scenes s WHERE `+where, args...).Scan(&n).Error; err != nil {
		return 0, fmt.Errorf("failed to count the scenes of the %s run: %w", kind, err)
	}
	return int(n), nil
}

func (r *fingerprintAnalysisRepository) SetDone(kind string, scenes []AnalysisScene) error {
	if len(scenes) == 0 {
		return nil
	}
	rows := make([]AnalysisState, len(scenes))
	for i, s := range scenes {
		rows[i] = AnalysisState{Kind: kind, SceneID: s.ID, Status: AnalysisDone, FingerprintAt: s.FingerprintAt, UpdatedAt: time.Now()}
	}
	return r.db.Transaction(func(tx *gorm.DB) error {
		if err := tx.Clauses(clause.OnConflict{
			Columns:   []clause.Column{{Name: "kind"}, {Name: "scene_id"}},
			DoUpdates: clause.AssignmentColumns([]string{"status", "fingerprint_at", "attempts", "error", "updated_at"}),
		}).CreateInBatches(rows, 500).Error; err != nil {
			return fmt.Errorf("failed to record the %s analysis: %w", kind, err)
		}
		// Fingerprinted again while it was analyzed: back in the queue
		if err := tx.Exec(`UPDATE fingerprint_analysis_states st SET status = 'pending' FROM scenes s
			WHERE st.kind = ? AND st.scene_id = ANY(?) AND s.id = st.scene_id
			AND st.fingerprint_at IS DISTINCT FROM s.fingerprint_at`, kind, analysisSceneIDs(scenes)).Error; err != nil {
			return fmt.Errorf("failed to check the analyzed fingerprints: %w", err)
		}
		return nil
	})
}

func (r *fingerprintAnalysisRepository) SetFailed(kind string, scenes []AnalysisScene, message string, maxAttempts int) error {
	if len(scenes) == 0 {
		return nil
	}
	err := r.db.Exec(`INSERT INTO fingerprint_analysis_states AS st (kind, scene_id, status, attempts, error)
		SELECT ?, id, CASE WHEN ? <= 1 THEN 'failed' ELSE 'pending' END, 1, ? FROM unnest(?::bigint[]) AS id
		ON CONFLICT (kind, scene_id) DO UPDATE SET attempts = st.attempts + 1, error = EXCLUDED.error, updated_at = NOW(),
			status = CASE WHEN st.attempts + 1 >= ? THEN 'failed' ELSE 'pending' END`,
		kind, maxAttempts, message, analysisSceneIDs(scenes), maxAttempts).Error
	if err != nil {
		return fmt.Errorf("failed to record the failed %s analysis: %w", kind, err)
	}
	return nil
}

func (r *fingerprintAnalysisRepository) Counts(kind string) (AnalysisCounts, error) {
	var c AnalysisCounts
	err := r.db.Raw(`SELECT COUNT(*) AS total,
			COUNT(*) FILTER (WHERE st.status = 'done' AND st.fingerprint_at IS NOT DISTINCT FROM s.fingerprint_at) AS done,
			COUNT(*) FILTER (WHERE st.status = 'pending') AS pending,
			COUNT(*) FILTER (WHERE st.status = 'failed') AS failed
		FROM scenes s LEFT JOIN fingerprint_analysis_states st ON st.scene_id = s.id AND st.kind = ?
		WHERE `+analysisLiveSQL, kind).Scan(&c).Error
	if err != nil {
		return c, fmt.Errorf("failed to count the %s analysis: %w", kind, err)
	}
	return c, nil
}

func (r *fingerprintAnalysisRepository) SceneStatus(kind string, sceneID uint) (string, error) {
	var status string
	err := r.db.Raw(`SELECT CASE
			WHEN s.fingerprint_type IS NULL THEN 'no_fingerprint'
			WHEN st.status = 'done' AND st.fingerprint_at IS DISTINCT FROM s.fingerprint_at THEN 'none'
			ELSE COALESCE(st.status, 'none') END
		FROM scenes s LEFT JOIN fingerprint_analysis_states st ON st.scene_id = s.id AND st.kind = ?
		WHERE s.id = ?`, kind, sceneID).Scan(&status).Error
	if err != nil {
		return "", fmt.Errorf("failed to get the %s analysis of scene %d: %w", kind, sceneID, err)
	}
	return status, nil
}

func (r *fingerprintAnalysisRepository) GetRun(kind string) (*AnalysisRun, error) {
	var run AnalysisRun
	err := r.db.Where("kind = ?", kind).First(&run).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("failed to get the %s run: %w", kind, err)
	}
	return &run, nil
}

func (r *fingerprintAnalysisRepository) SaveRun(run *AnalysisRun) error {
	run.UpdatedAt = time.Now()
	if err := r.db.Clauses(clause.OnConflict{UpdateAll: true}).Create(run).Error; err != nil {
		return fmt.Errorf("failed to save the %s run: %w", run.Kind, err)
	}
	return nil
}

func (r *fingerprintAnalysisRepository) LoadFingerprints(ids []uint) ([]SceneFingerprint, error) {
	if len(ids) == 0 {
		return nil, nil
	}
	rows, err := r.db.Raw(`SELECT id, duration, audio_fingerprint, visual_fingerprint FROM scenes
		WHERE id = ANY(?) AND deleted_at IS NULL`, toInt64Array(ids)).Rows()
	if err != nil {
		return nil, fmt.Errorf("failed to load fingerprints: %w", err)
	}
	defer rows.Close()
	out := make([]SceneFingerprint, 0, len(ids))
	for rows.Next() {
		var f SceneFingerprint
		if err := rows.Scan(&f.ID, &f.Duration, &f.Audio, &f.Visual); err != nil {
			return nil, fmt.Errorf("failed to read a fingerprint: %w", err)
		}
		out = append(out, f)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("failed to read fingerprints: %w", err)
	}
	return out, nil
}

func (r *fingerprintAnalysisRepository) ListExclusions(ids []uint) ([]DuplicateExclusion, error) {
	var out []DuplicateExclusion
	if len(ids) == 0 {
		return out, nil
	}
	err := r.db.Where("scene_id_a = ANY(?) OR scene_id_b = ANY(?)", toInt64Array(ids), toInt64Array(ids)).Find(&out).Error
	if err != nil {
		return nil, fmt.Errorf("failed to list the excluded pairs: %w", err)
	}
	return out, nil
}

func analysisSceneIDs(scenes []AnalysisScene) pq.Int64Array {
	ids := make(pq.Int64Array, len(scenes))
	for i, s := range scenes {
		ids[i] = int64(s.ID)
	}
	return ids
}
