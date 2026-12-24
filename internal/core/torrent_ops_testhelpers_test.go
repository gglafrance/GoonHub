package core

// Test helpers of the torrent ops feature: an in-memory data.TorrentOpsRepository reading the
// files of the in-memory torrent repository, and an env whose storage path 2 is a temp dir.

import (
	"os"
	"path/filepath"
	"slices"
	"sort"
	"sync"
	"testing"
	"time"

	"goonhub/internal/data"

	"go.uber.org/zap"
)

type memOpsRepo struct {
	mu       sync.Mutex
	torrents *memTorrentRepo
	row      data.TorrentOpsSettings
	scenes   map[string]uint
	engaged  []bool
}

func newMemOpsRepo(torrents *memTorrentRepo) *memOpsRepo {
	return &memOpsRepo{torrents: torrents, row: data.TorrentOpsSettings{ID: 1, Settings: data.TorrentOpsSettingsJSON("{}")}, scenes: map[string]uint{}}
}

func (r *memOpsRepo) GetSettings() (*data.TorrentOpsSettings, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	cp := r.row
	cp.Settings = append(data.TorrentOpsSettingsJSON(nil), r.row.Settings...)
	return &cp, nil
}

func (r *memOpsRepo) SaveSettings(settings data.TorrentOpsSettingsJSON, updatedBy *uint) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.row.Settings, r.row.UpdatedBy, r.row.UpdatedAt = append(data.TorrentOpsSettingsJSON(nil), settings...), updatedBy, time.Now()
	return nil
}

func (r *memOpsRepo) SetThrottleEngaged(engaged bool, at time.Time) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.row.ThrottleEngaged = engaged
	r.row.ThrottleEngagedAt = nil
	if engaged {
		r.row.ThrottleEngagedAt = &at
	}
	r.engaged = append(r.engaged, engaged)
	return nil
}

func (r *memOpsRepo) ListHealthLinks() ([]data.TorrentHealthLink, error) {
	tr := r.torrents
	tr.mu.Lock()
	defer tr.mu.Unlock()
	var out []data.TorrentHealthLink
	for id, files := range tr.files {
		if t := tr.torrents[id]; t == nil || t.RemovedFromClientAt != nil {
			continue
		}
		for _, f := range files {
			if f.SceneID != nil {
				out = append(out, data.TorrentHealthLink{TorrentDBID: id, FileIndex: f.FileIndex})
			}
		}
	}
	return out, nil
}

func (r *memOpsRepo) ListHealthFiles(ids []uint) ([]data.TorrentHealthFile, error) {
	tr := r.torrents
	tr.mu.Lock()
	defer tr.mu.Unlock()
	var out []data.TorrentHealthFile
	for id, files := range tr.files {
		if t := tr.torrents[id]; t == nil || t.RemovedFromClientAt != nil || !slices.Contains(ids, id) {
			continue
		}
		for _, f := range files {
			out = append(out, data.TorrentHealthFile{TorrentDBID: id, FileIndex: f.FileIndex, Path: f.Path, Size: f.Size,
				Priority: f.Priority, Progress: f.Progress, SceneID: f.SceneID})
		}
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].TorrentDBID != out[j].TorrentDBID {
			return out[i].TorrentDBID < out[j].TorrentDBID
		}
		return out[i].FileIndex < out[j].FileIndex
	})
	return out, nil
}

func (r *memOpsRepo) ExistingScenePaths(paths []string) (map[string]uint, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	out := map[string]uint{}
	for _, p := range paths {
		if id, ok := r.scenes[p]; ok {
			out[p] = id
		}
	}
	return out, nil
}

// opsTestEnv is a running integration whose storage path 2 (/downloads) is a temp dir.
type opsTestEnv struct {
	*torrentTestEnv
	dir      string
	ops      *memOpsRepo
	settings *TorrentOpsSettingsService
}

// newOpsTestEnv starts the integration with /downloads mapped to a temp dir; configure seeds
// the fake (and registers the services under test) before the start.
func newOpsTestEnv(t *testing.T, configure func(env *opsTestEnv)) *opsTestEnv {
	t.Helper()
	dir := t.TempDir()
	out := &opsTestEnv{dir: dir}
	out.torrentTestEnv = newTorrentTestEnv(t, func(env *torrentTestEnv) {
		env.paths.paths = []data.StoragePath{{ID: 2, Name: "Data", Path: dir}, {ID: 3, Name: "RO", Path: "/media/ro", ReadOnly: true}}
		out.torrentTestEnv = env
		out.ops = newMemOpsRepo(env.repo)
		out.settings = NewTorrentOpsSettingsService(out.ops, zap.NewNop())
		if configure != nil {
			configure(out)
		}
	})
	return out
}

// writeFile creates a file (and its directories) under the env's data dir.
func (e *opsTestEnv) writeFile(t *testing.T, rel string) string {
	t.Helper()
	p := filepath.Join(e.dir, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	return filepath.ToSlash(p)
}

// opsConfig saves settings changed by fn.
func (e *opsTestEnv) opsConfig(t *testing.T, fn func(c *TorrentOpsConfig)) {
	t.Helper()
	c := e.settings.Config()
	fn(&c)
	if _, err := e.settings.Update(c, 1); err != nil {
		t.Fatal(err)
	}
}

// liveFilesReady waits until the sync fetched the files of the torrents.
func (e *opsTestEnv) liveFilesReady(t *testing.T, hashes ...string) {
	t.Helper()
	waitFor(t, "live files", func() bool {
		snap := e.ti.Snapshot()
		for _, h := range hashes {
			lt, ok := snap.Torrent(h)
			if !ok || lt.DBID == 0 || lt.Files == nil {
				return false
			}
		}
		return true
	})
}
