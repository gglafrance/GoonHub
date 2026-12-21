package data

import (
	"database/sql/driver"
	"encoding/json"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/lib/pq"
	"gorm.io/gorm"

	"goonhub/internal/pmv"
	"goonhub/pkg/beat"
)

// Models of the PMV generator (docs/PMV.md, migration 151).

// Kinds of PMV sources.
const (
	// PMVSourceMarkers: the markers matching a filter
	PMVSourceMarkers = "markers"
	// PMVSourcePlaylist: the scenes or markers of a playlist
	PMVSourcePlaylist = "playlist"
	// PMVSourceActor and PMVSourceTag: the scenes of an actor or with a tag
	PMVSourceActor = "actor"
	PMVSourceTag   = "tag"
	// PMVSourcePicked: scenes and markers chosen by hand
	PMVSourcePicked = "picked"
)

// PMVSource says where excerpts come from. Only the fields of its kind are used.
type PMVSource struct {
	Kind string `json:"kind"`
	// Name shown by the interface
	Name string `json:"name,omitempty"`

	// Markers: same filters as the markers page
	Labels     []string `json:"labels,omitempty"`
	Tags       []string `json:"tags,omitempty"`
	Actors     []string `json:"actors,omitempty"`
	MarkerTags []string `json:"marker_tags,omitempty"`
	Studio     string   `json:"studio,omitempty"`
	Query      string   `json:"query,omitempty"`
	RangesOnly bool     `json:"ranges_only,omitempty"`

	// Playlist
	PlaylistUUID string `json:"playlist_uuid,omitempty"`

	// Actor (also restricts Markers), Tag
	ActorID uint `json:"actor_id,omitempty"`
	TagID   uint `json:"tag_id,omitempty"`

	// Picked
	SceneIDs  []uint `json:"scene_ids,omitempty"`
	MarkerIDs []uint `json:"marker_ids,omitempty"`
}

// PMVJSON stores a value of the PMV tables in a JSONB column.
type PMVJSON[T any] struct{ V T }

// Value implements driver.Valuer.
func (j PMVJSON[T]) Value() (driver.Value, error) { return json.Marshal(j.V) }

// Scan implements sql.Scanner.
func (j *PMVJSON[T]) Scan(value any) error {
	switch v := value.(type) {
	case nil:
		return nil
	case []byte:
		return json.Unmarshal(v, &j.V)
	case string:
		return json.Unmarshal([]byte(v), &j.V)
	default:
		return fmt.Errorf("failed to scan a PMV JSON column from %T", value)
	}
}

// PMVSettings are the instance settings (one row).
type PMVSettings struct {
	ID                  int       `gorm:"primarykey" json:"-"`
	Enabled             bool      `json:"enabled"`
	MaxTrackMB          int       `gorm:"column:max_track_mb" json:"max_track_mb"`
	MaxTrackMinutes     int       `json:"max_track_minutes"`
	MaxProjectsPerUser  int       `json:"max_projects_per_user"`
	MaxStorageMBPerUser int       `gorm:"column:max_storage_mb_per_user" json:"max_storage_mb_per_user"`
	MaxCutsPerProject   int       `json:"max_cuts_per_project"`
	UpdatedAt           time.Time `json:"-"`
}

func (PMVSettings) TableName() string { return "pmv_settings" }

// PMVTrack is a music of an account.
type PMVTrack struct {
	ID        uint      `gorm:"primarykey"`
	UUID      uuid.UUID `gorm:"type:uuid;not null"`
	UserID    uint      `gorm:"not null"`
	Name      string    `gorm:"size:200;not null"`
	Filename  string    `gorm:"size:80;not null"`
	SizeBytes int64     `gorm:"not null"`
	Duration  float64   `gorm:"not null"`
	Analysis  PMVJSON[beat.Analysis]
	Rhythm    PMVJSON[pmv.Rhythm]
	CreatedAt time.Time
	UpdatedAt time.Time
}

func (PMVTrack) TableName() string { return "pmv_tracks" }

// BeforeCreate generates the UUID if not set.
func (t *PMVTrack) BeforeCreate(*gorm.DB) error {
	if t.UUID == uuid.Nil {
		t.UUID = uuid.New()
	}
	return nil
}

// PMVTrackSummary is a track of a listing: no analysis, and how many projects use it.
type PMVTrackSummary struct {
	UUID      uuid.UUID
	Name      string
	SizeBytes int64
	Duration  float64
	BPM       float64 `gorm:"column:bpm"`
	Projects  int
	CreatedAt time.Time
}

// PMVProject is a PMV: its sources, settings and edit.
type PMVProject struct {
	ID         uint      `gorm:"primarykey"`
	UUID       uuid.UUID `gorm:"type:uuid;not null"`
	UserID     uint      `gorm:"not null"`
	TrackID    uint      `gorm:"not null"`
	Name       string    `gorm:"size:100;not null"`
	Visibility string    `gorm:"size:10;not null"`
	Sources    PMVJSON[[]PMVSource]
	Settings   PMVJSON[pmv.Settings]
	Cuts       PMVJSON[[]pmv.Cut]
	CutCount   int           `gorm:"not null"`
	SceneIDs   pq.Int64Array `gorm:"column:scene_ids;type:bigint[]"`
	Version    int64         `gorm:"not null"`
	CreatedAt  time.Time
	UpdatedAt  time.Time
}

func (PMVProject) TableName() string { return "pmv_projects" }

// BeforeCreate generates the UUID if not set.
func (p *PMVProject) BeforeCreate(*gorm.DB) error {
	if p.UUID == uuid.Nil {
		p.UUID = uuid.New()
	}
	return nil
}

// SetCuts replaces the edit and what is derived from it.
func (p *PMVProject) SetCuts(cuts []pmv.Cut) {
	if cuts == nil {
		cuts = []pmv.Cut{}
	}
	p.Cuts.V, p.CutCount, p.SceneIDs = cuts, len(cuts), pq.Int64Array{}
	seen := map[uint]bool{}
	for _, c := range cuts {
		if !seen[c.SceneID] {
			seen[c.SceneID] = true
			p.SceneIDs = append(p.SceneIDs, int64(c.SceneID))
		}
	}
}

// PMVProjectSummary is a project of a listing.
type PMVProjectSummary struct {
	UUID       uuid.UUID
	UserID     uint
	OwnerName  string
	Name       string
	Visibility string
	CutCount   int
	TrackName  string
	Duration   float64
	// BrokenScenes is the number of scenes of the edit that are trashed or deleted
	BrokenScenes int
	// Covers are the first live scenes of the edit
	Covers    pq.Int64Array `gorm:"type:bigint[]"`
	CreatedAt time.Time
	UpdatedAt time.Time
}

// PMVScene is what the generator and the player need to know about a live scene.
type PMVScene struct {
	ID         uint
	Title      string
	Duration   int
	Width      int
	Height     int
	StoredPath string
	VideoCodec string
	AudioCodec string
	HasPreview bool
	UpdatedAt  time.Time
}

// PMVMarker is a marker as a source of excerpts.
type PMVMarker struct {
	ID          uint
	SceneID     uint
	Timestamp   int
	End         *int `gorm:"column:end_timestamp"`
	Label       string
	HasAnimated bool
	UpdatedAt   time.Time
}

// PMVSignals is what a user did with a scene.
type PMVSignals struct {
	// Heat is the watched time (ms) of each hundredth of the scene
	Heat []int32
	// Climaxes are the estimated positions (seconds) of the user's O
	Climaxes []float64
	// Os is the total number of O, with or without a known position
	Os int
}
