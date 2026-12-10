package core

import (
	"time"

	"goonhub/internal/infrastructure/qbittorrent"
)

// LiveTorrent is the live state of one torrent in qBittorrent, as last synced. Values are
// immutable once published in a snapshot: never modify one you received (copy it).
type LiveTorrent struct {
	// Info is the torrent as qBittorrent reports it (merged sync/maindata fields)
	Info qbittorrent.TorrentInfo
	// DBID is the torrents.id row (0 until persisted, normally set at once)
	DBID uint
	// LocalSavePath is the GoonHub path of the save path ("" when no mapping applies) and
	// StoragePathID the storage path it maps to
	LocalSavePath string
	StoragePathID *uint
	// Files of the torrent (nil until fetched: fetched once, then again when the torrent's
	// progress, size or state changes)
	Files []qbittorrent.TorrentFile
	// FilesSyncedAt is when Files was fetched (zero when seeded from the database)
	FilesSyncedAt time.Time
	// FilesLive: Files were read from qBittorrent by this process; false when they were
	// seeded from the stored rows after a GoonHub restart (structure archived, state as last
	// written), until the torrent changes and its files are read again
	FilesLive bool
}

// ID is the qBittorrent id (hash) of the torrent.
func (t *LiveTorrent) ID() string { return t.Info.Hash }

// Complete reports whether every wanted byte is downloaded.
func (t *LiveTorrent) Complete() bool { return t.Info.Progress >= 1 }

// Stopped reports whether the torrent is stopped (paused).
func (t *LiveTorrent) Stopped() bool { return IsStoppedState(t.Info.State) }

// IsStoppedState reports whether a qBittorrent state is a stopped (paused) state.
func IsStoppedState(state string) bool {
	switch state {
	case qbittorrent.StatePausedDL, qbittorrent.StatePausedUP, qbittorrent.StateStoppedDL, qbittorrent.StateStoppedUP:
		return true
	}
	return false
}

// IsErrorState reports whether a state is an error (error, missing files).
func IsErrorState(state string) bool {
	return state == qbittorrent.StateError || state == qbittorrent.StateMissingFiles
}

// TorrentSnapshot is the whole qBittorrent state after one sync. Immutable: the worker
// builds a new one at every poll (unchanged torrents share their *LiveTorrent).
type TorrentSnapshot struct {
	// Torrents by qBittorrent id
	Torrents map[string]*LiveTorrent
	// Categories by name, Tags sorted
	Categories map[string]qbittorrent.Category
	Tags       []string
	// Server is the merged server_state (global speeds, free space, alt speed mode...)
	Server qbittorrent.ServerState
	// TrackerTorrents maps a tracker URL to the hashes of its torrents (URLs carry passkeys:
	// never send them to users without torrents:trackers)
	TrackerTorrents map[string][]string
	// SyncedAt is when this snapshot was taken; Rid the sync/maindata response id
	SyncedAt time.Time
	Rid      int64
}

// Torrent returns a torrent by qBittorrent id.
func (s *TorrentSnapshot) Torrent(id string) (*LiveTorrent, bool) {
	if s == nil {
		return nil, false
	}
	t, ok := s.Torrents[id]
	return t, ok
}

// ByDBID returns a torrent by its torrents.id.
func (s *TorrentSnapshot) ByDBID(id uint) (*LiveTorrent, bool) {
	if s == nil || id == 0 {
		return nil, false
	}
	for _, t := range s.Torrents {
		if t.DBID == id {
			return t, true
		}
	}
	return nil, false
}

// emptySnapshot is the snapshot before the first sync.
func emptySnapshot() *TorrentSnapshot {
	return &TorrentSnapshot{
		Torrents:        map[string]*LiveTorrent{},
		Categories:      map[string]qbittorrent.Category{},
		Tags:            []string{},
		TrackerTorrents: map[string][]string{},
	}
}
