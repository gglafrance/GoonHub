package apperrors

import (
	"errors"
	"net/http"
)

// Torrent error codes (docs/TORRENTS.md).
const (
	CodeTorrentsDisabled       = "TORRENTS_DISABLED"
	CodeQBittorrentUnreachable = "QBITTORRENT_UNREACHABLE"
	CodeQBittorrentAuth        = "QBITTORRENT_AUTH"
	CodeQBittorrentError       = "QBITTORRENT_ERROR"
	CodeQBittorrentBusy        = "QBITTORRENT_BUSY"
	CodeTorrentUnsafe          = "TORRENT_UNSAFE"
	CodeTorrentConfirmRequired = "CONFIRM_REQUIRED"
)

// TorrentError is an error of the qBittorrent integration, with its own code and status.
type TorrentError struct {
	baseError
}

// NewTorrentError creates a torrent error (feature services use it for their own cases).
func NewTorrentError(code string, status int, message string, cause error) *TorrentError {
	return &TorrentError{baseError: baseError{message: message, code: code, httpStatus: status, cause: cause}}
}

// ErrTorrentsDisabled: the integration is turned off (Settings > Torrents).
func ErrTorrentsDisabled() *TorrentError {
	return NewTorrentError(CodeTorrentsDisabled, http.StatusConflict, "the qBittorrent integration is disabled", nil)
}

// ErrQBittorrentUnreachable: qBittorrent did not answer.
func ErrQBittorrentUnreachable(cause error) *TorrentError {
	return NewTorrentError(CodeQBittorrentUnreachable, http.StatusBadGateway, "qBittorrent is unreachable", cause)
}

// ErrQBittorrentBusy: qBittorrent did not answer in time (it is overloaded); try again.
func ErrQBittorrentBusy(cause error) *TorrentError {
	return NewTorrentError(CodeQBittorrentBusy, http.StatusServiceUnavailable, "qBittorrent is slow to answer, try again in a moment", cause)
}

// ErrQBittorrentAuth: qBittorrent refused the credentials (or banned the address).
func ErrQBittorrentAuth(cause error) *TorrentError {
	return NewTorrentError(CodeQBittorrentAuth, http.StatusBadGateway, "qBittorrent refused the credentials", cause)
}

// ErrQBittorrent: qBittorrent answered an error.
func ErrQBittorrent(message string, cause error) *TorrentError {
	return NewTorrentError(CodeQBittorrentError, http.StatusBadGateway, message, cause)
}

// ErrTorrentUnsafe: the action could move or delete media files (safety rules).
func ErrTorrentUnsafe(message string) *TorrentError {
	return NewTorrentError(CodeTorrentUnsafe, http.StatusConflict, message, nil)
}

// ErrConfirmRequired: a destructive action was sent without its explicit confirm flag.
func ErrConfirmRequired(message string) *TorrentError {
	return NewTorrentError(CodeTorrentConfirmRequired, http.StatusBadRequest, message, nil)
}

// IsTorrentError reports whether err is a TorrentError with the given code.
func IsTorrentError(err error, code string) bool {
	var te *TorrentError
	if !errors.As(err, &te) {
		return false
	}
	return te.code == code
}
