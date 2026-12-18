package core

// Test helpers of the link feature: an in-memory data.TorrentLinkRepository on top of the
// foundation's memTorrentRepo (file rows), with library files (scenes and copies) and the
// deselection queue.

import (
	"context"
	"sort"
	"strconv"
	"sync"
	"time"

	"goonhub/internal/data"

	"github.com/lib/pq"
)

type memLink struct {
	sceneID   uint
	method    string
	level     *string
	path      string
	linkedAt  time.Time
	checkedAt *time.Time
}

type memLinkRepo struct {
	mu       sync.Mutex
	torrents *memTorrentRepo
	settings data.TorrentLinkSettings
	library  []data.LibraryFile
	links    map[uint]memLink // by global file id
	checked  map[uint]time.Time
	queue    map[string]*data.TorrentDeselectEntry
	nextQ    uint
}

func newMemLinkRepo(torrents *memTorrentRepo) *memLinkRepo {
	return &memLinkRepo{torrents: torrents, links: map[uint]memLink{}, checked: map[uint]time.Time{}, queue: map[string]*data.TorrentDeselectEntry{},
		settings: data.TorrentLinkSettings{ID: 1, AutoLink: true, AutoImport: true, ImportExtensions: pq.StringArray(data.DefaultTorrentImportExtensions),
			DeletionSync: data.TorrentDeletionSyncDeselect, Inheritance: data.TorrentInheritanceRules{TorrentName: data.TorrentNameTitle, CommentAsSourceURL: true}}}
}

// globalFileID makes the per-torrent ids of memTorrentRepo unique.
func globalFileID(torrentDBID uint, index int) uint { return torrentDBID*100000 + uint(index) + 1 }

func splitFileID(id uint) (uint, int) { return (id - 1) / 100000, int((id - 1) % 100000) }

func (r *memLinkRepo) addLibrary(files ...data.LibraryFile) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.library = append(r.library, files...)
}

func (r *memLinkRepo) GetSettings() (*data.TorrentLinkSettings, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	s := r.settings
	return &s, nil
}

func (r *memLinkRepo) SaveSettings(s *data.TorrentLinkSettings) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.settings = *s
	return nil
}

func (r *memLinkRepo) ListLinkFiles(torrentDBID uint) ([]data.TorrentLinkFile, error) {
	files, err := r.torrents.ListFiles(torrentDBID)
	if err != nil {
		return nil, err
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	out := make([]data.TorrentLinkFile, 0, len(files))
	for _, f := range files {
		id := globalFileID(torrentDBID, f.FileIndex)
		lf := data.TorrentLinkFile{ID: id, TorrentID: torrentDBID, FileIndex: f.FileIndex, Path: f.Path, Size: f.Size, Offset: f.Offset,
			FirstPiece: f.FirstPiece, LastPiece: f.LastPiece, PiecesRoot: f.PiecesRoot, Priority: f.Priority, Progress: f.Progress}
		if l, ok := r.links[id]; ok {
			sid, m, p, at := l.sceneID, l.method, l.path, l.linkedAt
			lf.SceneID, lf.LinkMethod, lf.LinkLevel, lf.LinkedPath, lf.LinkedAt = &sid, &m, l.level, &p, &at
			for _, lib := range r.library {
				if lib.SceneID == sid && !lib.IsCopy {
					title := lib.Title
					lf.SceneTitle = &title
					lf.IsCopy = lib.Path != p
				}
			}
		}
		if at, ok := r.checked[id]; ok {
			lf.LinkCheckedAt = &at
		}
		out = append(out, lf)
	}
	return out, nil
}

func (r *memLinkRepo) FindLibraryByPaths(paths []string) (map[string]data.LibraryFile, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	want := map[string]bool{}
	for _, p := range paths {
		want[p] = true
	}
	out := map[string]data.LibraryFile{}
	for _, l := range r.library {
		if want[l.Path] {
			out[l.Path] = l
		}
	}
	return out, nil
}

func (r *memLinkRepo) FindLibraryBySizes(sizes []int64) ([]data.LibraryFile, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	want := map[int64]bool{}
	for _, s := range sizes {
		want[s] = true
	}
	var out []data.LibraryFile
	for _, l := range r.library {
		if want[l.Size] && !l.Trashed {
			out = append(out, l)
		}
	}
	return out, nil
}

func (r *memLinkRepo) FindLibraryByOshash(hash string, size int64) ([]data.LibraryFile, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	var out []data.LibraryFile
	for _, l := range r.library {
		if l.Oshash == hash && l.Size == size && !l.Trashed {
			out = append(out, l)
		}
	}
	return out, nil
}

func (r *memLinkRepo) SceneTitles(ids []uint) (map[uint]string, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	out := map[uint]string{}
	for _, id := range ids {
		for _, l := range r.library {
			if l.SceneID == id {
				out[id] = l.Title
			}
		}
	}
	return out, nil
}

func (r *memLinkRepo) SceneExists(id uint) (bool, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, l := range r.library {
		if l.SceneID == id {
			return true, nil
		}
	}
	return false, nil
}

func (r *memLinkRepo) SetLinks(links []data.TorrentFileLink) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, l := range links {
		r.links[l.FileID] = memLink{sceneID: l.SceneID, method: l.Method, level: l.Level, path: l.LinkedPath, linkedAt: time.Now()}
		delete(r.checked, l.FileID)
	}
	return nil
}

func (r *memLinkRepo) SetLinkLevel(fileID uint, method string, level *string) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if l, ok := r.links[fileID]; ok {
		l.method, l.level = method, level
		r.links[fileID] = l
	}
	return nil
}

func (r *memLinkRepo) ClearLinks(torrentDBID uint, indexes []int) (int64, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	var n int64
	for _, idx := range indexes {
		id := globalFileID(torrentDBID, idx)
		if _, ok := r.links[id]; ok {
			delete(r.links, id)
			n++
		}
	}
	return n, nil
}

func (r *memLinkRepo) MarkChecked(fileIDs []uint, at time.Time) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, id := range fileIDs {
		r.checked[id] = at
	}
	return nil
}

func (r *memLinkRepo) refs(match func(id uint, l memLink) bool) []data.TorrentFileRefRow {
	r.mu.Lock()
	links := map[uint]memLink{}
	for id, l := range r.links {
		links[id] = l
	}
	r.mu.Unlock()
	var out []data.TorrentFileRefRow
	for id, l := range links {
		if !match(id, l) {
			continue
		}
		dbID, idx := splitFileID(id)
		t, err := r.torrents.GetByID(dbID)
		if err != nil {
			continue
		}
		sid, p := l.sceneID, l.path
		out = append(out, data.TorrentFileRefRow{FileID: id, TorrentDBID: dbID, TorrentID: t.TorrentID, FileIndex: idx, SceneID: &sid, LinkedPath: &p})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].FileID < out[j].FileID })
	return out
}

func (r *memLinkRepo) FilesOfScene(sceneID uint) ([]data.TorrentFileRefRow, error) {
	return r.refs(func(_ uint, l memLink) bool { return l.sceneID == sceneID }), nil
}

func (r *memLinkRepo) FilesByLinkedPaths(paths []string) ([]data.TorrentFileRefRow, error) {
	want := map[string]bool{}
	for _, p := range paths {
		want[p] = true
	}
	return r.refs(func(_ uint, l memLink) bool { return want[l.path] }), nil
}

func (r *memLinkRepo) TorrentFilesBySizes(sizes []int64, exclude string) ([]data.TorrentSizeMatch, error) {
	want := map[int64]bool{}
	for _, s := range sizes {
		want[s] = true
	}
	rows, _ := r.torrents.List(true)
	var out []data.TorrentSizeMatch
	for _, t := range rows {
		if t.TorrentID == exclude {
			continue
		}
		files, _ := r.torrents.ListFiles(t.ID)
		for _, f := range files {
			if want[f.Size] {
				out = append(out, data.TorrentSizeMatch{TorrentDBID: t.ID, TorrentID: t.TorrentID, Name: t.Name, FileIndex: f.FileIndex, Path: f.Path, Size: f.Size, PiecesRoot: f.PiecesRoot})
			}
		}
	}
	return out, nil
}

func (r *memLinkRepo) BackfillTargets() ([]data.TorrentBackfillTarget, error) {
	rows, _ := r.torrents.List(false)
	var out []data.TorrentBackfillTarget
	for _, t := range rows {
		files, _ := r.ListLinkFiles(t.ID)
		n := 0
		for _, f := range files {
			if f.SceneID == nil {
				n++
			}
		}
		if n > 0 {
			out = append(out, data.TorrentBackfillTarget{ID: t.ID, TorrentID: t.TorrentID, SavePath: t.SavePath, Unlinked: n})
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out, nil
}

func (r *memLinkRepo) EnqueueDeselects(entries []data.TorrentDeselectEntry) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, e := range entries {
		key := e.TorrentID + "/" + strconv.Itoa(e.FileIndex)
		if old, ok := r.queue[key]; ok {
			old.Reason, old.NextAttemptAt, old.StopWhenEmpty = e.Reason, time.Now(), old.StopWhenEmpty || e.StopWhenEmpty
			continue
		}
		r.nextQ++
		e.ID, e.NextAttemptAt, e.CreatedAt = r.nextQ, time.Now(), time.Now()
		cp := e
		r.queue[key] = &cp
	}
	return nil
}

func (r *memLinkRepo) DueDeselects(now time.Time, limit int) ([]data.TorrentDeselectEntry, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	var out []data.TorrentDeselectEntry
	for _, e := range r.queue {
		if !e.NextAttemptAt.After(now) && len(out) < limit {
			out = append(out, *e)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out, nil
}

func (r *memLinkRepo) DeleteDeselects(ids []uint) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, id := range ids {
		for k, e := range r.queue {
			if e.ID == id {
				delete(r.queue, k)
			}
		}
	}
	return nil
}

func (r *memLinkRepo) RescheduleDeselect(id uint, attempts int, next time.Time, lastError string) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, e := range r.queue {
		if e.ID == id {
			e.Attempts, e.NextAttemptAt, e.LastError = attempts, next, lastError
		}
	}
	return nil
}

func (r *memLinkRepo) CountDeselects() (int64, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	return int64(len(r.queue)), nil
}

func (r *memLinkRepo) queued() []data.TorrentDeselectEntry {
	r.mu.Lock()
	defer r.mu.Unlock()
	var out []data.TorrentDeselectEntry
	for _, e := range r.queue {
		out = append(out, *e)
	}
	return out
}

// fakeImporter records imports and answers new scenes.
type fakeImporter struct {
	mu     sync.Mutex
	calls  [][]string
	nextID uint
	err    error
}

func (f *fakeImporter) ImportFiles(_ context.Context, paths []string, _ ScanImportLookup) ([]ImportedFile, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls = append(f.calls, append([]string(nil), paths...))
	if f.err != nil {
		return nil, f.err
	}
	out := make([]ImportedFile, len(paths))
	for i, p := range paths {
		f.nextID++
		out[i] = ImportedFile{Path: p, SceneID: 1000 + f.nextID, Created: true}
	}
	return out, nil
}

func (f *fakeImporter) callCount() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return len(f.calls)
}

// fakeEditor records the inherited metadata.
type fakeEditor struct {
	mu     sync.Mutex
	tags   map[uint][]string
	studio map[uint]string
	source map[uint]string
	title  map[uint]string
	desc   map[uint]string
}

func newFakeEditor() *fakeEditor {
	return &fakeEditor{tags: map[uint][]string{}, studio: map[uint]string{}, source: map[uint]string{}, title: map[uint]string{}, desc: map[uint]string{}}
}

func (e *fakeEditor) AddSceneTags(id uint, names []string) error {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.tags[id] = append(e.tags[id], names...)
	return nil
}
func (e *fakeEditor) SetSceneStudio(id uint, name string) error {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.studio[id] = name
	return nil
}
func (e *fakeEditor) SetSceneSourceURL(id uint, u string) error {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.source[id] = u
	return nil
}
func (e *fakeEditor) SetSceneTitle(id uint, t string) error {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.title[id] = t
	return nil
}
func (e *fakeEditor) SetSceneDescription(id uint, d string) error {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.desc[id] = d
	return nil
}
