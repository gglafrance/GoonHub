package core

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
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
	// torrentFilesPerPoll bounds the refreshes of the files of changing torrents in one
	// poll (torrentFilesPerPollBusy while qBittorrent is busy). They run one at a time: the
	// limiter gives the background a single slot anyway.
	torrentFilesPerPoll     = 24
	torrentFilesPerPollBusy = 2
	// Backfill: the first read of the files (and the archive) of torrents never read, done
	// only while qBittorrent answers quickly (average latency under
	// torrentBackfillMaxLatency, not busy), at most torrentBackfillPerPoll torrents and
	// torrentBackfillFileBudget files per poll (a large torrent costs qBittorrent more).
	torrentBackfillPerPoll    = 2
	torrentBackfillFileBudget = 4000
	torrentBackfillMaxLatency = 500 * time.Millisecond
	// Adaptive polling: the interval is at least torrentPollLatencyFactor times the
	// latency of the last sync/maindata, up to torrentMaxPollInterval. A wake-up (after an
	// action) waits at least torrentWakeLatencyFactor times that latency after the last poll.
	torrentPollLatencyFactor = 5
	torrentWakeLatencyFactor = 2
	torrentMaxPollInterval   = 60 * time.Second
	// torrentExportRetry is the wait before exporting again a torrent whose export failed.
	torrentExportRetry = 10 * time.Minute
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
	// staleRows are the torrents whose row was changed by something else than the worker
	staleRows map[string]bool

	// loop state (worker goroutine only)
	rid         int64
	raw         map[string]map[string]json.RawMessage
	rawServer   map[string]json.RawMessage
	categories  map[string]qbittorrent.Category
	tags        map[string]bool
	trackers    map[string][]string
	prev        *TorrentSnapshot
	initialized bool
	dbIDs       map[string]uint
	presentInDB map[string]bool
	dirty       map[string]bool
	// saved is the state of each torrent in the database: a torrent whose state did not
	// change (peers, speeds and other live values are not stored) is not written again
	saved          map[string]data.TorrentSyncState
	lastPersist    time.Time
	structureSaved map[string]bool
	lastSSE        map[string]torrentLiveItem
	lastTransfer   map[string]any
	hookCh         chan torrentHookEvent
	ctx            context.Context
	connected      bool
	// mainDataLatency is the duration of the last sync/maindata (adaptive polling)
	mainDataLatency time.Duration
	// seed: files stored in the database by qBittorrent id, given to the torrents at their
	// first sight after a start (then dropped); storedProgress/storedFileCount: the stored
	// progress and file count of the known torrents
	seed            map[string][]qbittorrent.TorrentFile
	storedProgress  map[string]float64
	storedFileCount map[string]int
	exportFailedAt  map[string]time.Time
	// load returns the load of the client (tests replace it)
	load func() qbittorrent.Load
}

func newTorrentSyncWorker(ti *TorrentIntegration, client qbittorrent.Client, interval time.Duration) *TorrentSyncWorker {
	if interval < 500*time.Millisecond {
		interval = 2 * time.Second
	}
	return &TorrentSyncWorker{
		ti:              ti,
		client:          client,
		interval:        interval,
		logger:          ti.logger.With(zap.String("worker", "torrent_sync")),
		wake:            make(chan struct{}, 1),
		staleFiles:      map[string]bool{},
		staleRows:       map[string]bool{},
		raw:             map[string]map[string]json.RawMessage{},
		rawServer:       map[string]json.RawMessage{},
		categories:      map[string]qbittorrent.Category{},
		tags:            map[string]bool{},
		trackers:        map[string][]string{},
		prev:            emptySnapshot(),
		dbIDs:           map[string]uint{},
		presentInDB:     map[string]bool{},
		dirty:           map[string]bool{},
		saved:           map[string]data.TorrentSyncState{},
		structureSaved:  map[string]bool{},
		lastSSE:         map[string]torrentLiveItem{},
		seed:            map[string][]qbittorrent.TorrentFile{},
		storedProgress:  map[string]float64{},
		storedFileCount: map[string]int{},
		exportFailedAt:  map[string]time.Time{},
		load:            ti.Load,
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

// markRowStale tells that the row of a torrent was written by something else: its next live
// state is saved even if it did not change.
func (w *TorrentSyncWorker) markRowStale(torrentID string) {
	w.staleMu.Lock()
	w.staleRows[torrentID] = true
	w.staleMu.Unlock()
}

// dropStaleRows forgets the saved state of the torrents marked by markRowStale.
func (w *TorrentSyncWorker) dropStaleRows() {
	w.staleMu.Lock()
	defer w.staleMu.Unlock()
	for id := range w.staleRows {
		delete(w.saved, id)
	}
	clear(w.staleRows)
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

	w.loadStored()

	failures := 0
	for {
		var wait time.Duration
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
			wait = w.effectiveInterval()
			w.ti.pollInterval.Store(int64(wait / time.Millisecond))
			w.ti.noteLoad()
		}
		w.sleep(ctx, wait)
		if ctx.Err() != nil {
			break
		}
	}
	// last write of the live state
	w.persistDirty(time.Now())
}

// loadStored reads the known torrents and the stored files of those whose structure is
// archived: after a restart their files are not read from qBittorrent again unless they
// change (docs/TORRENTS.md, "Load on qBittorrent").
func (w *TorrentSyncWorker) loadStored() {
	rows, err := w.ti.torrentRepo.List(true)
	if err != nil {
		w.logger.Error("Failed to load the known torrents", zap.Error(err))
		return
	}
	byDBID := make(map[uint]string, len(rows))
	for _, r := range rows {
		w.dbIDs[r.TorrentID] = r.ID
		byDBID[r.ID] = r.TorrentID
		w.storedProgress[r.TorrentID] = r.Progress
		w.storedFileCount[r.TorrentID] = r.FileCount
		if r.RemovedFromClientAt == nil {
			w.presentInDB[r.TorrentID] = true
			w.saved[r.TorrentID] = storedSyncState(&r)
		}
	}
	stored, err := w.ti.torrentRepo.ListStructuredFiles()
	if err != nil {
		w.logger.Error("Failed to load the stored torrent files", zap.Error(err))
		return
	}
	files := 0
	for dbID, rows := range stored {
		hash, ok := byDBID[dbID]
		if !ok || len(rows) == 0 {
			continue
		}
		out := make([]qbittorrent.TorrentFile, len(rows))
		for i, r := range rows {
			out[i] = qbittorrent.TorrentFile{Index: r.FileIndex, Name: r.Path, Size: r.Size, Priority: r.Priority,
				Progress: r.Progress, PieceRange: []int{r.FirstPiece, r.LastPiece}}
		}
		w.seed[hash] = out
		files += len(out)
	}
	if len(w.seed) > 0 {
		w.logger.Info("Torrent files loaded from the database", zap.Int("torrents", len(w.seed)), zap.Int("files", files))
	}
}

// effectiveInterval is the wait before the next poll: the configured interval, or more when
// sync/maindata is slow (torrentPollLatencyFactor times its latency, capped).
func (w *TorrentSyncWorker) effectiveInterval() time.Duration {
	return adaptiveInterval(w.interval, w.mainDataLatency)
}

// adaptiveInterval is max(interval, torrentPollLatencyFactor x latency), capped at
// torrentMaxPollInterval (or the interval when longer).
func adaptiveInterval(interval, latency time.Duration) time.Duration {
	d := max(interval, time.Duration(torrentPollLatencyFactor)*latency)
	return min(d, max(interval, torrentMaxPollInterval))
}

// sleep waits until the next poll: wait, or earlier on a wake-up (an action asked for a
// sync), but never sooner than torrentWakeLatencyFactor times the last maindata latency
// after the last poll (a slow qBittorrent is not asked again at once).
func (w *TorrentSyncWorker) sleep(ctx context.Context, wait time.Duration) {
	start := time.Now()
	due := start.Add(wait)
	timer := time.NewTimer(wait)
	defer timer.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-timer.C:
			return
		case <-w.wake:
			earliest := start.Add(min(wait, time.Duration(torrentWakeLatencyFactor)*w.mainDataLatency))
			if earliest.Before(due) {
				due = earliest
			}
			if !time.Now().Before(due) {
				return
			}
			if !timer.Stop() {
				<-timer.C
			}
			timer.Reset(time.Until(due))
		}
	}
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
	started := time.Now()
	md, err := w.client.MainData(ctx, w.rid)
	if err != nil {
		return err
	}
	w.mainDataLatency = time.Since(started)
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
		seeded := false
		if had {
			lt.Files, lt.FilesSyncedAt, lt.FilesLive = old.Files, old.FilesSyncedAt, old.FilesLive
		} else if files, ok := w.seed[hash]; ok {
			// first sight after a restart: the stored files, read again only if it changed
			delete(w.seed, hash)
			lt.Files = files
			w.structureSaved[hash] = true
			seeded = true
		}
		next.Torrents[hash] = lt
		w.dirty[hash] = true
		refresh := stale[hash]
		if seeded {
			if !seededUnchanged(info, lt.Files, w.storedProgress[hash]) {
				// kept as an explicit request until read: an unchanged torrent does not come
				// back by itself when this poll's refresh budget is spent
				stale[hash] = true
				refresh = true
			}
		} else {
			refresh = refresh || needsFileRefresh(old, had, info, keys, now)
		}
		if info.HasMetadata && refresh {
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
					w.saved[s.TorrentID] = mergeSyncState(w.saved[s.TorrentID], s)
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
			delete(w.saved, lt.ID())
			delete(w.structureSaved, lt.ID())
			delete(w.lastSSE, lt.ID())
			delete(w.exportFailedAt, lt.ID())
		}
		if err := w.ti.torrentRepo.MarkRemoved(ids, now); err != nil {
			w.logger.Error("Failed to mark removed torrents", zap.Error(err))
		}
	}

	// files of the torrents that changed (incomplete ones first), bounded per poll, then the
	// backfill of those never read while qBittorrent is responsive
	fileEvents := w.syncFiles(ctx, next, fileCandidates, stale, now)
	pending := 0
	for _, lt := range next.Torrents {
		if lt.Files == nil && lt.Info.HasMetadata {
			pending++
		}
	}
	w.ti.filesPending.Store(int64(pending))
	if !w.initialized {
		w.seed = map[string][]qbittorrent.TorrentFile{} // torrents gone meanwhile
	}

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

// seededUnchanged reports whether the stored files of a torrent seen for the first time
// after a restart can be kept without reading them again: the torrent is complete and was
// complete when last written, its wanted size matches the stored priorities (a file
// selection changed in qBittorrent meanwhile changes it) and every wanted file is stored as
// complete (rows written while it was still downloading, e.g. when qBittorrent was too slow
// to answer the last reads, are stale: read again, which also imports those files).
func seededUnchanged(info qbittorrent.TorrentInfo, files []qbittorrent.TorrentFile, storedProgress float64) bool {
	if info.Progress < 1 || storedProgress < 1 {
		return false
	}
	var wanted int64
	for _, f := range files {
		if f.Priority > 0 {
			if f.Progress < 1 {
				return false
			}
			wanted += f.Size
		}
	}
	return wanted == info.Size
}

// fileEvent is a file that completed during a poll.
type fileEvent struct {
	torrent string
	file    qbittorrent.TorrentFile
}

// isRefresh reports whether a file candidate is a refresh (files known and changing, asked
// for explicitly, or an active download never read) rather than a backfill.
func isRefresh(lt *LiveTorrent, stale bool) bool {
	return stale || lt.Files != nil || (lt.Info.Progress < 1 && !lt.Stopped())
}

// splitFileCandidates sorts the candidates into the refreshes and the backfill (torrents
// never read), each with the incomplete torrents first, then known files before first
// reads, then the newest first.
func splitFileCandidates(snap *TorrentSnapshot, candidates []string, stale map[string]bool) (refresh, backfill []string) {
	for _, h := range candidates {
		if isRefresh(snap.Torrents[h], stale[h]) {
			refresh = append(refresh, h)
		} else {
			backfill = append(backfill, h)
		}
	}
	order := func(list []string) {
		sort.SliceStable(list, func(i, j int) bool {
			a, b := snap.Torrents[list[i]], snap.Torrents[list[j]]
			ai, bi := a.Info.Progress < 1, b.Info.Progress < 1
			if ai != bi {
				return ai
			}
			af, bf := a.Files != nil, b.Files != nil
			if af != bf {
				return af // refreshes before first fetches
			}
			if a.Info.AddedOn != b.Info.AddedOn {
				return a.Info.AddedOn > b.Info.AddedOn
			}
			return list[i] < list[j]
		})
	}
	order(refresh)
	order(backfill)
	return refresh, backfill
}

// backfillAllowed reports whether qBittorrent answers quickly enough for the backfill.
func backfillAllowed(load qbittorrent.Load) bool {
	return !load.Busy && load.QueuedInteractive == 0 && load.LatencyMS < torrentBackfillMaxLatency.Milliseconds()
}

// syncFiles reads the files of the candidates: first the refreshes (changing torrents, up
// to torrentFilesPerPoll, fewer while qBittorrent is busy), then the backfill (torrents
// never read, within its budget and only while qBittorrent is responsive), one request at a
// time. The files go to next (copies) and to the database.
func (w *TorrentSyncWorker) syncFiles(ctx context.Context, next *TorrentSnapshot, candidates []string, stale map[string]bool, now time.Time) []fileEvent {
	if len(candidates) == 0 {
		return nil
	}
	refresh, backfill := splitFileCandidates(next, candidates, stale)
	limit := torrentFilesPerPoll
	if w.load().Busy {
		limit = torrentFilesPerPollBusy
	}
	var events []fileEvent
	for i, hash := range refresh {
		if i >= limit || ctx.Err() != nil {
			// not read this time: the explicit requests are kept for the next poll (the
			// changed torrents come back by themselves: their files are older)
			for _, h := range refresh[i:] {
				if stale[h] {
					w.markStaleQuiet(h)
				}
			}
			break
		}
		events = append(events, w.fetchFiles(ctx, next, hash, now)...)
	}
	spent, done := 0, 0
	for _, hash := range backfill {
		if done >= torrentBackfillPerPoll || ctx.Err() != nil || !backfillAllowed(w.load()) {
			break
		}
		if n := w.storedFileCount[hash]; spent > 0 && spent+n > torrentBackfillFileBudget {
			break
		}
		w.fetchFiles(ctx, next, hash, now)
		if lt := next.Torrents[hash]; lt.Files != nil {
			spent += len(lt.Files)
		}
		done++
	}
	return events
}

// markStaleQuiet marks the files of a torrent stale without waking the worker.
func (w *TorrentSyncWorker) markStaleQuiet(torrentID string) {
	w.staleMu.Lock()
	w.staleFiles[torrentID] = true
	w.staleMu.Unlock()
}

// fetchFiles reads the files of one torrent, stores them in next and the database, and
// returns the files that completed since the last read. After files seeded from the
// database, a wanted file stored as incomplete and now complete fires the hook too: it
// completed while GoonHub was not looking (stopped, or qBittorrent too slow to answer), and
// its import is still due (imports are idempotent).
func (w *TorrentSyncWorker) fetchFiles(ctx context.Context, next *TorrentSnapshot, hash string, now time.Time) []fileEvent {
	files, err := w.client.Files(ctx, hash)
	if err != nil {
		if ctx.Err() == nil {
			w.logger.Debug("Failed to fetch torrent files", zap.String("torrent_id", hash), zap.Error(err))
		}
		return nil
	}
	old := next.Torrents[hash]
	cp := *old
	cp.Files = files
	cp.FilesSyncedAt = now
	cp.FilesLive = true
	next.Torrents[hash] = &cp
	var events []fileEvent
	if old.Files != nil {
		oldProgress := make(map[int]float64, len(old.Files))
		for _, f := range old.Files {
			oldProgress[f.Index] = f.Progress
		}
		for _, f := range files {
			if p, ok := oldProgress[f.Index]; ok && p < 1 && f.Progress >= 1 {
				events = append(events, fileEvent{torrent: hash, file: f})
			}
		}
	}
	w.persistFiles(ctx, &cp, old.Files)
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
		var meta *torrentmeta.Torrent
		v2Skipped := false
		if at, failed := w.exportFailedAt[hash]; !failed || time.Since(at) >= torrentExportRetry {
			var err error
			meta, err = w.ensureArchive(ctx, lt)
			if errors.Is(err, errV2ExportSkipped) {
				v2Skipped = true
			} else if err != nil {
				w.exportFailedAt[hash] = time.Now()
				w.logger.Debug("Torrent archive not available", zap.String("torrent_id", hash), zap.Error(err))
			} else {
				delete(w.exportFailedAt, hash)
			}
		}
		rows := torrentFileRows(lt.Files, meta)
		if err := w.ti.torrentRepo.UpsertFiles(lt.DBID, rows); err != nil {
			w.logger.Error("Failed to save torrent files", zap.String("torrent_id", hash), zap.Error(err))
			return
		}
		// a v2 or hybrid torrent keeps the structure read from torrents/files (no archive)
		w.structureSaved[hash] = meta != nil || v2Skipped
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
// qBittorrent and archiving it when the database has none. A v2 or hybrid torrent is never
// exported automatically (errV2ExportSkipped): see exportIsExpensive.
func (w *TorrentSyncWorker) ensureArchive(ctx context.Context, lt *LiveTorrent) (*torrentmeta.Torrent, error) {
	raw, err := w.ti.torrentRepo.GetMetainfo(lt.DBID)
	if err != nil {
		return nil, err
	}
	if raw == nil {
		if exportIsExpensive(lt.Info) {
			return nil, errV2ExportSkipped
		}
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
		w.markRowStale(lt.ID())
		return meta, nil
	}
	return torrentmeta.Parse(raw)
}

// errV2ExportSkipped: the .torrent of a v2 or hybrid torrent is not exported from
// qBittorrent (exportIsExpensive); its files come from torrents/files only.
var errV2ExportSkipped = errors.New("v2 or hybrid torrent: not exported from qBittorrent")

// exportIsExpensive reports whether exporting the .torrent of a torrent from qBittorrent
// would freeze it: for a v2 or hybrid torrent (a v2 info hash), qBittorrent 5 rebuilds the
// merkle trees (SHA-256 of every piece layer) on its main thread, measured in production as
// minutes of 100% CPU during which the WebAPI and the WebUI answer nothing.
func exportIsExpensive(info qbittorrent.TorrentInfo) bool {
	return info.InfohashV2 != ""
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

// storedSyncState is the state held by a row.
func storedSyncState(r *data.Torrent) data.TorrentSyncState {
	return data.TorrentSyncState{
		TorrentID: r.TorrentID, InfoHashV1: r.InfoHashV1, InfoHashV2: r.InfoHashV2, Name: r.Name,
		Category: r.Category, Tags: r.Tags, SavePath: r.SavePath, StoragePathID: r.StoragePathID,
		State: r.State, Progress: r.Progress, Ratio: r.Ratio, Uploaded: r.Uploaded,
		Downloaded: r.Downloaded, SeedingTime: r.SeedingTime, TotalSize: r.TotalSize,
		IsPrivate: r.IsPrivate, TrackerHost: r.TrackerHost, Comment: r.Comment,
		CompletedAt: r.CompletedAt, AddedAt: r.AddedAt,
	}
}

// mergeSyncState is what a row holding stored contains once next is written by
// UpsertSyncStates, which keeps the stored value where next has none: a value of the row
// missing from stored (never read) changes nothing to what writing next would do.
func mergeSyncState(stored, next data.TorrentSyncState) data.TorrentSyncState {
	if next.InfoHashV1 == "" {
		next.InfoHashV1 = stored.InfoHashV1
	}
	if next.InfoHashV2 == "" {
		next.InfoHashV2 = stored.InfoHashV2
	}
	if next.TotalSize <= 0 {
		next.TotalSize = stored.TotalSize
	}
	if next.TrackerHost == "" {
		next.TrackerHost = stored.TrackerHost
	}
	if next.Comment == "" {
		next.Comment = stored.Comment
	}
	if next.AddedAt == nil {
		next.AddedAt = stored.AddedAt
	}
	next.IsPrivate = next.IsPrivate || stored.IsPrivate
	next.Progress = min(max(next.Progress, 0), 1)
	return next
}

func sameSyncState(a, b data.TorrentSyncState) bool {
	return a.TorrentID == b.TorrentID && a.InfoHashV1 == b.InfoHashV1 && a.InfoHashV2 == b.InfoHashV2 &&
		a.Name == b.Name && a.Category == b.Category && slices.Equal(a.Tags, b.Tags) && a.SavePath == b.SavePath &&
		samePointed(a.StoragePathID, b.StoragePathID) && a.State == b.State && a.Progress == b.Progress &&
		a.Ratio == b.Ratio && a.Uploaded == b.Uploaded && a.Downloaded == b.Downloaded &&
		a.SeedingTime == b.SeedingTime && a.TotalSize == b.TotalSize && a.IsPrivate == b.IsPrivate &&
		a.TrackerHost == b.TrackerHost && a.Comment == b.Comment &&
		sameInstant(a.CompletedAt, b.CompletedAt) && sameInstant(a.AddedAt, b.AddedAt)
}

func samePointed(a, b *uint) bool {
	return a == b || (a != nil && b != nil && *a == *b)
}

func sameInstant(a, b *time.Time) bool {
	return a == b || (a != nil && b != nil && a.Equal(*b))
}

// persistDirtyFrom writes the live state of the torrents whose stored state changed.
func (w *TorrentSyncWorker) persistDirtyFrom(snap *TorrentSnapshot, now time.Time) {
	w.lastPersist = now
	if len(w.dirty) == 0 {
		return
	}
	w.dropStaleRows()
	var states []data.TorrentSyncState
	for hash := range w.dirty {
		lt, ok := snap.Torrents[hash]
		if !ok {
			continue
		}
		state := syncStateOf(lt)
		if stored, ok := w.saved[hash]; ok && sameSyncState(stored, mergeSyncState(stored, state)) {
			continue
		}
		states = append(states, state)
	}
	if len(states) == 0 {
		w.dirty = map[string]bool{}
		return
	}
	ids, err := w.ti.torrentRepo.UpsertSyncStates(states, now)
	if err != nil {
		w.logger.Error("Failed to save the torrent states", zap.Error(err))
		return
	}
	for id, dbID := range ids {
		w.dbIDs[id] = dbID
	}
	for _, s := range states {
		w.saved[s.TorrentID] = mergeSyncState(w.saved[s.TorrentID], s)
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
