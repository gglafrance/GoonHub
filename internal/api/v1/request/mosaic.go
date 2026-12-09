package request

import "goonhub/internal/core"

// Saved mosaic requests (docs/MOSAIC.md).

// MosaicCreateRequest is POST /mosaics: a name ("" = "Mosaic N") and optional first tiles.
type MosaicCreateRequest struct {
	Name         string                 `json:"name"`
	Tiles        []core.MosaicTileInput `json:"tiles"`
	MasterVolume *int                   `json:"master_volume"`
	FocusIndex   *int                   `json:"focus_index"`
	// Layout is "smart" (default) or "grid"
	Layout string `json:"layout"`
}

// MosaicUpdateRequest is PUT /mosaics/:uuid: the fields given replace the stored ones; tiles is
// the whole list. expected_version is the version the change was made on (409 when older).
type MosaicUpdateRequest struct {
	ExpectedVersion int64                   `json:"expected_version"`
	Name            *string                 `json:"name"`
	Tiles           *[]core.MosaicTileInput `json:"tiles"`
	MasterVolume    *int                    `json:"master_volume"`
	FocusIndex      *int                    `json:"focus_index"`
	Layout          *string                 `json:"layout"`
}

// MosaicAddTilesRequest is POST /mosaics/:uuid/tiles: tiles appended to the mosaic.
type MosaicAddTilesRequest struct {
	Tiles []core.MosaicTileInput `json:"tiles"`
}

// MosaicRemoveTilesRequest is POST /mosaics/:uuid/tiles/remove: tile keys (s12, m56,
// r34@30-60) to take out.
type MosaicRemoveTilesRequest struct {
	Keys []string `json:"keys"`
}

// MosaicDuplicateRequest is POST /mosaics/:uuid/duplicate ("" name = "<name> (copy)").
type MosaicDuplicateRequest struct {
	Name string `json:"name"`
}
