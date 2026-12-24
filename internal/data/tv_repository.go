package data

import (
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/lib/pq"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

var (
	// ErrTVChannelLimit is returned by CreateChannel when there are already limit channels.
	ErrTVChannelLimit = errors.New("too many TV channels")
	// ErrTVNumberTaken is returned when another channel (of the instance, or of the same owner)
	// has the number.
	ErrTVNumberTaken = errors.New("TV channel number already taken")
	// ErrTVChannelChanged is returned by EditSchedule when the channel changed since the version
	// the schedule was computed for.
	ErrTVChannelChanged = errors.New("TV channel changed meanwhile")
)

// tvLockClass is the high half of the advisory lock key taken while channels are created or
// numbered (the low half is the owner, 0 for the instance).
const tvLockClass int64 = 0x5456

// tvInsertBatch is the most programmes inserted by one statement.
const tvInsertBatch = 1000

// tvPoolBatch is the most scene IDs of one pool query.
const tvPoolBatch = 20000

// TVRepository stores the TV channels and their schedules (docs/TV_CHANNELS.md).
type TVRepository interface {
	// GetSettings returns the stored settings object.
	GetSettings() ([]byte, error)
	SaveSettings(raw []byte, userID uint) error

	// ListChannels returns the channels of the instance (owner nil) or of a user, in order.
	ListChannels(owner *uint) ([]TVChannel, error)
	// ListAllChannels returns every channel, those of the instance first.
	ListAllChannels() ([]TVChannel, error)
	GetChannel(id uint) (*TVChannel, error)
	// CreateChannel inserts a channel at the end of its owner's list; Number 0 takes the first
	// free one from firstNumber. At most limit channels per owner (ErrTVChannelLimit).
	CreateChannel(ch *TVChannel, limit, firstNumber int) error
	// UpdateChannel locks the channel, passes it to fn and saves it with a new version.
	UpdateChannel(id uint, fn func(ch *TVChannel) error) (*TVChannel, error)
	DeleteChannel(id uint) (bool, error)
	// ReorderChannels gives the channels of an owner the order of ids (the others follow);
	// renumber also numbers them from firstNumber in that order.
	ReorderChannels(owner *uint, ids []uint, renumber bool, firstNumber int) error
	// SetScheduleError stores why the schedule could not be made ("" once it is).
	SetScheduleError(id uint, message string, at time.Time) error
	// MarkOutdated makes the server compute every schedule again.
	MarkOutdated() error
	SetLogo(id uint, image []byte) error
	DeleteLogo(id uint) error
	// Logo returns the logo, gorm.ErrRecordNotFound when there is none.
	Logo(id uint) ([]byte, time.Time, error)

	// Programmes returns the programmes on air between two instants, by channel and time.
	Programmes(channelIDs []uint, from, to time.Time) ([]TVProgrammeRow, error)
	// NextProgrammes returns the limit first programmes of each channel not over at an instant.
	NextProgrammes(channelIDs []uint, at time.Time, limit int) ([]TVProgrammeRow, error)
	// ScheduleEnds returns when the schedule of each channel ends (absent: no programme).
	ScheduleEnds(channelIDs []uint) (map[uint]time.Time, error)
	// ChannelsWithGoneScenes returns the channels having programmes not over whose scene is
	// trashed or deleted.
	ChannelsWithGoneScenes(at time.Time) ([]uint, error)
	// UpcomingFiles returns the programmes (of live scenes) not over at from that start before to.
	UpcomingFiles(channelIDs []uint, from, to time.Time) ([]TVUpcomingFile, error)
	// SceneAired tells whether the scene was on air on the channel between two instants.
	SceneAired(channelID, sceneID uint, from, to time.Time) (bool, error)
	// PruneProgrammes deletes the programmes over before an instant.
	PruneProgrammes(before time.Time) (int64, error)
	// EditSchedule runs fn with the schedule of a channel locked (one writer at a time, other
	// servers included). ErrTVChannelChanged when the channel is not at version anymore.
	EditSchedule(channelID uint, version int64, fn func(tx TVScheduleEditor) error) error

	// PoolScenes reads the scenes that may be scheduled among ids: live, not corrupted, their
	// file not found missing by the last library check. Any order.
	PoolScenes(ids []uint) ([]TVPoolScene, error)
	// RoleNames lists the roles a channel may be for.
	RoleNames() ([]string, error)
	// SceneInfos returns what the guide shows of live scenes.
	SceneInfos(ids []uint) (map[uint]TVSceneInfo, error)
}

// TVScheduleEditor changes the locked schedule of one channel.
type TVScheduleEditor interface {
	// End is when the schedule ends, false without any programme.
	End() (time.Time, bool, error)
	// Airings returns the start times of the scenes on air from an instant on, in order.
	Airings(from time.Time) (map[uint][]time.Time, error)
	// NotOver returns the programmes not over at an instant, in order, and which have a live
	// scene.
	NotOver(at time.Time) ([]TVProgrammeRow, error)
	Insert(programmes []TVProgramme) error
	Delete(ids []uint) error
	// DeleteFrom deletes the programmes starting at an instant or after.
	DeleteFrom(at time.Time) error
	// Cut ends a programme at an instant.
	Cut(id uint, at time.Time) error
	// Shift moves the programmes starting at an instant or after by a duration.
	Shift(from time.Time, by time.Duration) error
	// SetScheduled marks the schedule as up to date; message says what is wrong with it ("").
	SetScheduled(message string, at time.Time) error
}

type TVRepositoryImpl struct {
	DB *gorm.DB
}

func NewTVRepository(db *gorm.DB) *TVRepositoryImpl { return &TVRepositoryImpl{DB: db} }

func (r *TVRepositoryImpl) GetSettings() ([]byte, error) {
	var raw []byte
	err := r.DB.Raw("SELECT settings FROM tv_settings WHERE id = 1").Row().Scan(&raw)
	return raw, err
}

func (r *TVRepositoryImpl) SaveSettings(raw []byte, userID uint) error {
	var by *uint
	if userID != 0 {
		by = &userID
	}
	return r.DB.Exec(`INSERT INTO tv_settings (id, settings, updated_by, updated_at) VALUES (1, ?::jsonb, ?, NOW())
		ON CONFLICT (id) DO UPDATE SET settings = EXCLUDED.settings, updated_by = EXCLUDED.updated_by, updated_at = NOW()`,
		string(raw), by).Error
}

func tvOwnerScope(db *gorm.DB, owner *uint) *gorm.DB {
	if owner == nil {
		return db.Where("owner_user_id IS NULL")
	}
	return db.Where("owner_user_id = ?", *owner)
}

// withTVDetails reads the roles and logo dates of channels.
func withTVDetails(db *gorm.DB, channels []TVChannel) error {
	if len(channels) == 0 {
		return nil
	}
	ids := make([]uint, len(channels))
	at := make(map[uint]*TVChannel, len(channels))
	for i := range channels {
		channels[i].Roles = []string{}
		ids[i] = channels[i].ID
		at[ids[i]] = &channels[i]
	}
	var roles []struct {
		ChannelID uint
		RoleName  string
	}
	if err := db.Raw("SELECT channel_id, role_name FROM tv_channel_roles WHERE channel_id IN ? ORDER BY role_name", ids).Scan(&roles).Error; err != nil {
		return err
	}
	for _, row := range roles {
		at[row.ChannelID].Roles = append(at[row.ChannelID].Roles, row.RoleName)
	}
	var logos []struct {
		ChannelID uint
		UpdatedAt time.Time
	}
	if err := db.Raw("SELECT channel_id, updated_at FROM tv_channel_logos WHERE channel_id IN ?", ids).Scan(&logos).Error; err != nil {
		return err
	}
	for _, row := range logos {
		updated := row.UpdatedAt
		at[row.ChannelID].LogoUpdatedAt = &updated
	}
	return nil
}

func (r *TVRepositoryImpl) listChannels(query *gorm.DB) ([]TVChannel, error) {
	channels := []TVChannel{}
	if err := query.Order("owner_user_id NULLS FIRST, position, number, id").Find(&channels).Error; err != nil {
		return nil, err
	}
	return channels, withTVDetails(r.DB, channels)
}

func (r *TVRepositoryImpl) ListChannels(owner *uint) ([]TVChannel, error) {
	return r.listChannels(tvOwnerScope(r.DB, owner))
}

func (r *TVRepositoryImpl) ListAllChannels() ([]TVChannel, error) { return r.listChannels(r.DB) }

func (r *TVRepositoryImpl) GetChannel(id uint) (*TVChannel, error) {
	channels, err := r.listChannels(r.DB.Where("id = ?", id))
	if err != nil {
		return nil, err
	}
	if len(channels) == 0 {
		return nil, gorm.ErrRecordNotFound
	}
	return &channels[0], nil
}

// tvWriteError maps a unique violation of the channel numbers.
func tvWriteError(err error) error {
	if err != nil && (strings.Contains(err.Error(), "idx_tv_channels_instance_number") || strings.Contains(err.Error(), "idx_tv_channels_owner_number")) {
		return ErrTVNumberTaken
	}
	return err
}

func lockTVChannels(tx *gorm.DB, owner *uint) error {
	key := tvLockClass << 32
	if owner != nil {
		key |= int64(*owner)
	}
	return tx.Exec("SELECT pg_advisory_xact_lock(?::bigint)", key).Error
}

func setTVRoles(tx *gorm.DB, id uint, roles []string) error {
	if err := tx.Exec("DELETE FROM tv_channel_roles WHERE channel_id = ?", id).Error; err != nil {
		return err
	}
	for _, role := range roles {
		if err := tx.Exec("INSERT INTO tv_channel_roles (channel_id, role_name) VALUES (?, ?) ON CONFLICT DO NOTHING", id, role).Error; err != nil {
			return err
		}
	}
	return nil
}

func (r *TVRepositoryImpl) CreateChannel(ch *TVChannel, limit, firstNumber int) error {
	return tvWriteError(r.DB.Transaction(func(tx *gorm.DB) error {
		if err := lockTVChannels(tx, ch.OwnerUserID); err != nil {
			return err
		}
		var taken []TVChannel
		if err := tvOwnerScope(tx, ch.OwnerUserID).Select("id", "number", "position").Find(&taken).Error; err != nil {
			return err
		}
		if len(taken) >= limit {
			return ErrTVChannelLimit
		}
		ch.Position = max(ch.Position, 1)
		used := make(map[int]bool, len(taken))
		for _, other := range taken {
			used[other.Number] = true
			if other.Position >= ch.Position {
				ch.Position = other.Position + 1
			}
		}
		if ch.Number == 0 {
			for ch.Number = firstNumber; used[ch.Number]; ch.Number++ {
			}
		}
		now := time.Now()
		ch.Version, ch.CreatedAt, ch.UpdatedAt = 1, now, now
		if err := tx.Create(ch).Error; err != nil {
			return err
		}
		return setTVRoles(tx, ch.ID, ch.Roles)
	}))
}

func (r *TVRepositoryImpl) UpdateChannel(id uint, fn func(ch *TVChannel) error) (*TVChannel, error) {
	var out *TVChannel
	err := r.DB.Transaction(func(tx *gorm.DB) error {
		var channels []TVChannel
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("id = ?", id).Find(&channels).Error; err != nil {
			return err
		}
		if len(channels) == 0 {
			return gorm.ErrRecordNotFound
		}
		if err := withTVDetails(tx, channels); err != nil {
			return err
		}
		ch := &channels[0]
		if err := fn(ch); err != nil {
			return err
		}
		ch.Version++
		ch.UpdatedAt = time.Now()
		if err := tx.Model(&TVChannel{}).Where("id = ?", id).Updates(map[string]any{
			"number": ch.Number, "name": ch.Name, "description": ch.Description, "icon": ch.Icon,
			"color": ch.Color, "enabled": ch.Enabled, "chat_enabled": ch.ChatEnabled, "reactions_enabled": ch.ReactionsEnabled, "audience": ch.Audience, "rules": ch.Rules,
			"slots": ch.Slots, "options": ch.Options, "seed": ch.Seed, "version": ch.Version, "outdated": ch.Outdated,
			"updated_at": ch.UpdatedAt,
		}).Error; err != nil {
			return err
		}
		out = ch
		return setTVRoles(tx, id, ch.Roles)
	})
	if err != nil {
		return nil, tvWriteError(err)
	}
	return out, nil
}

func (r *TVRepositoryImpl) DeleteChannel(id uint) (bool, error) {
	res := r.DB.Where("id = ?", id).Delete(&TVChannel{})
	return res.RowsAffected > 0, res.Error
}

func (r *TVRepositoryImpl) ReorderChannels(owner *uint, ids []uint, renumber bool, firstNumber int) error {
	return r.DB.Transaction(func(tx *gorm.DB) error {
		if err := lockTVChannels(tx, owner); err != nil {
			return err
		}
		var channels []TVChannel
		if err := tvOwnerScope(tx, owner).Select("id", "number").Order("position, number, id").Find(&channels).Error; err != nil {
			return err
		}
		known := make(map[uint]bool, len(channels))
		used := make(map[int]bool, len(channels))
		for _, ch := range channels {
			known[ch.ID] = true
			used[ch.Number] = true
		}
		order := make([]uint, 0, len(channels))
		for _, id := range ids {
			if known[id] {
				known[id] = false
				order = append(order, id)
			}
		}
		for _, ch := range channels {
			if known[ch.ID] {
				order = append(order, ch.ID)
			}
		}
		if renumber {
			// Out of the way first, on free numbers: they are unique at any time
			free := 9999
			for _, id := range order {
				for used[free] {
					free--
				}
				if err := tx.Model(&TVChannel{}).Where("id = ?", id).UpdateColumn("number", free).Error; err != nil {
					return err
				}
				free--
			}
		}
		for i, id := range order {
			values := map[string]any{"position": i + 1}
			if renumber {
				values["number"] = firstNumber + i
			}
			if err := tx.Model(&TVChannel{}).Where("id = ?", id).UpdateColumns(values).Error; err != nil {
				return err
			}
		}
		return nil
	})
}

func (r *TVRepositoryImpl) SetScheduleError(id uint, message string, at time.Time) error {
	return r.DB.Exec("UPDATE tv_channels SET schedule_error = LEFT(?, 255), generated_at = ? WHERE id = ?", message, at, id).Error
}

func (r *TVRepositoryImpl) MarkOutdated() error {
	return r.DB.Exec("UPDATE tv_channels SET outdated = TRUE").Error
}

func (r *TVRepositoryImpl) SetLogo(id uint, image []byte) error {
	return r.DB.Exec(`INSERT INTO tv_channel_logos (channel_id, image, updated_at) VALUES (?, ?, NOW())
		ON CONFLICT (channel_id) DO UPDATE SET image = EXCLUDED.image, updated_at = NOW()`, id, image).Error
}

func (r *TVRepositoryImpl) DeleteLogo(id uint) error {
	return r.DB.Exec("DELETE FROM tv_channel_logos WHERE channel_id = ?", id).Error
}

func (r *TVRepositoryImpl) Logo(id uint) ([]byte, time.Time, error) {
	var rows []struct {
		Image     []byte
		UpdatedAt time.Time
	}
	if err := r.DB.Raw("SELECT image, updated_at FROM tv_channel_logos WHERE channel_id = ?", id).Scan(&rows).Error; err != nil {
		return nil, time.Time{}, err
	}
	if len(rows) == 0 {
		return nil, time.Time{}, gorm.ErrRecordNotFound
	}
	return rows[0].Image, rows[0].UpdatedAt, nil
}

// tvProgrammeColumns reads a programme "p" with its live scene "s" (nothing of a gone one).
const tvProgrammeColumns = `p.id, p.channel_id, p.scene_id, p.starts_at, p.ends_at, p.block,
	s.id IS NOT NULL AS live, COALESCE(s.title, '') AS title, COALESCE(s.duration, 0) AS duration,
	COALESCE(s.width, 0) AS width, COALESCE(s.height, 0) AS height,
	COALESCE(s.thumbnail_path, '') <> '' AS has_thumbnail, s.updated_at AS scene_updated_at`

const tvLiveSceneJoin = ` LEFT JOIN scenes s ON s.id = p.scene_id AND s.deleted_at IS NULL AND s.trashed_at IS NULL `

func (r *TVRepositoryImpl) Programmes(channelIDs []uint, from, to time.Time) ([]TVProgrammeRow, error) {
	rows := []TVProgrammeRow{}
	if len(channelIDs) == 0 {
		return rows, nil
	}
	err := r.DB.Raw("SELECT "+tvProgrammeColumns+" FROM tv_programmes p"+tvLiveSceneJoin+
		"WHERE p.channel_id IN ? AND p.ends_at > ? AND p.starts_at < ? ORDER BY p.channel_id, p.starts_at",
		channelIDs, from, to).Scan(&rows).Error
	return rows, err
}

func (r *TVRepositoryImpl) NextProgrammes(channelIDs []uint, at time.Time, limit int) ([]TVProgrammeRow, error) {
	rows := []TVProgrammeRow{}
	if len(channelIDs) == 0 {
		return rows, nil
	}
	err := r.DB.Raw("SELECT "+tvProgrammeColumns+` FROM unnest(?::bigint[]) AS c(id)
		CROSS JOIN LATERAL (SELECT * FROM tv_programmes WHERE channel_id = c.id AND ends_at > ? ORDER BY ends_at LIMIT ?) p`+
		tvLiveSceneJoin+"ORDER BY p.channel_id, p.starts_at",
		tvIDArray(channelIDs), at, limit).Scan(&rows).Error
	return rows, err
}

func tvIDArray(ids []uint) pq.Int64Array {
	out := make(pq.Int64Array, len(ids))
	for i, id := range ids {
		out[i] = int64(id)
	}
	return out
}

func (r *TVRepositoryImpl) ScheduleEnds(channelIDs []uint) (map[uint]time.Time, error) {
	out := map[uint]time.Time{}
	if len(channelIDs) == 0 {
		return out, nil
	}
	var rows []struct {
		ChannelID uint
		EndsAt    time.Time
	}
	if err := r.DB.Raw(`SELECT c.id AS channel_id, p.ends_at FROM unnest(?::bigint[]) AS c(id)
		CROSS JOIN LATERAL (SELECT ends_at FROM tv_programmes WHERE channel_id = c.id ORDER BY ends_at DESC LIMIT 1) p`,
		tvIDArray(channelIDs)).Scan(&rows).Error; err != nil {
		return nil, err
	}
	for _, row := range rows {
		out[row.ChannelID] = row.EndsAt
	}
	return out, nil
}

func (r *TVRepositoryImpl) ChannelsWithGoneScenes(at time.Time) ([]uint, error) {
	ids := []uint{}
	// The anti join reads the small index of the gone scenes (liveSceneRefSQL)
	err := r.DB.Raw(`SELECT DISTINCT p.channel_id FROM tv_programmes p
		WHERE p.ends_at > ? AND (p.scene_id IS NULL OR NOT (`+liveSceneRefSQL("p.scene_id")+`)) ORDER BY p.channel_id`, at).Scan(&ids).Error
	return ids, err
}

func (r *TVRepositoryImpl) UpcomingFiles(channelIDs []uint, from, to time.Time) ([]TVUpcomingFile, error) {
	rows := []TVUpcomingFile{}
	if len(channelIDs) == 0 {
		return rows, nil
	}
	// The programmes of the window first (a few per channel), then their scenes by primary key.
	// The planner takes the two bounds of the window as independent, expects thousands of
	// programmes and would hash the whole library: LATERAL ... OFFSET 0 keeps it from it.
	err := r.DB.Raw(`SELECT p.id, p.channel_id, s.id AS scene_id, COALESCE(s.stored_path, '') AS stored_path
		FROM tv_programmes p CROSS JOIN LATERAL (
			SELECT id, stored_path FROM scenes
			WHERE id = p.scene_id AND deleted_at IS NULL AND trashed_at IS NULL OFFSET 0) s
		WHERE p.channel_id IN ? AND p.ends_at > ? AND p.starts_at < ? ORDER BY p.channel_id, p.starts_at`,
		channelIDs, from, to).Scan(&rows).Error
	return rows, err
}

func (r *TVRepositoryImpl) SceneAired(channelID, sceneID uint, from, to time.Time) (bool, error) {
	var found bool
	err := r.DB.Raw(`SELECT EXISTS (SELECT 1 FROM tv_programmes
		WHERE channel_id = ? AND scene_id = ? AND ends_at > ? AND starts_at <= ?)`, channelID, sceneID, from, to).Scan(&found).Error
	return found, err
}

func (r *TVRepositoryImpl) PruneProgrammes(before time.Time) (int64, error) {
	res := r.DB.Exec("DELETE FROM tv_programmes WHERE ends_at < ?", before)
	return res.RowsAffected, res.Error
}

func (r *TVRepositoryImpl) EditSchedule(channelID uint, version int64, fn func(tx TVScheduleEditor) error) error {
	return r.DB.Transaction(func(tx *gorm.DB) error {
		var ch TVChannel
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Select("id", "version").Where("id = ?", channelID).First(&ch).Error; err != nil {
			return err
		}
		if ch.Version != version {
			return ErrTVChannelChanged
		}
		return fn(&tvScheduleEditor{tx: tx, channelID: channelID})
	})
}

func (r *TVRepositoryImpl) PoolScenes(ids []uint) ([]TVPoolScene, error) {
	out := make([]TVPoolScene, 0, len(ids))
	for start := 0; start < len(ids); start += tvPoolBatch {
		var rows []TVPoolScene
		batch := ids[start:min(start+tvPoolBatch, len(ids))]
		if err := r.DB.Raw(`SELECT s.id, COALESCE(s.title, '') AS title, COALESCE(s.duration, 0) AS duration,
				COALESCE(s.width, 0) AS width, COALESCE(s.height, 0) AS height,
				COALESCE(s.view_count, 0) AS view_count, s.created_at, s.release_date
			FROM scenes s
			WHERE s.id = ANY(?::bigint[]) AND s.deleted_at IS NULL AND s.trashed_at IS NULL AND s.duration > 0
				AND NOT COALESCE(s.is_corrupted, FALSE)
				AND s.id NOT IN (SELECT i.scene_id FROM library_health_check_items i
					WHERE i.scene_id IS NOT NULL AND i.reason = ? AND i.check_id =
						(SELECT id FROM library_health_checks WHERE kind = ? AND status = ? ORDER BY id DESC LIMIT 1))`,
			tvIDArray(batch), HealthItemReasonMissing, HealthCheckKindMissingFiles, HealthCheckStatusCompleted).Scan(&rows).Error; err != nil {
			return nil, fmt.Errorf("failed to read the scenes of the pool: %w", err)
		}
		out = append(out, rows...)
	}
	return out, nil
}

func (r *TVRepositoryImpl) RoleNames() ([]string, error) {
	names := []string{}
	err := r.DB.Raw("SELECT name FROM roles ORDER BY name").Scan(&names).Error
	return names, err
}

func (r *TVRepositoryImpl) SceneInfos(ids []uint) (map[uint]TVSceneInfo, error) {
	out := make(map[uint]TVSceneInfo, len(ids))
	if len(ids) == 0 {
		return out, nil
	}
	var rows []struct {
		ID uint
		TVSceneInfo
	}
	if err := r.DB.Raw(`SELECT s.id, COALESCE(s.title, '') AS title, COALESCE(s.duration, 0) AS duration,
			COALESCE(s.width, 0) AS width, COALESCE(s.height, 0) AS height,
			COALESCE(s.thumbnail_path, '') <> '' AS has_thumbnail, s.updated_at AS scene_updated_at
		FROM scenes s WHERE s.id = ANY(?::bigint[]) AND s.deleted_at IS NULL AND s.trashed_at IS NULL`, tvIDArray(ids)).Scan(&rows).Error; err != nil {
		return nil, err
	}
	for _, row := range rows {
		out[row.ID] = row.TVSceneInfo
	}
	return out, nil
}

// tvScheduleEditor is the TVScheduleEditor of a transaction holding the lock of the channel.
type tvScheduleEditor struct {
	tx        *gorm.DB
	channelID uint
}

func (e *tvScheduleEditor) End() (time.Time, bool, error) {
	var ends []time.Time
	err := e.tx.Raw("SELECT ends_at FROM tv_programmes WHERE channel_id = ? ORDER BY ends_at DESC LIMIT 1", e.channelID).Scan(&ends).Error
	if err != nil || len(ends) == 0 {
		return time.Time{}, false, err
	}
	return ends[0], true, nil
}

func (e *tvScheduleEditor) Airings(from time.Time) (map[uint][]time.Time, error) {
	var rows []struct {
		SceneID  uint
		StartsAt time.Time
	}
	if err := e.tx.Raw(`SELECT scene_id, starts_at FROM tv_programmes
		WHERE channel_id = ? AND ends_at > ? AND scene_id IS NOT NULL ORDER BY starts_at`, e.channelID, from).Scan(&rows).Error; err != nil {
		return nil, err
	}
	out := make(map[uint][]time.Time, len(rows))
	for _, row := range rows {
		out[row.SceneID] = append(out[row.SceneID], row.StartsAt)
	}
	return out, nil
}

func (e *tvScheduleEditor) NotOver(at time.Time) ([]TVProgrammeRow, error) {
	rows := []TVProgrammeRow{}
	err := e.tx.Raw("SELECT "+tvProgrammeColumns+" FROM tv_programmes p"+tvLiveSceneJoin+
		"WHERE p.channel_id = ? AND p.ends_at > ? ORDER BY p.starts_at", e.channelID, at).Scan(&rows).Error
	return rows, err
}

func (e *tvScheduleEditor) Insert(programmes []TVProgramme) error {
	if len(programmes) == 0 {
		return nil
	}
	for i := range programmes {
		programmes[i].ID = 0
		programmes[i].ChannelID = e.channelID
	}
	return e.tx.CreateInBatches(programmes, tvInsertBatch).Error
}

func (e *tvScheduleEditor) Delete(ids []uint) error {
	if len(ids) == 0 {
		return nil
	}
	return e.tx.Exec("DELETE FROM tv_programmes WHERE channel_id = ? AND id = ANY(?::bigint[])", e.channelID, tvIDArray(ids)).Error
}

func (e *tvScheduleEditor) DeleteFrom(at time.Time) error {
	return e.tx.Exec("DELETE FROM tv_programmes WHERE channel_id = ? AND starts_at >= ?", e.channelID, at).Error
}

func (e *tvScheduleEditor) Cut(id uint, at time.Time) error {
	return e.tx.Exec("UPDATE tv_programmes SET ends_at = ? WHERE channel_id = ? AND id = ?", at, e.channelID, id).Error
}

func (e *tvScheduleEditor) Shift(from time.Time, by time.Duration) error {
	seconds := by.Seconds()
	return e.tx.Exec(`UPDATE tv_programmes SET starts_at = starts_at + make_interval(secs => ?), ends_at = ends_at + make_interval(secs => ?)
		WHERE channel_id = ? AND starts_at >= ?`, seconds, seconds, e.channelID, from).Error
}

func (e *tvScheduleEditor) SetScheduled(message string, at time.Time) error {
	return e.tx.Exec("UPDATE tv_channels SET outdated = FALSE, schedule_error = LEFT(?, 255), generated_at = ? WHERE id = ?", message, at, e.channelID).Error
}
