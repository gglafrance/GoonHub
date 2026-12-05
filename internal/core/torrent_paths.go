package core

import (
	"path"
	"sort"
	"strings"

	"goonhub/internal/data"
)

// TorrentPathMapper translates qBittorrent paths (container side, e.g. /downloads2/x) to
// GoonHub paths (/media/stash/data2/x) and back, from the integration path mappings and the
// storage paths. The longest matching prefix wins, on path component boundaries. Immutable:
// a new mapper is built when the settings or the storage paths change.
type TorrentPathMapper struct {
	entries []torrentPathEntry
}

type torrentPathEntry struct {
	qbit          string // cleaned, no trailing slash ("/" kept)
	local         string // storage path root, cleaned
	storagePathID uint
}

// NewTorrentPathMapper builds a mapper. Mappings whose storage path is unknown are ignored.
func NewTorrentPathMapper(mappings []data.QBittorrentPathMapping, storagePaths []data.StoragePath) *TorrentPathMapper {
	byID := make(map[uint]string, len(storagePaths))
	for _, sp := range storagePaths {
		byID[sp.ID] = cleanSlashPath(sp.Path)
	}
	m := &TorrentPathMapper{}
	for _, mp := range mappings {
		local, ok := byID[mp.StoragePathID]
		if !ok || mp.QbitPath == "" {
			continue
		}
		m.entries = append(m.entries, torrentPathEntry{qbit: cleanSlashPath(mp.QbitPath), local: local, storagePathID: mp.StoragePathID})
	}
	return m
}

// cleanSlashPath cleans a "/" path and removes a trailing slash (except for the root).
// Windows-style separators of qBittorrent on Windows are turned into "/".
func cleanSlashPath(p string) string {
	p = strings.ReplaceAll(p, "\\", "/")
	if p == "" {
		return ""
	}
	return path.Clean(p)
}

// pathHasPrefix reports whether p is root or under root (component boundary).
func pathHasPrefix(p, root string) bool {
	if root == "/" {
		return strings.HasPrefix(p, "/")
	}
	return p == root || strings.HasPrefix(p, root+"/")
}

func joinUnder(root, rest string) string {
	if rest == "" {
		return root
	}
	if root == "/" {
		return "/" + strings.TrimPrefix(rest, "/")
	}
	return root + "/" + strings.TrimPrefix(rest, "/")
}

// ToLocal maps a qBittorrent path to the GoonHub path and its storage path.
func (m *TorrentPathMapper) ToLocal(qbitPath string) (string, uint, bool) {
	if m == nil || qbitPath == "" {
		return "", 0, false
	}
	p := cleanSlashPath(qbitPath)
	best := -1
	for i, e := range m.entries {
		if pathHasPrefix(p, e.qbit) && (best < 0 || len(e.qbit) > len(m.entries[best].qbit)) {
			best = i
		}
	}
	if best < 0 {
		return "", 0, false
	}
	e := m.entries[best]
	rest := strings.TrimPrefix(strings.TrimPrefix(p, e.qbit), "/")
	if e.qbit == "/" {
		rest = strings.TrimPrefix(p, "/")
	}
	return joinUnder(e.local, rest), e.storagePathID, true
}

// ToQbit maps a GoonHub path to the qBittorrent path (longest storage path prefix; when
// several mappings point to the same storage path, the longest qBittorrent path wins).
func (m *TorrentPathMapper) ToQbit(localPath string) (string, bool) {
	if m == nil || localPath == "" {
		return "", false
	}
	p := cleanSlashPath(localPath)
	best := -1
	for i, e := range m.entries {
		if !pathHasPrefix(p, e.local) {
			continue
		}
		if best < 0 || len(e.local) > len(m.entries[best].local) ||
			(len(e.local) == len(m.entries[best].local) && len(e.qbit) > len(m.entries[best].qbit)) {
			best = i
		}
	}
	if best < 0 {
		return "", false
	}
	e := m.entries[best]
	rest := strings.TrimPrefix(strings.TrimPrefix(p, e.local), "/")
	if e.local == "/" {
		rest = strings.TrimPrefix(p, "/")
	}
	return joinUnder(e.qbit, rest), true
}

// QbitRoot returns the qBittorrent save path to use for new torrents stored under a storage
// path (the shortest qBittorrent path mapped to it, for a stable choice).
func (m *TorrentPathMapper) QbitRoot(storagePathID uint) (string, bool) {
	if m == nil {
		return "", false
	}
	var roots []string
	for _, e := range m.entries {
		if e.storagePathID == storagePathID {
			roots = append(roots, e.qbit)
		}
	}
	if len(roots) == 0 {
		return "", false
	}
	sort.Slice(roots, func(i, j int) bool {
		if len(roots[i]) != len(roots[j]) {
			return len(roots[i]) < len(roots[j])
		}
		return roots[i] < roots[j]
	})
	return roots[0], true
}

// StoragePathIDs returns the mapped storage paths (each once, in mapping order).
func (m *TorrentPathMapper) StoragePathIDs() []uint {
	if m == nil {
		return nil
	}
	seen := map[uint]bool{}
	var out []uint
	for _, e := range m.entries {
		if !seen[e.storagePathID] {
			seen[e.storagePathID] = true
			out = append(out, e.storagePathID)
		}
	}
	return out
}

// LocalFilePath returns the GoonHub path of a torrent file: save path + file name (the name
// qBittorrent reports, relative, "/" separated).
func (m *TorrentPathMapper) LocalFilePath(savePath, fileName string) (string, uint, bool) {
	if savePath == "" || fileName == "" {
		return "", 0, false
	}
	return m.ToLocal(joinUnder(cleanSlashPath(savePath), strings.ReplaceAll(fileName, "\\", "/")))
}
