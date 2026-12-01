package apperrors

import "net/http"

// Watch later queue errors (docs/WATCH_LATER.md).

// ErrWatchLaterFull is returned when adding would exceed the queue size limit
// (watch_later.max_items).
var ErrWatchLaterFull = &ValidationError{
	baseError: baseError{
		message:    "the watch later queue is full",
		code:       "WATCH_LATER_FULL",
		httpStatus: http.StatusBadRequest,
	},
}

// ErrWatchLaterEmptyRequest is returned when no scene, marker or item is given.
var ErrWatchLaterEmptyRequest = &ValidationError{
	baseError: baseError{
		message:    "give at least one scene, marker or item",
		code:       "WATCH_LATER_EMPTY_REQUEST",
		httpStatus: http.StatusBadRequest,
	},
}

// ErrWatchLaterTooMany is returned when a request names more items than the queue can hold.
var ErrWatchLaterTooMany = &ValidationError{
	baseError: baseError{
		message:    "too many items in one request",
		code:       "WATCH_LATER_TOO_MANY",
		httpStatus: http.StatusBadRequest,
	},
}

// ErrWatchLaterSceneNotFound is returned when a scene to add does not exist or is trashed.
var ErrWatchLaterSceneNotFound = &NotFoundError{
	baseError: baseError{
		message:    "scene not found",
		code:       "WATCH_LATER_SCENE_NOT_FOUND",
		httpStatus: http.StatusNotFound,
	},
}

// ErrWatchLaterMarkerNotFound is returned when a marker to add does not exist or is not visible
// to the user (both answer the same, so as not to reveal private markers).
var ErrWatchLaterMarkerNotFound = &NotFoundError{
	baseError: baseError{
		message:    "marker not found",
		code:       "WATCH_LATER_MARKER_NOT_FOUND",
		httpStatus: http.StatusNotFound,
	},
}
