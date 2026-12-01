package data

import (
	"database/sql/driver"
	"encoding/json"
	"errors"
	"time"

	"github.com/lib/pq"
)

// Piece verification levels of a link (torrent_files.link_level).
const (
	TorrentLinkLevelSampled = "sampled"
	TorrentLinkLevelFull    = "full"
)

// Deletion sync modes (torrent_link_settings.deletion_sync).
const (
	TorrentDeletionSyncOff          = "off"
	TorrentDeletionSyncDeselect     = "deselect"
	TorrentDeletionSyncDeselectStop = "deselect_stop"
)

// Torrent name inheritance modes (TorrentInheritanceRules.TorrentName).
const (
	TorrentNameOff         = "off"
	TorrentNameTitle       = "title"
	TorrentNameDescription = "description"
)

// DefaultTorrentImportExtensions are the extensions imported by default: the library
// scanner's video extensions.
var DefaultTorrentImportExtensions = []string{".mp4", ".mkv", ".avi", ".mov", ".webm", ".wmv", ".m4v"}

// TorrentTrackerRule maps a tracker host to tags and/or a studio for imported scenes.
type TorrentTrackerRule struct {
	Host   string   `json:"host"`
	Tags   []string `json:"tags"`
	Studio string   `json:"studio"`
}

// TorrentInheritanceRules is what a scene newly imported from a torrent inherits (JSONB).
type TorrentInheritanceRules struct {
	// CategoryAsTag applies the qBittorrent category as a tag
	CategoryAsTag bool `json:"category_as_tag"`
	// TagsAsTags applies the qBittorrent tags as tags
	TagsAsTags bool `json:"tags_as_tags"`
	// TagPrefix is put before the category and qBittorrent tags ("" = none)
	TagPrefix string `json:"tag_prefix"`
	// TrackerRules by tracker host
	TrackerRules []TorrentTrackerRule `json:"tracker_rules"`
	// CommentAsSourceURL sets the scene source URL from an http(s) torrent comment
	CommentAsSourceURL bool `json:"comment_as_source_url"`
	// TorrentName: off, title (when the scene title is only its file name) or description
	TorrentName string `json:"torrent_name"`
}

// Value implements driver.Valuer (JSONB).
func (r TorrentInheritanceRules) Value() (driver.Value, error) {
	if r.TrackerRules == nil {
		r.TrackerRules = []TorrentTrackerRule{}
	}
	return json.Marshal(r)
}

// Scan implements sql.Scanner (JSONB).
func (r *TorrentInheritanceRules) Scan(value any) error {
	var raw []byte
	switch v := value.(type) {
	case []byte:
		raw = v
	case string:
		raw = []byte(v)
	case nil:
		*r = TorrentInheritanceRules{}
		return nil
	default:
		return errors.New("failed to scan TorrentInheritanceRules: expected []byte")
	}
	out := TorrentInheritanceRules{}
	if err := json.Unmarshal(raw, &out); err != nil {
		return err
	}
	if out.TrackerRules == nil {
		out.TrackerRules = []TorrentTrackerRule{}
	}
	*r = out
	return nil
}

// TorrentLinkSettings is the configuration of the link feature (singleton row, id 1).
type TorrentLinkSettings struct {
	ID               int                     `gorm:"primaryKey"`
	AutoLink         bool                    `gorm:"not null"`
	AutoImport       bool                    `gorm:"not null"`
	ImportExtensions pq.StringArray          `gorm:"type:text[];not null"`
	Inheritance      TorrentInheritanceRules `gorm:"type:jsonb;not null"`
	DeletionSync     string                  `gorm:"size:16;not null"`
	UpdatedBy        *uint
	UpdatedAt        time.Time
}

func (TorrentLinkSettings) TableName() string { return "torrent_link_settings" }

// TorrentLinkFile is a torrent file with its link columns and the linked scene.
type TorrentLinkFile struct {
	ID            uint
	TorrentID     uint
	FileIndex     int
	Path          string
	Size          int64
	Offset        int64
	FirstPiece    int
	LastPiece     int
	PiecesRoot    *string
	Priority      int
	Progress      float64
	SceneID       *uint
	LinkMethod    *string
	LinkLevel     *string
	LinkedPath    *string
	LinkedAt      *time.Time
	LinkCheckedAt *time.Time
	// SceneTitle and SceneTrashed describe the linked scene; IsCopy is true when the link
	// points at one of its copies (scene_copies) rather than its main file
	SceneTitle   *string
	SceneTrashed bool
	IsCopy       bool
}

// LibraryFile is a library file a torrent file can be linked to: a scene's main file or one
// of its copies.
type LibraryFile struct {
	SceneID uint
	Path    string
	Size    int64
	// Oshash is the scene's file_hash or the copy's oshash ("" when not computed yet)
	Oshash  string
	IsCopy  bool
	Trashed bool
	Title   string
}

// TorrentFileLink is a link to write on one torrent file.
type TorrentFileLink struct {
	FileID     uint
	SceneID    uint
	Method     string
	Level      *string
	LinkedPath string
}

// TorrentFileRefRow locates a torrent file (with its torrent) from a scene or a path.
type TorrentFileRefRow struct {
	FileID      uint
	TorrentDBID uint
	TorrentID   string
	FileIndex   int
	Path        string
	SceneID     *uint
	LinkedPath  *string
}

// TorrentSizeMatch is a file of a known torrent with a given size (Add dialog: "already in
// another torrent").
type TorrentSizeMatch struct {
	TorrentDBID uint
	TorrentID   string
	Name        string
	FileIndex   int
	Path        string
	Size        int64
	PiecesRoot  *string
	Removed     bool
}

// TorrentBackfillTarget is a torrent the backfill visits.
type TorrentBackfillTarget struct {
	ID        uint
	TorrentID string
	SavePath  string
	Unlinked  int
}

// TorrentDeselectEntry is a file to deselect in qBittorrent (torrent_deselect_queue).
type TorrentDeselectEntry struct {
	ID            uint `gorm:"primaryKey"`
	TorrentID     string
	FileIndex     int
	SceneID       *uint
	Reason        string
	StopWhenEmpty bool
	Attempts      int
	LastError     string
	NextAttemptAt time.Time
	CreatedAt     time.Time
}

func (TorrentDeselectEntry) TableName() string { return "torrent_deselect_queue" }
