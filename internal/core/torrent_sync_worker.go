package core

import (
	"context"
	"encoding/json"
	"errors"
	"sort"
	"sync"
	"time"

	"goonhub/internal/data"
	"goonhub/internal/infrastructure/qbittorrent"
	"goonhub/pkg/torrentmeta"

	"go.uber.org/zap"
)

// Torrent SSE events (docs/TORRENTS.md, "Live events"), received by torrents:view holders.
const (
	TorrentUpdatedEvent   = "torrent:updated"
	TorrentAddedEvent     = "torrent:added"
	TorrentRemovedEvent   = "torrent:removed"
	TorrentCompletedEvent = "torrent:completed"
	TorrentResyncEvent    = "torrent:resync"
	TorrentTransferEvent  = "torrent:transfer"
)

const (
	// torrentPersistInterval throttles the writes of the live state to the database.
	torrentPersistInterval = 10 * time.Second
	// torrentFilesPerPoll bounds the torrents whose files are fetched in one poll.
	torrentFilesPerPoll = 24
	// torrentFilesConcurrency bounds the parallel file requests.
	torrentFilesConcurrency = 4
	// torrentFilesMinRefresh is the minimum time between two file fetches of a torrent that
	// keeps changing (downloading), unless it completes or its state changes.
	torrentFilesMinRefresh = 10 * time.Second
	// torrentMaxBackoff bounds the wait between two attempts when qBittorrent is unreachable;
	// torrentAuthBackoff is the wait after refused credentials (qBittorrent bans an address
	// after a few failed logins).
	torrentMaxBackoff  = 60 * time.Second
	torrentAuthBackoff = 5 * time.Minute
	// torrentSSEMaxItems: beyond it a torrent:resync is sent instead of the diff.
	torrentSSEMaxItems = 400
	// torrentHookQueue is the capacity of the hook dispatcher queue.
	torrentHookQueue = 1024
)

// TorrentSyncWorker polls sync/maindata incrementally, keeps the snapshot, persists the
// useful state (throttled, batched), fetches the files of the torrents that change, archives
// the .torrent files, fires the hooks and publishes the live events. One per enabled
// integration (TorrentIntegration starts and stops it).
type TorrentSyncWorker struct {
	ti       *TorrentIntegration
	client   qbittorrent.Client
	interval time.Duration
	logger   *zap.Logger
	wake     chan struct{}

	staleMu    sync.Mutex
	staleFiles map[string]bool

	// loop state (worker goroutine only)
	rid            int64
	raw            map[string]map[string]json.RawMessage
	rawServer      map[string]json.RawMessage
	categories     map[string]qbittorrent.Category
	tags           map[string]bool
	trackers       map[string][]string
	prev           *TorrentSnapshot
	initialized    bool
	dbIDs          map[string]uint
	presentInDB    map[string]bool
	dirty          map[string]bool
	lastPersist    time.Time
	structureSaved map[string]bool
	lastSSE        map[string]torrentLiveItem
	lastTransfer   map[string]any
	hookCh         chan torrentHookEvent
	ctx            context.Context
	connected      bool
}

func newTorrentSyncWorker(ti *TorrentIntegration, client qbittorrent.Client, interval time.Duration) *TorrentSyncWorker {
	if interval < 500*time.Millisecond {
		interval = 2 * time.Second
	}
	return &TorrentSyncWorker{
		ti:             ti,
		client:         client,
		interval:       interval,
		logger:         ti.logger.With(zap.String("worker", "torrent_sync")),
		wake:           make(chan struct{}, 1),
		staleFiles:     map[string]bool{},
		raw:            map[string]map[string]json.RawMessage{},
		rawServer:      map[string]json.RawMessage{},
		categories:     map[string]qbittorrent.Category{},
		tags:           map[string]bool{},
		trackers:       map[string][]string{},
		prev:           emptySnapshot(),
		dbIDs:          map[string]uint{},
		presentInDB:    map[string]bool{},
		dirty:          map[string]bool{},
		structureSaved: map[string]bool{},
		lastSSE:        map[string]torrentLiveItem{},
	}
}

func (w *TorrentSyncWorker) requestSync() {
	select {
	case w.wake <- struct{}{}:
	default:
	}
}

func (w *TorrentSyncWorker) markFilesStale(torrentID string) {
	w.staleMu.Lock()
	w.staleFiles[torrentID] = true
	w.staleMu.Unlock()
	w.requestSync()
}

func (w *TorrentSyncWorker) takeStale() map[string]bool {
	w.staleMu.Lock()
	defer w.staleMu.Unlock()
	out := w.staleFiles
	w.staleFiles = map[string]bool{}
	return out
}

// run is the worker loop; returns when ctx is cancelled.
func (w *TorrentSyncWorker) run(ctx context.Context) {
	w.ctx = ctx
	w.hookCh = make(chan torrentHookEvent, torrentHookQueue)
	var dispatcher sync.WaitGroup
	dispatcher.Add(1)
	go func() {
		defer dispatcher.Done()
		for {
			select {
			case <-ctx.Done():
				return
			case ev := <-w.hookCh:
				w.ti.hooks.dispatch(ctx, ev)
			}
		}
	}()
	defer dispatcher.Wait()

	if rows, err := w.ti.torrentRepo.List(true); err != nil {
		w.logger.Error("Failed to load the known torrents", zap.Error(err))
	} else {
		for _, r := range rows {
			w.dbIDs[r.TorrentID] = r.ID
			if r.RemovedFromClientAt == nil {
				w.presentInDB[r.TorrentID] = true
			}
		}
	}

	failures := 0
	for {
		wait := w.interval
		if err := w.syncOnce(ctx); err != nil {
			if ctx.Err() != nil {
				break
			}
			failures++
			wait = backoffDelay(w.interval, failures)
			if errors.Is(err, qbittorrent.ErrUnauthorized) || errors.Is(err, qbittorrent.ErrBanned) {
				wait = torrentAuthBackoff
			}
			if failures == 1 || failures%10 == 0 {
				w.logger.Warn("qBittorrent sync failed", zap.Int("failures", failures), zap.Duration("retry_in", wait), zap.Error(err))
			}
			w.connected = false
			w.ti.setConnection(false, connectionErrorMessage(err), "", "", nil)
		} else {
			failures = 0
		}
		timer := time.NewTimer(wait)
		select {
		case <-ctx.Done():
			timer.Stop()
		case <-w.wake:
			timer.Stop()
		case <-timer.C:
		}
		if ctx.Err() != nil {
			break
		}
	}
	// last write of the live state
	w.persistDirty(time.Now())
}

// backoffDelay doubles the interval per failure, up to torrentMaxBackoff.
func backoffDelay(interval time.Duration, failures int) time.Duration {
	d := interval
	for i := 1; i < failures && d < torrentMaxBackoff; i++ {
		d *= 2
	}
	return min(d, torrentMaxBackoff)
}

// syncOnce runs one poll.
func (w *TorrentSyncWorker) syncOnce(ctx context.Context) error {
	md, err := w.client.MainData(ctx, w.rid)
	if err != nil {
		return err
	}
	now := time.Now()
	if !w.connected {
		version, _ := w.client.Version(ctx)
		webapi, _ := w.client.WebAPIVersion(ctx)
		w.connected = true
		w.ti.setConnection(true, "", version, webapi, &now)
	}
	changedFields := w.merge(md)
	w.rid = md.Rid

	mapper := w.ti.Mapper()
	prev := w.prev
	next := &TorrentSnapshot{
		Torrents:        make(map[string]*LiveTorrent, len(w.raw)),
		Categories:      make(map[string]qbittorrent.Category, len(w.categories)),
		Tags:            make([]string, 0, len(w.tags)),
		TrackerTorrents: make(map[string][]string, len(w.trackers)),
		SyncedAt:        now,
		Rid:             md.Rid,
	}
	for k, v := range w.categories {
		next.Categories[k] = v
	}
	for t := range w.tags {
		next.Tags = append(next.Tags, t)
	}
	sort.Strings(next.Tags)
	for k, v := range w.trackers {
		next.TrackerTorrents[k] = v
	}
	if s, err := qbittorrent.DecodeServerState(w.rawServer); err == nil {
		next.Server = s
	}

	stale := w.takeStale()
	var fileCandidates []string
	for hash, fields := range w.raw {
		old, had := prev.Torrents[hash]
		keys, changed := changedFields[hash]
		if !changed && had {
			next.Torrents[hash] = old
			if stale[hash] || (old.Files == nil && old.Info.HasMetadata) {
				fileCandidates = append(fileCandidates, hash)
			}
			continue
		}
		info, err := qbittorrent.DecodeTorrent(hash, fields)
		if err != nil {
			w.logger.Warn("Skipped a torrent qBittorrent described badly", zap.String("torrent_id", hash), zap.Error(err))
			continue
		}
		lt := &LiveTorrent{Info: info, DBID: w.dbIDs[hash]}
		if local, spID, ok := mapper.ToLocal(info.SavePath); ok {
			lt.LocalSavePath = local
			lt.StoragePathID = &spID
		}
		if had {
			lt.Files, lt.FilesSyncedAt = old.Files, old.FilesSyncedAt
		}
		next.Torrents[hash] = lt
		w.dirty[hash] = true
		if info.HasMetadata && (stale[hash] || needsFileRefresh(old, had, info, keys, now)) {
			fileCandidates = append(fileCandidates, hash)
		}
	}

	// rows for the new torrents at once (their database id is needed), removals
	var newStates []data.TorrentSyncState
	for _, lt := range next.Torrents {
		if lt.DBID == 0 {
			newStates = append(newStates, syncStateOf(lt))
		}
	}
	if len(newStates) > 0 {
		ids, err := w.ti.torrentRepo.UpsertSyncStates(newStates, now)
		if err != nil {
			w.logger.Error("Failed to record new torrents", zap.Error(err))
		} else {
			for _, s := range newStates {
				if id, ok := ids[s.TorrentID]; ok {
					w.dbIDs[s.TorrentID] = id
					cp := *next.Torrents[s.TorrentID]
					cp.DBID = id
					next.Torrents[s.TorrentID] = &cp
					delete(w.dirty, s.TorrentID)
				}
			}
		}
	}
	var removed []*LiveTorrent
	for hash, lt := range prev.Torrents {
		if _, ok := next.Torrents[hash]; !ok {
			removed = append(removed, lt)
		}
	}
	if !w.initialized {
		for hash := range w.presentInDB {
			if _, ok := next.Torrents[hash]; !ok {
				removed = append(removed, &LiveTorrent{Info: qbittorrent.TorrentInfo{Hash: hash}, DBID: w.dbIDs[hash]})
			}
		}
	}
	if len(removed) > 0 {
		ids := make([]string, len(removed))
		for i, lt := range removed {
			ids[i] = lt.ID()
			delete(w.dirty, lt.ID())
			delete(w.structureSaved, lt.ID())
			delete(w.lastSSE, lt.ID())
		}
		if err := w.ti.torrentRepo.MarkRemoved(ids, now); err != nil {
			w.logger.Error("Failed to mark removed torrents", zap.Error(err))
		}
	}

	// files of the torrents that changed (incomplete ones first), bounded per poll
	fileEvents := w.syncFiles(ctx, next, fileCandidates, now)

	if now.Sub(w.lastPersist) >= torrentPersistInterval {
		w.persistDirtyFrom(next, now)
	}

	w.prev = next
	w.ti.snapshot.Store(next)
	w.ti.setConnection(true, "", "", "", &now)

	w.publish(prev, next, removed, fileEvents)
	w.initialized = true
	return nil
}

// merge applies one sync/maindata answer to the raw state. Returns, per changed torrent, the
// fields present in the answer (nil = every field: full update).
func (w *TorrentSyncWorker) merge(md *qbittorrent.MainData) map[string]map[string]bool {
	changed := map[string]map[string]bool{}
	if md.FullUpdate {
		w.raw = make(map[string]map[string]json.RawMessage, len(md.Torrents))
		for hash, fields := range md.Torrents {
			cp := make(map[string]json.RawMessage, len(fields))
			for k, v := range fields {
				cp[k] = v
			}
			w.raw[hash] = cp
			changed[hash] = nil
		}
		w.categories = map[string]qbittorrent.Category{}
		w.tags = map[string]bool{}
		w.trackers = map[string][]string{}
		w.rawServer = map[string]json.RawMessage{}
	} else {
		for hash, fields := range md.Torrents {
			m := w.raw[hash]
			if m == nil {
				m = make(map[string]json.RawMessage, len(fields))
				w.raw[hash] = m
				changed[hash] = nil
			} else {
				keys := make(map[string]bool, len(fields))
				for k := range fields {
					keys[k] = true
				}
				changed[hash] = keys
			}
			for k, v := range fields {
				m[k] = v
			}
		}
		for _, hash := range md.TorrentsRemoved {
			delete(w.raw, hash)
			delete(changed, hash)
		}
	}
	for name, c := range md.Categories {
		old := w.categories[name]
		if c.Name == "" {
			c.Name = name
		}
		if c.SavePath == "" && !md.FullUpdate {
			c.SavePath = old.SavePath
		}
		w.categories[name] = c
	}
	for _, name := range md.CategoriesRemoved {
		delete(w.categories, name)
	}
	for _, t := range md.Tags {
		w.tags[t] = true
	}
	for _, t := range md.TagsRemoved {
		delete(w.tags, t)
	}
	for url, hashes := range md.Trackers {
		w.trackers[url] = hashes
	}
	for _, url := range md.TrackersRemoved {
		delete(w.trackers, url)
	}
	for k, v := range md.ServerState {
		w.rawServer[k] = v
	}
	return changed
}

// fileRefreshKeys are the torrent fields whose change means the files changed.
var fileRefreshKeys = []string{"progress", "size", "total_size", "state", "amount_left", "completed", "has_metadata", "save_path"}

// needsFileRefresh decides whether the files of a changed torrent are fetched again.
func needsFileRefresh(old *LiveTorrent, had bool, info qbittorrent.TorrentInfo, keys map[string]bool, now time.Time) bool {
	if !had || old.Files == nil {
		return true
	}
	if old.Info.State != info.State || (old.Info.Progress < 1 && info.Progress >= 1) || old.Info.SavePath != info.SavePath {
		return true
	}
	relevant := keys == nil
	for _, k := range fileRefreshKeys {
		if keys[k] {
			relevant = true
			break
		}
	}
	if keys == nil {
		relevant = old.Info.Progress != info.Progress || old.Info.Size != info.Size || old.Info.AmountLeft != info.AmountLeft
	}
	return relevant && now.Sub(old.FilesSyncedAt) >= torrentFilesMinRefresh
}

// fileEvent is a file that completed during a poll.
type fileEvent struct {
	torrent string
	file    qbittorrent.TorrentFile
}

// syncFiles fetches the files of up to torrentFilesPerPoll candidates (incomplete torrents
// first, then those never fetched), stores them in next (copies) and in the database.
func (w *TorrentSyncWorker) syncFiles(ctx context.Context, next *TorrentSnapshot, candidates []string, now time.Time) []fileEvent {
	if len(candidates) == 0 {
		return nil
	}
	sort.SliceStable(candidates, func(i, j int) bool {
		a, b := next.Torrents[candidates[i]], next.Torrents[candidates[j]]
		ai, bi := a.Info.Progress < 1, b.Info.Progress < 1
		if ai != bi {
			return ai
		}
		af, bf := a.Files != nil, b.Files != nil
		if af != bf {
			return af // refreshes before first fetches
		}
		return a.Info.AddedOn > b.Info.AddedOn
	})
	if len(candidates) > torrentFilesPerPoll {
		candidates = candidates[:torrentFilesPerPoll]
	}
	type result struct {
		hash  string
		files []qbittorrent.TorrentFile
		err   error
	}
	results := make([]result, len(candidates))
	sem := make(chan struct{}, torrentFilesConcurrency)
	var wg sync.WaitGroup
	for i, hash := range candidates {
		wg.Add(1)
		sem <- struct{}{}
		go func() {
			defer wg.Done()
			defer func() { <-sem }()
			files, err := w.client.Files(ctx, hash)
			results[i] = result{hash: hash, files: files, err: err}
		}()
	}
	wg.Wait()

	var events []fileEvent
	for _, r := range results {
		if r.err != nil {
			if ctx.Err() == nil {
				w.logger.Debug("Failed to fetch torrent files", zap.String("torrent_id", r.hash), zap.Error(r.err))
			}
			continue
		}
		old := next.Torrents[r.hash]
		cp := *old
		cp.Files = r.files
		cp.FilesSyncedAt = now
		next.Torrents[r.hash] = &cp
		if old.Files != nil {
			oldProgress := make(map[int]float64, len(old.Files))
			for _, f := range old.Files {
				oldProgress[f.Index] = f.Progress
			}
			for _, f := range r.files {
				if p, ok := oldProgress[f.Index]; ok && p < 1 && f.Progress >= 1 {
					events = append(events, fileEvent{torrent: r.hash, file: f})
				}
			}
		}
		w.persistFiles(ctx, &cp, old.Files)
	}
	return events
}

// persistFiles writes the files of a torrent: the first time in this process, the structure
// from the archived .torrent (fetched from qBittorrent and archived when missing); then only
// the changed priorities and progress.
func (w *TorrentSyncWorker) persistFiles(ctx context.Context, lt *LiveTorrent, oldFiles []qbittorrent.TorrentFile) {
	if lt.DBID == 0 {
		return
	}
	hash := lt.ID()
	if !w.structureSaved[hash] {
		meta, err := w.ensureArchive(ctx, lt)
		if err != nil {
			w.logger.Debug("Torrent archive not available", zap.String("torrent_id", hash), zap.Error(err))
		}
		rows := torrentFileRows(lt.Files, meta)
		if err := w.ti.torrentRepo.UpsertFiles(lt.DBID, rows); err != nil {
			w.logger.Error("Failed to save torrent files", zap.String("torrent_id", hash), zap.Error(err))
			return
		}
		w.structureSaved[hash] = meta != nil
		return
	}
	oldByIndex := make(map[int]qbittorrent.TorrentFile, len(oldFiles))
	for _, f := range oldFiles {
		oldByIndex[f.Index] = f
	}
	var states []data.TorrentFileState
	for _, f := range lt.Files {
		if o, ok := oldByIndex[f.Index]; ok && o.Priority == f.Priority && o.Progress == f.Progress {
			continue
		}
		states = append(states, data.TorrentFileState{FileIndex: f.Index, Priority: f.Priority, Progress: f.Progress})
	}
	if err := w.ti.torrentRepo.UpdateFileStates(lt.DBID, states); err != nil {
		w.logger.Error("Failed to update torrent files", zap.String("torrent_id", hash), zap.Error(err))
	}
}

// ensureArchive returns the parsed archived .torrent of a torrent, exporting it from
// qBittorrent and archiving it when the database has none.
func (w *TorrentSyncWorker) ensureArchive(ctx context.Context, lt *LiveTorrent) (*torrentmeta.Torrent, error) {
	raw, err := w.ti.torrentRepo.GetMetainfo(lt.DBID)
	if err != nil {
		return nil, err
	}
	if raw == nil {
		raw, err = w.client.ExportTorrent(ctx, lt.ID())
		if err != nil {
			return nil, err
		}
		meta, err := torrentmeta.Parse(raw)
		if err != nil {
			return nil, err
		}
		if err := w.ti.torrentRepo.SaveMetainfo(lt.DBID, metaInfoOf(meta, raw)); err != nil {
			return nil, err
		}
		return meta, nil
	}
	return torrentmeta.Parse(raw)
}

// metaInfoOf is what the archive of a parsed .torrent tells.
func metaInfoOf(meta *torrentmeta.Torrent, raw []byte) data.TorrentMetaInfo {
	var created *time.Time
	if !meta.CreationDate.IsZero() {
		c := meta.CreationDate
		created = &c
	}
	return data.TorrentMetaInfo{
		InfoHashV1: meta.InfoHashV1, InfoHashV2: meta.InfoHashV2, Name: meta.Name, Metainfo: raw,
		Comment: meta.Comment, CreatedBy: meta.CreatedBy, CreationDate: created, IsPrivate: meta.Private,
		PieceLength: meta.PieceLength, TotalSize: meta.TotalSize, FileCount: len(meta.Files),
		TrackerHost: meta.MainTrackerHost(),
	}
}

// torrentFileRows builds the torrent_files rows: path, priority and progress from
// qBittorrent (the name on disk), offsets, pieces and pieces roots from the .torrent when
// known (joined by index).
func torrentFileRows(files []qbittorrent.TorrentFile, meta *torrentmeta.Torrent) []data.TorrentFile {
	var byIndex map[int]torrentmeta.File
	if meta != nil {
		byIndex = make(map[int]torrentmeta.File, len(meta.Files))
		for _, f := range meta.Files {
			byIndex[f.Index] = f
		}
	}
	rows := make([]data.TorrentFile, 0, len(files))
	for _, f := range files {
		row := data.TorrentFile{FileIndex: f.Index, Path: f.Name, Size: f.Size, Priority: f.Priority, Progress: f.Progress}
		if len(f.PieceRange) == 2 {
			row.FirstPiece, row.LastPiece = f.PieceRange[0], f.PieceRange[1]
		}
		if mf, ok := byIndex[f.Index]; ok {
			row.Offset, row.FirstPiece, row.LastPiece = mf.Offset, mf.FirstPiece, mf.LastPiece
			if mf.PiecesRoot != "" {
				root := mf.PiecesRoot
				row.PiecesRoot = &root
			}
		}
		rows = append(rows, row)
	}
	return rows
}

// syncStateOf is the database state of a live torrent.
func syncStateOf(lt *LiveTorrent) data.TorrentSyncState {
	i := lt.Info
	s := data.TorrentSyncState{
		TorrentID: i.Hash, InfoHashV1: i.InfohashV1, InfoHashV2: i.InfohashV2, Name: i.Name,
		Category: i.Category, Tags: i.TagList(), SavePath: i.SavePath, StoragePathID: lt.StoragePathID,
		State: i.State, Progress: i.Progress, Ratio: i.Ratio, Uploaded: i.Uploaded,
		Downloaded: i.Downloaded, SeedingTime: i.SeedingTime, TotalSize: i.TotalSize,
		IsPrivate: i.Private, TrackerHost: torrentmeta.TrackerHost(i.Tracker), Comment: i.Comment,
	}
	if i.CompletionOn > 0 {
		t := time.Unix(i.CompletionOn, 0)
		s.CompletedAt = &t
	}
	if i.AddedOn > 0 {
		t := time.Unix(i.AddedOn, 0)
		s.AddedAt = &t
	}
	return s
}

// persistDirtyFrom writes the live state of the changed torrents.
func (w *TorrentSyncWorker) persistDirtyFrom(snap *TorrentSnapshot, now time.Time) {
	w.lastPersist = now
	if len(w.dirty) == 0 {
		return
	}
	states := make([]data.TorrentSyncState, 0, len(w.dirty))
	for hash := range w.dirty {
		if lt, ok := snap.Torrents[hash]; ok {
			states = append(states, syncStateOf(lt))
		}
	}
	ids, err := w.ti.torrentRepo.UpsertSyncStates(states, now)
	if err != nil {
		w.logger.Error("Failed to save the torrent states", zap.Error(err))
		return
	}
	for id, dbID := range ids {
		w.dbIDs[id] = dbID
	}
	w.dirty = map[string]bool{}
}

// persistDirty writes the pending states from the last snapshot (worker stop).
func (w *TorrentSyncWorker) persistDirty(now time.Time) {
	if w.prev != nil {
		w.persistDirtyFrom(w.prev, now)
	}
}

// torrentLiveItem is the compact live state sent in torrent:updated (no path; the sizes go
// in a separate object needing files:view_size).
type torrentLiveItem struct {
	ID           uint     `json:"id"`
	TorrentID    string   `json:"torrent_id"`
	Name         string   `json:"name"`
	State        string   `json:"state"`
	Progress     float64  `json:"progress"`
	DlSpeed      int64    `json:"dlspeed"`
	UpSpeed      int64    `json:"upspeed"`
	Eta          int64    `json:"eta"`
	Ratio        float64  `json:"ratio"`
	NumSeeds     int64    `json:"num_seeds"`
	NumLeechs    int64    `json:"num_leechs"`
	Category     string   `json:"category"`
	Tags         []string `json:"tags"`
	SeedingTime  int64    `json:"seeding_time"`
	Availability float64  `json:"availability"`
	CompletionOn int64    `json:"completion_on"`
	size         torrentLiveSizes
}

// torrentLiveSizes are the byte counts of a torrent (files:view_size).
type torrentLiveSizes struct {
	Size       int64 `json:"size"`
	TotalSize  int64 `json:"total_size"`
	Downloaded int64 `json:"downloaded"`
	Uploaded   int64 `json:"uploaded"`
	AmountLeft int64 `json:"amount_left"`
}

func liveItemOf(lt *LiveTorrent) torrentLiveItem {
	i := lt.Info
	return torrentLiveItem{
		ID: lt.DBID, TorrentID: i.Hash, Name: i.Name, State: i.State, Progress: i.Progress,
		DlSpeed: i.DlSpeed, UpSpeed: i.UpSpeed, Eta: i.Eta, Ratio: i.Ratio, NumSeeds: i.NumSeeds,
		NumLeechs: i.NumLeechs, Category: i.Category, Tags: i.TagList(), SeedingTime: i.SeedingTime,
		Availability: i.Availability, CompletionOn: i.CompletionOn,
		size: torrentLiveSizes{Size: i.Size, TotalSize: i.TotalSize, Downloaded: i.Downloaded, Uploaded: i.Uploaded, AmountLeft: i.AmountLeft},
	}
}

func sameLiveItem(a, b torrentLiveItem) bool {
	if a.ID != b.ID || a.Name != b.Name || a.State != b.State || a.Progress != b.Progress ||
		a.DlSpeed != b.DlSpeed || a.UpSpeed != b.UpSpeed || a.Eta != b.Eta || a.Ratio != b.Ratio ||
		a.NumSeeds != b.NumSeeds || a.NumLeechs != b.NumLeechs || a.Category != b.Category ||
		a.SeedingTime != b.SeedingTime || a.Availability != b.Availability ||
		a.CompletionOn != b.CompletionOn || a.size != b.size || len(a.Tags) != len(b.Tags) {
		return false
	}
	for i := range a.Tags {
		if a.Tags[i] != b.Tags[i] {
			return false
		}
	}
	return true
}

// publish sends the live events and queues the hooks of one poll.
func (w *TorrentSyncWorker) publish(prev, next *TorrentSnapshot, removed []*LiveTorrent, fileEvents []fileEvent) {
	bus := w.ti.eventBus
	first := !w.initialized

	var updated []torrentLiveItem
	for hash, lt := range next.Torrents {
		item := liveItemOf(lt)
		if last, ok := w.lastSSE[hash]; ok && sameLiveItem(last, item) {
			continue
		}
		w.lastSSE[hash] = item
		updated = append(updated, item)
	}

	for hash, lt := range next.Torrents {
		old, had := prev.Torrents[hash]
		if !had {
			if !first || !w.presentInDB[hash] {
				w.enqueue(torrentHookEvent{kind: "added", torrent: lt})
				if !first && bus != nil {
					bus.Publish(SceneEvent{Type: TorrentAddedEvent, Data: map[string]any{"id": lt.DBID, "torrent_id": hash, "name": lt.Info.Name}})
				}
			}
			continue
		}
		if old.Info.State != lt.Info.State {
			w.enqueue(torrentHookEvent{kind: "state_changed", torrent: lt, oldState: old.Info.State})
		}
		if old.Info.Progress < 1 && lt.Info.Progress >= 1 {
			w.enqueue(torrentHookEvent{kind: "completed", torrent: lt})
			if bus != nil {
				bus.Publish(SceneEvent{Type: TorrentCompletedEvent, Data: map[string]any{"id": lt.DBID, "torrent_id": hash, "name": lt.Info.Name}})
			}
		}
	}
	for _, fe := range fileEvents {
		if lt, ok := next.Torrents[fe.torrent]; ok {
			w.enqueue(torrentHookEvent{kind: "file_completed", torrent: lt, file: fe.file})
		}
	}
	for _, lt := range removed {
		w.enqueue(torrentHookEvent{kind: "removed", torrent: lt})
		if bus != nil {
			bus.Publish(SceneEvent{Type: TorrentRemovedEvent, Data: map[string]any{"id": lt.DBID, "torrent_id": lt.ID()}})
		}
	}
	for hash := range w.presentInDB {
		if _, ok := next.Torrents[hash]; !ok {
			delete(w.presentInDB, hash)
		}
	}
	for hash := range next.Torrents {
		w.presentInDB[hash] = true
	}

	if bus != nil && !first {
		if len(updated) > torrentSSEMaxItems {
			bus.Publish(SceneEvent{Type: TorrentResyncEvent})
		} else if len(updated) > 0 {
			sort.Slice(updated, func(i, j int) bool { return updated[i].TorrentID < updated[j].TorrentID })
			sizes := make(map[string]torrentLiveSizes, len(updated))
			for _, it := range updated {
				sizes[it.TorrentID] = it.size
			}
			bus.Publish(SceneEvent{Type: TorrentUpdatedEvent, Data: map[string]any{"torrents": updated, "sizes": sizes}})
		}
	}
	if bus != nil {
		s := next.Server
		transfer := map[string]any{
			"dl_speed": s.DlInfoSpeed, "up_speed": s.UpInfoSpeed, "dl_limit": s.DlRateLimit,
			"up_limit": s.UpRateLimit, "alt_speed": s.UseAltSpeedLimits, "free_space": s.FreeSpaceOnDisk,
			"connection_status": s.ConnectionStatus,
		}
		if !sameTransfer(w.lastTransfer, transfer) {
			w.lastTransfer = transfer
			bus.Publish(SceneEvent{Type: TorrentTransferEvent, Data: transfer})
		}
	}
	if w.ti.hooks.hasSyncHooks() {
		w.enqueue(torrentHookEvent{kind: "sync", snapshot: next})
	}
}

func sameTransfer(a, b map[string]any) bool {
	if len(a) != len(b) {
		return false
	}
	for k, v := range a {
		if b[k] != v {
			return false
		}
	}
	return true
}

// enqueue queues a hook event (blocks when the queue is full: back pressure on the sync).
func (w *TorrentSyncWorker) enqueue(ev torrentHookEvent) {
	if w.hookCh == nil {
		return
	}
	select {
	case w.hookCh <- ev:
	case <-w.ctx.Done():
	}
}
