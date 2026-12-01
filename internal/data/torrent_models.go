package data

import (
	"database/sql/driver"
	"encoding/json"
	"errors"
	"time"

	"github.com/lib/pq"
)

// QBittorrentPathMapping maps a qBittorrent save path root (container side, e.g. /downloads2)
// to a GoonHub storage path. The longest matching prefix wins (docs/TORRENTS.md).
type QBittorrentPathMapping struct {
	QbitPath      string `json:"qbit_path"`
	StoragePathID uint   `json:"storage_path_id"`
}

// QBittorrentPathMappings is the JSONB list of the mappings.
type QBittorrentPathMappings []QBittorrentPathMapping

// Value implements driver.Valuer (JSONB).
func (m QBittorrentPathMappings) Value() (driver.Value, error) {
	if m == nil {
		m = QBittorrentPathMappings{}
	}
	return json.Marshal(m)
}

// Scan implements sql.Scanner (JSONB).
func (m *QBittorrentPathMappings) Scan(value any) error {
	var raw []byte
	switch v := value.(type) {
	case []byte:
		raw = v
	case string:
		raw = []byte(v)
	case nil:
		*m = QBittorrentPathMappings{}
		return nil
	default:
		return errors.New("failed to scan QBittorrentPathMappings: expected []byte")
	}
	out := QBittorrentPathMappings{}
	if err := json.Unmarshal(raw, &out); err != nil {
		return err
	}
	*m = out
	return nil
}

// QBittorrentSettings is the qBittorrent integration configuration (singleton row, id 1).
// Password is write-only through the API.
type QBittorrentSettings struct {
	ID                   int                     `gorm:"primaryKey"`
	Enabled              bool                    `gorm:"not null"`
	BaseURL              string                  `gorm:"column:base_url;not null"`
	Username             string                  `gorm:"not null"`
	Password             string                  `gorm:"not null"`
	PollIntervalMs       int                     `gorm:"column:poll_interval_ms;not null"`
	DefaultCategory      string                  `gorm:"not null"`
	DefaultStoragePathID *uint                   `gorm:"column:default_storage_path_id"`
	PathMappings         QBittorrentPathMappings `gorm:"type:jsonb;not null"`
	UpdatedBy            *uint
	UpdatedAt            time.Time
}

func (QBittorrentSettings) TableName() string { return "qbittorrent_settings" }

// Link methods of torrent_files.link_method (how a torrent file was linked to a scene).
const (
	TorrentLinkPath       = "path"
	TorrentLinkPieces     = "pieces"
	TorrentLinkPiecesRoot = "pieces_root"
	TorrentLinkOshash     = "oshash"
	TorrentLinkManual     = "manual"
)

// Torrent is a torrent known to GoonHub (table torrents). The row and its archived .torrent
// (Metainfo, contains the passkeys) are kept when the torrent leaves qBittorrent
// (RemovedFromClientAt).
type Torrent struct {
	ID                  uint           `gorm:"primaryKey" json:"id"`
	TorrentID           string         `gorm:"column:torrent_id;size:40;not null" json:"torrent_id"`
	InfoHashV1          string         `gorm:"column:info_hash_v1;size:40;not null" json:"info_hash_v1"`
	InfoHashV2          string         `gorm:"column:info_hash_v2;size:64;not null" json:"info_hash_v2"`
	Name                string         `gorm:"not null" json:"name"`
	Metainfo            []byte         `gorm:"column:metainfo" json:"-"`
	Comment             string         `gorm:"not null" json:"comment"`
	CreatedBy           string         `gorm:"column:created_by;not null" json:"created_by"`
	CreationDate        *time.Time     `json:"creation_date"`
	IsPrivate           bool           `gorm:"not null" json:"is_private"`
	PieceLength         int64          `gorm:"not null" json:"piece_length"`
	TotalSize           int64          `gorm:"not null" json:"total_size"`
	FileCount           int            `gorm:"not null" json:"file_count"`
	TrackerHost         string         `gorm:"not null" json:"tracker_host"`
	Category            string         `gorm:"not null" json:"category"`
	Tags                pq.StringArray `gorm:"type:text[];not null" json:"tags"`
	SavePath            string         `gorm:"not null" json:"save_path"`
	StoragePathID       *uint          `json:"storage_path_id"`
	State               string         `gorm:"size:32;not null" json:"state"`
	Progress            float64        `gorm:"not null" json:"progress"`
	Ratio               float64        `gorm:"not null" json:"ratio"`
	Uploaded            int64          `gorm:"not null" json:"uploaded"`
	Downloaded          int64          `gorm:"not null" json:"downloaded"`
	SeedingTime         int64          `gorm:"not null" json:"seeding_time"`
	CompletedAt         *time.Time     `json:"completed_at"`
	AddedAt             *time.Time     `json:"added_at"`
	AddedByUserID       *uint          `json:"added_by_user_id"`
	LastSyncedAt        *time.Time     `json:"last_synced_at"`
	RemovedFromClientAt *time.Time     `json:"removed_from_client_at"`
	CreatedAt           time.Time      `json:"created_at"`
	UpdatedAt           time.Time      `json:"updated_at"`
}

func (Torrent) TableName() string { return "torrents" }

// TorrentFile is one file of a torrent (table torrent_files). FileIndex is the qBittorrent
// index (padding files excluded), Path is relative to the save path, "/" separated.
type TorrentFile struct {
	ID         uint       `gorm:"primaryKey" json:"id"`
	TorrentID  uint       `gorm:"column:torrent_id;not null" json:"torrent_id"`
	FileIndex  int        `gorm:"column:file_index;not null" json:"file_index"`
	Path       string     `gorm:"not null" json:"path"`
	Size       int64      `gorm:"not null" json:"size"`
	Offset     int64      `gorm:"column:offset;not null" json:"offset"`
	FirstPiece int        `gorm:"not null" json:"first_piece"`
	LastPiece  int        `gorm:"not null" json:"last_piece"`
	PiecesRoot *string    `gorm:"size:64" json:"pieces_root"`
	Priority   int        `gorm:"not null" json:"priority"`
	Progress   float64    `gorm:"not null" json:"progress"`
	SceneID    *uint      `json:"scene_id"`
	LinkMethod *string    `gorm:"size:16" json:"link_method"`
	LinkedAt   *time.Time `json:"linked_at"`
	CreatedAt  time.Time  `json:"created_at"`
	UpdatedAt  time.Time  `json:"updated_at"`
}

func (TorrentFile) TableName() string { return "torrent_files" }

// TorrentSyncState is the live state of a torrent written by the sync worker (batched upsert,
// never touches the archive, the link columns nor added_by_user_id).
type TorrentSyncState struct {
	TorrentID     string
	InfoHashV1    string
	InfoHashV2    string
	Name          string
	Category      string
	Tags          []string
	SavePath      string
	StoragePathID *uint
	State         string
	Progress      float64
	Ratio         float64
	Uploaded      int64
	Downloaded    int64
	SeedingTime   int64
	TotalSize     int64
	IsPrivate     bool
	TrackerHost   string
	Comment       string
	CompletedAt   *time.Time
	AddedAt       *time.Time
}

// TorrentMetaInfo is what an archived .torrent tells (written with the archive).
type TorrentMetaInfo struct {
	InfoHashV1   string
	InfoHashV2   string
	Name         string
	Metainfo     []byte
	Comment      string
	CreatedBy    string
	CreationDate *time.Time
	IsPrivate    bool
	PieceLength  int64
	TotalSize    int64
	FileCount    int
	TrackerHost  string
}

// TorrentFileState is the live state of one file (priority and progress).
type TorrentFileState struct {
	FileIndex int
	Priority  int
	Progress  float64
}

// TorrentFileStats counts the files of a torrent and those linked to a scene.
type TorrentFileStats struct {
	TorrentID   uint
	FileCount   int
	LinkedCount int
}
