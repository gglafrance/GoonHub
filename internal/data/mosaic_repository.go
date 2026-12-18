package data

import (
	"database/sql/driver"
	"encoding/json"
	"errors"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// Saved mosaics (docs/MOSAIC.md, table user_mosaics, migration 136): each user keeps several
// mosaics, each an ordered list of up to 9 tiles (a scene, a marker or a range of a scene) with
// the sound of each tile, a master volume and the big tile. The tiles are one JSON list written
// as a whole; version is bumped by every change (optimistic concurrency between tabs).

// Layouts of a mosaic (migration 137): smart places each video as big as possible from its
// aspect ratio, grid uses uniform cells.
const (
	MosaicLayoutSmart = "smart"
	MosaicLayoutGrid  = "grid"
)

// Kinds of mosaic tiles.
const (
	MosaicTileScene  = "scene"
	MosaicTileMarker = "marker"
	MosaicTileRange  = "range"
)

// MosaicTile is one tile of a saved mosaic. A scene tile has SceneID, a marker tile MarkerID
// (its scene is read through the marker: markers can move), a range tile SceneID, Start and End
// (seconds, tenths). Volume is in percent (0-100).
type MosaicTile struct {
	Kind     string  `json:"kind"`
	SceneID  uint    `json:"scene_id,omitempty"`
	MarkerID uint    `json:"marker_id,omitempty"`
	Start    float64 `json:"start,omitempty"`
	End      float64 `json:"end,omitempty"`
	Volume   int     `json:"volume"`
	Muted    bool    `json:"muted"`
}

// MarshalJSON always writes Start and End for a range tile, even 0: a range from the very
// beginning of the scene has Start 0, and clients reject a range without a start. Other kinds
// omit them.
func (t MosaicTile) MarshalJSON() ([]byte, error) {
	type plain MosaicTile
	if t.Kind != MosaicTileRange {
		return json.Marshal(plain(t))
	}
	return json.Marshal(struct {
		plain
		Start float64 `json:"start"`
		End   float64 `json:"end"`
	}{plain: plain(t), Start: t.Start, End: t.End})
}

// MosaicTiles is the JSONB list of the tiles of a mosaic, in grid order.
type MosaicTiles []MosaicTile

// Value implements driver.Valuer for JSONB storage (never null: an empty list).
func (t MosaicTiles) Value() (driver.Value, error) {
	if t == nil {
		return []byte("[]"), nil
	}
	return json.Marshal([]MosaicTile(t))
}

// Scan implements sql.Scanner for JSONB retrieval.
func (t *MosaicTiles) Scan(value any) error {
	if value == nil {
		*t = MosaicTiles{}
		return nil
	}
	var raw []byte
	switch v := value.(type) {
	case []byte:
		raw = v
	case string:
		raw = []byte(v)
	default:
		return errors.New("failed to scan MosaicTiles: expected []byte")
	}
	var tiles []MosaicTile
	if err := json.Unmarshal(raw, &tiles); err != nil {
		return err
	}
	if tiles == nil {
		tiles = []MosaicTile{}
	}
	*t = tiles
	return nil
}

// UserMosaic is a row of user_mosaics.
type UserMosaic struct {
	ID           uint        `gorm:"primarykey"`
	UUID         uuid.UUID   `gorm:"type:uuid;not null"`
	UserID       uint        `gorm:"not null"`
	Name         string      `gorm:"size:100;not null"`
	Tiles        MosaicTiles `gorm:"type:jsonb;not null"`
	MasterVolume int         `gorm:"not null"`
	FocusIndex   int         `gorm:"not null"`
	Layout       string      `gorm:"size:10;not null"`
	Version      int64       `gorm:"not null"`
	CreatedAt    time.Time
	UpdatedAt    time.Time
	LastUsedAt   time.Time `gorm:"not null"`
}

func (UserMosaic) TableName() string { return "user_mosaics" }

// BeforeCreate generates the UUID if not set.
func (m *UserMosaic) BeforeCreate(tx *gorm.DB) error {
	if m.UUID == uuid.Nil {
		m.UUID = uuid.New()
	}
	return nil
}

// ErrMosaicLimit is returned by Create when the user already has maxPerUser mosaics.
var ErrMosaicLimit = errors.New("too many mosaics")

// ErrMosaicStop is returned by a Mutate function to leave the mosaic unchanged (no new
// version, no error for the caller of Mutate).
var ErrMosaicStop = errors.New("mosaic unchanged")

// MosaicRepository stores the saved mosaics. Every method is scoped to the owner: a mosaic of
// another user is not found (gorm.ErrRecordNotFound).
type MosaicRepository interface {
	// List returns the user's mosaics, most recently used first.
	List(userID uint) ([]UserMosaic, error)
	// Get returns one mosaic of the user by UUID.
	Get(userID uint, id uuid.UUID) (*UserMosaic, error)
	// Create inserts the mosaic (version 1). Fails with ErrMosaicLimit when the user already
	// has maxPerUser mosaics (0 = no limit); concurrent creations of a user are serialized.
	Create(m *UserMosaic, maxPerUser int) error
	// Mutate locks the mosaic (SELECT ... FOR UPDATE), passes it to fn and saves what fn
	// changed with version + 1 and new updated_at and last_used_at. fn returning ErrMosaicStop
	// saves nothing and Mutate returns the mosaic as read; any other error is returned as is.
	Mutate(userID uint, id uuid.UUID, fn func(m *UserMosaic) error) (*UserMosaic, error)
	// Delete removes the mosaic; false when there was none.
	Delete(userID uint, id uuid.UUID) (bool, error)
	// Touch sets last_used_at (opening a mosaic), without a new version.
	Touch(userID uint, id uuid.UUID, at time.Time) error
	// LiveSceneDurations returns the duration (seconds) of the given scenes that are neither
	// trashed nor deleted; the others are absent from the map.
	LiveSceneDurations(ids []uint) (map[uint]int, error)
	// VisibleMarkerScenes returns the scene of the given markers the user sees (their own or a
	// shared one, VisibleMarkersSQL) whose scene is neither trashed nor deleted; the others are
	// absent from the map.
	VisibleMarkerScenes(userID uint, ids []uint) (map[uint]uint, error)
}

// mosaicLockClass is the high half of the advisory lock key taken while creating a mosaic (the
// low half is the user ID), so the per-user limit holds under concurrent creations.
const mosaicLockClass int64 = 0x4d53

type MosaicRepositoryImpl struct {
	DB *gorm.DB
}

func NewMosaicRepository(db *gorm.DB) *MosaicRepositoryImpl {
	return &MosaicRepositoryImpl{DB: db}
}

func (r *MosaicRepositoryImpl) List(userID uint) ([]UserMosaic, error) {
	mosaics := []UserMosaic{}
	if err := r.DB.Where("user_id = ?", userID).
		Order("last_used_at DESC, id DESC").
		Find(&mosaics).Error; err != nil {
		return nil, err
	}
	return mosaics, nil
}

func (r *MosaicRepositoryImpl) Get(userID uint, id uuid.UUID) (*UserMosaic, error) {
	var m UserMosaic
	if err := r.DB.Where("user_id = ? AND uuid = ?", userID, id).First(&m).Error; err != nil {
		return nil, err
	}
	return &m, nil
}

func (r *MosaicRepositoryImpl) Create(m *UserMosaic, maxPerUser int) error {
	return r.DB.Transaction(func(tx *gorm.DB) error {
		if err := tx.Exec("SELECT pg_advisory_xact_lock(?::bigint)", mosaicLockClass<<32|int64(m.UserID)).Error; err != nil {
			return err
		}
		if maxPerUser > 0 {
			var count int64
			if err := tx.Model(&UserMosaic{}).Where("user_id = ?", m.UserID).Count(&count).Error; err != nil {
				return err
			}
			if count >= int64(maxPerUser) {
				return ErrMosaicLimit
			}
		}
		now := time.Now()
		m.Version = 1
		m.CreatedAt = now
		m.UpdatedAt = now
		m.LastUsedAt = now
		if m.Tiles == nil {
			m.Tiles = MosaicTiles{}
		}
		if m.Layout == "" {
			m.Layout = MosaicLayoutSmart
		}
		return tx.Create(m).Error
	})
}

func (r *MosaicRepositoryImpl) Mutate(userID uint, id uuid.UUID, fn func(m *UserMosaic) error) (*UserMosaic, error) {
	var out *UserMosaic
	err := r.DB.Transaction(func(tx *gorm.DB) error {
		var m UserMosaic
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).
			Where("user_id = ? AND uuid = ?", userID, id).
			First(&m).Error; err != nil {
			return err
		}
		if err := fn(&m); err != nil {
			if errors.Is(err, ErrMosaicStop) {
				out = &m
				return nil
			}
			return err
		}
		now := time.Now()
		m.Version++
		m.UpdatedAt = now
		m.LastUsedAt = now
		if m.Tiles == nil {
			m.Tiles = MosaicTiles{}
		}
		if err := tx.Model(&UserMosaic{}).Where("id = ?", m.ID).Updates(map[string]any{
			"name":          m.Name,
			"tiles":         m.Tiles,
			"master_volume": m.MasterVolume,
			"focus_index":   m.FocusIndex,
			"layout":        m.Layout,
			"version":       m.Version,
			"updated_at":    m.UpdatedAt,
			"last_used_at":  m.LastUsedAt,
		}).Error; err != nil {
			return err
		}
		out = &m
		return nil
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}

func (r *MosaicRepositoryImpl) Delete(userID uint, id uuid.UUID) (bool, error) {
	res := r.DB.Where("user_id = ? AND uuid = ?", userID, id).Delete(&UserMosaic{})
	if res.Error != nil {
		return false, res.Error
	}
	return res.RowsAffected > 0, nil
}

func (r *MosaicRepositoryImpl) Touch(userID uint, id uuid.UUID, at time.Time) error {
	res := r.DB.Model(&UserMosaic{}).Where("user_id = ? AND uuid = ?", userID, id).
		UpdateColumn("last_used_at", at)
	if res.Error != nil {
		return res.Error
	}
	if res.RowsAffected == 0 {
		return gorm.ErrRecordNotFound
	}
	return nil
}

func (r *MosaicRepositoryImpl) LiveSceneDurations(ids []uint) (map[uint]int, error) {
	out := map[uint]int{}
	ids = uniqueUints(ids)
	if len(ids) == 0 {
		return out, nil
	}
	var rows []struct {
		ID       uint
		Duration int
	}
	if err := r.DB.Raw(`SELECT id, COALESCE(duration, 0) AS duration FROM scenes
		WHERE id IN ? AND deleted_at IS NULL AND trashed_at IS NULL`, ids).Scan(&rows).Error; err != nil {
		return nil, err
	}
	for _, row := range rows {
		out[row.ID] = row.Duration
	}
	return out, nil
}

func (r *MosaicRepositoryImpl) VisibleMarkerScenes(userID uint, ids []uint) (map[uint]uint, error) {
	out := map[uint]uint{}
	ids = uniqueUints(ids)
	if len(ids) == 0 {
		return out, nil
	}
	var rows []struct {
		ID      uint
		SceneID uint
	}
	if err := r.DB.Raw(`SELECT m.id, m.scene_id FROM user_scene_markers m
		WHERE m.id IN ? AND `+VisibleMarkersSQL("m")+` AND `+liveSceneRefSQL("m.scene_id"),
		ids, userID).Scan(&rows).Error; err != nil {
		return nil, err
	}
	for _, row := range rows {
		out[row.ID] = row.SceneID
	}
	return out, nil
}
