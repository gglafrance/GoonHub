package data

import (
	"time"

	"github.com/lib/pq"
)

// TorrentSeedingSettings are the rotation settings (singleton row id 1, migration 129).
type TorrentSeedingSettings struct {
	ID                    int       `gorm:"primaryKey" json:"-"`
	Enabled               bool      `gorm:"not null" json:"enabled"`
	IntervalSeconds       int       `gorm:"column:interval_seconds;not null" json:"interval_seconds"`
	MaxActive             int       `gorm:"column:max_active;not null" json:"max_active"`
	MinActiveMinutes      int       `gorm:"column:min_active_minutes;not null" json:"min_active_minutes"`
	MaxChangesPerRun      int       `gorm:"column:max_changes_per_run;not null" json:"max_changes_per_run"`
	ManagedTag            string    `gorm:"column:managed_tag;not null" json:"managed_tag"`
	TrackerCheckMinutes   int       `gorm:"column:tracker_check_minutes;not null" json:"tracker_check_minutes"`
	SnapshotRetentionDays int       `gorm:"column:snapshot_retention_days;not null" json:"snapshot_retention_days"`
	LogRetentionDays      int       `gorm:"column:log_retention_days;not null" json:"log_retention_days"`
	UpdatedBy             *uint     `json:"-"`
	UpdatedAt             time.Time `json:"updated_at"`
}

func (TorrentSeedingSettings) TableName() string { return "torrent_seeding_settings" }

// DefaultTorrentSeedingSettings are the values of the migration (used when the row is
// missing).
func DefaultTorrentSeedingSettings() TorrentSeedingSettings {
	return TorrentSeedingSettings{ID: 1, IntervalSeconds: 300, MaxActive: 180, MinActiveMinutes: 60, MaxChangesPerRun: 50,
		ManagedTag: "goonhub:seeding", TrackerCheckMinutes: 15, SnapshotRetentionDays: 365, LogRetentionDays: 30}
}

// TorrentSeedingPolicy is the seeding policy of a tracker host ("" = the default policy).
type TorrentSeedingPolicy struct {
	ID                uint           `gorm:"primaryKey" json:"id"`
	TrackerHost       string         `gorm:"column:tracker_host;not null" json:"tracker_host"`
	Enabled           bool           `gorm:"not null" json:"enabled"`
	MinSeedingMinutes int            `gorm:"column:min_seeding_minutes;not null" json:"min_seeding_minutes"`
	TargetRatio       float64        `gorm:"column:target_ratio;not null" json:"target_ratio"`
	MaxSeedingMinutes *int           `gorm:"column:max_seeding_minutes" json:"max_seeding_minutes"`
	MaxActive         int            `gorm:"column:max_active;not null" json:"max_active"`
	SeedSatisfied     bool           `gorm:"column:seed_satisfied;not null" json:"seed_satisfied"`
	IdleMinutes       int            `gorm:"column:idle_minutes;not null" json:"idle_minutes"`
	CooldownMinutes   int            `gorm:"column:cooldown_minutes;not null" json:"cooldown_minutes"`
	PriorityOrder     pq.StringArray `gorm:"column:priority_order;type:text[];not null" json:"priority_order"`
	ExcludeCategories pq.StringArray `gorm:"column:exclude_categories;type:text[];not null" json:"exclude_categories"`
	ExcludeTags       pq.StringArray `gorm:"column:exclude_tags;type:text[];not null" json:"exclude_tags"`
	CreatedAt         time.Time      `json:"created_at"`
	UpdatedAt         time.Time      `json:"updated_at"`
}

func (TorrentSeedingPolicy) TableName() string { return "torrent_seeding_policies" }

// Overrides of a torrent's rotation state (the user stopped or started a managed torrent by
// hand).
const (
	SeedOverrideNone    = ""
	SeedOverrideStopped = "stopped"
	SeedOverrideStarted = "started"
)

// Last actions of the rotation.
const (
	SeedActionStart = "start"
	SeedActionStop  = "stop"
)

// TorrentSeedingState is the rotation state of one torrent (torrent_seeding_states).
type TorrentSeedingState struct {
	TorrentID    uint       `gorm:"column:torrent_id;primaryKey" json:"torrent_id"`
	Pinned       bool       `gorm:"not null" json:"pinned"`
	Excluded     bool       `gorm:"not null" json:"excluded"`
	Override     string     `gorm:"size:16;not null" json:"override"`
	OverrideAt   *time.Time `json:"override_at"`
	LastAction   string     `gorm:"column:last_action;size:16;not null" json:"last_action"`
	LastActionAt *time.Time `gorm:"column:last_action_at" json:"last_action_at"`
	RotatedOutAt *time.Time `gorm:"column:rotated_out_at" json:"rotated_out_at"`
	UpdatedAt    time.Time  `json:"updated_at"`
}

func (TorrentSeedingState) TableName() string { return "torrent_seeding_states" }

// Actions of the seeding log.
const (
	SeedLogStart    = "start"
	SeedLogStop     = "stop"
	SeedLogOverride = "override"
	SeedLogError    = "error"
)

// TorrentSeedingLogEntry is one action of the rotation (torrent_seeding_log).
type TorrentSeedingLogEntry struct {
	ID          uint      `gorm:"primaryKey" json:"id"`
	TorrentID   *uint     `gorm:"column:torrent_id" json:"torrent_id"`
	TorrentName string    `gorm:"column:torrent_name;not null" json:"torrent_name"`
	TrackerHost string    `gorm:"column:tracker_host;not null" json:"tracker_host"`
	Action      string    `gorm:"size:16;not null" json:"action"`
	Reason      string    `gorm:"not null" json:"reason"`
	UserID      *uint     `gorm:"column:user_id" json:"user_id"`
	CreatedAt   time.Time `json:"created_at"`
}

func (TorrentSeedingLogEntry) TableName() string { return "torrent_seeding_log" }

// TorrentTrackerSnapshot is the statistics of one tracker host on one day
// (torrent_tracker_snapshots).
type TorrentTrackerSnapshot struct {
	Day         time.Time `gorm:"column:day;type:date;primaryKey" json:"day"`
	TrackerHost string    `gorm:"column:tracker_host;primaryKey" json:"tracker_host"`
	Torrents    int       `gorm:"not null" json:"torrents"`
	TotalSize   int64     `gorm:"column:total_size;not null" json:"total_size"`
	Uploaded    int64     `gorm:"not null" json:"uploaded"`
	Downloaded  int64     `gorm:"not null" json:"downloaded"`
	Seeding     int       `gorm:"not null" json:"seeding"`
	SeedingTime int64     `gorm:"column:seeding_time;not null" json:"seeding_time"`
	HnrRisk     int       `gorm:"column:hnr_risk;not null" json:"hnr_risk"`
	UpdatedAt   time.Time `json:"-"`
}

func (TorrentTrackerSnapshot) TableName() string { return "torrent_tracker_snapshots" }

// TorrentRSSFollow links an actor to a qBittorrent RSS rule built from their names
// (torrent_rss_follows).
type TorrentRSSFollow struct {
	ID          uint           `gorm:"primaryKey" json:"id"`
	ActorID     uint           `gorm:"column:actor_id;not null" json:"actor_id"`
	RuleName    string         `gorm:"column:rule_name;not null" json:"rule_name"`
	SyncedNames pq.StringArray `gorm:"column:synced_names;type:text[];not null" json:"synced_names"`
	SyncedAt    *time.Time     `gorm:"column:synced_at" json:"synced_at"`
	SyncError   string         `gorm:"column:sync_error;not null" json:"sync_error"`
	CreatedBy   *uint          `gorm:"column:created_by" json:"created_by"`
	CreatedAt   time.Time      `json:"created_at"`
	UpdatedAt   time.Time      `json:"updated_at"`
}

func (TorrentRSSFollow) TableName() string { return "torrent_rss_follows" }
