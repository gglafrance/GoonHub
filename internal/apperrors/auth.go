package apperrors

import "net/http"

// Auth-specific error types.

// ErrInvalidCredentials is returned when login credentials are incorrect.
var ErrInvalidCredentials = &UnauthorizedError{
	baseError: baseError{
		message:    "invalid credentials",
		code:       "INVALID_CREDENTIALS",
		httpStatus: http.StatusUnauthorized,
	},
}

// ErrTokenExpired is returned when a token has expired.
var ErrTokenExpired = &UnauthorizedError{
	baseError: baseError{
		message:    "token expired",
		code:       "TOKEN_EXPIRED",
		httpStatus: http.StatusUnauthorized,
	},
}

// ErrTokenInvalid is returned when a token is malformed or invalid.
var ErrTokenInvalid = &UnauthorizedError{
	baseError: baseError{
		message:    "invalid token",
		code:       "TOKEN_INVALID",
		httpStatus: http.StatusUnauthorized,
	},
}

// ErrTokenRevoked is returned when a token has been revoked.
var ErrTokenRevoked = &UnauthorizedError{
	baseError: baseError{
		message:    "token has been revoked",
		code:       "TOKEN_REVOKED",
		httpStatus: http.StatusUnauthorized,
	},
}

// ErrUserNotFound creates a NotFoundError for a user.
func ErrUserNotFound(id uint) *NotFoundError {
	return NewNotFoundError("user", id)
}

// ErrUserNotFoundByUsername creates a NotFoundError for a user by username.
func ErrUserNotFoundByUsername(username string) *NotFoundError {
	return NewNotFoundError("user", username)
}
