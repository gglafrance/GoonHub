package qbittorrent

import (
	"context"
	"encoding/json"
	"time"
)

// Config is the connection to one qBittorrent WebUI.
type Config struct {
	// BaseURL of the WebUI, e.g. http://qbittorrent:8080 (no /api/v2 suffix)
	BaseURL  string
	Username string
	// Password of the WebUI user. Never logged.
	Password string
	// Timeout of one request (default DefaultTimeout). Uploads (torrents/add) get
	// UploadTimeout.
	Timeout time.Duration
}

// Default timeouts.
const (
	DefaultTimeout = 15 * time.Second
	UploadTimeout  = 60 * time.Second
	// SlowTimeout is the timeout of the answers that grow with the library (sync/maindata,
	// the files of a torrent, torrents/export, rss/items with articles): a saturated
	// qBittorrent can take tens of seconds, and giving up only makes it start again.
	SlowTimeout = 60 * time.Second
)

// Client is the qBittorrent WebAPI v2. Implementations are safe for concurrent use. A
// request answered 403 (session expired, qBittorrent restarted) logs in again once and is
// retried. Errors are typed (errors.go): ErrUnauthorized (bad credentials), ErrBanned,
// ErrNotFound, ErrConflict, ErrUnreachable, *APIError.
//
// There is deliberately no setLocation (move storage) nor setAutoManagement: GoonHub never
// moves torrent data (docs/TORRENTS.md, "Safety rules"). Feature agents add the endpoints
// they need in their own file (client_<feature>.go) as methods of *HTTPClient and, when
// the services must mock them, in a small interface of their own.
type Client interface {
	// Login opens a session (auth/login). Called automatically; exposed for the connection
	// test.
	Login(ctx context.Context) error
	// Version is app/version ("v5.2.3").
	Version(ctx context.Context) (string, error)
	// WebAPIVersion is app/webapiVersion ("2.11.4"). Cached after the first call (reset on
	// re-login).
	WebAPIVersion(ctx context.Context) (string, error)

	// App
	Preferences(ctx context.Context) (map[string]json.RawMessage, error)
	// SetPreferences sends only the given keys (app/setPreferences json=...).
	SetPreferences(ctx context.Context, prefs map[string]any) error
	DefaultSavePath(ctx context.Context) (string, error)

	// Sync: rid 0 asks for a full update.
	MainData(ctx context.Context, rid int64) (*MainData, error)

	// Torrents
	Torrents(ctx context.Context, filter TorrentFilter) ([]TorrentInfo, error)
	Properties(ctx context.Context, hash string) (*TorrentProperties, error)
	Files(ctx context.Context, hash string) ([]TorrentFile, error)
	Trackers(ctx context.Context, hash string) ([]Tracker, error)
	// PieceStates: 0 not downloaded, 1 downloading, 2 downloaded
	PieceStates(ctx context.Context, hash string) ([]int, error)
	// PieceHashes: hex hashes of the pieces (torrents/pieceHashes)
	PieceHashes(ctx context.Context, hash string) ([]string, error)
	// Add uploads torrents or magnet links (multipart torrents/add). qBittorrent answers
	// "Fails." when nothing was added (already present, invalid): ErrConflict.
	Add(ctx context.Context, req AddRequest) error
	// SetFilePriority sets the priority of files by index (torrents/filePrio).
	SetFilePriority(ctx context.Context, hash string, indexes []int, priority int) error
	// Start / Stop use torrents/start|stop (WebAPI >= 2.11) or resume|pause (older).
	Start(ctx context.Context, hashes []string) error
	Stop(ctx context.Context, hashes []string) error
	Recheck(ctx context.Context, hashes []string) error
	Reannounce(ctx context.Context, hashes []string) error
	// Delete removes torrents. deleteFiles true deletes their data from disk: only through a
	// confirmed request of a user holding torrents:delete_files.
	Delete(ctx context.Context, hashes []string, deleteFiles bool) error
	SetCategory(ctx context.Context, hashes []string, category string) error
	AddTags(ctx context.Context, hashes []string, tags []string) error
	RemoveTags(ctx context.Context, hashes []string, tags []string) error
	// SetShareLimits: ratio -2 global / -1 unlimited; times in minutes, -2 global / -1
	// unlimited.
	SetShareLimits(ctx context.Context, hashes []string, ratioLimit float64, seedingTimeLimit, inactiveSeedingTimeLimit int64) error
	// SetDownloadLimit / SetUploadLimit per torrent, bytes/s (0 = unlimited).
	SetDownloadLimit(ctx context.Context, hashes []string, limit int64) error
	SetUploadLimit(ctx context.Context, hashes []string, limit int64) error
	ToggleSequentialDownload(ctx context.Context, hashes []string) error
	ToggleFirstLastPiecePrio(ctx context.Context, hashes []string) error
	// RenameFile / RenameFolder rename on disk: only for torrents GoonHub added itself,
	// before any data exists (docs/TORRENTS.md).
	RenameFile(ctx context.Context, hash, oldPath, newPath string) error
	RenameFolder(ctx context.Context, hash, oldPath, newPath string) error
	// ExportTorrent returns the .torrent file (torrents/export, WebAPI >= 2.8.14).
	ExportTorrent(ctx context.Context, hash string) ([]byte, error)

	// Categories and tags
	Categories(ctx context.Context) (map[string]Category, error)
	CreateCategory(ctx context.Context, name, savePath string) error
	EditCategory(ctx context.Context, name, savePath string) error
	RemoveCategories(ctx context.Context, names []string) error
	Tags(ctx context.Context) ([]string, error)
	CreateTags(ctx context.Context, tags []string) error
	DeleteTags(ctx context.Context, tags []string) error

	// Transfer (global)
	TransferInfo(ctx context.Context) (*TransferInfo, error)
	// SpeedLimitsMode: true when the alternative speed limits are on.
	SpeedLimitsMode(ctx context.Context) (bool, error)
	ToggleSpeedLimitsMode(ctx context.Context) error
	// Global limits in bytes/s (0 = unlimited).
	GlobalDownloadLimit(ctx context.Context) (int64, error)
	GlobalUploadLimit(ctx context.Context) (int64, error)
	SetGlobalDownloadLimit(ctx context.Context, limit int64) error
	SetGlobalUploadLimit(ctx context.Context, limit int64) error

	// RSS. Feed URLs carry passkeys: never log them.
	RSSItems(ctx context.Context, withData bool) (map[string]json.RawMessage, error)
	RSSAddFeed(ctx context.Context, url, path string) error
	RSSRemoveItem(ctx context.Context, path string) error
	RSSRefreshItem(ctx context.Context, path string) error
	RSSRules(ctx context.Context) (map[string]RSSRule, error)
	RSSSetRule(ctx context.Context, name string, rule RSSRule) error
	RSSRemoveRule(ctx context.Context, name string) error
	// RSSMatchingArticles maps a feed name to the matching article titles.
	RSSMatchingArticles(ctx context.Context, ruleName string) (map[string][]string, error)

	// Log: entries with an id greater than lastKnownID (-1 = all).
	Log(ctx context.Context, lastKnownID int64) ([]LogEntry, error)
}

// Factory creates a client for a configuration (the integration settings can change at
// runtime). Replaced in tests.
type Factory func(cfg Config) Client
