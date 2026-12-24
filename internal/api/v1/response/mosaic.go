package response

import (
	"time"

	"goonhub/internal/core"
	"goonhub/internal/data"
)

// MosaicTileResponse is a tile of a saved mosaic (docs/MOSAIC.md). PreviewSceneID is the scene
// whose thumbnail stands for the tile (the marker's scene for a marker), 0 when the tile is not
// playable for the user anymore. No file information.
type MosaicTileResponse struct {
	Kind     string `json:"kind"`
	SceneID  uint   `json:"scene_id,omitempty"`
	MarkerID uint   `json:"marker_id,omitempty"`
	// Start and End (seconds) are set for a range tile only, 0 included
	Start          *float64 `json:"start,omitempty"`
	End            *float64 `json:"end,omitempty"`
	Volume         int      `json:"volume"`
	Muted          bool     `json:"muted"`
	Key            string   `json:"key"`
	PreviewSceneID uint     `json:"preview_scene_id"`
}

// MosaicResponse is a saved mosaic.
type MosaicResponse struct {
	UUID         string               `json:"uuid"`
	Name         string               `json:"name"`
	Tiles        []MosaicTileResponse `json:"tiles"`
	MasterVolume int                  `json:"master_volume"`
	FocusIndex   int                  `json:"focus_index"`
	Layout       string               `json:"layout"`
	Version      int64                `json:"version"`
	CreatedAt    time.Time            `json:"created_at"`
	UpdatedAt    time.Time            `json:"updated_at"`
	LastUsedAt   time.Time            `json:"last_used_at"`
}

// MosaicListResponse is GET /mosaics: the user's mosaics, most recently used first.
type MosaicListResponse struct {
	Mosaics []MosaicResponse `json:"mosaics"`
	// MaxPerUser is the most mosaics a user keeps (0 = no limit), MaxTiles the most tiles of one
	MaxPerUser int `json:"max_per_user"`
	MaxTiles   int `json:"max_tiles"`
}

// MosaicAddTilesResponse is POST /mosaics/:uuid/tiles.
type MosaicAddTilesResponse struct {
	Mosaic  MosaicResponse `json:"mosaic"`
	Added   int            `json:"added"`
	Skipped int            `json:"skipped"`
}

func newMosaicTile(t data.MosaicTile, preview uint) MosaicTileResponse {
	out := MosaicTileResponse{
		Kind:           t.Kind,
		SceneID:        t.SceneID,
		MarkerID:       t.MarkerID,
		Volume:         t.Volume,
		Muted:          t.Muted,
		Key:            core.MosaicTileKey(t),
		PreviewSceneID: preview,
	}
	if t.Kind == data.MosaicTileRange {
		start, end := t.Start, t.End
		out.Start, out.End = &start, &end
	}
	return out
}

// NewMosaicResponse converts a mosaic.
func NewMosaicResponse(v *core.MosaicView) MosaicResponse {
	tiles := make([]MosaicTileResponse, len(v.Tiles))
	for i, t := range v.Tiles {
		var preview uint
		if i < len(v.PreviewSceneIDs) {
			preview = v.PreviewSceneIDs[i]
		}
		tiles[i] = newMosaicTile(t, preview)
	}
	return MosaicResponse{
		UUID:         v.UUID.String(),
		Name:         v.Name,
		Tiles:        tiles,
		MasterVolume: v.MasterVolume,
		FocusIndex:   v.FocusIndex,
		Layout:       mosaicLayout(v.Layout),
		Version:      v.Version,
		CreatedAt:    v.CreatedAt,
		UpdatedAt:    v.UpdatedAt,
		LastUsedAt:   v.LastUsedAt,
	}
}

// NewMosaicListResponse converts the user's mosaics.
func NewMosaicListResponse(views []core.MosaicView, maxPerUser int) MosaicListResponse {
	out := make([]MosaicResponse, len(views))
	for i := range views {
		out[i] = NewMosaicResponse(&views[i])
	}
	return MosaicListResponse{Mosaics: out, MaxPerUser: maxPerUser, MaxTiles: core.MosaicMaxTiles}
}

// mosaicLayout is the layout of a mosaic ("smart" when unset).
func mosaicLayout(layout string) string {
	if layout == data.MosaicLayoutGrid {
		return data.MosaicLayoutGrid
	}
	return data.MosaicLayoutSmart
}
