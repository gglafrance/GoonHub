package apperrors

import (
	"fmt"
	"net/http"
)

// PMV errors (docs/PMV.md).

func pmvNotFound(resource, message, code string) *NotFoundError {
	return &NotFoundError{baseError: baseError{message: message, code: code, httpStatus: http.StatusNotFound}, Resource: resource}
}

func pmvInvalid(message, code, field string) *ValidationError {
	return &ValidationError{baseError: baseError{message: message, code: code, httpStatus: http.StatusBadRequest}, Field: field}
}

func pmvConflict(resource, message, code string) *ConflictError {
	return &ConflictError{baseError: baseError{message: message, code: code, httpStatus: http.StatusConflict}, Resource: resource}
}

func pmvForbidden(message, code string) *ForbiddenError {
	return &ForbiddenError{baseError: baseError{message: message, code: code, httpStatus: http.StatusForbidden}}
}

var (
	// ErrPMVDisabled: the feature is off on this instance
	ErrPMVDisabled = pmvForbidden("PMVs are turned off on this server", "PMV_DISABLED")
	// ErrPMVProjectNotFound: unknown, or not visible to the user (same answer)
	ErrPMVProjectNotFound = pmvNotFound("pmv project", "PMV not found", "PMV_NOT_FOUND")
	ErrPMVTrackNotFound   = pmvNotFound("pmv track", "music not found", "PMV_TRACK_NOT_FOUND")
	// ErrPMVVersionConflict: changed elsewhere since the version the change was made on
	ErrPMVVersionConflict = pmvConflict("pmv project", "this PMV was changed elsewhere meanwhile: reload it", "PMV_VERSION_CONFLICT")
	ErrPMVTrackInUse      = pmvConflict("pmv track", "a PMV uses this music: delete the PMV first", "PMV_TRACK_IN_USE")
	ErrPMVProjectLimit    = pmvInvalid("you have reached the maximum number of PMVs: delete one first", "PMV_LIMIT", "")
	ErrPMVStorageLimit    = pmvInvalid("your music storage is full: delete a music first", "PMV_STORAGE_FULL", "file")
	ErrPMVNoExcerpt       = pmvInvalid("no excerpt found: choose other sources", "PMV_NO_EXCERPT", "sources")
	ErrPMVNotAudio        = pmvInvalid("this file is not a supported audio file", "PMV_NOT_AUDIO", "file")
	ErrPMVTrackTooShort   = pmvInvalid("this music is too short to find a rhythm", "PMV_TRACK_TOO_SHORT", "file")
	ErrPMVShareForbidden  = pmvForbidden("you do not have permission to share PMVs", "PMV_SHARE_FORBIDDEN")
	ErrPMVPublishDenied   = pmvForbidden("you do not have permission to publish PMVs to everyone", "PMV_PUBLISH_FORBIDDEN")
)

// NewPMVTrackTooLarge: the file is over the instance limit.
func NewPMVTrackTooLarge(maxMB int) *ValidationError {
	e := pmvInvalid(fmt.Sprintf("the file is larger than %d MB", maxMB), "PMV_TRACK_TOO_LARGE", "file")
	e.httpStatus = http.StatusRequestEntityTooLarge
	return e
}

// NewPMVTrackTooLong: the music is over the instance limit.
func NewPMVTrackTooLong(maxMinutes int) *ValidationError {
	return pmvInvalid(fmt.Sprintf("the music is longer than %d minutes", maxMinutes), "PMV_TRACK_TOO_LONG", "file")
}
