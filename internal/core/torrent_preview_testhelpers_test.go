package core

// Test helpers of the torrent previews: an in-memory data.TorrentPreviewRepository, a fake
// media tool and newPreviewEnv (the integration against the fake qBittorrent with
// /downloads mapped to a temporary directory).

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"sync"
	"testing"
	"time"

	"goonhub/internal/data"

	"go.uber.org/zap"
)

type memPreviewRepo struct {
	mu       sync.Mutex
	settings data.TorrentPreviewSettings
	states   map[uint]data.TorrentPreviewState
	peeks    map[uint]data.TorrentPeek
	nextID   uint
	files    *memTorrentRepo
}

func newMemPreviewRepo(files *memTorrentRepo) *memPreviewRepo {
	return &memPreviewRepo{settings: data.DefaultTorrentPreviewSettings(), states: map[uint]data.TorrentPreviewState{},
		peeks: map[uint]data.TorrentPeek{}, files: files}
}

func (r *memPreviewRepo) GetSettings() (*data.TorrentPreviewSettings, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	cp := r.settings
	cp.ImageExtensions = append([]string(nil), r.settings.ImageExtensions...)
	return &cp, nil
}

func (r *memPreviewRepo) SaveSettings(s *data.TorrentPreviewSettings) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.settings = *s
	return nil
}

func copyState(s data.TorrentPreviewState) data.TorrentPreviewState {
	saved := data.TorrentFilePriorities{}
	for k, v := range s.SavedPriorities {
		saved[k] = v
	}
	s.SavedPriorities = saved
	if s.WantedIndexes != nil {
		s.WantedIndexes = append(data.TorrentFileIndexes{}, s.WantedIndexes...)
	}
	return s
}

func (r *memPreviewRepo) GetState(id uint) (*data.TorrentPreviewState, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	s, ok := r.states[id]
	if !ok {
		return nil, nil
	}
	cp := copyState(s)
	return &cp, nil
}

func (r *memPreviewRepo) SaveState(s *data.TorrentPreviewState) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.states[s.TorrentID] = copyState(*s)
	return nil
}

func (r *memPreviewRepo) DeleteState(id uint) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	delete(r.states, id)
	return nil
}

func (r *memPreviewRepo) ListStates() ([]data.TorrentPreviewState, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	var out []data.TorrentPreviewState
	for _, s := range r.states {
		out = append(out, copyState(s))
	}
	return out, nil
}

func (r *memPreviewRepo) state(id uint) (data.TorrentPreviewState, bool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	s, ok := r.states[id]
	return s, ok
}

func (r *memPreviewRepo) GetPeek(torrentID uint, index int) (*data.TorrentPeek, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, p := range r.peeks {
		if p.TorrentID == torrentID && p.FileIndex == index {
			cp := p
			return &cp, nil
		}
	}
	return nil, nil
}

func (r *memPreviewRepo) ListPeeks(torrentID uint) ([]data.TorrentPeek, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	var out []data.TorrentPeek
	for _, p := range r.peeks {
		if p.TorrentID == torrentID {
			out = append(out, p)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].FileIndex < out[j].FileIndex })
	return out, nil
}

func (r *memPreviewRepo) ListActivePeeks() ([]data.TorrentPeek, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	var out []data.TorrentPeek
	for _, p := range r.peeks {
		if p.Active() || p.Raised {
			out = append(out, p)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out, nil
}

func (r *memPreviewRepo) SavePeek(p *data.TorrentPeek) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if p.ID == 0 {
		for id, old := range r.peeks {
			if old.TorrentID == p.TorrentID && old.FileIndex == p.FileIndex {
				p.ID = id
			}
		}
	}
	if p.ID == 0 {
		r.nextID++
		p.ID = r.nextID
	}
	r.peeks[p.ID] = *p
	return nil
}

func (r *memPreviewRepo) DeletePeek(id uint) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	delete(r.peeks, id)
	return nil
}

func (r *memPreviewRepo) ImageCounts(exts []string) (map[uint]data.TorrentImageCount, error) {
	re := regexp.MustCompile("(?i)" + data.ImageExtensionsRegex(exts))
	out := map[uint]data.TorrentImageCount{}
	r.files.mu.Lock()
	defer r.files.mu.Unlock()
	for tid, files := range r.files.files {
		for _, f := range files {
			if re.MatchString(f.Path) {
				c := out[tid]
				c.TorrentID = tid
				c.Images++
				if f.Progress >= 1 {
					c.Complete++
				}
				out[tid] = c
			}
		}
	}
	return out, nil
}

// fakePreviewTool writes small files instead of running ffmpeg.
type fakePreviewTool struct {
	mu        sync.Mutex
	resizes   int
	frames    int
	failFrame bool
	duration  float64
	inputs    []string
}

func (f *fakePreviewTool) ResizeImage(_ context.Context, in, out string, _, _ int) error {
	f.mu.Lock()
	f.resizes++
	f.inputs = append(f.inputs, in)
	f.mu.Unlock()
	if _, err := os.Stat(in); err != nil {
		return err
	}
	return os.WriteFile(out, []byte("RIFFwebp"), 0o644)
}

func (f *fakePreviewTool) Duration(context.Context, string) (float64, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.duration == 0 {
		return 0, errors.New("no duration")
	}
	return f.duration, nil
}

func (f *fakePreviewTool) ExtractFrame(_ context.Context, in, out string, _ float64, _, _ int) error {
	f.mu.Lock()
	f.frames++
	fail := f.failFrame
	f.mu.Unlock()
	if fail {
		return errors.New("invalid data")
	}
	if _, err := os.Stat(in); err != nil {
		return err
	}
	return os.WriteFile(out, []byte("RIFFframe"), 0o644)
}

func (f *fakePreviewTool) counts() (int, int) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.resizes, f.frames
}

// previewEnv is the preview service on the fake qBittorrent; /downloads maps to media
// (storage path 2, writable) and /ro to roDir (storage path 3, read-only).
type previewEnv struct {
	*torrentTestEnv
	svc   *TorrentPreviewService
	prev  *memPreviewRepo
	tool  *fakePreviewTool
	media string
	roDir string
	cache string
}

func newPreviewEnv(t *testing.T, configure func(pe *previewEnv)) *previewEnv {
	t.Helper()
	pe := &previewEnv{tool: &fakePreviewTool{duration: 100}, media: t.TempDir(), roDir: t.TempDir(), cache: t.TempDir()}
	pe.torrentTestEnv = newTorrentTestEnv(t, func(env *torrentTestEnv) {
		pe.torrentTestEnv = env
		env.paths.paths[0].Path = pe.media
		env.paths.paths[1].Path = pe.roDir
		pe.prev = newMemPreviewRepo(env.repo)
		pe.svc = NewTorrentPreviewService(env.ti, pe.prev, env.repo, env.paths, pe.cache, zap.NewNop())
		pe.svc.tick = 20 * time.Millisecond
		pe.svc.SetMediaTool(pe.tool)
		if configure != nil {
			configure(pe)
		}
	})
	return pe
}

// writeMedia writes a file under the media directory (the GoonHub side of /downloads).
func (pe *previewEnv) writeMedia(t *testing.T, rel string, size int) string {
	t.Helper()
	p := filepath.Join(pe.media, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, make([]byte, size), 0o644); err != nil {
		t.Fatal(err)
	}
	return p
}
