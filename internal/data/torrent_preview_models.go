package data

import (
	"database/sql/driver"
	"encoding/json"
	"errors"
	"strconv"
	"time"

	"github.com/lib/pq"
)

// TorrentPreviewSettings configures the torrent previews (singleton row, id 1; migration 127).
type TorrentPreviewSettings struct {
	ID                 int            `gorm:"primaryKey" json:"-"`
	PeekHeadMiB        int            `gorm:"column:peek_head_mib;not null" json:"peek_head_mib"`
	PeekTailMiB        int            `gorm:"column:peek_tail_mib;not null" json:"peek_tail_mib"`
	PeekFrames         int            `gorm:"column:peek_frames;not null" json:"peek_frames"`
	MaxConcurrentPeeks int            `gorm:"column:max_concurrent_peeks;not null" json:"max_concurrent_peeks"`
	PeekTimeoutMinutes int            `gorm:"column:peek_timeout_minutes;not null" json:"peek_timeout_minutes"`
	CacheMaxMiB        int            `gorm:"column:cache_max_mib;not null" json:"cache_max_mib"`
	ImageExtensions    pq.StringArray `gorm:"column:image_extensions;type:text[];not null" json:"image_extensions"`
	UpdatedBy          *uint          `json:"updated_by,omitempty"`
	UpdatedAt          time.Time      `json:"updated_at"`
}

func (TorrentPreviewSettings) TableName() string { return "torrent_preview_settings" }

// DefaultTorrentPreviewSettings are the defaults of migration 127.
func DefaultTorrentPreviewSettings() TorrentPreviewSettings {
	return TorrentPreviewSettings{
		ID: 1, PeekHeadMiB: 32, PeekTailMiB: 8, PeekFrames: 6, MaxConcurrentPeeks: 2, PeekTimeoutMinutes: 30,
		CacheMaxMiB:     2048,
		ImageExtensions: pq.StringArray{"jpg", "jpeg", "png", "gif", "webp", "bmp", "tif", "tiff", "avif", "jfif", "heic"},
	}
}

// TorrentFilePriorities maps a file index to a priority (JSONB object with string keys).
type TorrentFilePriorities map[int]int

// Value implements driver.Valuer.
func (m TorrentFilePriorities) Value() (driver.Value, error) {
	out := make(map[string]int, len(m))
	for k, v := range m {
		out[strconv.Itoa(k)] = v
	}
	return json.Marshal(out)
}

// Scan implements sql.Scanner.
func (m *TorrentFilePriorities) Scan(value any) error {
	raw, err := jsonbBytes(value)
	if err != nil {
		return err
	}
	out := TorrentFilePriorities{}
	if raw == nil {
		*m = out
		return nil
	}
	var in map[string]int
	if err := json.Unmarshal(raw, &in); err != nil {
		return err
	}
	for k, v := range in {
		i, err := strconv.Atoi(k)
		if err != nil {
			return errors.New("failed to scan TorrentFilePriorities: invalid file index")
		}
		out[i] = v
	}
	*m = out
	return nil
}

// TorrentFileIndexes is a JSONB array of file indexes; nil is stored as NULL.
type TorrentFileIndexes []int

// Value implements driver.Valuer.
func (l TorrentFileIndexes) Value() (driver.Value, error) {
	if l == nil {
		return nil, nil
	}
	return json.Marshal([]int(l))
}

// Scan implements sql.Scanner.
func (l *TorrentFileIndexes) Scan(value any) error {
	raw, err := jsonbBytes(value)
	if err != nil {
		return err
	}
	if raw == nil {
		*l = nil
		return nil
	}
	out := TorrentFileIndexes{}
	if err := json.Unmarshal(raw, &out); err != nil {
		return err
	}
	*l = out
	return nil
}

func jsonbBytes(value any) ([]byte, error) {
	switch v := value.(type) {
	case []byte:
		return v, nil
	case string:
		return []byte(v), nil
	case nil:
		return nil, nil
	default:
		return nil, errors.New("failed to scan a JSONB column: expected []byte")
	}
}

// Images first modes of a preview state.
const (
	TorrentPreviewModeAdd   = "add"
	TorrentPreviewModeFetch = "fetch"
)

// TorrentPreviewState is the preview activity of one torrent: the images first session and
// what the previews changed on the whole torrent (restored when they end).
type TorrentPreviewState struct {
	TorrentID        uint                  `gorm:"primaryKey;column:torrent_id;autoIncrement:false"`
	ImagesActive     bool                  `gorm:"not null"`
	ImagesMode       string                `gorm:"size:8;not null"`
	ImagesUserID     *uint                 `gorm:"column:images_user_id"`
	ImagesStartedAt  *time.Time            `gorm:"column:images_started_at"`
	SavedPriorities  TorrentFilePriorities `gorm:"type:jsonb;not null"`
	WantedIndexes    TorrentFileIndexes    `gorm:"type:jsonb"`
	WasStopped       bool                  `gorm:"not null"`
	SequentialBefore *bool                 `gorm:"column:sequential_before"`
	FirstLastBefore  *bool                 `gorm:"column:first_last_before"`
	CreatedAt        time.Time
	UpdatedAt        time.Time
}

func (TorrentPreviewState) TableName() string { return "torrent_preview_states" }

// Peek statuses.
const (
	TorrentPeekQueued      = "queued"
	TorrentPeekDownloading = "downloading"
	TorrentPeekExtracting  = "extracting"
	TorrentPeekReady       = "ready"
	TorrentPeekFailed      = "failed"
)

// TorrentPeek is the peek of one video file: its beginning (and end) downloaded, frames
// extracted from the partial file.
type TorrentPeek struct {
	ID               uint       `gorm:"primaryKey" json:"id"`
	TorrentID        uint       `gorm:"column:torrent_id;not null" json:"torrent_id"`
	FileIndex        int        `gorm:"column:file_index;not null" json:"file_index"`
	UserID           *uint      `json:"user_id,omitempty"`
	Status           string     `gorm:"size:16;not null" json:"status"`
	Error            string     `gorm:"not null" json:"error,omitempty"`
	OriginalPriority int        `gorm:"not null" json:"original_priority"`
	Raised           bool       `gorm:"not null" json:"-"`
	HeadBytes        int64      `gorm:"not null" json:"head_bytes"`
	TailBytes        int64      `gorm:"not null" json:"tail_bytes"`
	FrameCount       int        `gorm:"not null" json:"frame_count"`
	StartedAt        *time.Time `json:"started_at,omitempty"`
	FinishedAt       *time.Time `json:"finished_at,omitempty"`
	CreatedAt        time.Time  `json:"created_at"`
	UpdatedAt        time.Time  `json:"updated_at"`
}

func (TorrentPeek) TableName() string { return "torrent_peeks" }

// Active reports whether the peek is still running (queued, downloading or extracting).
func (p *TorrentPeek) Active() bool {
	switch p.Status {
	case TorrentPeekQueued, TorrentPeekDownloading, TorrentPeekExtracting:
		return true
	}
	return false
}

// TorrentImageCount is the number of image files of a torrent (and how many are complete).
type TorrentImageCount struct {
	TorrentID uint `json:"-"`
	Images    int  `json:"images"`
	Complete  int  `json:"complete"`
}
