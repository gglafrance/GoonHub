package data

import (
	"errors"
	"fmt"
	"time"

	"gorm.io/gorm"
)

// SegmentSettings are the runtime settings of the tracklists (singleton row id 1, migration
// 146, docs/TRACKLISTS.md).
type SegmentSettings struct {
	ID                int       `gorm:"primaryKey" json:"-"`
	Enabled           bool      `json:"enabled"`
	AnalyzeNew        bool      `json:"analyze_new"`
	AudioEnabled      bool      `json:"audio_enabled"`
	VisualEnabled     bool      `json:"visual_enabled"`
	MinAudioSeconds   float64   `json:"min_audio_seconds"`
	MinVisualSeconds  float64   `json:"min_visual_seconds"`
	AudioMaxBitError  float64   `json:"audio_max_bit_error"`
	VisualMaxDistance int       `json:"visual_max_distance"`
	MaxHashScenes     int       `json:"max_hash_scenes"`
	CopyCoverage      float64   `json:"copy_coverage"`
	MarkerLabel       string    `json:"marker_label"`
	BatchHashes       int       `json:"batch_hashes"`
	ClickhouseThreads int       `json:"clickhouse_threads"`
	PauseMs           int       `json:"pause_ms"`
	UpdatedAt         time.Time `json:"updated_at"`
}

func (SegmentSettings) TableName() string { return "segment_settings" }

// DefaultSegmentSettings are the values of the migration (used when the row is missing).
func DefaultSegmentSettings() SegmentSettings {
	return SegmentSettings{ID: 1, Enabled: true, AnalyzeNew: true, AudioEnabled: true, VisualEnabled: true,
		MinAudioSeconds: 6, MinVisualSeconds: 10, AudioMaxBitError: 8, VisualMaxDistance: 8, MaxHashScenes: 30,
		CopyCoverage: 0.85, MarkerLabel: "Excerpt", BatchHashes: 600000, ClickhouseThreads: 2, PauseMs: 1000}
}

// SceneSegment is a passage shared by two scenes, stored once with SceneAID < SceneBID.
type SceneSegment struct {
	ID         uint       `gorm:"primaryKey"`
	SceneAID   uint       `gorm:"column:scene_a_id;not null"`
	SceneBID   uint       `gorm:"column:scene_b_id;not null"`
	AStart     float64    `gorm:"column:a_start;not null"`
	AEnd       float64    `gorm:"column:a_end;not null"`
	BStart     float64    `gorm:"column:b_start;not null"`
	BEnd       float64    `gorm:"column:b_end;not null"`
	MatchType  string     `gorm:"not null"`
	Confidence float64    `gorm:"not null"`
	HiddenAt   *time.Time `gorm:"column:hidden_at"`
	HiddenBy   *uint      `gorm:"column:hidden_by"`
	CreatedAt  time.Time
}

func (SceneSegment) TableName() string { return "scene_segments" }

// SegmentScene is the card data of a scene of a tracklist.
type SegmentScene struct {
	ID            uint
	Title         string
	Duration      int
	Width         int
	Height        int
	ThumbnailPath string
	Type          string
	// IsCompilation is what an editor said, nil when nobody did
	IsCompilation *bool
}

// HiddenSegment is a hidden passage with the titles of its scenes.
type HiddenSegment struct {
	SceneSegment
	TitleA       string
	TitleB       string
	HiddenByName string
}

// SegmentRepository stores the passages shared by the scenes.
type SegmentRepository interface {
	GetSettings() (SegmentSettings, error)
	SaveSettings(s SegmentSettings) error

	// ReplaceSceneSegments replaces every passage of a scene. Hidden ones are kept, and a new
	// passage overlapping a hidden one of the same pair on both sides is dropped. Returns how
	// many were stored.
	ReplaceSceneSegments(sceneID uint, segments []SceneSegment) (int, error)
	// ListTouching returns the visible passages of scenes, both sides living, not marked "not
	// duplicates", at most limit.
	ListTouching(sceneIDs []uint, limit int) ([]SceneSegment, error)
	// GetScenes returns the card data of living scenes.
	GetScenes(ids []uint) ([]SegmentScene, error)
	// SetCompilation records whether a scene is a compilation, nil forgets it.
	SetCompilation(sceneID uint, isCompilation *bool, userID uint) error

	// HideSegments hides passages (hidden true) or shows them again; returns how many changed.
	HideSegments(ids []uint, hidden bool, userID uint) (int64, error)
	ListHidden(page, limit int) ([]HiddenSegment, int64, error)
	// CountSegments returns the number of visible passages and of scenes having some.
	CountSegments() (segments, scenes int64, err error)
}

type segmentRepository struct{ db *gorm.DB }

func NewSegmentRepository(db *gorm.DB) SegmentRepository { return &segmentRepository{db: db} }

func (r *segmentRepository) GetSettings() (SegmentSettings, error) {
	var s SegmentSettings
	err := r.db.First(&s, 1).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return DefaultSegmentSettings(), nil
	}
	if err != nil {
		return s, fmt.Errorf("failed to get the tracklist settings: %w", err)
	}
	return s, nil
}

func (r *segmentRepository) SaveSettings(s SegmentSettings) error {
	s.ID = 1
	s.UpdatedAt = time.Now()
	if err := r.db.Save(&s).Error; err != nil {
		return fmt.Errorf("failed to save the tracklist settings: %w", err)
	}
	return nil
}

// liveSegmentSQL keeps the visible passages between two living scenes that no administrator
// marked as unrelated.
var liveSegmentSQL = "sg.hidden_at IS NULL AND " + liveSceneRefSQL("sg.scene_a_id") + " AND " + liveSceneRefSQL("sg.scene_b_id") + `
	AND NOT EXISTS (SELECT 1 FROM duplicate_exclusions de WHERE de.scene_id_a = sg.scene_a_id AND de.scene_id_b = sg.scene_b_id)`

func (r *segmentRepository) ReplaceSceneSegments(sceneID uint, segments []SceneSegment) (int, error) {
	stored := 0
	err := r.db.Transaction(func(tx *gorm.DB) error {
		var hidden []SceneSegment
		if err := tx.Where("(scene_a_id = ? OR scene_b_id = ?) AND hidden_at IS NOT NULL", sceneID, sceneID).Find(&hidden).Error; err != nil {
			return err
		}
		if err := tx.Where("(scene_a_id = ? OR scene_b_id = ?) AND hidden_at IS NULL", sceneID, sceneID).Delete(&SceneSegment{}).Error; err != nil {
			return err
		}
		keep := make([]SceneSegment, 0, len(segments))
		for _, s := range segments {
			if !hiddenBefore(s, hidden) {
				keep = append(keep, s)
			}
		}
		stored = len(keep)
		if stored == 0 {
			return nil
		}
		return tx.CreateInBatches(keep, 500).Error
	})
	if err != nil {
		return 0, fmt.Errorf("failed to store the shared passages of scene %d: %w", sceneID, err)
	}
	return stored, nil
}

// hiddenBefore tells whether a passage is one an administrator hid, maybe with slightly
// different limits.
func hiddenBefore(s SceneSegment, hidden []SceneSegment) bool {
	overlaps := func(aStart, aEnd, bStart, bEnd float64) bool {
		return min(aEnd, bEnd)-max(aStart, bStart) >= 0.5*min(aEnd-aStart, bEnd-bStart)
	}
	for _, h := range hidden {
		if h.SceneAID == s.SceneAID && h.SceneBID == s.SceneBID &&
			overlaps(h.AStart, h.AEnd, s.AStart, s.AEnd) && overlaps(h.BStart, h.BEnd, s.BStart, s.BEnd) {
			return true
		}
	}
	return false
}

func (r *segmentRepository) ListTouching(sceneIDs []uint, limit int) ([]SceneSegment, error) {
	var out []SceneSegment
	if len(sceneIDs) == 0 {
		return out, nil
	}
	ids := toInt64Array(sceneIDs)
	// UNION instead of OR: each branch uses its own index
	err := r.db.Raw(`SELECT * FROM (
			SELECT sg.* FROM scene_segments sg WHERE sg.scene_a_id = ANY(?) AND `+liveSegmentSQL+`
			UNION
			SELECT sg.* FROM scene_segments sg WHERE sg.scene_b_id = ANY(?) AND `+liveSegmentSQL+`
		) t ORDER BY t.confidence * (t.a_end - t.a_start) DESC, t.id LIMIT ?`, ids, ids, limit).Scan(&out).Error
	if err != nil {
		return nil, fmt.Errorf("failed to list the shared passages: %w", err)
	}
	return out, nil
}

func (r *segmentRepository) GetScenes(ids []uint) ([]SegmentScene, error) {
	var out []SegmentScene
	if len(ids) == 0 {
		return out, nil
	}
	err := r.db.Raw(`SELECT s.id, s.title, s.duration, s.width, s.height, s.thumbnail_path, s.type, f.is_compilation
		FROM scenes s LEFT JOIN scene_compilation_flags f ON f.scene_id = s.id
		WHERE s.id = ANY(?) AND s.deleted_at IS NULL AND s.trashed_at IS NULL`, toInt64Array(ids)).Scan(&out).Error
	if err != nil {
		return nil, fmt.Errorf("failed to get the scenes of a tracklist: %w", err)
	}
	return out, nil
}

func (r *segmentRepository) SetCompilation(sceneID uint, isCompilation *bool, userID uint) error {
	var err error
	if isCompilation == nil {
		err = r.db.Exec(`DELETE FROM scene_compilation_flags WHERE scene_id = ?`, sceneID).Error
	} else {
		err = r.db.Exec(`INSERT INTO scene_compilation_flags (scene_id, is_compilation, set_by) VALUES (?, ?, ?)
			ON CONFLICT (scene_id) DO UPDATE SET is_compilation = EXCLUDED.is_compilation, set_by = EXCLUDED.set_by, updated_at = NOW()`,
			sceneID, *isCompilation, userID).Error
	}
	if err != nil {
		return fmt.Errorf("failed to record whether scene %d is a compilation: %w", sceneID, err)
	}
	return nil
}

func (r *segmentRepository) HideSegments(ids []uint, hidden bool, userID uint) (int64, error) {
	set := map[string]any{"hidden_at": nil, "hidden_by": nil}
	where := "id = ANY(?) AND hidden_at IS NOT NULL"
	if hidden {
		set = map[string]any{"hidden_at": time.Now(), "hidden_by": userID}
		where = "id = ANY(?) AND hidden_at IS NULL"
	}
	res := r.db.Model(&SceneSegment{}).Where(where, toInt64Array(ids)).Updates(set)
	if res.Error != nil {
		return 0, fmt.Errorf("failed to update the shared passages: %w", res.Error)
	}
	return res.RowsAffected, nil
}

func (r *segmentRepository) ListHidden(page, limit int) ([]HiddenSegment, int64, error) {
	var total int64
	if err := r.db.Model(&SceneSegment{}).Where("hidden_at IS NOT NULL").Count(&total).Error; err != nil {
		return nil, 0, fmt.Errorf("failed to count the hidden passages: %w", err)
	}
	var out []HiddenSegment
	err := r.db.Raw(`SELECT sg.*, a.title AS title_a, b.title AS title_b, COALESCE(u.username, '') AS hidden_by_name
		FROM scene_segments sg JOIN scenes a ON a.id = sg.scene_a_id JOIN scenes b ON b.id = sg.scene_b_id
		LEFT JOIN users u ON u.id = sg.hidden_by
		WHERE sg.hidden_at IS NOT NULL ORDER BY sg.hidden_at DESC, sg.id DESC LIMIT ? OFFSET ?`, limit, (page-1)*limit).Scan(&out).Error
	if err != nil {
		return nil, 0, fmt.Errorf("failed to list the hidden passages: %w", err)
	}
	return out, total, nil
}

func (r *segmentRepository) CountSegments() (int64, int64, error) {
	var c struct{ Segments, Scenes int64 }
	err := r.db.Raw(`SELECT (SELECT COUNT(*) FROM scene_segments WHERE hidden_at IS NULL) AS segments,
		(SELECT COUNT(*) FROM (SELECT scene_a_id FROM scene_segments WHERE hidden_at IS NULL
			UNION SELECT scene_b_id FROM scene_segments WHERE hidden_at IS NULL) t) AS scenes`).Scan(&c).Error
	if err != nil {
		return 0, 0, fmt.Errorf("failed to count the shared passages: %w", err)
	}
	return c.Segments, c.Scenes, nil
}
