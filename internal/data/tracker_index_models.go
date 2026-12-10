package data

import (
	"time"

	"github.com/lib/pq"
)

// TrackerProxy is an outgoing proxy of the tracker requests (migration 138).
type TrackerProxy struct {
	ID        uint      `gorm:"primaryKey"`
	Name      string    `gorm:"not null"`
	Scheme    string    `gorm:"not null"`
	Host      string    `gorm:"not null"`
	Port      int       `gorm:"not null"`
	Username  string    `gorm:"not null"`
	Password  string    `gorm:"not null"`
	CreatedAt time.Time `gorm:"not null"`
	UpdatedAt time.Time `gorm:"not null"`
}

func (TrackerProxy) TableName() string { return "tracker_proxies" }

// TrackerAccount is the user's account on a tracker (one per driver).
type TrackerAccount struct {
	ID                uint   `gorm:"primaryKey"`
	Tracker           string `gorm:"not null"`
	Enabled           bool   `gorm:"not null"`
	AuthKind          string `gorm:"column:auth_kind;not null"`
	Username          string `gorm:"not null"`
	Password          string `gorm:"not null"`
	Cookies           string `gorm:"not null"`
	UserAgent         string `gorm:"column:user_agent;not null"`
	ProxyID           *uint  `gorm:"column:proxy_id"`
	IndexEnabled      bool   `gorm:"column:index_enabled;not null"`
	RequestIntervalMS int    `gorm:"column:request_interval_ms;not null"`
	RefreshMinutes    int    `gorm:"column:refresh_minutes;not null"`
	DetailsMode       string `gorm:"column:details_mode;not null"`
	ResyncDays        int    `gorm:"column:resync_days;not null"`
	AccountName       string `gorm:"column:account_name;not null"`
	Status            string `gorm:"not null"`
	LastError         string `gorm:"column:last_error;not null"`
	LastCheckAt       *time.Time
	UpdatedBy         *uint
	CreatedAt         time.Time `gorm:"not null"`
	UpdatedAt         time.Time `gorm:"not null"`
}

func (TrackerAccount) TableName() string { return "tracker_accounts" }

// TrackerCrawlState is the progress of the crawl of an account.
type TrackerCrawlState struct {
	AccountID          uint   `gorm:"primaryKey;column:account_id"`
	Paused             bool   `gorm:"not null"`
	BackfillCursor     string `gorm:"column:backfill_cursor;not null"`
	BackfillDone       bool   `gorm:"column:backfill_done;not null"`
	BackfillPages      int    `gorm:"column:backfill_pages;not null"`
	BackfillStartedAt  *time.Time
	BackfillFinishedAt *time.Time
	RemoteTotal        int `gorm:"column:remote_total;not null"`
	LastRefreshAt      *time.Time
	LastRefreshNew     int    `gorm:"column:last_refresh_new;not null"`
	LastError          string `gorm:"column:last_error;not null"`
	LastErrorAt        *time.Time
	UpdatedAt          time.Time `gorm:"not null"`
}

func (TrackerCrawlState) TableName() string { return "tracker_crawl_states" }

// TrackerTorrent is an indexed torrent.
type TrackerTorrent struct {
	ID               uint           `gorm:"primaryKey"`
	AccountID        uint           `gorm:"column:account_id;not null"`
	ExternalID       string         `gorm:"column:external_id;not null"`
	Title            string         `gorm:"not null"`
	Category         string         `gorm:"not null"`
	CategoryName     string         `gorm:"column:category_name;not null"`
	Subcategories    pq.StringArray `gorm:"type:text[];not null"`
	Tags             pq.StringArray `gorm:"type:text[];not null"`
	TagsKnown        bool           `gorm:"column:tags_known;not null"`
	Description      string         `gorm:"not null"`
	SizeBytes        int64          `gorm:"column:size_bytes;not null"`
	SizeExact        bool           `gorm:"column:size_exact;not null"`
	FileCount        int            `gorm:"column:file_count;not null"`
	Seeders          int            `gorm:"not null"`
	Leechers         int            `gorm:"not null"`
	Snatched         int            `gorm:"not null"`
	Uploader         string         `gorm:"not null"`
	AddedAt          *time.Time
	Freeleech        bool   `gorm:"not null"`
	Images           []byte `gorm:"type:jsonb;not null"`
	Extra            []byte `gorm:"type:jsonb;not null"`
	Files            []byte `gorm:"type:jsonb"`
	FilesFetchedAt   *time.Time
	DetailsWanted    bool `gorm:"column:details_wanted;not null"`
	DetailsFetchedAt *time.Time
	DetailsFailedAt  *time.Time
	Excluded         bool      `gorm:"not null"`
	FirstSeenAt      time.Time `gorm:"column:first_seen_at;not null"`
	LastSeenAt       time.Time `gorm:"column:last_seen_at;not null"`
}

func (TrackerTorrent) TableName() string { return "tracker_torrents" }

// TrackerExclusion is an exclusion rule (AccountID nil: every tracker).
type TrackerExclusion struct {
	ID        uint  `gorm:"primaryKey"`
	AccountID *uint `gorm:"column:account_id"`
	Field     string
	Value     string
	Scope     string
	CreatedBy *uint
	CreatedAt time.Time
}

func (TrackerExclusion) TableName() string { return "tracker_exclusions" }

// TrackerSavedSearch is a saved query of the search page (migration 139).
type TrackerSavedSearch struct {
	ID        uint      `gorm:"primaryKey"`
	UserID    uint      `gorm:"column:user_id;not null"`
	Name      string    `gorm:"not null"`
	Params    []byte    `gorm:"type:jsonb;not null"`
	IsDefault bool      `gorm:"column:is_default;not null"`
	CreatedAt time.Time `gorm:"not null"`
	UpdatedAt time.Time `gorm:"not null"`
}

func (TrackerSavedSearch) TableName() string { return "tracker_saved_searches" }

// TrackerWishlistItem is a tracker torrent a user wants to download later (migration 140).
type TrackerWishlistItem struct {
	ID            uint       `gorm:"primaryKey"`
	UserID        uint       `gorm:"column:user_id;not null"`
	AccountID     uint       `gorm:"column:account_id;not null"`
	ExternalID    string     `gorm:"column:external_id;not null"`
	Title         string     `gorm:"not null"`
	SizeBytes     int64      `gorm:"column:size_bytes;not null"`
	CategoryName  string     `gorm:"column:category_name;not null"`
	Note          string     `gorm:"not null"`
	Status        string     `gorm:"not null"`
	GoneAt        *time.Time `gorm:"column:gone_at"`
	LastCheckedAt *time.Time `gorm:"column:last_checked_at"`
	CreatedAt     time.Time  `gorm:"not null"`
}

func (TrackerWishlistItem) TableName() string { return "tracker_wishlist" }

// Wishlist statuses.
const (
	TrackerWishlistWanted = "wanted"
	TrackerWishlistGone   = "gone"
)

// Exclusion fields and scopes.
const (
	TrackerExcludeTag      = "tag"
	TrackerExcludeCategory = "category"
	TrackerExcludeKeyword  = "keyword"
	TrackerExcludeUploader = "uploader"

	TrackerScopeSearch = "search"
	TrackerScopeIndex  = "index"
)
