package qbittorrent

import (
	"errors"
	"fmt"
)

// Sentinel errors of the client. Test them with errors.Is: an *APIError matches the sentinel
// of its status (404 ErrNotFound, 409 ErrConflict, 401 ErrUnauthorized).
var (
	// ErrUnauthorized: the WebUI refused the credentials (login answered "Fails." or 401).
	ErrUnauthorized = errors.New("qbittorrent: invalid credentials")
	// ErrBanned: qBittorrent banned the client IP after too many failed logins.
	ErrBanned = errors.New("qbittorrent: client IP banned by the WebUI (too many failed logins)")
	// ErrNotFound: unknown torrent hash, or missing endpoint.
	ErrNotFound = errors.New("qbittorrent: not found")
	// ErrConflict: 409 (invalid argument for the current state), or torrents/add answered
	// "Fails." (nothing added: already in the client or invalid torrent).
	ErrConflict = errors.New("qbittorrent: conflict")
	// ErrUnreachable: network error or timeout. The cause is wrapped.
	ErrUnreachable = errors.New("qbittorrent: unreachable")
	// ErrUnsupported: the endpoint does not exist for the WebAPI version of the server.
	ErrUnsupported = errors.New("qbittorrent: not supported by this qBittorrent version")
)

// APIError is an unexpected HTTP answer of the WebAPI. Body is truncated and never carries
// credentials (qBittorrent error bodies are short messages).
type APIError struct {
	Status   int
	Endpoint string
	Body     string
}

func (e *APIError) Error() string {
	if e.Body == "" {
		return fmt.Sprintf("qbittorrent: %s answered HTTP %d", e.Endpoint, e.Status)
	}
	return fmt.Sprintf("qbittorrent: %s answered HTTP %d: %s", e.Endpoint, e.Status, e.Body)
}

// Is lets errors.Is(err, ErrNotFound) and friends match an APIError by status.
func (e *APIError) Is(target error) bool {
	switch target {
	case ErrNotFound:
		return e.Status == 404
	case ErrConflict:
		return e.Status == 409
	case ErrUnauthorized:
		return e.Status == 401
	}
	return false
}

// unreachableError wraps a network error: errors.Is(err, ErrUnreachable) and the cause both
// match. The message names the endpoint, never the URL (it could carry credentials).
type unreachableError struct {
	endpoint string
	cause    error
}

func (e *unreachableError) Error() string {
	return fmt.Sprintf("qbittorrent: %s: unreachable: %v", e.endpoint, e.cause)
}

func (e *unreachableError) Is(target error) bool { return target == ErrUnreachable }

func (e *unreachableError) Unwrap() error { return e.cause }

const maxErrorBody = 256

func truncateBody(b []byte) string {
	if len(b) > maxErrorBody {
		return string(b[:maxErrorBody]) + "..."
	}
	return string(b)
}
