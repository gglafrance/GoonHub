package apperrors

// Error codes for API responses.
// These codes provide machine-readable error identification.
const (
	// General errors
	CodeNotFound        = "NOT_FOUND"
	CodeValidation      = "VALIDATION_ERROR"
	CodeConflict        = "CONFLICT"
	CodeInternal        = "INTERNAL_ERROR"
	CodeForbidden       = "FORBIDDEN"
	CodeUnauthorized    = "UNAUTHORIZED"
	CodeTooManyRequests = "TOO_MANY_REQUESTS"

	// Auth errors
	CodeInvalidCredentials = "INVALID_CREDENTIALS"
	CodeTokenExpired       = "TOKEN_EXPIRED"
	CodeTokenInvalid       = "TOKEN_INVALID"
	CodeTokenRevoked       = "TOKEN_REVOKED"
	CodeAccountLocked      = "ACCOUNT_LOCKED"

	// Scene errors
	CodeInvalidFileExtension        = "INVALID_FILE_EXTENSION"
	CodeInvalidImageExtension       = "INVALID_IMAGE_EXTENSION"
	CodeVideoDimensionsNotAvailable = "VIDEO_DIMENSIONS_NOT_AVAILABLE"
	CodeVideoFileNotFound           = "VIDEO_FILE_NOT_FOUND"

	// Storage errors
	CodeStoragePathReadOnly = "STORAGE_PATH_READ_ONLY"

	// Goon2gether errors
	CodeLobbyBanned = "LOBBY_BANNED"
	CodeLobbyFull   = "LOBBY_FULL"

	// Processing errors
	CodeProcessingFailed = "PROCESSING_FAILED"
	CodeProcessingQueued = "PROCESSING_QUEUED"
)
