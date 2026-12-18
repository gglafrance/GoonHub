package core

// Test helpers of the qBittorrent integration, reusable by the feature tests of the same
// package: in-memory repositories and newTorrentTestEnv (a fake qBittorrent, the integration
// enabled with a mapping /downloads -> storage path 2 at /media/data).

import (
	"errors"
	"sort"
	"sync"
	"testing"
	"time"

	"goonhub/internal/data"
	"goonhub/internal/infrastructure/qbittorrent"
	"goonhub/internal/infrastructure/qbittorrent/qbtfake"

	"go.uber.org/zap"
	"gorm.io/gorm"
)

// memTorrentRepo is an in-memory data.TorrentRepository.
type memTorrentRepo struct {
	mu       sync.Mutex
	nextID   uint
	torrents map[uint]*data.Torrent
	files    map[uint]map[int]data.TorrentFile
}

func newMemTorrentRepo() *memTorrentRepo {
	return &memTorrentRepo{torrents: map[uint]*data.Torrent{}, files: map[uint]map[int]data.TorrentFile{}}
}

func (r *memTorrentRepo) byTorrentID(id string) *data.Torrent {
	for _, t := range r.torrents {
		if t.TorrentID == id {
			return t
		}
	}
	return nil
}

func copyTorrent(t *data.Torrent) *data.Torrent {
	cp := *t
	cp.Metainfo = nil
	cp.Tags = append([]string{}, t.Tags...)
	return &cp
}

func (r *memTorrentRepo) GetByID(id uint) (*data.Torrent, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	t, ok := r.torrents[id]
	if !ok {
		return nil, gorm.ErrRecordNotFound
	}
	return copyTorrent(t), nil
}

func (r *memTorrentRepo) GetByTorrentID(torrentID string) (*data.Torrent, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	t := r.byTorrentID(torrentID)
	if t == nil {
		return nil, gorm.ErrRecordNotFound
	}
	return copyTorrent(t), nil
}

func (r *memTorrentRepo) List(includeRemoved bool) ([]data.Torrent, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	var out []data.Torrent
	for _, t := range r.torrents {
		if includeRemoved || t.RemovedFromClientAt == nil {
			out = append(out, *copyTorrent(t))
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out, nil
}

func (r *memTorrentRepo) ListByTorrentIDs(ids []string) ([]data.Torrent, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	var out []data.Torrent
	for _, id := range ids {
		if t := r.byTorrentID(id); t != nil {
			out = append(out, *copyTorrent(t))
		}
	}
	return out, nil
}

func (r *memTorrentRepo) UpsertSyncStates(states []data.TorrentSyncState, at time.Time) (map[string]uint, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	ids := map[string]uint{}
	for _, s := range states {
		t := r.byTorrentID(s.TorrentID)
		if t == nil {
			r.nextID++
			t = &data.Torrent{ID: r.nextID, TorrentID: s.TorrentID, CreatedAt: at}
			r.torrents[t.ID] = t
		}
		if s.InfoHashV1 != "" {
			t.InfoHashV1 = s.InfoHashV1
		}
		if s.InfoHashV2 != "" {
			t.InfoHashV2 = s.InfoHashV2
		}
		t.Name, t.Category, t.Tags, t.SavePath, t.StoragePathID = s.Name, s.Category, append([]string{}, s.Tags...), s.SavePath, s.StoragePathID
		t.State, t.Progress, t.Ratio, t.Uploaded, t.Downloaded, t.SeedingTime = s.State, s.Progress, s.Ratio, s.Uploaded, s.Downloaded, s.SeedingTime
		if s.TotalSize > 0 {
			t.TotalSize = s.TotalSize
		}
		t.IsPrivate = t.IsPrivate || s.IsPrivate
		if s.TrackerHost != "" {
			t.TrackerHost = s.TrackerHost
		}
		t.CompletedAt, t.AddedAt = s.CompletedAt, s.AddedAt
		synced := at
		t.LastSyncedAt, t.RemovedFromClientAt, t.UpdatedAt = &synced, nil, at
		ids[s.TorrentID] = t.ID
	}
	return ids, nil
}

func (r *memTorrentRepo) MarkRemoved(ids []string, at time.Time) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, id := range ids {
		if t := r.byTorrentID(id); t != nil && t.RemovedFromClientAt == nil {
			ts := at
			t.RemovedFromClientAt = &ts
		}
	}
	return nil
}

func (r *memTorrentRepo) MarkRemovedExcept(present []string, at time.Time) (int64, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	keep := map[string]bool{}
	for _, p := range present {
		keep[p] = true
	}
	var n int64
	for _, t := range r.torrents {
		if t.RemovedFromClientAt == nil && !keep[t.TorrentID] {
			ts := at
			t.RemovedFromClientAt = &ts
			n++
		}
	}
	return n, nil
}

func (r *memTorrentRepo) SetAddedBy(torrentID string, userID uint) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if t := r.byTorrentID(torrentID); t != nil && t.AddedByUserID == nil {
		u := userID
		t.AddedByUserID = &u
	}
	return nil
}

func (r *memTorrentRepo) SaveMetainfo(id uint, meta data.TorrentMetaInfo) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	t, ok := r.torrents[id]
	if !ok {
		return errors.New("unknown torrent")
	}
	t.Metainfo = append([]byte(nil), meta.Metainfo...)
	t.CreatedBy, t.CreationDate, t.IsPrivate, t.PieceLength, t.FileCount = meta.CreatedBy, meta.CreationDate, meta.IsPrivate, meta.PieceLength, meta.FileCount
	if meta.Comment != "" {
		t.Comment = meta.Comment
	}
	if meta.TotalSize > 0 {
		t.TotalSize = meta.TotalSize
	}
	if meta.TrackerHost != "" {
		t.TrackerHost = meta.TrackerHost
	}
	if meta.InfoHashV1 != "" {
		t.InfoHashV1 = meta.InfoHashV1
	}
	if meta.InfoHashV2 != "" {
		t.InfoHashV2 = meta.InfoHashV2
	}
	return nil
}

func (r *memTorrentRepo) GetMetainfo(id uint) ([]byte, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	t, ok := r.torrents[id]
	if !ok {
		return nil, gorm.ErrRecordNotFound
	}
	if t.Metainfo == nil {
		return nil, nil
	}
	return append([]byte(nil), t.Metainfo...), nil
}

func (r *memTorrentRepo) HasMetainfo(id uint) (bool, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	t, ok := r.torrents[id]
	if !ok {
		return false, gorm.ErrRecordNotFound
	}
	return t.Metainfo != nil, nil
}

func (r *memTorrentRepo) IDsWithoutMetainfo(limit int) ([]data.Torrent, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	var out []data.Torrent
	for _, t := range r.torrents {
		if t.Metainfo == nil && t.RemovedFromClientAt == nil && len(out) < limit {
			out = append(out, data.Torrent{ID: t.ID, TorrentID: t.TorrentID})
		}
	}
	return out, nil
}

// UnavailableScenes: the memory repo has no scenes, every linked scene is live.
func (r *memTorrentRepo) UnavailableScenes(ids []uint) (map[uint]string, error) {
	return map[uint]string{}, nil
}

func (r *memTorrentRepo) ListFiles(torrentID uint) ([]data.TorrentFile, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	var out []data.TorrentFile
	for _, f := range r.files[torrentID] {
		out = append(out, f)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].FileIndex < out[j].FileIndex })
	return out, nil
}

func (r *memTorrentRepo) UpsertFiles(torrentID uint, files []data.TorrentFile) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	m := r.files[torrentID]
	if m == nil {
		m = map[int]data.TorrentFile{}
		r.files[torrentID] = m
	}
	for _, f := range files {
		old, ok := m[f.FileIndex]
		f.TorrentID = torrentID
		if ok {
			f.ID, f.SceneID, f.LinkMethod, f.LinkedAt = old.ID, old.SceneID, old.LinkMethod, old.LinkedAt
			if f.PiecesRoot == nil {
				f.PiecesRoot = old.PiecesRoot
			}
		} else {
			f.ID = uint(len(m) + 1)
			f.SceneID, f.LinkMethod, f.LinkedAt = nil, nil, nil
		}
		m[f.FileIndex] = f
	}
	return nil
}

func (r *memTorrentRepo) UpdateFileStates(torrentID uint, states []data.TorrentFileState) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, s := range states {
		if f, ok := r.files[torrentID][s.FileIndex]; ok {
			f.Priority, f.Progress = s.Priority, s.Progress
			r.files[torrentID][s.FileIndex] = f
		}
	}
	return nil
}

func (r *memTorrentRepo) FileStats() (map[uint]data.TorrentFileStats, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	out := map[uint]data.TorrentFileStats{}
	for id, files := range r.files {
		st := data.TorrentFileStats{TorrentID: id, FileCount: len(files)}
		for _, f := range files {
			if f.SceneID != nil {
				st.LinkedCount++
			}
		}
		out[id] = st
	}
	return out, nil
}

func (r *memTorrentRepo) FileStatsOf(torrentID uint) (data.TorrentFileStats, error) {
	all, _ := r.FileStats()
	st := all[torrentID]
	st.TorrentID = torrentID
	return st, nil
}

func (r *memTorrentRepo) ListStructuredFiles() (map[uint][]data.TorrentFile, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	out := map[uint][]data.TorrentFile{}
	for id, t := range r.torrents {
		if t.Metainfo == nil || t.RemovedFromClientAt != nil || len(r.files[id]) == 0 {
			continue
		}
		for _, f := range r.files[id] {
			out[id] = append(out[id], f)
		}
		sort.Slice(out[id], func(i, j int) bool { return out[id][i].FileIndex < out[id][j].FileIndex })
	}
	return out, nil
}

// memQBSettingsRepo is an in-memory data.QBittorrentSettingsRepository.
type memQBSettingsRepo struct {
	mu  sync.Mutex
	row data.QBittorrentSettings
}

func (r *memQBSettingsRepo) Get() (*data.QBittorrentSettings, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	cp := r.row
	cp.PathMappings = append(data.QBittorrentPathMappings{}, r.row.PathMappings...)
	return &cp, nil
}

func (r *memQBSettingsRepo) Save(s *data.QBittorrentSettings) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.row = *s
	r.row.ID = 1
	r.row.UpdatedAt = time.Now()
	return nil
}

// memStoragePathRepo is an in-memory data.StoragePathRepository (reads only).
type memStoragePathRepo struct {
	paths []data.StoragePath
}

func (r *memStoragePathRepo) List() ([]data.StoragePath, error) {
	return append([]data.StoragePath(nil), r.paths...), nil
}

func (r *memStoragePathRepo) GetByID(id uint) (*data.StoragePath, error) {
	for _, p := range r.paths {
		if p.ID == id {
			cp := p
			return &cp, nil
		}
	}
	return nil, gorm.ErrRecordNotFound
}

func (r *memStoragePathRepo) GetByPath(path string) (*data.StoragePath, error) {
	for _, p := range r.paths {
		if p.Path == path {
			cp := p
			return &cp, nil
		}
	}
	return nil, gorm.ErrRecordNotFound
}

func (r *memStoragePathRepo) GetDefault() (*data.StoragePath, error) {
	for _, p := range r.paths {
		if p.IsDefault {
			cp := p
			return &cp, nil
		}
	}
	return nil, gorm.ErrRecordNotFound
}

func (r *memStoragePathRepo) Create(*data.StoragePath) error { return errors.New("read only") }
func (r *memStoragePathRepo) Update(*data.StoragePath) error { return errors.New("read only") }
func (r *memStoragePathRepo) Delete(uint) error              { return errors.New("read only") }
func (r *memStoragePathRepo) ClearDefault() error            { return errors.New("read only") }
func (r *memStoragePathRepo) Count() (int64, error)          { return int64(len(r.paths)), nil }

// torrentTestEnv is a running integration against a fake qBittorrent.
type torrentTestEnv struct {
	fake     *qbtfake.Server
	repo     *memTorrentRepo
	settings *memQBSettingsRepo
	paths    *memStoragePathRepo
	hooks    *TorrentHooks
	bus      *EventBus
	ti       *TorrentIntegration
}

// newTorrentTestEnv starts the integration (poll 500 ms) against a fake qBittorrent with the
// mapping /downloads -> storage path 2 (/media/data) and /ro -> storage path 3 (read-only,
// /media/ro). configure runs before the start (register hooks, seed the fake).
func newTorrentTestEnv(t *testing.T, configure func(env *torrentTestEnv)) *torrentTestEnv {
	t.Helper()
	fake := qbtfake.New(t)
	env := &torrentTestEnv{
		fake:  fake,
		repo:  newMemTorrentRepo(),
		paths: &memStoragePathRepo{paths: []data.StoragePath{{ID: 2, Name: "Data", Path: "/media/data"}, {ID: 3, Name: "RO", Path: "/media/ro", ReadOnly: true}}},
		hooks: NewTorrentHooks(zap.NewNop()),
		bus:   NewEventBus(zap.NewNop()),
	}
	sp := uint(2)
	env.settings = &memQBSettingsRepo{row: data.QBittorrentSettings{
		ID: 1, Enabled: true, BaseURL: fake.URL(), Username: "admin", Password: "adminadmin", PollIntervalMs: 500,
		DefaultCategory: "goonhub", DefaultStoragePathID: &sp,
		PathMappings: data.QBittorrentPathMappings{{QbitPath: "/downloads", StoragePathID: 2}, {QbitPath: "/ro", StoragePathID: 3}},
	}}
	env.ti = NewTorrentIntegration(env.settings, env.paths, env.repo, func(cfg qbittorrent.Config) qbittorrent.Client {
		return qbittorrent.NewHTTPClient(cfg)
	}, env.hooks, env.bus, "", zap.NewNop())
	if configure != nil {
		configure(env)
	}
	env.ti.Start()
	t.Cleanup(env.ti.Stop)
	return env
}

// waitFor polls cond until true (5 s max).
func waitFor(t *testing.T, what string, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for !cond() {
		if time.Now().After(deadline) {
			t.Fatalf("timed out waiting for %s", what)
		}
		time.Sleep(20 * time.Millisecond)
	}
}

// seedTorrent adds a torrent to the fake (saved under /downloads) with files of the given
// progress.
func seedTorrent(env *torrentTestEnv, hash, name string, progress float64, files ...qbittorrent.TorrentFile) {
	var size int64
	for _, f := range files {
		size += f.Size
	}
	state := qbittorrent.StateStoppedDL
	if progress >= 1 {
		state = qbittorrent.StateStoppedUP
	}
	env.fake.AddTorrent(qbittorrent.TorrentInfo{
		Hash: hash, InfohashV1: hash, Name: name, SavePath: "/downloads", ContentPath: "/downloads/" + name,
		Progress: progress, State: state, Size: size, TotalSize: size, HasMetadata: true, AddedOn: time.Now().Unix(),
		Tracker: "https://tracker.example.org/abcdef/announce",
	}, files, nil)
}

// userAccess builds an access with permissions.
func userAccess(id uint, perms ...string) *UserAccess {
	return NewUserAccess(id, "custom", false, perms...)
}
