package response

import (
	"time"

	"goonhub/internal/core"
	"goonhub/internal/data"
	"goonhub/internal/pmv"
	"goonhub/pkg/beat"
)

// PMV responses (docs/PMV.md). No file name or path is ever sent.

// PMVConfigResponse is GET /pmv/config.
type PMVConfigResponse struct {
	*data.PMVSettings
	core.PMVLimits
	Transcoding  bool  `json:"transcoding"`
	StorageBytes int64 `json:"storage_bytes"`
	Projects     int64 `json:"projects"`
}

func NewPMVConfigResponse(c *core.PMVConfig) PMVConfigResponse {
	return PMVConfigResponse{PMVSettings: c.Settings, PMVLimits: c.Limits, Transcoding: c.Transcoding, StorageBytes: c.StorageBytes, Projects: c.Projects}
}

// PMVTrackItem is a music of a listing.
type PMVTrackItem struct {
	UUID      string    `json:"uuid"`
	Name      string    `json:"name"`
	SizeBytes int64     `json:"size_bytes"`
	Duration  float64   `json:"duration"`
	BPM       float64   `json:"bpm"`
	Projects  int       `json:"projects"`
	CreatedAt time.Time `json:"created_at"`
}

func NewPMVTrackItems(tracks []data.PMVTrackSummary) []PMVTrackItem {
	out := make([]PMVTrackItem, len(tracks))
	for i, t := range tracks {
		out[i] = PMVTrackItem{UUID: t.UUID.String(), Name: t.Name, SizeBytes: t.SizeBytes, Duration: t.Duration, BPM: t.BPM, Projects: t.Projects, CreatedAt: t.CreatedAt}
	}
	return out
}

// PMVTrackResponse is a music with its analysis.
type PMVTrackResponse struct {
	UUID      string        `json:"uuid"`
	Name      string        `json:"name"`
	SizeBytes int64         `json:"size_bytes"`
	Duration  float64       `json:"duration"`
	Analysis  beat.Analysis `json:"analysis"`
	Rhythm    pmv.Rhythm    `json:"rhythm"`
}

func NewPMVTrackResponse(t *data.PMVTrack) PMVTrackResponse {
	return PMVTrackResponse{UUID: t.UUID.String(), Name: t.Name, SizeBytes: t.SizeBytes, Duration: t.Duration, Analysis: t.Analysis.V, Rhythm: t.Rhythm.V}
}

// PMVProjectItem is a project of a listing.
type PMVProjectItem struct {
	UUID         string    `json:"uuid"`
	Name         string    `json:"name"`
	Owner        PMVOwner  `json:"owner"`
	Visibility   string    `json:"visibility"`
	CutCount     int       `json:"cut_count"`
	TrackName    string    `json:"track_name"`
	Duration     float64   `json:"duration"`
	BrokenScenes int       `json:"broken_scenes"`
	Covers       []int64   `json:"covers"`
	CreatedAt    time.Time `json:"created_at"`
	UpdatedAt    time.Time `json:"updated_at"`
}

// PMVOwner is the author of a project.
type PMVOwner struct {
	ID       uint   `json:"id"`
	Username string `json:"username"`
}

// PMVProjectList is GET /pmv/projects.
type PMVProjectList struct {
	Projects []PMVProjectItem `json:"projects"`
	Total    int64            `json:"total"`
}

func NewPMVProjectList(projects []data.PMVProjectSummary, total int64) PMVProjectList {
	out := PMVProjectList{Projects: make([]PMVProjectItem, len(projects)), Total: total}
	for i, p := range projects {
		covers := []int64(p.Covers)
		if covers == nil {
			covers = []int64{}
		}
		out.Projects[i] = PMVProjectItem{
			UUID: p.UUID.String(), Name: p.Name, Owner: PMVOwner{ID: p.UserID, Username: p.OwnerName}, Visibility: p.Visibility, CutCount: p.CutCount,
			TrackName: p.TrackName, Duration: p.Duration, BrokenScenes: p.BrokenScenes, Covers: covers, CreatedAt: p.CreatedAt, UpdatedAt: p.UpdatedAt,
		}
	}
	return out
}

// PMVProjectResponse is a project with everything needed to play it. A cut whose scene is
// absent from scenes cannot be played (trashed, deleted).
type PMVProjectResponse struct {
	UUID       string           `json:"uuid"`
	Name       string           `json:"name"`
	Owner      PMVOwner         `json:"owner"`
	Mine       bool             `json:"mine"`
	Visibility string           `json:"visibility"`
	Version    int64            `json:"version"`
	Track      PMVTrackResponse `json:"track"`
	Sources    []data.PMVSource `json:"sources"`
	Settings   pmv.Settings     `json:"settings"`
	Cuts       []pmv.Cut        `json:"cuts"`
	*core.PMVMedia
	Stats     *pmv.Stats `json:"stats,omitempty"`
	CreatedAt time.Time  `json:"created_at"`
	UpdatedAt time.Time  `json:"updated_at"`
}

func NewPMVProjectResponse(v *core.PMVProjectView) PMVProjectResponse {
	p := v.Project
	return PMVProjectResponse{
		UUID: p.UUID.String(), Name: p.Name, Owner: PMVOwner{ID: p.UserID, Username: v.OwnerName}, Mine: v.Mine, Visibility: p.Visibility,
		Version: p.Version, Track: NewPMVTrackResponse(v.Track), Sources: p.Sources.V, Settings: p.Settings.V, Cuts: p.Cuts.V, PMVMedia: v.Media,
		Stats: v.Stats, CreatedAt: p.CreatedAt, UpdatedAt: p.UpdatedAt,
	}
}

// PMVEditResponse is what the generator answers: cuts (or moments) and their scenes.
type PMVEditResponse struct {
	Cuts    []pmv.Cut        `json:"cuts"`
	Stats   pmv.Stats        `json:"stats"`
	Moments []core.PMVMoment `json:"moments,omitempty"`
	*core.PMVMedia
}

func NewPMVEditResponse(e *core.PMVEdit) PMVEditResponse {
	return PMVEditResponse{Cuts: e.Cuts, Stats: e.Stats, Moments: e.Moments, PMVMedia: e.Media}
}
