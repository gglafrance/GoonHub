package core

import (
	"context"
	"errors"
	"fmt"
	"hash/maphash"
	"io/fs"
	"iter"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"goonhub/internal/data"
	"goonhub/internal/infrastructure/qbittorrent"
)

// Kinds of health problems (docs/TORRENTS.md, "Health").
const (
	TorrentHealthErrored     = "errored"
	TorrentHealthMissing     = "missing_files"
	TorrentHealthNotImported = "not_imported"
	TorrentHealthStalled     = "stalled"
	TorrentHealthUnmapped    = "unmapped"
	TorrentHealthAutoTMM     = "auto_tmm"
	TorrentHealthOrphans     = "orphans"
)

// TorrentHealthKinds lists the kinds in display order.
var TorrentHealthKinds = []string{
	TorrentHealthErrored, TorrentHealthMissing, TorrentHealthNotImported, TorrentHealthStalled,
	TorrentHealthUnmapped, TorrentHealthAutoTMM, TorrentHealthOrphans,
}

// torrentHealthItem is one problem found by a detector (unredacted; the service redacts
// sizes and paths for the reader).
type torrentHealthItem struct {
	Key       string
	Kind      string
	DBID      uint
	Hash      string
	Name      string
	State     string
	FileIndex int // -1 for a torrent-level item
	File      string
	Size      int64
	LocalPath string
	Detail    string
	Since     *time.Time
}

func torrentItemKey(dbid uint) string { return strconv.FormatUint(uint64(dbid), 10) }

func torrentFileKey(dbid uint, index int) string {
	return strconv.FormatUint(uint64(dbid), 10) + ":" + strconv.Itoa(index)
}

func torrentLevelItem(kind string, t *LiveTorrent, detail string) torrentHealthItem {
	return torrentHealthItem{Key: torrentItemKey(t.DBID), Kind: kind, DBID: t.DBID, Hash: t.ID(), Name: t.Info.Name,
		State: t.Info.State, FileIndex: -1, Detail: detail}
}

// sortedTorrents returns the torrents of a snapshot by name (stable lists).
func sortedTorrents(snap *TorrentSnapshot) []*LiveTorrent {
	out := make([]*LiveTorrent, 0, len(snap.Torrents))
	for _, t := range snap.Torrents {
		if t.DBID != 0 {
			out = append(out, t)
		}
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Info.Name != out[j].Info.Name {
			return out[i].Info.Name < out[j].Info.Name
		}
		return out[i].ID() < out[j].ID()
	})
	return out
}

// torrentProgressMark is the last progress seen of a torrent (stall detection).
type torrentProgressMark struct {
	completed int64
	progress  float64
	since     time.Time
}

// torrentStallTracker remembers when each torrent last made progress.
type torrentStallTracker struct {
	mu    sync.Mutex
	marks map[string]torrentProgressMark
}

func newTorrentStallTracker() *torrentStallTracker {
	return &torrentStallTracker{marks: map[string]torrentProgressMark{}}
}

// observe records the progress of every torrent (a torrent first seen counts as moving).
func (st *torrentStallTracker) observe(snap *TorrentSnapshot, now time.Time) {
	st.mu.Lock()
	defer st.mu.Unlock()
	seen := make(map[string]bool, len(snap.Torrents))
	for hash, t := range snap.Torrents {
		seen[hash] = true
		m, ok := st.marks[hash]
		if !ok || m.completed != t.Info.Completed || m.progress != t.Info.Progress {
			st.marks[hash] = torrentProgressMark{completed: t.Info.Completed, progress: t.Info.Progress, since: now}
		}
	}
	for hash := range st.marks {
		if !seen[hash] {
			delete(st.marks, hash)
		}
	}
}

// stalledSince returns when a torrent last made progress.
func (st *torrentStallTracker) stalledSince(hash string) (time.Time, bool) {
	st.mu.Lock()
	defer st.mu.Unlock()
	m, ok := st.marks[hash]
	return m.since, ok
}

// isStallCandidate: the torrent should be downloading (not stopped, queued, checking,
// complete or errored).
func isStallCandidate(t *LiveTorrent) bool {
	if t.Complete() {
		return false
	}
	switch t.Info.State {
	case qbittorrent.StateDownloading, qbittorrent.StateStalledDL, qbittorrent.StateForcedDL,
		qbittorrent.StateMetaDL, qbittorrent.StateForcedMetaDL:
		return true
	}
	return false
}

// detectTorrentStates finds the torrent-level problems: errored and missing files states,
// downloads without progress for stallAfter, torrents whose save path no mapping covers,
// and torrents in automatic management mode (informational: GoonHub never changes them).
func detectTorrentStates(snap *TorrentSnapshot, stall *torrentStallTracker, stallAfter time.Duration, now time.Time) map[string][]torrentHealthItem {
	out := map[string][]torrentHealthItem{}
	for _, t := range sortedTorrents(snap) {
		if IsErrorState(t.Info.State) {
			detail := "qBittorrent reports an error"
			if t.Info.State == qbittorrent.StateMissingFiles {
				detail = "qBittorrent cannot find the files"
			}
			out[TorrentHealthErrored] = append(out[TorrentHealthErrored], torrentLevelItem(TorrentHealthErrored, t, detail))
		}
		if isStallCandidate(t) && stall != nil {
			if since, ok := stall.stalledSince(t.ID()); ok && now.Sub(since) >= stallAfter {
				it := torrentLevelItem(TorrentHealthStalled, t, "no progress for "+now.Sub(since).Round(time.Minute).String())
				s := since
				it.Since = &s
				out[TorrentHealthStalled] = append(out[TorrentHealthStalled], it)
			}
		}
		if t.StoragePathID == nil {
			it := torrentLevelItem(TorrentHealthUnmapped, t, "its save path is not under a mapped qBittorrent path")
			it.LocalPath = t.Info.SavePath // qBittorrent side, redacted like the local paths
			out[TorrentHealthUnmapped] = append(out[TorrentHealthUnmapped], it)
		}
		if t.Info.AutoTMM {
			out[TorrentHealthAutoTMM] = append(out[TorrentHealthAutoTMM],
				torrentLevelItem(TorrentHealthAutoTMM, t, "automatic management: qBittorrent may move its files when its category changes"))
		}
	}
	return out
}

// healthFile is one file of a torrent as the file detectors see it.
type healthFile struct {
	torrent   *LiveTorrent
	index     int
	name      string
	size      int64
	priority  int
	progress  float64
	linked    bool // to a scene
	localPath string
}

// torrentHealthFiles gives the files of the torrents in qBittorrent: the live list when the
// sync fetched it, else the stored rows; the scene links always from the stored rows. The
// files are walked, never gathered: there can be hundreds of thousands of them.
type torrentHealthFiles struct {
	torrents []*LiveTorrent
	mapper   *TorrentPathMapper
	linked   map[torrentFileRef]struct{}
	// stored holds the rows of the torrents whose file list was not fetched
	stored map[uint][]data.TorrentHealthFile
}

type torrentFileRef struct {
	dbid  uint
	index int
}

func loadHealthFiles(repo data.TorrentOpsRepository, snap *TorrentSnapshot, mapper *TorrentPathMapper) (*torrentHealthFiles, error) {
	h := &torrentHealthFiles{torrents: sortedTorrents(snap), mapper: mapper, stored: map[uint][]data.TorrentHealthFile{}}
	var notFetched []uint
	for _, t := range h.torrents {
		if t.Files == nil {
			notFetched = append(notFetched, t.DBID)
		}
	}
	rows, err := repo.ListHealthFiles(notFetched)
	if err != nil {
		return nil, err
	}
	for _, f := range rows {
		h.stored[f.TorrentDBID] = append(h.stored[f.TorrentDBID], f)
	}
	links, err := repo.ListHealthLinks()
	if err != nil {
		return nil, err
	}
	h.linked = make(map[torrentFileRef]struct{}, len(links))
	for _, l := range links {
		h.linked[torrentFileRef{l.TorrentDBID, l.FileIndex}] = struct{}{}
	}
	return h, nil
}

// all walks every file, by torrent name then in the order of the torrent.
func (h *torrentHealthFiles) all(yield func(healthFile) bool) {
	for _, t := range h.torrents {
		emit := func(hf healthFile) bool {
			if local, _, ok := h.mapper.LocalFilePath(t.Info.SavePath, hf.name); ok {
				hf.localPath = local
			}
			_, hf.linked = h.linked[torrentFileRef{t.DBID, hf.index}]
			return yield(hf)
		}
		if t.Files != nil {
			for _, f := range t.Files {
				if !emit(healthFile{torrent: t, index: f.Index, name: f.Name, size: f.Size, priority: f.Priority, progress: f.Progress}) {
					return
				}
			}
			continue
		}
		for _, r := range h.stored[t.DBID] {
			if !emit(healthFile{torrent: t, index: r.FileIndex, name: r.Path, size: r.Size, priority: r.Priority, progress: r.Progress}) {
				return
			}
		}
	}
}

// pathSet is a set of paths kept as 128-bit hashes (a tenth of the memory of the paths).
type pathSet struct {
	a, b maphash.Seed
	set  map[[2]uint64]struct{}
}

func newPathSet() *pathSet {
	return &pathSet{a: maphash.MakeSeed(), b: maphash.MakeSeed(), set: map[[2]uint64]struct{}{}}
}

func (p *pathSet) key(path string) [2]uint64 {
	return [2]uint64{maphash.String(p.a, path), maphash.String(p.b, path)}
}

func (p *pathSet) add(path string) { p.set[p.key(path)] = struct{}{} }

func (p *pathSet) has(path string) bool {
	_, ok := p.set[p.key(path)]
	return ok
}

// dirLister lists the names of a directory (os.ReadDir: one readdir, no stat per entry,
// gentle on NFS); a missing directory gives an empty set.
type dirLister func(dir string) (map[string]bool, error)

func osDirLister(dir string) (map[string]bool, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return map[string]bool{}, nil
		}
		return nil, err
	}
	out := make(map[string]bool, len(entries))
	for _, e := range entries {
		out[e.Name()] = true
	}
	return out, nil
}

// listDirs lists directories with bounded concurrency.
func listDirs(ctx context.Context, dirs []string, list dirLister, concurrency int) (map[string]map[string]bool, map[string]error) {
	if concurrency < 1 {
		concurrency = 1
	}
	out := make(map[string]map[string]bool, len(dirs))
	errs := map[string]error{}
	var mu sync.Mutex
	work := make(chan string)
	var wg sync.WaitGroup
	for i := 0; i < min(concurrency, max(len(dirs), 1)); i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for dir := range work {
				names, err := list(dir)
				mu.Lock()
				if err != nil {
					errs[dir] = err
				} else {
					out[dir] = names
				}
				mu.Unlock()
			}
		}()
	}
feed:
	for _, d := range dirs {
		select {
		case <-ctx.Done():
			break feed
		case work <- d:
		}
	}
	close(work)
	wg.Wait()
	return out, errs
}

// detectFiles checks the selected, complete files of the torrents on disk (one directory
// listing per directory, bounded concurrency): those missing are "missing files"; those
// present, videos, without a scene link are the candidates of "not imported" (the caller
// removes those whose path is a scene).
func detectFiles(ctx context.Context, files iter.Seq[healthFile], list dirLister, concurrency int) (missing, candidates []torrentHealthItem, err error) {
	dirSet := map[string]bool{}
	for f := range files {
		if f.priority > 0 && f.progress >= 1 && f.localPath != "" {
			dirSet[path.Dir(f.localPath)] = true
		}
	}
	dirs := make([]string, 0, len(dirSet))
	for d := range dirSet {
		dirs = append(dirs, d)
	}
	sort.Strings(dirs)
	listing, errs := listDirs(ctx, dirs, list, concurrency)
	if ctx.Err() != nil {
		return nil, nil, ctx.Err()
	}
	for f := range files {
		if f.priority <= 0 || f.progress < 1 || f.localPath == "" {
			continue
		}
		dir := path.Dir(f.localPath)
		if _, failed := errs[dir]; failed {
			continue // unreadable directory: unknown, not reported as missing
		}
		it := torrentHealthItem{Key: torrentFileKey(f.torrent.DBID, f.index), DBID: f.torrent.DBID, Hash: f.torrent.ID(),
			Name: f.torrent.Info.Name, State: f.torrent.Info.State, FileIndex: f.index, File: f.name, Size: f.size, LocalPath: f.localPath}
		if !listing[dir][path.Base(f.localPath)] {
			it.Kind, it.Detail = TorrentHealthMissing, "complete in qBittorrent but missing on disk"
			missing = append(missing, it)
			continue
		}
		if !f.linked && isVideoExtension(strings.ToLower(path.Ext(f.localPath))) {
			it.Kind, it.Detail = TorrentHealthNotImported, "on disk, not in the library"
			candidates = append(candidates, it)
		}
	}
	if len(errs) > 0 {
		err = fmt.Errorf("%d directories could not be listed", len(errs))
	}
	return missing, candidates, err
}

// orphanFile is a file under a mapped save root that belongs to no torrent.
type orphanFile struct {
	Path    string
	Size    int64
	ModTime time.Time
}

// orphanScan is the result of a scan of the save roots.
type orphanScan struct {
	Files     []orphanFile
	Scanned   int
	Truncated bool
	At        time.Time
	Duration  time.Duration
}

// qbPartSuffix is the extension qBittorrent gives incomplete files (optional setting).
const qbPartSuffix = ".!qB"

// scanOrphans walks the roots (directory listings; a stat only for the orphans found) and
// lists the files no torrent knows (known paths, or under a skipped content path: torrents
// whose file list is not known yet), stopping after maxEntries entries. Read-only.
func scanOrphans(ctx context.Context, roots []string, known *pathSet, skip []string, maxEntries int) orphanScan {
	start := time.Now()
	res := orphanScan{At: start}
	errStop := errors.New("stop")
	for _, root := range roots {
		err := filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
			if ctx.Err() != nil {
				return errStop
			}
			if err != nil {
				return nil // unreadable entry: skipped (a missing root too)
			}
			res.Scanned++
			if res.Scanned > maxEntries {
				res.Truncated = true
				return errStop
			}
			if d.IsDir() || !d.Type().IsRegular() {
				return nil
			}
			slash := filepath.ToSlash(p)
			if known.has(slash) || known.has(strings.TrimSuffix(slash, qbPartSuffix)) {
				return nil
			}
			for _, prefix := range skip {
				if pathHasPrefix(slash, prefix) {
					return nil
				}
			}
			of := orphanFile{Path: slash}
			if info, err := d.Info(); err == nil {
				of.Size, of.ModTime = info.Size(), info.ModTime()
			}
			res.Files = append(res.Files, of)
			return nil
		})
		if errors.Is(err, errStop) {
			break
		}
	}
	sort.Slice(res.Files, func(i, j int) bool { return res.Files[i].Path < res.Files[j].Path })
	res.Duration = time.Since(start)
	return res
}

// contentWithoutFiles returns the local content paths of the torrents whose file list is not
// known (neither fetched by the sync nor stored): their files are not orphans.
func contentWithoutFiles(snap *TorrentSnapshot, stored map[uint][]data.TorrentHealthFile, mapper *TorrentPathMapper) []string {
	var out []string
	for _, t := range snap.Torrents {
		if t.Files != nil || (t.DBID != 0 && len(stored[t.DBID]) > 0) {
			continue
		}
		content := t.Info.ContentPath
		if content == "" && t.Info.Name != "" {
			content = joinUnder(cleanSlashPath(t.Info.SavePath), t.Info.Name)
		}
		if local, _, ok := mapper.ToLocal(content); ok {
			out = append(out, local)
		}
	}
	sort.Strings(out)
	return out
}

// orphanRoots returns the local roots of the path mappings (nested roots dropped).
func orphanRoots(mappings []data.QBittorrentPathMapping, mapper *TorrentPathMapper) []string {
	var roots []string
	for _, m := range mappings {
		if local, _, ok := mapper.ToLocal(m.QbitPath); ok {
			roots = append(roots, local)
		}
	}
	sort.Strings(roots)
	var out []string
	for _, r := range roots {
		nested := false
		for _, o := range out {
			if pathHasPrefix(r, o) {
				nested = true
				break
			}
		}
		if !nested {
			out = append(out, r)
		}
	}
	return out
}
