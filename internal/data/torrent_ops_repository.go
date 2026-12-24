package data

import (
	"database/sql/driver"
	"errors"
	"fmt"
	"time"

	"github.com/lib/pq"
	"gorm.io/gorm"
)

// TorrentOpsSettingsJSON is the raw JSONB settings object of torrent_ops_settings (decoded
// over the defaults by core.TorrentOpsSettingsService, so missing keys keep their default).
type TorrentOpsSettingsJSON []byte

// Value implements driver.Valuer (JSONB, sent as text).
func (j TorrentOpsSettingsJSON) Value() (driver.Value, error) {
	if len(j) == 0 {
		return "{}", nil
	}
	return string(j), nil
}

// Scan implements sql.Scanner (JSONB).
func (j *TorrentOpsSettingsJSON) Scan(value any) error {
	switch v := value.(type) {
	case []byte:
		*j = append(TorrentOpsSettingsJSON(nil), v...)
	case string:
		*j = TorrentOpsSettingsJSON(v)
	case nil:
		*j = TorrentOpsSettingsJSON("{}")
	default:
		return errors.New("failed to scan TorrentOpsSettingsJSON: expected []byte")
	}
	return nil
}

// TorrentOpsSettings is the singleton row of the torrent ops feature (migration 128): health
// check, disk guard, stream throttling and notification settings, and the throttling state.
type TorrentOpsSettings struct {
	ID       int                    `gorm:"primaryKey"`
	Settings TorrentOpsSettingsJSON `gorm:"type:jsonb;not null"`
	// ThrottleEngaged: GoonHub turned qBittorrent's alternative speed limits on (streams)
	ThrottleEngaged   bool `gorm:"not null"`
	ThrottleEngagedAt *time.Time
	UpdatedBy         *uint
	UpdatedAt         time.Time
}

func (TorrentOpsSettings) TableName() string { return "torrent_ops_settings" }

// TorrentHealthFile is one file of a torrent present in qBittorrent, as stored (health check).
type TorrentHealthFile struct {
	TorrentDBID uint    `gorm:"column:torrent_db_id"`
	FileIndex   int     `gorm:"column:file_index"`
	Path        string  `gorm:"column:path"`
	Size        int64   `gorm:"column:size"`
	Priority    int     `gorm:"column:priority"`
	Progress    float64 `gorm:"column:progress"`
	SceneID     *uint   `gorm:"column:scene_id"`
}

// TorrentHealthLink is a file of a torrent linked to a scene.
type TorrentHealthLink struct {
	TorrentDBID uint `gorm:"column:torrent_db_id"`
	FileIndex   int  `gorm:"column:file_index"`
}

// TorrentOpsRepository stores the ops settings and reads what the health check needs. It
// never writes torrent_files (the link columns belong to the link feature).
type TorrentOpsRepository interface {
	// GetSettings returns the row (created by migration 128); nil when missing.
	GetSettings() (*TorrentOpsSettings, error)
	// SaveSettings writes the settings object.
	SaveSettings(settings TorrentOpsSettingsJSON, updatedBy *uint) error
	// SetThrottleEngaged records whether GoonHub turned the alternative speed limits on.
	SetThrottleEngaged(engaged bool, at time.Time) error
	// ListHealthFiles returns the stored files of the given torrents still in qBittorrent.
	ListHealthFiles(torrentIDs []uint) ([]TorrentHealthFile, error)
	// ListHealthLinks returns the files linked to a scene of the torrents still in qBittorrent.
	ListHealthLinks() ([]TorrentHealthLink, error)
	// ExistingScenePaths maps the given paths that are a scene (not deleted) or a known copy
	// of a scene to the scene id.
	ExistingScenePaths(paths []string) (map[string]uint, error)
}

type TorrentOpsRepositoryImpl struct {
	DB *gorm.DB
}

func NewTorrentOpsRepository(db *gorm.DB) *TorrentOpsRepositoryImpl {
	return &TorrentOpsRepositoryImpl{DB: db}
}

func (r *TorrentOpsRepositoryImpl) GetSettings() (*TorrentOpsSettings, error) {
	var row TorrentOpsSettings
	if err := r.DB.Where("id = ?", 1).Take(&row).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil
		}
		return nil, fmt.Errorf("failed to read the torrent ops settings: %w", err)
	}
	return &row, nil
}

func (r *TorrentOpsRepositoryImpl) SaveSettings(settings TorrentOpsSettingsJSON, updatedBy *uint) error {
	err := r.DB.Exec(`INSERT INTO torrent_ops_settings (id, settings, updated_by, updated_at) VALUES (1, ?::jsonb, ?, NOW())
		ON CONFLICT (id) DO UPDATE SET settings = EXCLUDED.settings, updated_by = EXCLUDED.updated_by, updated_at = NOW()`,
		settings, updatedBy).Error
	if err != nil {
		return fmt.Errorf("failed to save the torrent ops settings: %w", err)
	}
	return nil
}

func (r *TorrentOpsRepositoryImpl) SetThrottleEngaged(engaged bool, at time.Time) error {
	var engagedAt *time.Time
	if engaged {
		engagedAt = &at
	}
	err := r.DB.Exec(`INSERT INTO torrent_ops_settings (id, throttle_engaged, throttle_engaged_at) VALUES (1, ?, ?)
		ON CONFLICT (id) DO UPDATE SET throttle_engaged = EXCLUDED.throttle_engaged, throttle_engaged_at = EXCLUDED.throttle_engaged_at`,
		engaged, engagedAt).Error
	if err != nil {
		return fmt.Errorf("failed to save the throttling state: %w", err)
	}
	return nil
}

func (r *TorrentOpsRepositoryImpl) ListHealthLinks() ([]TorrentHealthLink, error) {
	var out []TorrentHealthLink
	err := r.DB.Raw(`SELECT f.torrent_id AS torrent_db_id, f.file_index
		FROM torrent_files f JOIN torrents t ON t.id = f.torrent_id
		WHERE f.scene_id IS NOT NULL AND t.removed_from_client_at IS NULL`).Scan(&out).Error
	if err != nil {
		return nil, fmt.Errorf("failed to list the linked torrent files: %w", err)
	}
	return out, nil
}

func (r *TorrentOpsRepositoryImpl) ListHealthFiles(torrentIDs []uint) ([]TorrentHealthFile, error) {
	var out []TorrentHealthFile
	if len(torrentIDs) == 0 {
		return out, nil
	}
	ids := make(pq.Int64Array, len(torrentIDs))
	for i, id := range torrentIDs {
		ids[i] = int64(id)
	}
	err := r.DB.Raw(`SELECT f.torrent_id AS torrent_db_id, f.file_index, f.path, f.size, f.priority, f.progress, f.scene_id
		FROM torrent_files f JOIN torrents t ON t.id = f.torrent_id
		WHERE t.removed_from_client_at IS NULL AND f.torrent_id = ANY(?)
		ORDER BY f.torrent_id, f.file_index`, ids).Scan(&out).Error
	if err != nil {
		return nil, fmt.Errorf("failed to list torrent files: %w", err)
	}
	return out, nil
}

// existingPathsChunk bounds the paths of one query.
const existingPathsChunk = 1000

func (r *TorrentOpsRepositoryImpl) ExistingScenePaths(paths []string) (map[string]uint, error) {
	out := make(map[string]uint)
	type row struct {
		Path    string `gorm:"column:path"`
		SceneID uint   `gorm:"column:scene_id"`
	}
	for start := 0; start < len(paths); start += existingPathsChunk {
		end := min(start+existingPathsChunk, len(paths))
		chunk := pq.StringArray(paths[start:end])
		var rows []row
		err := r.DB.Raw(`SELECT stored_path AS path, id AS scene_id FROM scenes WHERE deleted_at IS NULL AND stored_path = ANY(?)
			UNION ALL
			SELECT c.stored_path AS path, c.scene_id FROM scene_copies c JOIN scenes s ON s.id = c.scene_id
			WHERE s.deleted_at IS NULL AND c.stored_path = ANY(?)`, chunk, chunk).Scan(&rows).Error
		if err != nil {
			return nil, fmt.Errorf("failed to look up scene paths: %w", err)
		}
		for _, rw := range rows {
			if _, ok := out[rw.Path]; !ok {
				out[rw.Path] = rw.SceneID
			}
		}
	}
	return out, nil
}
