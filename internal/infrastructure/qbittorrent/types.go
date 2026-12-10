// Package qbittorrent is a client of the qBittorrent WebAPI v2 (docs/TORRENTS.md).
//
// Safety (docs/TORRENTS.md, "Safety rules"): this client deliberately has no setLocation
// (move storage) and no setAutoManagement call: GoonHub never moves the files of a torrent.
// RenameFile and RenameFolder rename files on disk: the services only call them for torrents
// GoonHub added itself, before any data exists. Delete with deleteFiles=true is only reached
// through a confirmed request of a user holding torrents:delete_files.
package qbittorrent

import (
	"encoding/json"
	"strings"
)

// Torrent states reported by qBittorrent (field "state"). qBittorrent 5 renamed pausedDL/UP to
// stoppedDL/UP; both are listed.
const (
	StateError              = "error"
	StateMissingFiles       = "missingFiles"
	StateUploading          = "uploading"
	StatePausedUP           = "pausedUP"
	StateStoppedUP          = "stoppedUP"
	StateQueuedUP           = "queuedUP"
	StateStalledUP          = "stalledUP"
	StateCheckingUP         = "checkingUP"
	StateForcedUP           = "forcedUP"
	StateAllocating         = "allocating"
	StateDownloading        = "downloading"
	StateMetaDL             = "metaDL"
	StateForcedMetaDL       = "forcedMetaDL"
	StatePausedDL           = "pausedDL"
	StateStoppedDL          = "stoppedDL"
	StateQueuedDL           = "queuedDL"
	StateStalledDL          = "stalledDL"
	StateCheckingDL         = "checkingDL"
	StateForcedDL           = "forcedDL"
	StateCheckingResumeData = "checkingResumeData"
	StateMoving             = "moving"
	StateUnknown            = "unknown"
)

// File priorities (torrents/filePrio).
const (
	PriorityDoNotDownload = 0
	PriorityNormal        = 1
	PriorityHigh          = 6
	PriorityMaximal       = 7
)

// TorrentInfo is a torrent as listed by torrents/info and sync/maindata. Unknown or absent
// fields stay zero.
type TorrentInfo struct {
	Hash                     string  `json:"hash"`
	InfohashV1               string  `json:"infohash_v1"`
	InfohashV2               string  `json:"infohash_v2"`
	Name                     string  `json:"name"`
	MagnetURI                string  `json:"magnet_uri"`
	Size                     int64   `json:"size"`
	TotalSize                int64   `json:"total_size"`
	Progress                 float64 `json:"progress"`
	DlSpeed                  int64   `json:"dlspeed"`
	UpSpeed                  int64   `json:"upspeed"`
	Priority                 int64   `json:"priority"`
	NumSeeds                 int64   `json:"num_seeds"`
	NumComplete              int64   `json:"num_complete"`
	NumLeechs                int64   `json:"num_leechs"`
	NumIncomplete            int64   `json:"num_incomplete"`
	Ratio                    float64 `json:"ratio"`
	Eta                      int64   `json:"eta"`
	State                    string  `json:"state"`
	SeqDl                    bool    `json:"seq_dl"`
	FLPiecePrio              bool    `json:"f_l_piece_prio"`
	Category                 string  `json:"category"`
	Tags                     string  `json:"tags"`
	SuperSeeding             bool    `json:"super_seeding"`
	ForceStart               bool    `json:"force_start"`
	SavePath                 string  `json:"save_path"`
	DownloadPath             string  `json:"download_path"`
	ContentPath              string  `json:"content_path"`
	RootPath                 string  `json:"root_path"`
	AddedOn                  int64   `json:"added_on"`
	CompletionOn             int64   `json:"completion_on"`
	Tracker                  string  `json:"tracker"`
	TrackersCount            int64   `json:"trackers_count"`
	DlLimit                  int64   `json:"dl_limit"`
	UpLimit                  int64   `json:"up_limit"`
	Downloaded               int64   `json:"downloaded"`
	Uploaded                 int64   `json:"uploaded"`
	DownloadedSession        int64   `json:"downloaded_session"`
	UploadedSession          int64   `json:"uploaded_session"`
	AmountLeft               int64   `json:"amount_left"`
	Completed                int64   `json:"completed"`
	MaxRatio                 float64 `json:"max_ratio"`
	MaxSeedingTime           int64   `json:"max_seeding_time"`
	MaxInactiveSeedingTime   int64   `json:"max_inactive_seeding_time"`
	RatioLimit               float64 `json:"ratio_limit"`
	SeedingTimeLimit         int64   `json:"seeding_time_limit"`
	InactiveSeedingTimeLimit int64   `json:"inactive_seeding_time_limit"`
	SeenComplete             int64   `json:"seen_complete"`
	LastActivity             int64   `json:"last_activity"`
	TimeActive               int64   `json:"time_active"`
	SeedingTime              int64   `json:"seeding_time"`
	AutoTMM                  bool    `json:"auto_tmm"`
	Availability             float64 `json:"availability"`
	Private                  bool    `json:"private"`
	HasMetadata              bool    `json:"has_metadata"`
	Comment                  string  `json:"comment"`
	Reannounce               int64   `json:"reannounce"`
	Popularity               float64 `json:"popularity"`
}

// TagList splits the comma separated tags of a torrent ("a, b" -> ["a", "b"]).
func (t *TorrentInfo) TagList() []string {
	return SplitTags(t.Tags)
}

// SplitTags splits a qBittorrent tag list ("a, b" or "a,b"), dropping empty entries.
func SplitTags(s string) []string {
	if strings.TrimSpace(s) == "" {
		return []string{}
	}
	parts := strings.Split(s, ",")
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		if p = strings.TrimSpace(p); p != "" {
			out = append(out, p)
		}
	}
	return out
}

// TorrentProperties is torrents/properties (generic properties of one torrent).
type TorrentProperties struct {
	SavePath               string  `json:"save_path"`
	DownloadPath           string  `json:"download_path"`
	CreationDate           int64   `json:"creation_date"`
	PieceSize              int64   `json:"piece_size"`
	Comment                string  `json:"comment"`
	TotalWasted            int64   `json:"total_wasted"`
	TotalUploaded          int64   `json:"total_uploaded"`
	TotalUploadedSession   int64   `json:"total_uploaded_session"`
	TotalDownloaded        int64   `json:"total_downloaded"`
	TotalDownloadedSession int64   `json:"total_downloaded_session"`
	UpLimit                int64   `json:"up_limit"`
	DlLimit                int64   `json:"dl_limit"`
	TimeElapsed            int64   `json:"time_elapsed"`
	SeedingTime            int64   `json:"seeding_time"`
	NbConnections          int64   `json:"nb_connections"`
	NbConnectionsLimit     int64   `json:"nb_connections_limit"`
	ShareRatio             float64 `json:"share_ratio"`
	AdditionDate           int64   `json:"addition_date"`
	CompletionDate         int64   `json:"completion_date"`
	CreatedBy              string  `json:"created_by"`
	DlSpeedAvg             int64   `json:"dl_speed_avg"`
	DlSpeed                int64   `json:"dl_speed"`
	Eta                    int64   `json:"eta"`
	LastSeen               int64   `json:"last_seen"`
	Peers                  int64   `json:"peers"`
	PeersTotal             int64   `json:"peers_total"`
	PiecesHave             int64   `json:"pieces_have"`
	PiecesNum              int64   `json:"pieces_num"`
	Reannounce             int64   `json:"reannounce"`
	Seeds                  int64   `json:"seeds"`
	SeedsTotal             int64   `json:"seeds_total"`
	TotalSize              int64   `json:"total_size"`
	UpSpeedAvg             int64   `json:"up_speed_avg"`
	UpSpeed                int64   `json:"up_speed"`
	IsPrivate              bool    `json:"is_private"`
	InfohashV1             string  `json:"infohash_v1"`
	InfohashV2             string  `json:"infohash_v2"`
	Hash                   string  `json:"hash"`
	Name                   string  `json:"name"`
	HasMetadata            bool    `json:"has_metadata"`
}

// TorrentFile is one file of torrents/files. Name is the path relative to the save path, with
// "/" separators (it includes the torrent's root folder for a multi-file torrent added with the
// original layout).
type TorrentFile struct {
	Index        int     `json:"index"`
	Name         string  `json:"name"`
	Size         int64   `json:"size"`
	Progress     float64 `json:"progress"`
	Priority     int     `json:"priority"`
	IsSeed       bool    `json:"is_seed"`
	PieceRange   []int   `json:"piece_range"`
	Availability float64 `json:"availability"`
}

// Tracker is one entry of torrents/trackers. The URL may carry a passkey: never log it and
// only return it to users holding torrents:trackers.
type Tracker struct {
	URL           string `json:"url"`
	Status        int    `json:"status"`
	Tier          int    `json:"tier"`
	NumPeers      int64  `json:"num_peers"`
	NumSeeds      int64  `json:"num_seeds"`
	NumLeeches    int64  `json:"num_leeches"`
	NumDownloaded int64  `json:"num_downloaded"`
	Msg           string `json:"msg"`
}

// Tracker statuses (torrents/trackers "status").
const (
	TrackerDisabled     = 0
	TrackerNotContacted = 1
	TrackerWorking      = 2
	TrackerUpdating     = 3
	TrackerNotWorking   = 4
)

// Category is a qBittorrent category.
type Category struct {
	Name     string `json:"name"`
	SavePath string `json:"savePath"`
}

// TransferInfo is transfer/info (global speeds and totals) and the matching part of the
// server_state of sync/maindata.
type TransferInfo struct {
	DlInfoSpeed      int64  `json:"dl_info_speed"`
	DlInfoData       int64  `json:"dl_info_data"`
	UpInfoSpeed      int64  `json:"up_info_speed"`
	UpInfoData       int64  `json:"up_info_data"`
	DlRateLimit      int64  `json:"dl_rate_limit"`
	UpRateLimit      int64  `json:"up_rate_limit"`
	DHTNodes         int64  `json:"dht_nodes"`
	ConnectionStatus string `json:"connection_status"`
}

// ServerState is the server_state object of sync/maindata (merged across increments).
type ServerState struct {
	TransferInfo
	AllTimeDl            int64  `json:"alltime_dl"`
	AllTimeUl            int64  `json:"alltime_ul"`
	FreeSpaceOnDisk      int64  `json:"free_space_on_disk"`
	GlobalRatio          string `json:"global_ratio"`
	QueuedIOJobs         int64  `json:"queued_io_jobs"`
	Queueing             bool   `json:"queueing"`
	ReadCacheHits        string `json:"read_cache_hits"`
	ReadCacheOverload    string `json:"read_cache_overload"`
	RefreshInterval      int64  `json:"refresh_interval"`
	TotalBuffersSize     int64  `json:"total_buffers_size"`
	TotalPeerConnections int64  `json:"total_peer_connections"`
	TotalQueuedSize      int64  `json:"total_queued_size"`
	TotalWastedSession   int64  `json:"total_wasted_session"`
	UseAltSpeedLimits    bool   `json:"use_alt_speed_limits"`
	WriteCacheOverload   string `json:"write_cache_overload"`
	AverageTimeQueue     int64  `json:"average_time_queue"`
	LastExternalAddrV4   string `json:"last_external_address_v4"`
	LastExternalAddrV6   string `json:"last_external_address_v6"`
}

// MainData is one answer of sync/maindata. Torrents and ServerState hold the raw partial
// objects: in an incremental answer (FullUpdate false) only the changed fields are present,
// so they are merged field by field by the caller (core.TorrentSyncWorker) and decoded with
// DecodeTorrent / DecodeServerState.
type MainData struct {
	Rid               int64                                 `json:"rid"`
	FullUpdate        bool                                  `json:"full_update"`
	Torrents          map[string]map[string]json.RawMessage `json:"torrents"`
	TorrentsRemoved   []string                              `json:"torrents_removed"`
	Categories        map[string]Category                   `json:"categories"`
	CategoriesRemoved []string                              `json:"categories_removed"`
	Tags              []string                              `json:"tags"`
	TagsRemoved       []string                              `json:"tags_removed"`
	ServerState       map[string]json.RawMessage            `json:"server_state"`
	// Trackers maps a tracker URL to the hashes of its torrents (qBittorrent 4.5+). URLs
	// carry passkeys.
	Trackers        map[string][]string `json:"trackers"`
	TrackersRemoved []string            `json:"trackers_removed"`
}

// DecodeTorrent decodes a (merged) raw torrent object of sync/maindata.
func DecodeTorrent(hash string, fields map[string]json.RawMessage) (TorrentInfo, error) {
	var t TorrentInfo
	raw, err := json.Marshal(fields)
	if err != nil {
		return t, err
	}
	if err := json.Unmarshal(raw, &t); err != nil {
		return t, err
	}
	t.Hash = hash
	return t, nil
}

// DecodeServerState decodes a (merged) raw server_state object of sync/maindata.
func DecodeServerState(fields map[string]json.RawMessage) (ServerState, error) {
	var s ServerState
	raw, err := json.Marshal(fields)
	if err != nil {
		return s, err
	}
	err = json.Unmarshal(raw, &s)
	return s, err
}

// TorrentFilter are the optional filters of torrents/info.
type TorrentFilter struct {
	// Filter: all, downloading, seeding, completed, stopped, active, inactive, running,
	// stalled, stalled_uploading, stalled_downloading, errored ("" = all)
	Filter   string
	Category *string // nil = any; "" = without category
	Tag      *string // nil = any; "" = without tag
	Hashes   []string
	Sort     string
	Reverse  bool
	Limit    int
	Offset   int
}

// AddTorrentFile is one .torrent to upload with torrents/add.
type AddTorrentFile struct {
	Filename string
	Data     []byte
}

// AddRequest is torrents/add. GoonHub always adds with an explicit SavePath and AutoTMM false
// (manual mode, never automatic torrent management).
type AddRequest struct {
	Files []AddTorrentFile
	URLs  []string // magnet links (or http URLs, not used by GoonHub)

	SavePath     string
	DownloadPath string
	// UseDownloadPath nil = qBittorrent default
	UseDownloadPath *bool
	Category        string
	Tags            []string
	SkipChecking    bool
	// Stopped adds the torrent stopped (sent as both "stopped" and "paused" so older versions
	// understand it)
	Stopped bool
	// StopCondition: "", "None", "MetadataReceived", "FilesChecked"
	StopCondition string
	// ContentLayout: "", "Original", "Subfolder", "NoSubfolder"
	ContentLayout      string
	Rename             string
	UpLimit            int64 // bytes/s, 0 = unset
	DlLimit            int64
	RatioLimit         *float64
	SeedingTimeLimit   *int64 // minutes
	SequentialDownload bool
	FirstLastPiecePrio bool
	AddToTopOfQueue    bool
}

// LogEntry is one entry of log/main.
type LogEntry struct {
	ID        int64  `json:"id"`
	Message   string `json:"message"`
	Timestamp int64  `json:"timestamp"`
	Type      int    `json:"type"` // 1 normal, 2 info, 4 warning, 8 critical
}

// RSSRule is an RSS auto-downloading rule (rss/rules, rss/setRule). Unknown fields are kept in
// Extra so that a rule read then written back loses nothing.
type RSSRule struct {
	Enabled                   bool           `json:"enabled"`
	MustContain               string         `json:"mustContain"`
	MustNotContain            string         `json:"mustNotContain"`
	UseRegex                  bool           `json:"useRegex"`
	EpisodeFilter             string         `json:"episodeFilter"`
	SmartFilter               bool           `json:"smartFilter"`
	PreviouslyMatchedEpisodes []string       `json:"previouslyMatchedEpisodes"`
	AffectedFeeds             []string       `json:"affectedFeeds"`
	IgnoreDays                int            `json:"ignoreDays"`
	LastMatch                 string         `json:"lastMatch"`
	AddPaused                 *bool          `json:"addPaused"`
	AssignedCategory          string         `json:"assignedCategory"`
	SavePath                  string         `json:"savePath"`
	TorrentParams             map[string]any `json:"torrentParams,omitempty"`
	Extra                     map[string]any `json:"-"`
}
