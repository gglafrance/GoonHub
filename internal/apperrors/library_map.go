package apperrors

import "net/http"

// Library map errors (docs/LIBRARY_MAP.md).

// ErrLibraryMapDisabled is returned while the map is turned off for the instance.
var ErrLibraryMapDisabled = &ForbiddenError{
	baseError: baseError{
		message:    "the library map is turned off",
		code:       "LIBRARY_MAP_DISABLED",
		httpStatus: http.StatusForbidden,
	},
}

// ErrLibraryMapZoneTooSmall is returned when exploring together from too few scenes: the draw
// would tell which ones the friend watched.
var ErrLibraryMapZoneTooSmall = &ValidationError{
	baseError: baseError{
		message:    "too few unexplored scenes here to explore together: pick a larger zone",
		code:       "LIBRARY_MAP_ZONE_TOO_SMALL",
		httpStatus: http.StatusBadRequest,
	},
	Field: "in",
}

// ErrLibraryMapRateLimited is returned when a user starts too many shared explorations.
var ErrLibraryMapRateLimited = &ForbiddenError{
	baseError: baseError{
		message:    "too many rooms started, try again later",
		code:       "LIBRARY_MAP_RATE_LIMITED",
		httpStatus: http.StatusTooManyRequests,
	},
}
