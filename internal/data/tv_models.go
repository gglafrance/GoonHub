package data

import (
	"database/sql/driver"
	"encoding/json"
	"fmt"
	"time"
)

// TV channels (docs/TV_CHANNELS.md).

// Audiences of a channel.
const (
	TVAudienceEveryone = "everyone"
	TVAudienceRoles    = "roles"
)

// TVRules are what a channel, or one of its time slots, airs: saved search filters (their sort
// is not used), the years of release, the shape of the picture and the order.
type TVRules struct {
	Filters Filters `json:"filters"`
	// MinYear and MaxYear bound the release date (0: no bound); a scene without one is out then
	MinYear int `json:"min_year,omitempty"`
	MaxYear int `json:"max_year,omitempty"`
	// Orientation is "", portrait, landscape or square
	Orientation string `json:"orientation,omitempty"`
	Order       string `json:"order,omitempty"`
}

// TVSlot is a part of the week with its own rules, in the instance time zone. Days are 0
// (Sunday) to 6, Start and End "HH:MM"; an end before the start is on the day after.
type TVSlot struct {
	Name  string  `json:"name"`
	Days  []int   `json:"days"`
	Start string  `json:"start"`
	End   string  `json:"end"`
	Rules TVRules `json:"rules"`
}

// TVSlots is the JSONB list of the slots of a channel, the first that applies winning.
type TVSlots []TVSlot

// TVChannelOptions replace the schedule settings of the instance for one channel (nil: the
// instance's). Durations are in seconds.
type TVChannelOptions struct {
	MinDuration *int    `json:"min_duration,omitempty"`
	MaxDuration *int    `json:"max_duration,omitempty"`
	ShortMode   *string `json:"short_mode,omitempty"`
	RepeatHours *int    `json:"repeat_hours,omitempty"`
	GapSeconds  *int    `json:"gap_seconds,omitempty"`
}

func scanJSON(value, target any, name string) error {
	switch v := value.(type) {
	case nil:
		return nil
	case []byte:
		return json.Unmarshal(v, target)
	case string:
		return json.Unmarshal([]byte(v), target)
	default:
		return fmt.Errorf("failed to scan %s: unexpected type %T", name, value)
	}
}

func (r TVRules) Value() (driver.Value, error) { return json.Marshal(r) }
func (r *TVRules) Scan(value any) error {
	*r = TVRules{}
	return scanJSON(value, r, "TVRules")
}

func (s TVSlots) Value() (driver.Value, error) {
	if s == nil {
		return []byte("[]"), nil
	}
	return json.Marshal([]TVSlot(s))
}
func (s *TVSlots) Scan(value any) error {
	out := []TVSlot{}
	err := scanJSON(value, &out, "TVSlots")
	*s = out
	return err
}

func (o TVChannelOptions) Value() (driver.Value, error) { return json.Marshal(o) }
func (o *TVChannelOptions) Scan(value any) error {
	*o = TVChannelOptions{}
	return scanJSON(value, o, "TVChannelOptions")
}

// TVChannel is a row of tv_channels. OwnerUserID is nil for a channel of the instance.
type TVChannel struct {
	ID          uint   `gorm:"primarykey"`
	OwnerUserID *uint  `gorm:"column:owner_user_id"`
	Number      int    `gorm:"not null"`
	Position    int    `gorm:"not null"`
	Name        string `gorm:"size:60;not null"`
	Description string `gorm:"size:500;not null"`
	Icon        string `gorm:"size:64;not null"`
	Color       string `gorm:"size:7;not null"`
	Enabled     bool   `gorm:"not null"`
	// ChatEnabled and ReactionsEnabled: the live side of the channel, while the instance has it on
	ChatEnabled      bool             `gorm:"not null"`
	ReactionsEnabled bool             `gorm:"not null"`
	Audience         string           `gorm:"size:10;not null"`
	Rules            TVRules          `gorm:"type:jsonb;not null"`
	Slots            TVSlots          `gorm:"type:jsonb;not null"`
	Options          TVChannelOptions `gorm:"type:jsonb;not null"`
	Seed             int64            `gorm:"not null"`
	Version          int64            `gorm:"not null"`
	// Outdated: the schedule does not follow what the channel airs anymore (rebuilt by the server)
	Outdated      bool   `gorm:"not null"`
	ScheduleError string `gorm:"size:255;not null"`
	GeneratedAt   *time.Time
	CreatedBy     *uint
	CreatedAt     time.Time
	UpdatedAt     time.Time
	// Roles of the "roles" audience, and when the logo was uploaded (nil: none); read with the
	// channel, not columns
	Roles         []string   `gorm:"-"`
	LogoUpdatedAt *time.Time `gorm:"-"`
}

func (TVChannel) TableName() string { return "tv_channels" }

// TVProgramme is a row of tv_programmes. SceneID is nil once the scene is deleted.
type TVProgramme struct {
	ID        uint      `gorm:"primarykey"`
	ChannelID uint      `gorm:"not null"`
	SceneID   *uint     `gorm:"column:scene_id"`
	StartsAt  time.Time `gorm:"not null"`
	EndsAt    time.Time `gorm:"not null"`
	Block     int64     `gorm:"not null"`
}

func (TVProgramme) TableName() string { return "tv_programmes" }

// TVSceneInfo is what the guide shows of a scene.
type TVSceneInfo struct {
	Title        string
	Duration     int
	Width        int
	Height       int
	HasThumbnail bool
	// SceneUpdatedAt versions the thumbnail
	SceneUpdatedAt *time.Time
}

// TVProgrammeRow is a programme with its scene. Live is false when the scene is trashed or
// deleted: nothing of it is read then.
type TVProgrammeRow struct {
	TVProgramme
	Live bool
	TVSceneInfo
}

// TVPoolScene is what the scheduler reads of a scene.
type TVPoolScene struct {
	ID          uint
	Title       string
	Duration    int
	Width       int
	Height      int
	ViewCount   int64
	CreatedAt   time.Time
	ReleaseDate *time.Time
}

// TVUpcomingFile is a programme about to air with the path of its video.
type TVUpcomingFile struct {
	ID         uint
	ChannelID  uint
	SceneID    uint
	StoredPath string
}
