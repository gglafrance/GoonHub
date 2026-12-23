package data

import (
	"errors"
	"fmt"
	"regexp"
	"strings"
	"time"

	"goonhub/internal/playability"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// TorrentPreviewRepository stores the torrent previews (migration 127): settings, preview
// states and peeks, plus the image counts of the torrents (from torrent_files).
type TorrentPreviewRepository interface {
	// GetSettings returns the settings row (defaults when missing).
	GetSettings() (*TorrentPreviewSettings, error)
	SaveSettings(s *TorrentPreviewSettings) error

	// GetState returns the preview state of a torrent, nil when there is none.
	GetState(torrentID uint) (*TorrentPreviewState, error)
	// SaveState inserts or replaces the state of a torrent.
	SaveState(s *TorrentPreviewState) error
	DeleteState(torrentID uint) error
	ListStates() ([]TorrentPreviewState, error)

	// GetPeek returns the peek of a file, nil when there is none.
	GetPeek(torrentID uint, fileIndex int) (*TorrentPeek, error)
	ListPeeks(torrentID uint) ([]TorrentPeek, error)
	// ListActivePeeks returns the queued, downloading and extracting peeks, and those whose
	// file priority is still raised (to set back), oldest first.
	ListActivePeeks() ([]TorrentPeek, error)
	// SavePeek inserts a peek (replacing a finished one of the same file) or updates it.
	SavePeek(p *TorrentPeek) error
	DeletePeek(id uint) error

	// ImageCounts counts the image files (by extension) of every torrent having some.
	ImageCounts(extensions []string) (map[uint]TorrentImageCount, error)
}

type TorrentPreviewRepositoryImpl struct {
	DB *gorm.DB
}

func NewTorrentPreviewRepository(db *gorm.DB) *TorrentPreviewRepositoryImpl {
	return &TorrentPreviewRepositoryImpl{DB: db}
}

func (r *TorrentPreviewRepositoryImpl) GetSettings() (*TorrentPreviewSettings, error) {
	var row TorrentPreviewSettings
	if err := r.DB.Where("id = ?", 1).Take(&row).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			d := DefaultTorrentPreviewSettings()
			return &d, nil
		}
		return nil, fmt.Errorf("failed to read the torrent preview settings: %w", err)
	}
	return &row, nil
}

func (r *TorrentPreviewRepositoryImpl) SaveSettings(s *TorrentPreviewSettings) error {
	row := *s
	row.ID = 1
	row.UpdatedAt = time.Now()
	err := r.DB.Clauses(clause.OnConflict{
		Columns: []clause.Column{{Name: "id"}},
		DoUpdates: clause.AssignmentColumns([]string{
			"peek_head_mib", "peek_tail_mib", "peek_frames", "max_concurrent_peeks", "peek_timeout_minutes",
			"cache_max_mib", "image_extensions", "updated_by", "updated_at",
		}),
	}).Create(&row).Error
	if err != nil {
		return fmt.Errorf("failed to save the torrent preview settings: %w", err)
	}
	return nil
}

func (r *TorrentPreviewRepositoryImpl) GetState(torrentID uint) (*TorrentPreviewState, error) {
	var row TorrentPreviewState
	if err := r.DB.Where("torrent_id = ?", torrentID).Take(&row).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil
		}
		return nil, fmt.Errorf("failed to read the preview state: %w", err)
	}
	return &row, nil
}

func (r *TorrentPreviewRepositoryImpl) SaveState(s *TorrentPreviewState) error {
	row := *s
	now := time.Now()
	if row.CreatedAt.IsZero() {
		row.CreatedAt = now
	}
	row.UpdatedAt = now
	if row.SavedPriorities == nil {
		row.SavedPriorities = TorrentFilePriorities{}
	}
	err := r.DB.Clauses(clause.OnConflict{
		Columns: []clause.Column{{Name: "torrent_id"}},
		DoUpdates: clause.AssignmentColumns([]string{
			"images_active", "images_mode", "images_user_id", "images_started_at", "saved_priorities",
			"wanted_indexes", "was_stopped", "sequential_before", "first_last_before", "updated_at",
		}),
	}).Create(&row).Error
	if err != nil {
		return fmt.Errorf("failed to save the preview state: %w", err)
	}
	return nil
}

func (r *TorrentPreviewRepositoryImpl) DeleteState(torrentID uint) error {
	if err := r.DB.Where("torrent_id = ?", torrentID).Delete(&TorrentPreviewState{}).Error; err != nil {
		return fmt.Errorf("failed to delete the preview state: %w", err)
	}
	return nil
}

func (r *TorrentPreviewRepositoryImpl) ListStates() ([]TorrentPreviewState, error) {
	var out []TorrentPreviewState
	if err := r.DB.Order("torrent_id").Find(&out).Error; err != nil {
		return nil, fmt.Errorf("failed to list the preview states: %w", err)
	}
	return out, nil
}

func (r *TorrentPreviewRepositoryImpl) GetPeek(torrentID uint, fileIndex int) (*TorrentPeek, error) {
	var row TorrentPeek
	if err := r.DB.Where("torrent_id = ? AND file_index = ?", torrentID, fileIndex).Take(&row).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil
		}
		return nil, fmt.Errorf("failed to read the peek: %w", err)
	}
	return &row, nil
}

func (r *TorrentPreviewRepositoryImpl) ListPeeks(torrentID uint) ([]TorrentPeek, error) {
	var out []TorrentPeek
	if err := r.DB.Where("torrent_id = ?", torrentID).Order("file_index").Find(&out).Error; err != nil {
		return nil, fmt.Errorf("failed to list the peeks: %w", err)
	}
	return out, nil
}

func (r *TorrentPreviewRepositoryImpl) ListActivePeeks() ([]TorrentPeek, error) {
	var out []TorrentPeek
	err := r.DB.Where("status IN ? OR raised", []string{TorrentPeekQueued, TorrentPeekDownloading, TorrentPeekExtracting}).
		Order("created_at, id").Find(&out).Error
	if err != nil {
		return nil, fmt.Errorf("failed to list the active peeks: %w", err)
	}
	return out, nil
}

func (r *TorrentPreviewRepositoryImpl) SavePeek(p *TorrentPeek) error {
	now := time.Now()
	p.UpdatedAt = now
	if p.ID != 0 {
		if err := r.DB.Save(p).Error; err != nil {
			return fmt.Errorf("failed to update the peek: %w", err)
		}
		return nil
	}
	if p.CreatedAt.IsZero() {
		p.CreatedAt = now
	}
	err := r.DB.Clauses(clause.OnConflict{
		Columns: []clause.Column{{Name: "torrent_id"}, {Name: "file_index"}},
		DoUpdates: clause.AssignmentColumns([]string{
			"user_id", "status", "error", "original_priority", "raised", "head_bytes", "tail_bytes", "frame_count",
			"started_at", "finished_at", "created_at", "updated_at",
		}),
	}).Create(p).Error
	if err != nil {
		return fmt.Errorf("failed to save the peek: %w", err)
	}
	if p.ID == 0 {
		var row TorrentPeek
		if err := r.DB.Where("torrent_id = ? AND file_index = ?", p.TorrentID, p.FileIndex).Take(&row).Error; err == nil {
			p.ID = row.ID
		}
	}
	return nil
}

func (r *TorrentPreviewRepositoryImpl) DeletePeek(id uint) error {
	if err := r.DB.Delete(&TorrentPeek{}, id).Error; err != nil {
		return fmt.Errorf("failed to delete the peek: %w", err)
	}
	return nil
}

var imageExtensionPattern = regexp.MustCompile(`^[a-z0-9]{1,10}$`)

// ImageExtensionsRegex builds the case-insensitive regular expression matching the paths
// ending with one of the extensions (invalid extensions are ignored); "" when none is valid.
func ImageExtensionsRegex(extensions []string) string {
	valid := validImageExtensions(extensions)
	if len(valid) == 0 {
		return ""
	}
	return `\.(` + strings.Join(valid, "|") + `)$`
}

// validImageExtensions returns the valid extensions, lower case and without their dot.
func validImageExtensions(extensions []string) []string {
	var valid []string
	for _, e := range extensions {
		e = strings.ToLower(strings.TrimPrefix(strings.TrimSpace(e), "."))
		if imageExtensionPattern.MatchString(e) {
			valid = append(valid, e)
		}
	}
	return valid
}

func (r *TorrentPreviewRepositoryImpl) ImageCounts(extensions []string) (map[uint]TorrentImageCount, error) {
	out := map[uint]TorrentImageCount{}
	valid := validImageExtensions(extensions)
	if len(valid) == 0 {
		return out, nil
	}
	isImage, args := playability.SQLHasExtension("path", valid)
	var rows []TorrentImageCount
	err := r.DB.Table("torrent_files").
		Select("torrent_id, COUNT(*) AS images, COUNT(*) FILTER (WHERE progress >= 1) AS complete").
		Where(isImage, args...).Group("torrent_id").Scan(&rows).Error
	if err != nil {
		return nil, fmt.Errorf("failed to count the torrent images: %w", err)
	}
	for _, row := range rows {
		out[row.TorrentID] = row
	}
	return out, nil
}
