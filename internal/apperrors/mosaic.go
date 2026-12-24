package apperrors

import "net/http"

// Saved mosaic errors (docs/MOSAIC.md).

// ErrMosaicNotFound is returned when a mosaic does not exist or belongs to another user (both
// answer the same).
var ErrMosaicNotFound = &NotFoundError{
	baseError: baseError{
		message:    "mosaic not found",
		code:       "MOSAIC_NOT_FOUND",
		httpStatus: http.StatusNotFound,
	},
	Resource: "mosaic",
}

// ErrMosaicFull is returned when the tiles would be more than a mosaic holds.
var ErrMosaicFull = &ValidationError{
	baseError: baseError{
		message:    "the mosaic is full: remove a tile first",
		code:       "MOSAIC_FULL",
		httpStatus: http.StatusBadRequest,
	},
	Field: "tiles",
}

// ErrMosaicLimit is returned when the user already has as many mosaics as allowed
// (mosaic.max_per_user).
var ErrMosaicLimit = &ValidationError{
	baseError: baseError{
		message:    "you have reached the maximum number of mosaics: delete one first",
		code:       "MOSAIC_LIMIT",
		httpStatus: http.StatusBadRequest,
	},
}

// ErrMosaicVersionConflict is returned when a change was made on an older version of the
// mosaic (another tab or device changed it meanwhile).
var ErrMosaicVersionConflict = &ConflictError{
	baseError: baseError{
		message:    "the mosaic was changed elsewhere meanwhile: reload it and try again",
		code:       "MOSAIC_VERSION_CONFLICT",
		httpStatus: http.StatusConflict,
	},
	Resource: "mosaic",
}

// ErrMosaicSceneNotFound is returned when a scene of a new tile does not exist or is trashed.
var ErrMosaicSceneNotFound = &NotFoundError{
	baseError: baseError{
		message:    "scene not found",
		code:       "MOSAIC_SCENE_NOT_FOUND",
		httpStatus: http.StatusNotFound,
	},
	Resource: "scene",
}

// ErrMosaicMarkerNotFound is returned when a marker of a new tile does not exist or is not
// visible to the user (both answer the same, so as not to reveal private markers).
var ErrMosaicMarkerNotFound = &NotFoundError{
	baseError: baseError{
		message:    "marker not found",
		code:       "MOSAIC_MARKER_NOT_FOUND",
		httpStatus: http.StatusNotFound,
	},
	Resource: "marker",
}

// ErrMosaicEmptyRequest is returned when an add or a removal names no tile.
var ErrMosaicEmptyRequest = &ValidationError{
	baseError: baseError{
		message:    "give at least one tile",
		code:       "MOSAIC_EMPTY_REQUEST",
		httpStatus: http.StatusBadRequest,
	},
	Field: "tiles",
}
