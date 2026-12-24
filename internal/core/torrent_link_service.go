package core

import (
	"context"
	"errors"
	"fmt"
	"os"
	"regexp"
	"sort"
	"strings"
	"sync"
	"time"

	"goonhub/internal/apperrors"
	"goonhub/internal/data"
	"goonhub/internal/infrastructure/qbittorrent"
	"goonhub/pkg/oshash"
	"goonhub/pkg/torrentmeta"

	"github.com/lib/pq"
	"go.uber.org/zap"
	"gorm.io/gorm"
)

// Limits of the link feature.
const (
	torrentLinkQueueSize      = 4096
	torrentLinkIOConcurrency  = 2 // files read at a time (the library is on NFS)
	torrentLinkMaxCandidates  = 8 // library files of the same size tried per torrent file
	torrentLinkSyncMinGap     = 2 * time.Minute
	torrentLinkSettingsTTL    = 30 * time.Second
	torrentInspectMatchTTL    = 30 * time.Minute
	torrentInspectBudget      = 20 * time.Second
	torrentImportRetry        = time.Minute
	torrentImportMaxAttempts  = 30
	torrentDeselectBatch      = 500
	torrentDeselectInterval   = 30 * time.Second
	torrentMaxImportExtension = 50
)

// States of a TorrentLinkTask: idle (none, or refused by a full queue), then queued by a request,
// running in the link worker, and done or failed. Only an idle or ended task leaves room for the
// next one (claimTask).
const (
	linkTaskIdle    = "idle"
	linkTaskQueued  = "queued"
	linkTaskRunning = "running"
	linkTaskDone    = "done"
	linkTaskFailed  = "failed"
)

// Kinds of a TorrentLinkTask
const (
	linkTaskKindLink   = "link"
	linkTaskKindVerify = "verify"
)

// Kinds of a linkJob
const (
	linkJobSync     = "sync" // the pass that follows a sync, not a task
	linkJobRun      = "run"
	linkJobVerify   = "verify"
	linkJobFinalize = "finalize" // end of an adoption
)

// TorrentLinkTask is the state of the last link or verify job of a torrent.
type TorrentLinkTask struct {
	State      string     `json:"state"` // idle, queued, running, done, failed
	Kind       string     `json:"kind"`  // link, verify
	Done       int        `json:"done"`
	Total      int        `json:"total"`
	Linked     int        `json:"linked"`
	Error      string     `json:"error,omitempty"`
	FinishedAt *time.Time `json:"finished_at,omitempty"`
}

// TorrentLibraryFile is one file of GET /torrents/:id/library.
type TorrentLibraryFile struct {
	Index        int        `json:"index"`
	Path         string     `json:"path"`
	Size         *int64     `json:"size,omitempty"`
	Progress     float64    `json:"progress"`
	Priority     int        `json:"priority"`
	SceneID      *uint      `json:"scene_id"`
	SceneTitle   *string    `json:"scene_title,omitempty"`
	SceneTrashed bool       `json:"scene_trashed,omitempty"`
	LinkMethod   *string    `json:"link_method"`
	LinkLevel    *string    `json:"link_level"`
	LinkedAt     *time.Time `json:"linked_at"`
	LinkedPath   *string    `json:"linked_path,omitempty"`
	IsCopy       bool       `json:"is_copy"`
	CheckedAt    *time.Time `json:"checked_at"`
}

// TorrentLibrarySummary counts the files of a torrent by link state.
type TorrentLibrarySummary struct {
	FileCount    int `json:"file_count"`
	Linked       int `json:"linked"`
	Unlinked     int `json:"unlinked"`
	VerifiedFull int `json:"verified_full"`
}

// TorrentLibrary is GET /torrents/:id/library.
type TorrentLibrary struct {
	Files       []TorrentLibraryFile   `json:"files"`
	Summary     TorrentLibrarySummary  `json:"summary"`
	Task        TorrentLinkTask        `json:"task"`
	Adoption    *TorrentAdoptionStatus `json:"adoption"`
	HasMetainfo bool                   `json:"has_metainfo"`
}

// TorrentLinkSettingsView is the API shape of the link settings.
type TorrentLinkSettingsView struct {
	AutoLink         bool                         `json:"auto_link"`
	AutoImport       bool                         `json:"auto_import"`
	ImportExtensions []string                     `json:"import_extensions"`
	DeletionSync     string                       `json:"deletion_sync"`
	Inheritance      data.TorrentInheritanceRules `json:"inheritance"`
	// response only
	DefaultExtensions []string `json:"default_extensions,omitempty"`
	Trackers          []string `json:"trackers,omitempty"`
}

// TorrentLinkImporter imports files into the library (ScanService.ImportFiles).
type TorrentLinkImporter interface {
	ImportFiles(ctx context.Context, paths []string, lookup ScanImportLookup) ([]ImportedFile, error)
}

// linkJob is one unit of work of the link worker.
type linkJob struct {
	kind        string // linkJob*
	torrentDBID uint
	hash        string
	deep        bool
	recheck     bool
	full        bool
	indexes     []int
}

// TorrentLinkService links torrent files to scenes (path, pieces, merkle root, oshash,
// manual), annotates the Add dialog, adopts existing files, imports completed downloads,
// applies the metadata inheritance and keeps qBittorrent in sync when GoonHub deletes files
// (docs/TORRENTS.md, "Linking, adoption and import"). It never writes a media file: library
// files are only opened for reading; the only qBittorrent calls that rename are the adoption
// renames of entries without data (see torrent_link_adopt.go).
type TorrentLinkService struct {
	integration *TorrentIntegration
	torrents    data.TorrentRepository
	repo        data.TorrentLinkRepository
	importer    TorrentLinkImporter
	editor      TorrentSceneEditor
	logger      *zap.Logger

	ioSem   chan struct{}
	jobs    chan linkJob
	imports chan importJob
	wake    chan struct{}
	now     func() time.Time
	// adoptSettle is how long a recheck may go unseen before the adoption is finalized
	adoptSettle time.Duration

	mu           sync.Mutex
	settings     *data.TorrentLinkSettings
	settingsAt   time.Time
	tasks        map[uint]*TorrentLinkTask
	queuedSync   map[uint]bool
	filesSeen    map[string]time.Time
	lastSyncLink map[string]time.Time
	// completeChecked: complete torrents already looked at by catchUpCompleted
	completeChecked map[string]bool
	inspectMatches  map[string]*inspectMatchEntry
	adoptions       map[string]*adoptionWatch
	adoptStatus     map[uint]*TorrentAdoptionStatus
	pendingAdopts   map[string]*adoptionPlanInternal
	backfill        TorrentBackfillStatus
	backfillStop    context.CancelFunc
	runCtx          context.Context
}

// NewTorrentLinkService creates the service and registers its hooks, inspect annotator,
// add mode, scene link lookup and background tasks.
func NewTorrentLinkService(integration *TorrentIntegration, torrents data.TorrentRepository, repo data.TorrentLinkRepository, importer TorrentLinkImporter, editor TorrentSceneEditor, guard *MediaFileGuard, logger *zap.Logger) *TorrentLinkService {
	if logger == nil {
		logger = zap.NewNop()
	}
	s := &TorrentLinkService{
		integration: integration, torrents: torrents, repo: repo, importer: importer, editor: editor,
		logger:  logger.With(zap.String("component", "torrent_link")),
		ioSem:   make(chan struct{}, torrentLinkIOConcurrency),
		jobs:    make(chan linkJob, torrentLinkQueueSize),
		imports: make(chan importJob, torrentLinkQueueSize),
		wake:    make(chan struct{}, 1),
		now:     time.Now, adoptSettle: 30 * time.Second,
		tasks: map[uint]*TorrentLinkTask{}, queuedSync: map[uint]bool{}, filesSeen: map[string]time.Time{},
		lastSyncLink: map[string]time.Time{}, completeChecked: map[string]bool{}, inspectMatches: map[string]*inspectMatchEntry{},
		adoptions: map[string]*adoptionWatch{}, adoptStatus: map[uint]*TorrentAdoptionStatus{},
		pendingAdopts: map[string]*adoptionPlanInternal{},
	}
	h := integration.Hooks()
	h.OnSync(s.onSync)
	h.OnStateChanged(s.onStateChanged)
	h.OnFileCompleted(s.onFileCompleted)
	h.OnTorrentCompleted(s.onTorrentCompleted)
	h.AddInspectAnnotator(s)
	h.RegisterAddMode(s.seedExistingMode())
	h.AddSceneLinkLookup(s.sceneLinks)
	h.AddBackgroundTask("torrent_link", s.runJobs)
	h.AddBackgroundTask("torrent_import", s.runImports)
	h.AddBackgroundTask("torrent_deselect", s.runDeselects)
	guard.AddListener(s)
	return s
}

// ---- settings ----

// currentSettings returns the cached settings (reloaded every 30 s).
func (s *TorrentLinkService) currentSettings() data.TorrentLinkSettings {
	s.mu.Lock()
	if s.settings != nil && s.now().Sub(s.settingsAt) < torrentLinkSettingsTTL {
		out := *s.settings
		s.mu.Unlock()
		return out
	}
	s.mu.Unlock()
	st, err := s.repo.GetSettings()
	if err != nil {
		s.logger.Warn("Failed to read the torrent link settings", zap.Error(err))
		st = &data.TorrentLinkSettings{AutoLink: true, AutoImport: true, ImportExtensions: data.DefaultTorrentImportExtensions, DeletionSync: data.TorrentDeletionSyncDeselect}
	}
	s.mu.Lock()
	s.settings, s.settingsAt = st, s.now()
	s.mu.Unlock()
	return *st
}

// GetSettings returns the link settings with the default extensions and the known tracker
// hosts (for the rule editor).
func (s *TorrentLinkService) GetSettings() (*TorrentLinkSettingsView, error) {
	st, err := s.repo.GetSettings()
	if err != nil {
		return nil, apperrors.NewInternalError("failed to read the link settings", err)
	}
	view := settingsView(st)
	view.DefaultExtensions = append([]string{}, data.DefaultTorrentImportExtensions...)
	view.Trackers = []string{}
	if rows, err := s.torrents.List(true); err == nil {
		seen := map[string]bool{}
		for _, r := range rows {
			if r.TrackerHost != "" && !seen[r.TrackerHost] {
				seen[r.TrackerHost] = true
				view.Trackers = append(view.Trackers, r.TrackerHost)
			}
		}
		sort.Strings(view.Trackers)
	}
	return view, nil
}

func settingsView(st *data.TorrentLinkSettings) *TorrentLinkSettingsView {
	rules := st.Inheritance
	if rules.TrackerRules == nil {
		rules.TrackerRules = []data.TorrentTrackerRule{}
	}
	return &TorrentLinkSettingsView{AutoLink: st.AutoLink, AutoImport: st.AutoImport,
		ImportExtensions: append([]string{}, st.ImportExtensions...), DeletionSync: st.DeletionSync, Inheritance: rules}
}

var extensionPattern = regexp.MustCompile(`^\.[a-z0-9]{1,10}$`)

// normalizeLinkSettings validates and cleans the settings of a PUT.
func normalizeLinkSettings(in TorrentLinkSettingsView) (*data.TorrentLinkSettings, error) {
	switch in.DeletionSync {
	case data.TorrentDeletionSyncOff, data.TorrentDeletionSyncDeselect, data.TorrentDeletionSyncDeselectStop:
	default:
		return nil, apperrors.NewValidationErrorWithField("deletion_sync", "deletion_sync must be off, deselect or deselect_stop")
	}
	exts := pq.StringArray{}
	seen := map[string]bool{}
	for _, e := range in.ImportExtensions {
		e = strings.ToLower(strings.TrimSpace(e))
		if e == "" {
			continue
		}
		if !strings.HasPrefix(e, ".") {
			e = "." + e
		}
		if !extensionPattern.MatchString(e) {
			return nil, apperrors.NewValidationErrorWithField("import_extensions", fmt.Sprintf("invalid extension %q", e))
		}
		if !seen[e] {
			seen[e] = true
			exts = append(exts, e)
		}
	}
	if len(exts) > torrentMaxImportExtension {
		return nil, apperrors.NewValidationErrorWithField("import_extensions", "too many extensions")
	}
	rules := in.Inheritance
	switch rules.TorrentName {
	case "":
		rules.TorrentName = data.TorrentNameOff
	case data.TorrentNameOff, data.TorrentNameTitle, data.TorrentNameDescription:
	default:
		return nil, apperrors.NewValidationErrorWithField("inheritance.torrent_name", "torrent_name must be off, title or description")
	}
	rules.TagPrefix = strings.TrimSpace(rules.TagPrefix)
	if len(rules.TagPrefix) > 50 {
		return nil, apperrors.NewValidationErrorWithField("inheritance.tag_prefix", "the tag prefix is too long")
	}
	if len(rules.TrackerRules) > 100 {
		return nil, apperrors.NewValidationErrorWithField("inheritance.tracker_rules", "too many tracker rules")
	}
	cleaned := make([]data.TorrentTrackerRule, 0, len(rules.TrackerRules))
	for _, r := range rules.TrackerRules {
		r.Host = strings.ToLower(strings.TrimSpace(r.Host))
		r.Studio = strings.TrimSpace(r.Studio)
		if r.Host == "" {
			return nil, apperrors.NewValidationErrorWithField("inheritance.tracker_rules", "a tracker rule needs a host")
		}
		var tags []string
		for _, t := range r.Tags {
			if t = strings.TrimSpace(t); t != "" {
				if len(t) > 100 {
					return nil, apperrors.NewValidationErrorWithField("inheritance.tracker_rules", "a tag is too long")
				}
				tags = append(tags, t)
			}
		}
		if tags == nil {
			tags = []string{}
		}
		r.Tags = tags
		if len(r.Studio) > 255 {
			return nil, apperrors.NewValidationErrorWithField("inheritance.tracker_rules", "a studio name is too long")
		}
		cleaned = append(cleaned, r)
	}
	rules.TrackerRules = cleaned
	return &data.TorrentLinkSettings{AutoLink: in.AutoLink, AutoImport: in.AutoImport, ImportExtensions: exts,
		DeletionSync: in.DeletionSync, Inheritance: rules}, nil
}

// SaveSettings validates and saves the link settings.
func (s *TorrentLinkService) SaveSettings(userID uint, in TorrentLinkSettingsView) (*TorrentLinkSettingsView, error) {
	st, err := normalizeLinkSettings(in)
	if err != nil {
		return nil, err
	}
	if userID != 0 {
		st.UpdatedBy = &userID
	}
	if err := s.repo.SaveSettings(st); err != nil {
		return nil, apperrors.NewInternalError("failed to save the link settings", err)
	}
	s.mu.Lock()
	s.settings, s.settingsAt = st, s.now()
	s.mu.Unlock()
	return s.GetSettings()
}

// ---- hooks ----

// onSync queues a path link pass for the torrents whose files changed, and watches the
// adoption rechecks. Short: the work is done by the link worker.
func (s *TorrentLinkService) onSync(_ context.Context, snap *TorrentSnapshot) {
	s.checkAdoptions(snap)
	s.catchUpCompleted(snap)
	if !s.currentSettings().AutoLink {
		return
	}
	now := s.now()
	var queue []linkJob
	s.mu.Lock()
	for hash, lt := range snap.Torrents {
		if lt.Files == nil || lt.DBID == 0 || s.queuedSync[lt.DBID] {
			continue
		}
		if seen, ok := s.filesSeen[hash]; ok && !lt.FilesSyncedAt.After(seen) {
			continue
		}
		if last, ok := s.lastSyncLink[hash]; ok && now.Sub(last) < torrentLinkSyncMinGap && !lt.Complete() {
			continue
		}
		s.filesSeen[hash], s.lastSyncLink[hash] = lt.FilesSyncedAt, now
		s.queuedSync[lt.DBID] = true
		queue = append(queue, linkJob{kind: linkJobSync, torrentDBID: lt.DBID, hash: hash})
	}
	s.mu.Unlock()
	for _, j := range queue {
		if !s.enqueue(j) {
			s.mu.Lock()
			delete(s.queuedSync, j.torrentDBID)
			delete(s.filesSeen, j.hash)
			s.mu.Unlock()
		}
	}
}

func (s *TorrentLinkService) enqueue(j linkJob) bool {
	select {
	case s.jobs <- j:
		return true
	default:
		return false
	}
}

// runJobs is the link worker (background task, one goroutine while the integration runs).
func (s *TorrentLinkService) runJobs(ctx context.Context) {
	s.mu.Lock()
	s.runCtx = ctx
	s.mu.Unlock()
	defer func() {
		s.mu.Lock()
		if s.backfillStop != nil {
			s.backfillStop()
		}
		s.mu.Unlock()
	}()
	for {
		select {
		case <-ctx.Done():
			return
		case j := <-s.jobs:
			s.runJob(ctx, j)
		}
	}
}

func (s *TorrentLinkService) runJob(ctx context.Context, j linkJob) {
	switch j.kind {
	case linkJobSync:
		s.mu.Lock()
		delete(s.queuedSync, j.torrentDBID)
		s.mu.Unlock()
		if _, err := s.linkTorrent(ctx, j.torrentDBID, false, false, nil); err != nil && ctx.Err() == nil {
			s.logger.Debug("Torrent link pass failed", zap.Uint("torrent", j.torrentDBID), zap.Error(err))
		}
	case linkJobRun:
		s.setTask(j.torrentDBID, TorrentLinkTask{State: linkTaskRunning, Kind: linkTaskKindLink})
		counts := &linkCounts{}
		n, err := s.linkTorrent(ctx, j.torrentDBID, j.deep, j.recheck, counts)
		s.finishTask(j.torrentDBID, linkTaskKindLink, counts.checked, n, err)
	case linkJobVerify:
		s.runVerify(ctx, j)
	case linkJobFinalize:
		s.finalizeAdoption(ctx, j.hash)
	}
}

func (s *TorrentLinkService) setTask(id uint, t TorrentLinkTask) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.tasks[id] = &t
}

// claimTask records t as the task of a torrent, unless one is already queued or running: it then
// returns that one and false.
func (s *TorrentLinkService) claimTask(id uint, t TorrentLinkTask) (TorrentLinkTask, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if current, ok := s.tasks[id]; ok && (current.State == linkTaskQueued || current.State == linkTaskRunning) {
		return *current, false
	}
	s.tasks[id] = &t
	return t, true
}

func (s *TorrentLinkService) updateTask(id uint, fn func(t *TorrentLinkTask)) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if t, ok := s.tasks[id]; ok {
		fn(t)
	}
}

func (s *TorrentLinkService) finishTask(id uint, kind string, done, linked int, err error) {
	now := s.now()
	t := TorrentLinkTask{State: linkTaskDone, Kind: kind, Done: done, Total: done, Linked: linked, FinishedAt: &now}
	if err != nil {
		t.State, t.Error = linkTaskFailed, err.Error()
	}
	s.setTask(id, t)
}

func (s *TorrentLinkService) task(id uint) TorrentLinkTask {
	s.mu.Lock()
	defer s.mu.Unlock()
	if t, ok := s.tasks[id]; ok {
		return *t
	}
	return TorrentLinkTask{State: linkTaskIdle}
}

// ---- linking engine ----

// linkCounts counts the links made by method.
type linkCounts struct {
	checked    int
	path       int
	pieces     int
	piecesRoot int
	oshash     int
}

func (c *linkCounts) add(method string) {
	if c == nil {
		return
	}
	switch method {
	case data.TorrentLinkPath:
		c.path++
	case data.TorrentLinkPieces:
		c.pieces++
	case data.TorrentLinkPiecesRoot:
		c.piecesRoot++
	case data.TorrentLinkOshash:
		c.oshash++
	}
}

// torrentSavePath is the qBittorrent save path of a torrent (live, else the stored one).
func (s *TorrentLinkService) torrentSavePath(row *data.Torrent) string {
	if lt, ok := s.integration.Snapshot().Torrent(row.TorrentID); ok && lt.Info.SavePath != "" {
		return lt.Info.SavePath
	}
	return row.SavePath
}

// linkTorrent links the unlinked files of a torrent: by path, and when deep by oshash and
// sampled pieces against the library files of the same size. Returns the number linked.
func (s *TorrentLinkService) linkTorrent(ctx context.Context, torrentDBID uint, deep, recheck bool, counts *linkCounts) (int, error) {
	row, err := s.torrents.GetByID(torrentDBID)
	if err != nil {
		return 0, fmt.Errorf("failed to read the torrent: %w", err)
	}
	files, err := s.repo.ListLinkFiles(row.ID)
	if err != nil {
		return 0, err
	}
	var unlinked []data.TorrentLinkFile
	for _, f := range files {
		if f.SceneID == nil {
			unlinked = append(unlinked, f)
		}
	}
	if counts != nil {
		counts.checked += len(unlinked)
	}
	if len(unlinked) == 0 {
		return 0, nil
	}
	mapper := s.integration.Mapper()
	savePath := s.torrentSavePath(row)
	localOf := map[uint]string{}
	var paths []string
	for _, f := range unlinked {
		if local, _, ok := mapper.LocalFilePath(savePath, f.Path); ok {
			localOf[f.ID] = local
			paths = append(paths, local)
		}
	}
	var links []data.TorrentFileLink
	linkedIDs := map[uint]bool{}
	if len(paths) > 0 {
		known, err := s.repo.FindLibraryByPaths(paths)
		if err != nil {
			return 0, err
		}
		for _, f := range unlinked {
			lf, ok := known[localOf[f.ID]]
			if !ok || lf.Trashed || lf.Size != f.Size {
				continue
			}
			links = append(links, data.TorrentFileLink{FileID: f.ID, SceneID: lf.SceneID, Method: data.TorrentLinkPath, LinkedPath: lf.Path})
			linkedIDs[f.ID] = true
			counts.add(data.TorrentLinkPath)
		}
	}
	if deep {
		var rest []data.TorrentLinkFile
		for _, f := range unlinked {
			if !linkedIDs[f.ID] && f.Size > 0 && (recheck || f.LinkCheckedAt == nil) {
				rest = append(rest, f)
			}
		}
		deepLinks, checked, err := s.deepMatch(ctx, row, rest, localOf, counts)
		if err != nil {
			return 0, err
		}
		links = append(links, deepLinks...)
		if len(checked) > 0 {
			if err := s.repo.MarkChecked(checked, s.now()); err != nil {
				s.logger.Warn("Failed to record checked torrent files", zap.Error(err))
			}
		}
	}
	if err := s.repo.SetLinks(links); err != nil {
		return 0, err
	}
	if len(links) > 0 {
		s.logger.Info("Torrent files linked", zap.Uint("torrent", row.ID), zap.String("name", row.Name), zap.Int("linked", len(links)))
	}
	return len(links), nil
}

// loadMeta parses the archived .torrent of a torrent (nil when not archived yet).
func (s *TorrentLinkService) loadMeta(torrentDBID uint) (*torrentmeta.Torrent, error) {
	raw, err := s.torrents.GetMetainfo(torrentDBID)
	if err != nil {
		return nil, err
	}
	if raw == nil {
		return nil, nil
	}
	return torrentmeta.Parse(raw)
}

func metaFile(meta *torrentmeta.Torrent, index int) (torrentmeta.File, bool) {
	if meta == nil || index < 0 || index >= len(meta.Files) || meta.Files[index].Index != index {
		if meta != nil {
			for _, f := range meta.Files {
				if f.Index == index {
					return f, true
				}
			}
		}
		return torrentmeta.File{}, false
	}
	return meta.Files[index], true
}

// deepMatch tries oshash (the torrent's own complete local file) then sampled pieces (library
// files of the same size) on the given files. Returns the links and the ids of the files
// checked without result.
func (s *TorrentLinkService) deepMatch(ctx context.Context, row *data.Torrent, files []data.TorrentLinkFile, localOf map[uint]string, counts *linkCounts) ([]data.TorrentFileLink, []uint, error) {
	if len(files) == 0 {
		return nil, nil, nil
	}
	meta, err := s.loadMeta(row.ID)
	if err != nil {
		s.logger.Debug("Torrent archive unreadable", zap.Uint("torrent", row.ID), zap.Error(err))
	}
	sizes := make([]int64, 0, len(files))
	seen := map[int64]bool{}
	for _, f := range files {
		if !seen[f.Size] {
			seen[f.Size] = true
			sizes = append(sizes, f.Size)
		}
	}
	candidates, err := s.repo.FindLibraryBySizes(sizes)
	if err != nil {
		return nil, nil, err
	}
	bySize := map[int64][]data.LibraryFile{}
	for _, c := range candidates {
		bySize[c.Size] = append(bySize[c.Size], c)
	}
	var links []data.TorrentFileLink
	var checked []uint
	for _, f := range files {
		if err := ctx.Err(); err != nil {
			return nil, nil, err
		}
		if link, ok := s.matchOshash(f, localOf[f.ID]); ok {
			links = append(links, link)
			counts.add(link.Method)
			continue
		}
		mf, ok := metaFile(meta, f.FileIndex)
		if !ok || len(bySize[f.Size]) == 0 {
			checked = append(checked, f.ID)
			continue
		}
		link, found, err := s.matchPieces(ctx, meta, mf, f.ID, bySize[f.Size])
		if err != nil {
			return nil, nil, err
		}
		if found {
			links = append(links, link)
			counts.add(link.Method)
		} else {
			checked = append(checked, f.ID)
		}
	}
	return links, checked, nil
}

// matchOshash hashes the torrent's own local file when it is complete and looks the hash up
// in the library.
func (s *TorrentLinkService) matchOshash(f data.TorrentLinkFile, local string) (data.TorrentFileLink, bool) {
	if local == "" || f.Progress < 1 {
		return data.TorrentFileLink{}, false
	}
	info, err := os.Stat(local)
	if err != nil || !info.Mode().IsRegular() || info.Size() != f.Size {
		return data.TorrentFileLink{}, false
	}
	s.ioSem <- struct{}{}
	hash, err := oshash.FromFile(local)
	<-s.ioSem
	if err != nil {
		return data.TorrentFileLink{}, false
	}
	found, err := s.repo.FindLibraryByOshash(hash, f.Size)
	if err != nil || len(found) == 0 {
		return data.TorrentFileLink{}, false
	}
	return data.TorrentFileLink{FileID: f.ID, SceneID: found[0].SceneID, Method: data.TorrentLinkOshash, LinkedPath: found[0].Path}, true
}

// matchPieces verifies sampled pieces of the torrent file against library candidates.
func (s *TorrentLinkService) matchPieces(ctx context.Context, meta *torrentmeta.Torrent, mf torrentmeta.File, fileID uint, candidates []data.LibraryFile) (data.TorrentFileLink, bool, error) {
	for i, c := range candidates {
		if i >= torrentLinkMaxCandidates {
			break
		}
		res, err := s.verify(ctx, meta, mf, c.Path, false, nil)
		if err != nil {
			if ctx.Err() != nil {
				return data.TorrentFileLink{}, false, ctx.Err()
			}
			continue
		}
		if res.Match {
			level := res.Level
			return data.TorrentFileLink{FileID: fileID, SceneID: c.SceneID, Method: res.Method, Level: &level, LinkedPath: c.Path}, true, nil
		}
	}
	return data.TorrentFileLink{}, false, nil
}

// verify runs VerifyTorrentFile within the IO bound.
func (s *TorrentLinkService) verify(ctx context.Context, meta *torrentmeta.Torrent, f torrentmeta.File, path string, full bool, neighbour torrentNeighbourFunc) (TorrentVerifyResult, error) {
	select {
	case s.ioSem <- struct{}{}:
	case <-ctx.Done():
		return TorrentVerifyResult{}, ctx.Err()
	}
	defer func() { <-s.ioSem }()
	return VerifyTorrentFile(ctx, meta, f, path, full, neighbour)
}

// ---- API ----

// resolveTorrent reads a torrent row by database id.
func (s *TorrentLinkService) resolveTorrent(id uint) (*data.Torrent, error) {
	row, err := s.torrents.GetByID(id)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, apperrors.NewNotFoundError("torrent", id)
		}
		return nil, apperrors.NewInternalError("failed to read the torrent", err)
	}
	return row, nil
}

// Library returns the per-file link state of a torrent.
func (s *TorrentLinkService) Library(access *UserAccess, id uint) (*TorrentLibrary, error) {
	row, err := s.resolveTorrent(id)
	if err != nil {
		return nil, err
	}
	files, err := s.repo.ListLinkFiles(row.ID)
	if err != nil {
		return nil, apperrors.NewInternalError("failed to list the torrent files", err)
	}
	seeSize, seePaths, seeScenes := access.Has(PermFilesViewSize), access.Has(PermFilesViewPaths), access.Has(PermScenesView)
	out := &TorrentLibrary{Files: make([]TorrentLibraryFile, 0, len(files)), Task: s.task(row.ID), HasMetainfo: len(row.Metainfo) > 0}
	if !out.HasMetainfo {
		raw, _ := s.torrents.GetMetainfo(row.ID)
		out.HasMetainfo = raw != nil
	}
	for _, f := range files {
		it := libraryFileOf(f, seeSize, seePaths, seeScenes)
		out.Files = append(out.Files, it)
		out.Summary.FileCount++
		if f.SceneID != nil {
			out.Summary.Linked++
			if f.LinkLevel != nil && *f.LinkLevel == data.TorrentLinkLevelFull {
				out.Summary.VerifiedFull++
			}
		} else {
			out.Summary.Unlinked++
		}
	}
	out.Adoption = s.adoptionStatus(row.ID)
	return out, nil
}

func libraryFileOf(f data.TorrentLinkFile, seeSize, seePaths, seeScenes bool) TorrentLibraryFile {
	it := TorrentLibraryFile{Index: f.FileIndex, Path: f.Path, Progress: f.Progress, Priority: f.Priority, SceneID: f.SceneID,
		LinkMethod: f.LinkMethod, LinkLevel: f.LinkLevel, LinkedAt: f.LinkedAt, IsCopy: f.IsCopy, CheckedAt: f.LinkCheckedAt,
		SceneTrashed: f.SceneTrashed}
	if seeSize {
		it.Size = i64(f.Size)
	}
	if seePaths && f.LinkedPath != nil {
		p := *f.LinkedPath
		it.LinkedPath = &p
	}
	if seeScenes && f.SceneTitle != nil {
		t := *f.SceneTitle
		it.SceneTitle = &t
	}
	return it
}

// RunLink queues a link pass of a torrent (deep: oshash and sampled pieces too).
func (s *TorrentLinkService) RunLink(id uint, deep, recheck bool) (*TorrentLinkTask, error) {
	if _, err := s.integration.Client(); err != nil {
		return nil, err
	}
	row, err := s.resolveTorrent(id)
	if err != nil {
		return nil, err
	}
	if t, ok := s.claimTask(row.ID, TorrentLinkTask{State: linkTaskQueued, Kind: linkTaskKindLink}); !ok {
		return &t, nil
	}
	if !s.enqueue(linkJob{kind: linkJobRun, torrentDBID: row.ID, deep: deep, recheck: recheck}) {
		s.setTask(row.ID, TorrentLinkTask{State: linkTaskIdle})
		return nil, apperrors.NewConflictError("torrent", "the link queue is full, try again later")
	}
	t := s.task(row.ID)
	return &t, nil
}

// Verify queues a piece verification (sampled or full) of linked files of a torrent.
func (s *TorrentLinkService) Verify(id uint, indexes []int, level string) (*TorrentLinkTask, error) {
	if _, err := s.integration.Client(); err != nil {
		return nil, err
	}
	if level != data.TorrentLinkLevelSampled && level != data.TorrentLinkLevelFull {
		return nil, apperrors.NewValidationErrorWithField("level", "level must be sampled or full")
	}
	if len(indexes) == 0 || len(indexes) > 100000 {
		return nil, apperrors.NewValidationErrorWithField("indexes", "give the files to verify")
	}
	row, err := s.resolveTorrent(id)
	if err != nil {
		return nil, err
	}
	if _, ok := s.claimTask(row.ID, TorrentLinkTask{State: linkTaskQueued, Kind: linkTaskKindVerify, Total: len(indexes)}); !ok {
		return nil, apperrors.NewConflictError("torrent", "a link task of this torrent is already running")
	}
	if !s.enqueue(linkJob{kind: linkJobVerify, torrentDBID: row.ID, indexes: append([]int(nil), indexes...), full: level == data.TorrentLinkLevelFull}) {
		s.setTask(row.ID, TorrentLinkTask{State: linkTaskIdle})
		return nil, apperrors.NewConflictError("torrent", "the link queue is full, try again later")
	}
	t := s.task(row.ID)
	return &t, nil
}

// runVerify verifies the linked files of a verify job against their library files.
func (s *TorrentLinkService) runVerify(ctx context.Context, j linkJob) {
	id := j.torrentDBID
	s.updateTask(id, func(t *TorrentLinkTask) { t.State = linkTaskRunning })
	err := func() error {
		row, err := s.torrents.GetByID(id)
		if err != nil {
			return fmt.Errorf("failed to read the torrent: %w", err)
		}
		meta, err := s.loadMeta(id)
		if err != nil || meta == nil {
			return errors.New("the .torrent of this torrent is not archived yet")
		}
		files, err := s.repo.ListLinkFiles(id)
		if err != nil {
			return err
		}
		byIndex := map[int]data.TorrentLinkFile{}
		for _, f := range files {
			byIndex[f.FileIndex] = f
		}
		mapper := s.integration.Mapper()
		savePath := s.torrentSavePath(row)
		neighbour := func(index int) (string, bool) {
			f, ok := byIndex[index]
			if !ok {
				return "", false
			}
			if f.LinkedPath != nil {
				return *f.LinkedPath, true
			}
			local, _, ok := mapper.LocalFilePath(savePath, f.Path)
			return local, ok
		}
		var failures []string
		for _, idx := range j.indexes {
			if err := ctx.Err(); err != nil {
				return err
			}
			f, ok := byIndex[idx]
			mf, okMeta := metaFile(meta, idx)
			if !ok || !okMeta || f.SceneID == nil || f.LinkedPath == nil {
				s.updateTask(id, func(t *TorrentLinkTask) { t.Done++ })
				continue
			}
			res, err := s.verify(ctx, meta, mf, *f.LinkedPath, j.full, neighbour)
			switch {
			case err != nil:
				failures = append(failures, fmt.Sprintf("file %d: %v", idx, err))
			case res.Match:
				method := res.Method
				if f.LinkMethod != nil && *f.LinkMethod == data.TorrentLinkPath || f.LinkMethod != nil && *f.LinkMethod == data.TorrentLinkManual {
					method = *f.LinkMethod // keep how it was found; the level tells the verification
				}
				level := res.Level
				if err := s.repo.SetLinkLevel(f.ID, method, &level); err != nil {
					return err
				}
				s.updateTask(id, func(t *TorrentLinkTask) { t.Linked++ })
			default:
				failures = append(failures, fmt.Sprintf("file %d: %s", idx, res.Reason))
				if err := s.repo.SetLinkLevel(f.ID, *f.LinkMethod, nil); err != nil {
					return err
				}
			}
			s.updateTask(id, func(t *TorrentLinkTask) { t.Done++ })
		}
		if len(failures) > 0 {
			if len(failures) > 5 {
				failures = append(failures[:5], fmt.Sprintf("and %d more", len(failures)-5))
			}
			return fmt.Errorf("verification failed: %s", strings.Join(failures, "; "))
		}
		return nil
	}()
	now := s.now()
	s.updateTask(id, func(t *TorrentLinkTask) {
		t.State, t.FinishedAt = linkTaskDone, &now
		if err != nil {
			t.State, t.Error = linkTaskFailed, err.Error()
		}
	})
}

// LinkManual links a file of a torrent to a scene by hand.
func (s *TorrentLinkService) LinkManual(access *UserAccess, id uint, index int, sceneID uint) (*TorrentLibraryFile, error) {
	row, err := s.resolveTorrent(id)
	if err != nil {
		return nil, err
	}
	ok, err := s.repo.SceneExists(sceneID)
	if err != nil {
		return nil, apperrors.NewInternalError("failed to check the scene", err)
	}
	if !ok {
		return nil, apperrors.NewNotFoundError("scene", sceneID)
	}
	files, err := s.repo.ListLinkFiles(row.ID)
	if err != nil {
		return nil, apperrors.NewInternalError("failed to list the torrent files", err)
	}
	var target *data.TorrentLinkFile
	for i := range files {
		if files[i].FileIndex == index {
			target = &files[i]
		}
	}
	if target == nil {
		return nil, apperrors.NewValidationErrorWithField("index", "unknown file index")
	}
	// the linked path: the scene's file or copy with the same size (deletion sync finds the
	// torrent file by it), else the scene's main file
	linkedPath := ""
	if lib, err := s.repo.FindLibraryBySizes([]int64{target.Size}); err == nil {
		for _, l := range lib {
			if l.SceneID == sceneID {
				linkedPath = l.Path
				break
			}
		}
	}
	if err := s.repo.SetLinks([]data.TorrentFileLink{{FileID: target.ID, SceneID: sceneID, Method: data.TorrentLinkManual, LinkedPath: linkedPath}}); err != nil {
		return nil, apperrors.NewInternalError("failed to link the file", err)
	}
	files, err = s.repo.ListLinkFiles(row.ID)
	if err != nil {
		return nil, apperrors.NewInternalError("failed to list the torrent files", err)
	}
	for _, f := range files {
		if f.FileIndex == index {
			it := libraryFileOf(f, access.Has(PermFilesViewSize), access.Has(PermFilesViewPaths), access.Has(PermScenesView))
			return &it, nil
		}
	}
	return nil, apperrors.NewInternalError("the file disappeared", nil)
}

// Unlink removes the links of files of a torrent.
func (s *TorrentLinkService) Unlink(id uint, indexes []int) (int64, error) {
	if len(indexes) == 0 {
		return 0, apperrors.NewValidationErrorWithField("indexes", "give the files to unlink")
	}
	row, err := s.resolveTorrent(id)
	if err != nil {
		return 0, err
	}
	n, err := s.repo.ClearLinks(row.ID, indexes)
	if err != nil {
		return 0, apperrors.NewInternalError("failed to unlink the files", err)
	}
	return n, nil
}

// sceneLinks is the scene link lookup of the hooks (scene Source tab, other features).
func (s *TorrentLinkService) sceneLinks(_ context.Context, sceneID uint) ([]TorrentFileRef, error) {
	rows, err := s.repo.FilesOfScene(sceneID)
	if err != nil {
		return nil, err
	}
	out := make([]TorrentFileRef, 0, len(rows))
	for _, r := range rows {
		out = append(out, TorrentFileRef{TorrentDBID: r.TorrentDBID, TorrentID: r.TorrentID, FileIndex: r.FileIndex})
	}
	return out, nil
}

// clientOrNil returns the client, nil when the integration is disabled.
func (s *TorrentLinkService) clientOrNil() qbittorrent.Client {
	c, err := s.integration.Client()
	if err != nil {
		return nil
	}
	return c
}
