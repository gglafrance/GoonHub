package request

import (
	"encoding/json"

	"goonhub/internal/data"
	"goonhub/internal/pmv"
)

// PMV requests (docs/PMV.md).

// PMVSettings are the settings of a PMV sent by a client; what is missing takes its default.
type PMVSettings struct{ pmv.Settings }

// UnmarshalJSON decodes over the defaults.
func (s *PMVSettings) UnmarshalJSON(b []byte) error {
	s.Settings = pmv.DefaultSettings()
	return json.Unmarshal(b, &s.Settings)
}

// PMVEditRequest is POST /pmv/generate: the edit of a music from sources. The locked cuts of
// the current edit are kept.
type PMVEditRequest struct {
	TrackUUID string           `json:"track_uuid"`
	Sources   []data.PMVSource `json:"sources"`
	Settings  *PMVSettings     `json:"settings"`
	Cuts      []pmv.Cut        `json:"cuts"`
	// HEVC: the browser decodes HEVC
	HEVC bool `json:"hevc"`
}

// PMVCreateRequest is POST /pmv/projects: a first edit is generated.
type PMVCreateRequest struct {
	PMVEditRequest
	// Name, "" = the name of the music
	Name string `json:"name"`
}

// PMVAlternativesRequest is POST /pmv/alternatives: other excerpts for the cut at index.
type PMVAlternativesRequest struct {
	PMVEditRequest
	Index   int    `json:"index"`
	Count   int    `json:"count"`
	Variant uint32 `json:"variant"`
}

// PMVResolveRequest is POST /pmv/resolve: scenes and markers chosen by hand.
type PMVResolveRequest struct {
	SceneIDs  []uint `json:"scene_ids"`
	MarkerIDs []uint `json:"marker_ids"`
}

// PMVUpdateRequest is PUT /pmv/projects/:uuid: the fields given replace the stored ones.
type PMVUpdateRequest struct {
	ExpectedVersion int64             `json:"expected_version"`
	Name            *string           `json:"name"`
	TrackUUID       *string           `json:"track_uuid"`
	Sources         *[]data.PMVSource `json:"sources"`
	Settings        *PMVSettings      `json:"settings"`
	Cuts            *[]pmv.Cut        `json:"cuts"`
}

// PMVVisibilityRequest is PUT /pmv/projects/:uuid/visibility.
type PMVVisibilityRequest struct {
	Visibility string `json:"visibility"`
}

// PMVTrackRequest is PUT /pmv/tracks/:uuid.
type PMVTrackRequest struct {
	Name        *string     `json:"name"`
	Rhythm      *pmv.Rhythm `json:"rhythm"`
	ResetRhythm bool        `json:"reset_rhythm"`
}
