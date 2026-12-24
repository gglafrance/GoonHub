package data

import (
	"fmt"
	"strings"
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// Integrity check statuses (scene_integrity_checks.status, docs/INTEGRITY_CHECK.md).
const (
	IntegrityStatusOK         = "ok"
	IntegrityStatusWarning    = "warning"
	IntegrityStatusCorrupt    = "corrupt"
	IntegrityStatusUnreadable = "unreadable"
)

// IntegrityStatuses lists the statuses in display order.
var IntegrityStatuses = []string{IntegrityStatusOK, IntegrityStatusWarning, IntegrityStatusCorrupt, IntegrityStatusUnreadable}

// Filters of the integrity list that are not a status.
const (
	// IntegrityFilterNonOK: warning, corrupt or unreadable
	IntegrityFilterNonOK = "non_ok"
	// IntegrityFilterUnchecked: never checked, or the file changed since (size)
	IntegrityFilterUnchecked = "unchecked"
	// IntegrityFilterChanged: checked, but the file size changed since
	IntegrityFilterChanged = "changed"
	// IntegrityFilterSuspect: not checked yet, but processing failed on it with a corruption-type
	// error (or it is flagged corrupted)
	IntegrityFilterSuspect = "suspect"
)

// Scopes of a bulk integrity run.
const (
	IntegrityScopeMissing = "missing" // never checked, or the file changed (size) since
	IntegrityScopeAll     = "all"
	IntegrityScopeNonOK   = "non_ok" // last check not ok
	IntegrityScopeSuspect = "suspect"
)

// SceneIntegrityCheck is the result of the last integrity check of a scene (migration 132).
type SceneIntegrityCheck struct {
	SceneID         uint       `gorm:"primaryKey;autoIncrement:false;column:scene_id" json:"scene_id"`
	Status          string     `gorm:"size:16;not null" json:"status"`
	Mode            string     `gorm:"size:8;not null" json:"mode"`
	ErrorCount      int        `gorm:"not null;default:0" json:"error_count"`
	Summary         string     `gorm:"type:text;not null;default:''" json:"summary"`
	ErrorExcerpt    string     `gorm:"type:text;not null;default:''" json:"error_excerpt"`
	DecodedSeconds  float64    `gorm:"not null;default:0" json:"decoded_seconds"`
	ExpectedSeconds float64    `gorm:"not null;default:0" json:"expected_seconds"`
	FileSize        *int64     `json:"file_size"`
	FileModTime     *time.Time `json:"file_mod_time"`
	CheckedAt       time.Time  `gorm:"not null" json:"checked_at"`
	CheckDurationMs int64      `gorm:"not null;default:0" json:"check_duration_ms"`
}

func (SceneIntegrityCheck) TableName() string { return "scene_integrity_checks" }

// IntegritySummary counts the live scenes (not trashed nor deleted) per integrity status.
type IntegritySummary struct {
	TotalScenes int64            `json:"total_scenes"`
	Counts      map[string]int64 `json:"counts"`
	// Unchecked: never checked, or the file size changed since the check (Changed of them)
	Unchecked int64 `json:"unchecked"`
	Changed   int64 `json:"changed"`
	// Suspect: unchecked scenes whose processing failed with a corruption-type error
	Suspect       int64      `json:"suspect"`
	LastCheckedAt *time.Time `json:"last_checked_at"`
}

// IntegrityListFilter selects the scenes of the integrity list.
type IntegrityListFilter struct {
	// Status is a status, IntegrityFilterNonOK, IntegrityFilterUnchecked,
	// IntegrityFilterChanged, IntegrityFilterSuspect, or "" for every checked scene
	Status string
	// Query is a case-insensitive substring of the title
	Query string
}

// IntegrityListRow is one scene of the integrity list. The check fields are empty for an
// unchecked scene.
type IntegrityListRow struct {
	SceneID         uint       `json:"scene_id"`
	Title           string     `json:"title"`
	StoredPath      string     `json:"-"`
	SceneSize       int64      `json:"-"`
	Duration        int        `json:"duration"`
	Status          *string    `json:"status"`
	Mode            *string    `json:"mode"`
	ErrorCount      *int       `json:"error_count"`
	Summary         *string    `json:"summary"`
	ErrorExcerpt    *string    `json:"error_excerpt"`
	DecodedSeconds  *float64   `json:"decoded_seconds"`
	ExpectedSeconds *float64   `json:"expected_seconds"`
	FileSize        *int64     `json:"file_size"`
	FileModTime     *time.Time `json:"file_mod_time"`
	CheckedAt       *time.Time `json:"checked_at"`
	CheckDurationMs *int64     `json:"check_duration_ms"`
	// SuspectError is the processing error that makes an unchecked scene suspect
	SuspectError *string `json:"suspect_error"`
}

// IntegrityRepository stores the integrity check results.
type IntegrityRepository interface {
	// Upsert saves the result of a check (replaces the previous one).
	Upsert(rec *SceneIntegrityCheck) error
	// GetBySceneID returns the last check of a scene (nil when never checked).
	GetBySceneID(sceneID uint) (*SceneIntegrityCheck, error)
	// Summary counts the live scenes per status.
	Summary() (*IntegritySummary, error)
	// List returns a page of the scenes matching the filter (most recent check first; unchecked
	// scenes by ID) and the total.
	List(filter IntegrityListFilter, page, limit int) ([]IntegrityListRow, int64, error)
	// TargetScenes returns the live scenes a bulk run of the scope would check (ID, title,
	// duration), without those that already have a pending or running integrity job. sceneIDs
	// limits the run to these scenes (nil = the whole library).
	TargetScenes(scope string, sceneIDs []uint) ([]Scene, error)
}

type IntegrityRepositoryImpl struct {
	DB *gorm.DB
}

func NewIntegrityRepository(db *gorm.DB) *IntegrityRepositoryImpl {
	return &IntegrityRepositoryImpl{DB: db}
}

// integrityLiveScenesSQL keeps the scenes that are neither deleted nor in the trash.
const integrityLiveScenesSQL = "scenes.deleted_at IS NULL AND scenes.trashed_at IS NULL"

// integrityChangedSQL: the file size known to the library differs from the size at check time
// (sizes 0 are unknown, never a change). A file rewritten with the same size is caught by the
// modification time, compared when a scene is shown (one stat), not here.
const integrityChangedSQL = "COALESCE(scenes.size > 0 AND sic.file_size IS NOT NULL AND sic.file_size <> scenes.size, false)"

// IntegrityUncheckedSQL selects the scenes (joined as sic on scene_integrity_checks, LEFT JOIN)
// that need a check: never checked, or changed since.
const IntegrityUncheckedSQL = "(sic.scene_id IS NULL OR " + integrityChangedSQL + ")"

// integritySuspectPatterns: processing errors that point at a broken file.
var integritySuspectPatterns = []string{
	"%corrupt%", "%invalid data found%", "%moov atom%", "%partial file%", "%end of file%",
	"%error while decoding%", "%could not find codec parameters%", "%failed to parse duration%",
}

// integritySuspectExistsSQL selects the suspect scenes: flagged corrupted by the metadata job,
// or failing a processing phase with a corruption-type error.
func integritySuspectExistsSQL() string {
	// IN: the few failures are read once, not once per scene
	return "(scenes.is_corrupted OR scenes.id IN (SELECT spf.scene_id FROM scene_phase_failures spf WHERE " +
		integritySuspectLikesSQL() + "))"
}

// integritySuspectLikesSQL matches spf.last_error against the suspect patterns (one argument
// per pattern: integritySuspectArgs).
func integritySuspectLikesSQL() string {
	likes := make([]string, len(integritySuspectPatterns))
	for i := range integritySuspectPatterns {
		likes[i] = "spf.last_error ILIKE ?"
	}
	return strings.Join(likes, " OR ")
}

func integritySuspectArgs() []any {
	args := make([]any, len(integritySuspectPatterns))
	for i, p := range integritySuspectPatterns {
		args[i] = p
	}
	return args
}

func (r *IntegrityRepositoryImpl) Upsert(rec *SceneIntegrityCheck) error {
	if rec.CheckedAt.IsZero() {
		rec.CheckedAt = time.Now()
	}
	return r.DB.Clauses(clause.OnConflict{
		Columns:   []clause.Column{{Name: "scene_id"}},
		UpdateAll: true,
	}).Create(rec).Error
}

func (r *IntegrityRepositoryImpl) GetBySceneID(sceneID uint) (*SceneIntegrityCheck, error) {
	var rec SceneIntegrityCheck
	err := r.DB.Where("scene_id = ?", sceneID).Limit(1).Find(&rec).Error
	if err != nil {
		return nil, err
	}
	if rec.SceneID == 0 {
		return nil, nil
	}
	return &rec, nil
}

// liveWithChecks is scenes LEFT JOIN scene_integrity_checks sic, live scenes only.
func (r *IntegrityRepositoryImpl) liveWithChecks() *gorm.DB {
	return r.DB.Table("scenes").
		Joins("LEFT JOIN scene_integrity_checks sic ON sic.scene_id = scenes.id").
		Where(integrityLiveScenesSQL)
}

func (r *IntegrityRepositoryImpl) Summary() (*IntegritySummary, error) {
	var row struct {
		Total         int64
		OK            int64
		Warning       int64
		Corrupt       int64
		Unreadable    int64
		Unchecked     int64
		Changed       int64
		LastCheckedAt *time.Time
	}
	err := r.liveWithChecks().Select(`
		COUNT(*) AS total,
		COUNT(*) FILTER (WHERE sic.status = 'ok' AND NOT ` + integrityChangedSQL + `) AS ok,
		COUNT(*) FILTER (WHERE sic.status = 'warning' AND NOT ` + integrityChangedSQL + `) AS warning,
		COUNT(*) FILTER (WHERE sic.status = 'corrupt' AND NOT ` + integrityChangedSQL + `) AS corrupt,
		COUNT(*) FILTER (WHERE sic.status = 'unreadable' AND NOT ` + integrityChangedSQL + `) AS unreadable,
		COUNT(*) FILTER (WHERE ` + IntegrityUncheckedSQL + `) AS unchecked,
		COUNT(*) FILTER (WHERE ` + integrityChangedSQL + `) AS changed,
		MAX(sic.checked_at) AS last_checked_at`).Scan(&row).Error
	if err != nil {
		return nil, fmt.Errorf("failed to count integrity checks: %w", err)
	}
	var suspect int64
	if err := r.liveWithChecks().Where(IntegrityUncheckedSQL).
		Where(integritySuspectExistsSQL(), integritySuspectArgs()...).
		Count(&suspect).Error; err != nil {
		return nil, fmt.Errorf("failed to count suspect scenes: %w", err)
	}
	return &IntegritySummary{
		TotalScenes: row.Total,
		Counts: map[string]int64{
			IntegrityStatusOK:         row.OK,
			IntegrityStatusWarning:    row.Warning,
			IntegrityStatusCorrupt:    row.Corrupt,
			IntegrityStatusUnreadable: row.Unreadable,
		},
		Unchecked:     row.Unchecked,
		Changed:       row.Changed,
		Suspect:       suspect,
		LastCheckedAt: row.LastCheckedAt,
	}, nil
}

// filtered applies a list filter to liveWithChecks.
func (r *IntegrityRepositoryImpl) filtered(filter IntegrityListFilter) (*gorm.DB, error) {
	q := r.liveWithChecks()
	switch filter.Status {
	case "":
		q = q.Where("sic.scene_id IS NOT NULL")
	case IntegrityStatusOK, IntegrityStatusWarning, IntegrityStatusCorrupt, IntegrityStatusUnreadable:
		q = q.Where("sic.status = ? AND NOT "+integrityChangedSQL, filter.Status)
	case IntegrityFilterNonOK:
		q = q.Where("sic.status <> 'ok' AND NOT " + integrityChangedSQL)
	case IntegrityFilterUnchecked:
		q = q.Where(IntegrityUncheckedSQL)
	case IntegrityFilterChanged:
		q = q.Where(integrityChangedSQL)
	case IntegrityFilterSuspect:
		q = q.Where(IntegrityUncheckedSQL).Where(integritySuspectExistsSQL(), integritySuspectArgs()...)
	default:
		return nil, fmt.Errorf("unknown integrity filter %q", filter.Status)
	}
	if query := strings.TrimSpace(filter.Query); query != "" {
		q = q.Where("scenes.title ILIKE ?", "%"+escapeLike(query)+"%")
	}
	return q, nil
}

func (r *IntegrityRepositoryImpl) List(filter IntegrityListFilter, page, limit int) ([]IntegrityListRow, int64, error) {
	if page < 1 {
		page = 1
	}
	if limit < 1 {
		limit = 20
	}
	q, err := r.filtered(filter)
	if err != nil {
		return nil, 0, err
	}
	var total int64
	if err := q.Count(&total).Error; err != nil {
		return nil, 0, fmt.Errorf("failed to count integrity rows: %w", err)
	}
	q, _ = r.filtered(filter)
	// The processing error that makes an unchecked scene suspect (NULL for the others)
	suspectError := `CASE WHEN ` + IntegrityUncheckedSQL + ` THEN COALESCE(
		(SELECT spf.last_error FROM scene_phase_failures spf WHERE spf.scene_id = scenes.id AND (` + integritySuspectLikesSQL() + `)
			ORDER BY spf.last_failed_at DESC LIMIT 1),
		CASE WHEN scenes.is_corrupted THEN 'Flagged as corrupted during processing' END) END AS suspect_error`
	var rows []IntegrityListRow
	err = q.Select(`scenes.id AS scene_id, scenes.title, scenes.stored_path, scenes.size AS scene_size, scenes.duration,
		sic.status, sic.mode, sic.error_count, sic.summary, sic.error_excerpt, sic.decoded_seconds,
		sic.expected_seconds, sic.file_size, sic.file_mod_time, sic.checked_at, sic.check_duration_ms, `+suspectError, integritySuspectArgs()...).
		Order("sic.checked_at DESC NULLS LAST, scenes.id DESC").
		Offset((page - 1) * limit).Limit(limit).
		Scan(&rows).Error
	if err != nil {
		return nil, 0, fmt.Errorf("failed to list integrity rows: %w", err)
	}
	return rows, total, nil
}

func (r *IntegrityRepositoryImpl) TargetScenes(scope string, sceneIDs []uint) ([]Scene, error) {
	q := r.liveWithChecks().
		Where("NOT EXISTS (SELECT 1 FROM job_history jh WHERE jh.scene_id = scenes.id AND jh.phase = 'integrity' AND jh.status IN ('pending', 'running'))")
	switch scope {
	case IntegrityScopeAll:
	case IntegrityScopeMissing, "":
		q = q.Where(IntegrityUncheckedSQL)
	case IntegrityScopeNonOK:
		q = q.Where("sic.status IS NOT NULL AND sic.status <> 'ok'")
	case IntegrityScopeSuspect:
		q = q.Where(IntegrityUncheckedSQL).Where(integritySuspectExistsSQL(), integritySuspectArgs()...)
	default:
		return nil, fmt.Errorf("unknown integrity scope %q", scope)
	}
	if sceneIDs != nil {
		if len(sceneIDs) == 0 {
			return nil, nil
		}
		q = q.Where("scenes.id IN ?", sceneIDs)
	}
	var scenes []Scene
	if err := q.Select("scenes.id, scenes.title, scenes.duration").Order("scenes.id").Find(&scenes).Error; err != nil {
		return nil, fmt.Errorf("failed to list the scenes to check: %w", err)
	}
	return scenes, nil
}
