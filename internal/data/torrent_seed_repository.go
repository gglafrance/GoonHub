package data

import (
	"errors"
	"fmt"
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// TorrentSeedRepository stores the seeding rotation (migration 129): its settings, the
// policies per tracker host, the per-torrent states (pins, exclusions, manual overrides), the
// activity log and the daily tracker statistics.
type TorrentSeedRepository interface {
	// GetSettings returns the settings row (nil when missing).
	GetSettings() (*TorrentSeedingSettings, error)
	SaveSettings(s *TorrentSeedingSettings) error

	// ListPolicies returns every policy, the default one ("" host) first.
	ListPolicies() ([]TorrentSeedingPolicy, error)
	// GetPolicy returns a policy (gorm.ErrRecordNotFound when unknown).
	GetPolicy(id uint) (*TorrentSeedingPolicy, error)
	CreatePolicy(p *TorrentSeedingPolicy) error
	UpdatePolicy(p *TorrentSeedingPolicy) error
	DeletePolicy(id uint) error

	ListStates() ([]TorrentSeedingState, error)
	// GetState returns the state of a torrent (nil when none).
	GetState(torrentID uint) (*TorrentSeedingState, error)
	// SaveStates upserts every column of the states.
	SaveStates(states []TorrentSeedingState) error

	AddLog(entries []TorrentSeedingLogEntry) error
	// ListLog returns the newest entries first (of one torrent when torrentID is set) and the
	// total.
	ListLog(torrentID *uint, limit, offset int) ([]TorrentSeedingLogEntry, int64, error)
	// PurgeLog deletes the entries older than before, then all but the newest keep.
	PurgeLog(before time.Time, keep int) (int64, error)

	// UpsertSnapshots writes the rows of a day (replacing the values of an existing row).
	UpsertSnapshots(rows []TorrentTrackerSnapshot) error
	// ListSnapshots returns the rows since a day, by day then host.
	ListSnapshots(since time.Time) ([]TorrentTrackerSnapshot, error)
	PurgeSnapshots(before time.Time) (int64, error)
}

type TorrentSeedRepositoryImpl struct {
	DB *gorm.DB
}

func NewTorrentSeedRepository(db *gorm.DB) *TorrentSeedRepositoryImpl {
	return &TorrentSeedRepositoryImpl{DB: db}
}

func (r *TorrentSeedRepositoryImpl) GetSettings() (*TorrentSeedingSettings, error) {
	var row TorrentSeedingSettings
	if err := r.DB.Where("id = ?", 1).Take(&row).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil
		}
		return nil, fmt.Errorf("failed to read the seeding settings: %w", err)
	}
	return &row, nil
}

func (r *TorrentSeedRepositoryImpl) SaveSettings(s *TorrentSeedingSettings) error {
	row := *s
	row.ID = 1
	row.UpdatedAt = time.Now()
	err := r.DB.Clauses(clause.OnConflict{
		Columns: []clause.Column{{Name: "id"}},
		DoUpdates: clause.AssignmentColumns([]string{
			"enabled", "interval_seconds", "max_active", "min_active_minutes", "max_changes_per_run", "managed_tag",
			"tracker_check_minutes", "snapshot_retention_days", "log_retention_days", "updated_by", "updated_at",
		}),
	}).Create(&row).Error
	if err != nil {
		return fmt.Errorf("failed to save the seeding settings: %w", err)
	}
	return nil
}

func (r *TorrentSeedRepositoryImpl) ListPolicies() ([]TorrentSeedingPolicy, error) {
	var out []TorrentSeedingPolicy
	if err := r.DB.Order("tracker_host").Find(&out).Error; err != nil {
		return nil, fmt.Errorf("failed to list the seeding policies: %w", err)
	}
	return out, nil
}

func (r *TorrentSeedRepositoryImpl) GetPolicy(id uint) (*TorrentSeedingPolicy, error) {
	var p TorrentSeedingPolicy
	if err := r.DB.Where("id = ?", id).Take(&p).Error; err != nil {
		return nil, err
	}
	return &p, nil
}

func normalizePolicyArrays(p *TorrentSeedingPolicy) {
	if p.PriorityOrder == nil {
		p.PriorityOrder = []string{}
	}
	if p.ExcludeCategories == nil {
		p.ExcludeCategories = []string{}
	}
	if p.ExcludeTags == nil {
		p.ExcludeTags = []string{}
	}
}

func (r *TorrentSeedRepositoryImpl) CreatePolicy(p *TorrentSeedingPolicy) error {
	normalizePolicyArrays(p)
	if err := r.DB.Create(p).Error; err != nil {
		return fmt.Errorf("failed to create the seeding policy: %w", err)
	}
	return nil
}

func (r *TorrentSeedRepositoryImpl) UpdatePolicy(p *TorrentSeedingPolicy) error {
	normalizePolicyArrays(p)
	p.UpdatedAt = time.Now()
	err := r.DB.Model(&TorrentSeedingPolicy{}).Where("id = ?", p.ID).Updates(map[string]any{
		"tracker_host": p.TrackerHost, "enabled": p.Enabled, "min_seeding_minutes": p.MinSeedingMinutes,
		"target_ratio": p.TargetRatio, "max_seeding_minutes": p.MaxSeedingMinutes, "max_active": p.MaxActive,
		"seed_satisfied": p.SeedSatisfied, "idle_minutes": p.IdleMinutes, "cooldown_minutes": p.CooldownMinutes,
		"priority_order": p.PriorityOrder, "exclude_categories": p.ExcludeCategories, "exclude_tags": p.ExcludeTags,
		"updated_at": p.UpdatedAt,
	}).Error
	if err != nil {
		return fmt.Errorf("failed to update the seeding policy: %w", err)
	}
	return nil
}

func (r *TorrentSeedRepositoryImpl) DeletePolicy(id uint) error {
	if err := r.DB.Where("id = ? AND tracker_host <> ''", id).Delete(&TorrentSeedingPolicy{}).Error; err != nil {
		return fmt.Errorf("failed to delete the seeding policy: %w", err)
	}
	return nil
}

func (r *TorrentSeedRepositoryImpl) ListStates() ([]TorrentSeedingState, error) {
	var out []TorrentSeedingState
	if err := r.DB.Find(&out).Error; err != nil {
		return nil, fmt.Errorf("failed to list the seeding states: %w", err)
	}
	return out, nil
}

func (r *TorrentSeedRepositoryImpl) GetState(torrentID uint) (*TorrentSeedingState, error) {
	var s TorrentSeedingState
	if err := r.DB.Where("torrent_id = ?", torrentID).Take(&s).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil
		}
		return nil, fmt.Errorf("failed to read the seeding state: %w", err)
	}
	return &s, nil
}

func (r *TorrentSeedRepositoryImpl) SaveStates(states []TorrentSeedingState) error {
	if len(states) == 0 {
		return nil
	}
	now := time.Now()
	rows := make([]TorrentSeedingState, len(states))
	for i, s := range states {
		s.UpdatedAt = now
		rows[i] = s
	}
	err := r.DB.Clauses(clause.OnConflict{
		Columns: []clause.Column{{Name: "torrent_id"}},
		DoUpdates: clause.AssignmentColumns([]string{
			"pinned", "excluded", "override", "override_at", "last_action", "last_action_at", "rotated_out_at", "updated_at",
		}),
	}).CreateInBatches(rows, 500).Error
	if err != nil {
		return fmt.Errorf("failed to save the seeding states: %w", err)
	}
	return nil
}

func (r *TorrentSeedRepositoryImpl) AddLog(entries []TorrentSeedingLogEntry) error {
	if len(entries) == 0 {
		return nil
	}
	if err := r.DB.CreateInBatches(entries, 500).Error; err != nil {
		return fmt.Errorf("failed to write the seeding log: %w", err)
	}
	return nil
}

func (r *TorrentSeedRepositoryImpl) ListLog(torrentID *uint, limit, offset int) ([]TorrentSeedingLogEntry, int64, error) {
	q := r.DB.Model(&TorrentSeedingLogEntry{})
	if torrentID != nil {
		q = q.Where("torrent_id = ?", *torrentID)
	}
	var total int64
	if err := q.Count(&total).Error; err != nil {
		return nil, 0, fmt.Errorf("failed to count the seeding log: %w", err)
	}
	var out []TorrentSeedingLogEntry
	if err := q.Order("created_at DESC, id DESC").Limit(limit).Offset(offset).Find(&out).Error; err != nil {
		return nil, 0, fmt.Errorf("failed to list the seeding log: %w", err)
	}
	return out, total, nil
}

func (r *TorrentSeedRepositoryImpl) PurgeLog(before time.Time, keep int) (int64, error) {
	res := r.DB.Where("created_at < ?", before).Delete(&TorrentSeedingLogEntry{})
	if res.Error != nil {
		return 0, fmt.Errorf("failed to purge the seeding log: %w", res.Error)
	}
	n := res.RowsAffected
	if keep > 0 {
		res = r.DB.Exec(`DELETE FROM torrent_seeding_log WHERE id < (
			SELECT id FROM torrent_seeding_log ORDER BY id DESC OFFSET ? LIMIT 1)`, keep-1)
		if res.Error != nil {
			return n, fmt.Errorf("failed to bound the seeding log: %w", res.Error)
		}
		n += res.RowsAffected
	}
	return n, nil
}

func (r *TorrentSeedRepositoryImpl) UpsertSnapshots(rows []TorrentTrackerSnapshot) error {
	if len(rows) == 0 {
		return nil
	}
	now := time.Now()
	out := make([]TorrentTrackerSnapshot, len(rows))
	for i, s := range rows {
		s.UpdatedAt = now
		out[i] = s
	}
	err := r.DB.Clauses(clause.OnConflict{
		Columns: []clause.Column{{Name: "day"}, {Name: "tracker_host"}},
		DoUpdates: clause.AssignmentColumns([]string{
			"torrents", "total_size", "uploaded", "downloaded", "seeding", "seeding_time", "hnr_risk", "updated_at",
		}),
	}).Create(&out).Error
	if err != nil {
		return fmt.Errorf("failed to save the tracker snapshots: %w", err)
	}
	return nil
}

func (r *TorrentSeedRepositoryImpl) ListSnapshots(since time.Time) ([]TorrentTrackerSnapshot, error) {
	var out []TorrentTrackerSnapshot
	if err := r.DB.Where("day >= ?", since.Format("2006-01-02")).Order("day, tracker_host").Find(&out).Error; err != nil {
		return nil, fmt.Errorf("failed to list the tracker snapshots: %w", err)
	}
	return out, nil
}

func (r *TorrentSeedRepositoryImpl) PurgeSnapshots(before time.Time) (int64, error) {
	res := r.DB.Where("day < ?", before.Format("2006-01-02")).Delete(&TorrentTrackerSnapshot{})
	if res.Error != nil {
		return 0, fmt.Errorf("failed to purge the tracker snapshots: %w", res.Error)
	}
	return res.RowsAffected, nil
}

// TorrentRSSFollowRepository stores the "follow a performer" RSS rules (migration 129).
type TorrentRSSFollowRepository interface {
	List() ([]TorrentRSSFollow, error)
	// GetByID returns a follow (gorm.ErrRecordNotFound when unknown).
	GetByID(id uint) (*TorrentRSSFollow, error)
	// GetByActor returns the follow of an actor (nil when none).
	GetByActor(actorID uint) (*TorrentRSSFollow, error)
	Create(f *TorrentRSSFollow) error
	// UpdateSync writes synced_names, synced_at and sync_error.
	UpdateSync(f *TorrentRSSFollow) error
	Delete(id uint) error
}

type TorrentRSSFollowRepositoryImpl struct {
	DB *gorm.DB
}

func NewTorrentRSSFollowRepository(db *gorm.DB) *TorrentRSSFollowRepositoryImpl {
	return &TorrentRSSFollowRepositoryImpl{DB: db}
}

func (r *TorrentRSSFollowRepositoryImpl) List() ([]TorrentRSSFollow, error) {
	var out []TorrentRSSFollow
	if err := r.DB.Order("id").Find(&out).Error; err != nil {
		return nil, fmt.Errorf("failed to list the RSS follows: %w", err)
	}
	return out, nil
}

func (r *TorrentRSSFollowRepositoryImpl) GetByID(id uint) (*TorrentRSSFollow, error) {
	var f TorrentRSSFollow
	if err := r.DB.Where("id = ?", id).Take(&f).Error; err != nil {
		return nil, err
	}
	return &f, nil
}

func (r *TorrentRSSFollowRepositoryImpl) GetByActor(actorID uint) (*TorrentRSSFollow, error) {
	var f TorrentRSSFollow
	if err := r.DB.Where("actor_id = ?", actorID).Take(&f).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil
		}
		return nil, fmt.Errorf("failed to read the RSS follow: %w", err)
	}
	return &f, nil
}

func (r *TorrentRSSFollowRepositoryImpl) Create(f *TorrentRSSFollow) error {
	if f.SyncedNames == nil {
		f.SyncedNames = []string{}
	}
	if err := r.DB.Create(f).Error; err != nil {
		return fmt.Errorf("failed to create the RSS follow: %w", err)
	}
	return nil
}

func (r *TorrentRSSFollowRepositoryImpl) UpdateSync(f *TorrentRSSFollow) error {
	if f.SyncedNames == nil {
		f.SyncedNames = []string{}
	}
	f.UpdatedAt = time.Now()
	err := r.DB.Model(&TorrentRSSFollow{}).Where("id = ?", f.ID).Updates(map[string]any{
		"synced_names": f.SyncedNames, "synced_at": f.SyncedAt, "sync_error": f.SyncError, "updated_at": f.UpdatedAt,
	}).Error
	if err != nil {
		return fmt.Errorf("failed to update the RSS follow: %w", err)
	}
	return nil
}

func (r *TorrentRSSFollowRepositoryImpl) Delete(id uint) error {
	if err := r.DB.Where("id = ?", id).Delete(&TorrentRSSFollow{}).Error; err != nil {
		return fmt.Errorf("failed to delete the RSS follow: %w", err)
	}
	return nil
}
