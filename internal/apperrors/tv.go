package apperrors

import (
	"fmt"
	"net/http"
)

// TV channel errors (docs/TV_CHANNELS.md).

// ErrTVDisabled is returned while the TV is turned off (Settings > TV).
var ErrTVDisabled = &NotFoundError{
	baseError: baseError{
		message:    "TV is turned off on this instance",
		code:       "TV_DISABLED",
		httpStatus: http.StatusNotFound,
	},
	Resource: "tv",
}

// ErrTVChannelNotFound is returned when a channel does not exist, is off or is not for the user
// (all answer the same).
var ErrTVChannelNotFound = &NotFoundError{
	baseError: baseError{
		message:    "channel not found",
		code:       "TV_CHANNEL_NOT_FOUND",
		httpStatus: http.StatusNotFound,
	},
	Resource: "tv_channel",
}

// ErrTVNumberTaken is returned when another channel already has the number.
var ErrTVNumberTaken = &ConflictError{
	baseError: baseError{
		message:    "another channel already has this number",
		code:       "TV_NUMBER_TAKEN",
		httpStatus: http.StatusConflict,
	},
	Resource: "tv_channel",
}

// ErrTVChannelLimit is returned when there are already as many channels as allowed.
func ErrTVChannelLimit(limit int) *ValidationError {
	return &ValidationError{baseError: baseError{
		message:    fmt.Sprintf("the limit of %d channels is reached: delete one first", limit),
		code:       "TV_CHANNEL_LIMIT",
		httpStatus: http.StatusBadRequest,
	}}
}
