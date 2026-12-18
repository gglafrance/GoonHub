package core

import (
	"sync"
	"time"
)

// TorrentFileGuard tells the library scan which files must be skipped because they belong to
// a torrent whose download is not complete: a partial file must never become a scene
// (docs/TORRENTS.md, "Scanner guard"). Implemented by TorrentIntegration; a no-op when the
// integration is disabled.
type TorrentFileGuard interface {
	IsIncomplete(localPath string) bool
}

// torrentGuardRebuildEvery bounds how often the index is rebuilt while the snapshot changes.
const torrentGuardRebuildEvery = 3 * time.Second

// torrentGuardIndex is the index of the incomplete torrent files by GoonHub path, rebuilt
// lazily from the snapshot.
type torrentGuardIndex struct {
	mu        sync.Mutex
	snap      *TorrentSnapshot
	builtAt   time.Time
	files     map[string]struct{}
	prefixes  []string // content roots of incomplete torrents whose files are not known yet
	mapperRef *TorrentPathMapper
}

func (g *torrentGuardIndex) reset() {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.snap, g.files, g.prefixes, g.mapperRef = nil, nil, nil, nil
}

func (g *torrentGuardIndex) isIncomplete(snap *TorrentSnapshot, mapper *TorrentPathMapper, localPath string) bool {
	if snap == nil || len(snap.Torrents) == 0 {
		return false
	}
	g.mu.Lock()
	if g.files == nil || g.mapperRef != mapper || (g.snap != snap && time.Since(g.builtAt) >= torrentGuardRebuildEvery) {
		g.build(snap, mapper)
	}
	files, prefixes := g.files, g.prefixes
	g.mu.Unlock()

	p := cleanSlashPath(localPath)
	if _, ok := files[p]; ok {
		return true
	}
	for _, prefix := range prefixes {
		if pathHasPrefix(p, prefix) {
			return true
		}
	}
	return false
}

// build indexes every file whose progress is below 1 (wanted or not: libtorrent writes the
// boundary pieces of unwanted files too, leaving partial files on disk), under the save path
// and, for incomplete torrents, the separate download path. Must hold g.mu.
func (g *torrentGuardIndex) build(snap *TorrentSnapshot, mapper *TorrentPathMapper) {
	files := map[string]struct{}{}
	var prefixes []string
	for _, t := range snap.Torrents {
		roots := []string{t.Info.SavePath}
		if t.Info.DownloadPath != "" && t.Info.Progress < 1 {
			roots = append(roots, t.Info.DownloadPath)
		}
		if t.Files == nil {
			if t.Info.Progress >= 1 && t.Info.Size >= t.Info.TotalSize {
				continue
			}
			// files unknown yet (the backfill reads them while qBittorrent is responsive):
			// the whole content of the incomplete torrent, or of a complete one with
			// unwanted files (they can be partial)
			for _, root := range roots {
				content := t.Info.ContentPath
				if root != t.Info.SavePath || content == "" {
					content = joinUnder(cleanSlashPath(root), t.Info.Name)
				}
				if local, _, ok := mapper.ToLocal(content); ok {
					prefixes = append(prefixes, local)
				}
			}
			continue
		}
		for _, f := range t.Files {
			if f.Progress >= 1 {
				continue
			}
			for _, root := range roots {
				if local, _, ok := mapper.LocalFilePath(root, f.Name); ok {
					files[local] = struct{}{}
				}
			}
		}
	}
	g.files, g.prefixes, g.snap, g.mapperRef, g.builtAt = files, prefixes, snap, mapper, time.Now()
}
