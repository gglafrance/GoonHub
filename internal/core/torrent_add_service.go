package core

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"sort"
	"strings"
	"sync"
	"time"

	"goonhub/internal/apperrors"
	"goonhub/internal/data"
	"goonhub/internal/infrastructure/qbittorrent"
	"goonhub/pkg/torrentmeta"

	"go.uber.org/zap"
)

// Limits of the Add dialog.
const (
	TorrentMaxFileBytes      = 16 << 20 // one .torrent
	TorrentMaxInspectItems   = 50       // torrents of one inspect
	torrentInspectTTL        = 30 * time.Minute
	torrentInspectCacheBytes = 128 << 20
	torrentAppearTimeout     = 20 * time.Second
	torrentPendingTTL        = 24 * time.Hour
)

// Built-in start modes of the Add dialog.
const (
	TorrentModeStart   = "start"
	TorrentModeStopped = "stopped"
)

// TorrentUpload is one uploaded .torrent file.
type TorrentUpload struct {
	Filename string
	Data     []byte
}

// TorrentInspectFile is one file of an inspected torrent.
type TorrentInspectFile struct {
	Index      int    `json:"index"`
	Path       string `json:"path"`
	Size       *int64 `json:"size,omitempty"`
	FirstPiece int    `json:"first_piece"`
	LastPiece  int    `json:"last_piece"`
}

// TorrentAnnotations are the badges of an inspected torrent.
type TorrentAnnotations struct {
	Torrent []TorrentAnnotation         `json:"torrent"`
	Files   map[int][]TorrentAnnotation `json:"files"`
}

// TorrentInspectItem is the result of inspecting one .torrent or magnet.
type TorrentInspectItem struct {
	// Token identifies the uploaded .torrent kept server side for the add (30 minutes)
	Token    string `json:"token,omitempty"`
	Source   string `json:"source"` // file, magnet
	Filename string `json:"filename,omitempty"`
	Magnet   string `json:"magnet,omitempty"`
	Error    string `json:"error,omitempty"`

	TorrentID    string     `json:"torrent_id,omitempty"`
	InfoHashV1   string     `json:"info_hash_v1,omitempty"`
	InfoHashV2   string     `json:"info_hash_v2,omitempty"`
	Name         string     `json:"name,omitempty"`
	Version      int        `json:"version,omitempty"`
	HasMetadata  bool       `json:"has_metadata"`
	TotalSize    *int64     `json:"total_size,omitempty"`
	PieceLength  int64      `json:"piece_length,omitempty"`
	FileCount    int        `json:"file_count"`
	Private      bool       `json:"private"`
	TrackerHost  string     `json:"tracker_host,omitempty"`
	Comment      string     `json:"comment,omitempty"`
	CreatedBy    string     `json:"created_by,omitempty"`
	CreationDate *time.Time `json:"creation_date,omitempty"`

	Files []TorrentInspectFile `json:"files"`
	// AlreadyInClient: qBittorrent has it (ExistingID is its torrents.id)
	AlreadyInClient bool               `json:"already_in_client"`
	ExistingID      uint               `json:"existing_id,omitempty"`
	Annotations     TorrentAnnotations `json:"annotations"`
}

// TorrentAddItem is one torrent of POST /torrents/add.
type TorrentAddItem struct {
	// Token of an inspected .torrent, or Magnet
	Token  string `json:"token"`
	Magnet string `json:"magnet"`
	// Selected file indexes (nil = every file; ignored for magnets)
	Selected []int `json:"selected"`
	// StoragePathID: where the data goes (nil = the default of the settings)
	StoragePathID *uint `json:"storage_path_id"`
	// Category (nil = the default of the settings, "" = none)
	Category *string  `json:"category"`
	Tags     []string `json:"tags"`
	// Mode: start (default), stopped, or a registered TorrentAddMode id
	Mode               string `json:"mode"`
	SequentialDownload bool   `json:"sequential_download"`
	FirstLastPiecePrio bool   `json:"first_last_piece_prio"`
}

// TorrentAddResult is the outcome of one item.
type TorrentAddResult struct {
	Token     string `json:"token,omitempty"`
	Magnet    string `json:"magnet,omitempty"`
	OK        bool   `json:"ok"`
	Error     string `json:"error,omitempty"`
	ID        uint   `json:"id,omitempty"`
	TorrentID string `json:"torrent_id,omitempty"`
	Name      string `json:"name,omitempty"`
}

// TorrentAddOptions is GET /torrents/add-options: what the Add dialog offers.
type TorrentAddOptions struct {
	StoragePaths         []TorrentStorageOption `json:"storage_paths"`
	DefaultStoragePathID *uint                  `json:"default_storage_path_id"`
	Categories           []qbittorrent.Category `json:"categories"`
	DefaultCategory      string                 `json:"default_category"`
	Tags                 []string               `json:"tags"`
	Modes                []TorrentAddMode       `json:"modes"`
}

// TorrentStorageOption is a storage path new torrents can go to.
type TorrentStorageOption struct {
	ID       uint   `json:"id"`
	Name     string `json:"name"`
	ReadOnly bool   `json:"read_only"`
	// files:view_paths
	Path     *string `json:"path,omitempty"`
	QbitPath *string `json:"qbit_path,omitempty"`
}

// inspectEntry is an uploaded .torrent waiting for its add.
type inspectEntry struct {
	userID  uint
	data    []byte
	meta    *torrentmeta.Torrent
	expires time.Time
}

// pendingMagnet is a magnet added to start once its metadata is received.
type pendingMagnet struct {
	userID  uint
	start   bool
	mode    string
	expires time.Time
}

// TorrentAddService inspects and adds torrents (the Add dialog). Torrents are always added
// with an explicit save path from the path mappings (manual mode, never automatic torrent
// management), stopped, then their file selection is applied, then they are started when
// asked.
type TorrentAddService struct {
	integration     *TorrentIntegration
	repo            data.TorrentRepository
	storagePathRepo data.StoragePathRepository
	logger          *zap.Logger

	mu         sync.Mutex
	cache      map[string]*inspectEntry
	cacheBytes int
	pending    map[string]pendingMagnet
	now        func() time.Time
	pollEvery  time.Duration
}

// NewTorrentAddService creates the service and registers its sync hook (magnets waiting for
// their metadata).
func NewTorrentAddService(integration *TorrentIntegration, repo data.TorrentRepository, storagePathRepo data.StoragePathRepository, logger *zap.Logger) *TorrentAddService {
	if logger == nil {
		logger = zap.NewNop()
	}
	s := &TorrentAddService{
		integration: integration, repo: repo, storagePathRepo: storagePathRepo,
		logger: logger.With(zap.String("component", "torrent_add")),
		cache:  map[string]*inspectEntry{}, pending: map[string]pendingMagnet{},
		now: time.Now, pollEvery: 250 * time.Millisecond,
	}
	integration.Hooks().OnSync(s.onSync)
	return s
}

// Options returns what the Add dialog offers to the user.
func (s *TorrentAddService) Options(ctx context.Context, access *UserAccess) (*TorrentAddOptions, error) {
	if _, err := s.integration.Client(); err != nil {
		return nil, err
	}
	settings := s.integration.Settings()
	mapper := s.integration.Mapper()
	paths, err := s.storagePathRepo.List()
	if err != nil {
		return nil, apperrors.NewInternalError("failed to list storage paths", err)
	}
	seePaths := access.Has(PermFilesViewPaths)
	out := &TorrentAddOptions{StoragePaths: []TorrentStorageOption{}, DefaultStoragePathID: settings.DefaultStoragePathID, DefaultCategory: settings.DefaultCategory}
	byID := map[uint]data.StoragePath{}
	for _, p := range paths {
		byID[p.ID] = p
	}
	for _, id := range mapper.StoragePathIDs() {
		p, ok := byID[id]
		if !ok {
			continue
		}
		opt := TorrentStorageOption{ID: p.ID, Name: p.Name, ReadOnly: p.ReadOnly}
		if seePaths {
			local := p.Path
			opt.Path = &local
			if q, ok := mapper.QbitRoot(id); ok {
				opt.QbitPath = &q
			}
		}
		out.StoragePaths = append(out.StoragePaths, opt)
	}
	snap := s.integration.Snapshot()
	out.Categories = sortedCategories(snap.Categories)
	out.Tags = append([]string{}, snap.Tags...)
	out.Modes = []TorrentAddMode{
		{ID: TorrentModeStart, Label: "Start now", Description: "Start downloading the selected files at once"},
		{ID: TorrentModeStopped, Label: "Add stopped", Description: "Add the torrent stopped; start it later"},
	}
	for _, m := range s.integration.Hooks().AddModes() {
		if m.Permission == "" || access.Has(m.Permission) {
			out.Modes = append(out.Modes, TorrentAddMode{ID: m.ID, Label: m.Label, Description: m.Description, Permission: m.Permission})
		}
	}
	return out, nil
}

func newInspectToken() string {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		panic(fmt.Sprintf("crypto/rand failed: %v", err))
	}
	return hex.EncodeToString(b[:])
}

// purgeLocked drops expired entries, then the oldest ones while over the byte budget.
func (s *TorrentAddService) purgeLocked(extra int) {
	now := s.now()
	for k, e := range s.cache {
		if now.After(e.expires) {
			s.cacheBytes -= len(e.data)
			delete(s.cache, k)
		}
	}
	for s.cacheBytes+extra > torrentInspectCacheBytes && len(s.cache) > 0 {
		var oldestKey string
		var oldest time.Time
		for k, e := range s.cache {
			if oldestKey == "" || e.expires.Before(oldest) {
				oldestKey, oldest = k, e.expires
			}
		}
		s.cacheBytes -= len(s.cache[oldestKey].data)
		delete(s.cache, oldestKey)
	}
	for k, p := range s.pending {
		if now.After(p.expires) {
			delete(s.pending, k)
		}
	}
}

// Inspect parses uploaded .torrent files and magnet links: file tree, sizes, hashes, whether
// qBittorrent already has them, and the annotations of the registered annotators. Each
// .torrent is kept server side (Token) for the add.
func (s *TorrentAddService) Inspect(ctx context.Context, access *UserAccess, uploads []TorrentUpload, magnets []string) ([]TorrentInspectItem, error) {
	if _, err := s.integration.Client(); err != nil {
		return nil, err
	}
	if len(uploads)+len(magnets) == 0 {
		return nil, apperrors.NewValidationError("no .torrent file nor magnet link given")
	}
	if len(uploads)+len(magnets) > TorrentMaxInspectItems {
		return nil, apperrors.NewValidationError(fmt.Sprintf("at most %d torrents at once", TorrentMaxInspectItems))
	}
	userID := uint(0)
	if access != nil {
		userID = access.UserID
	}
	items := make([]TorrentInspectItem, 0, len(uploads)+len(magnets))
	for _, up := range uploads {
		item := TorrentInspectItem{Source: "file", Filename: up.Filename, Files: []TorrentInspectFile{}}
		if len(up.Data) > TorrentMaxFileBytes {
			item.Error = "the .torrent file is too big"
			items = append(items, item)
			continue
		}
		meta, err := torrentmeta.Parse(up.Data)
		if err != nil {
			item.Error = "not a valid .torrent file: " + err.Error()
			items = append(items, item)
			continue
		}
		s.fillFromMeta(&item, meta, access)
		token := newInspectToken()
		s.mu.Lock()
		s.purgeLocked(len(up.Data))
		s.cache[token] = &inspectEntry{userID: userID, data: up.Data, meta: meta, expires: s.now().Add(torrentInspectTTL)}
		s.cacheBytes += len(up.Data)
		s.mu.Unlock()
		item.Token = token
		s.annotate(ctx, access, &item, meta, nil)
		items = append(items, item)
	}
	for _, raw := range magnets {
		raw = strings.TrimSpace(raw)
		item := TorrentInspectItem{Source: "magnet", Magnet: raw, Files: []TorrentInspectFile{}}
		m, err := torrentmeta.ParseMagnet(raw)
		if err != nil {
			item.Error = "not a valid magnet link: " + err.Error()
			items = append(items, item)
			continue
		}
		item.TorrentID, item.InfoHashV1, item.InfoHashV2, item.Name = m.ID(), m.InfoHashV1, m.InfoHashV2, m.Name
		if len(m.Trackers) > 0 {
			item.TrackerHost = torrentmeta.TrackerHost(m.Trackers[0])
		}
		s.markExisting(&item)
		s.annotate(ctx, access, &item, nil, m)
		items = append(items, item)
	}
	return items, nil
}

func (s *TorrentAddService) fillFromMeta(item *TorrentInspectItem, meta *torrentmeta.Torrent, access *UserAccess) {
	seeSize := access.Has(PermFilesViewSize)
	item.TorrentID, item.InfoHashV1, item.InfoHashV2, item.Name = meta.ID(), meta.InfoHashV1, meta.InfoHashV2, meta.Name
	item.Version, item.HasMetadata, item.PieceLength, item.FileCount = int(meta.Version), true, meta.PieceLength, len(meta.Files)
	item.Private, item.TrackerHost, item.Comment, item.CreatedBy = meta.Private, meta.MainTrackerHost(), meta.Comment, meta.CreatedBy
	if !meta.CreationDate.IsZero() {
		c := meta.CreationDate
		item.CreationDate = &c
	}
	if seeSize {
		item.TotalSize = i64(meta.TotalSize)
	}
	for _, f := range meta.Files {
		it := TorrentInspectFile{Index: f.Index, Path: f.Path, FirstPiece: f.FirstPiece, LastPiece: f.LastPiece}
		if seeSize {
			it.Size = i64(f.Size)
		}
		item.Files = append(item.Files, it)
	}
	s.markExisting(item)
}

// markExisting flags a torrent qBittorrent already has (by id, v1 or v2 hash).
func (s *TorrentAddService) markExisting(item *TorrentInspectItem) {
	snap := s.integration.Snapshot()
	for _, t := range snap.Torrents {
		if t.ID() == item.TorrentID ||
			(item.InfoHashV1 != "" && strings.EqualFold(t.Info.InfohashV1, item.InfoHashV1)) ||
			(item.InfoHashV2 != "" && strings.EqualFold(t.Info.InfohashV2, item.InfoHashV2)) {
			item.AlreadyInClient, item.ExistingID = true, t.DBID
			return
		}
	}
}

// annotate runs the registered annotators on an inspected torrent.
func (s *TorrentAddService) annotate(ctx context.Context, access *UserAccess, item *TorrentInspectItem, meta *torrentmeta.Torrent, magnet *torrentmeta.Magnet) {
	item.Annotations = TorrentAnnotations{Torrent: []TorrentAnnotation{}, Files: map[int][]TorrentAnnotation{}}
	for _, a := range s.integration.Hooks().Annotators() {
		in := &InspectContext{
			Access: access, Meta: meta, Magnet: magnet, TorrentID: item.TorrentID,
			AlreadyInClient: item.AlreadyInClient, Snapshot: s.integration.Snapshot(),
			Mapper: s.integration.Mapper(), source: a.ID(),
		}
		var err error
		func() {
			defer func() {
				if r := recover(); r != nil {
					err = fmt.Errorf("annotator panicked: %v", r)
				}
			}()
			err = a.Annotate(ctx, in)
		}()
		if err != nil {
			s.logger.Warn("Inspect annotator failed", zap.String("annotator", a.ID()), zap.Error(err))
		}
		item.Annotations.Torrent = append(item.Annotations.Torrent, in.torrentNotes...)
		for idx, notes := range in.fileNotes {
			item.Annotations.Files[idx] = append(item.Annotations.Files[idx], notes...)
		}
	}
}

// takeEntry returns (and removes) an inspected .torrent of the user.
func (s *TorrentAddService) takeEntry(token string, userID uint) (*inspectEntry, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.purgeLocked(0)
	e, ok := s.cache[token]
	if !ok || e.userID != userID {
		return nil, false
	}
	delete(s.cache, token)
	s.cacheBytes -= len(e.data)
	return e, true
}

// putBack keeps an entry after a failed add (the user can retry).
func (s *TorrentAddService) putBack(token string, e *inspectEntry) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.cache[token] = e
	s.cacheBytes += len(e.data)
}

// Add adds the items (each independently: one failure does not stop the others).
func (s *TorrentAddService) Add(ctx context.Context, access *UserAccess, items []TorrentAddItem) ([]TorrentAddResult, error) {
	client, err := s.integration.Client()
	if err != nil {
		return nil, err
	}
	if len(items) == 0 {
		return nil, apperrors.NewValidationError("nothing to add")
	}
	if len(items) > TorrentMaxInspectItems {
		return nil, apperrors.NewValidationError(fmt.Sprintf("at most %d torrents at once", TorrentMaxInspectItems))
	}
	results := make([]TorrentAddResult, 0, len(items))
	for _, item := range items {
		res := TorrentAddResult{Token: item.Token, Magnet: item.Magnet}
		var err error
		if item.Token != "" {
			err = s.addFile(ctx, client, access, item, &res)
		} else if strings.TrimSpace(item.Magnet) != "" {
			err = s.addMagnet(ctx, client, access, item, &res)
		} else {
			err = apperrors.NewValidationError("each item needs a token or a magnet link")
		}
		if err != nil {
			res.Error = err.Error()
		} else {
			res.OK = true
		}
		results = append(results, res)
	}
	s.integration.RequestSync()
	return results, nil
}

// target resolves the storage path, save path, category and tags of an item.
func (s *TorrentAddService) target(ctx context.Context, client qbittorrent.Client, item TorrentAddItem) (spID uint, savePath, category string, tags []string, err error) {
	settings := s.integration.Settings()
	if item.StoragePathID != nil {
		spID = *item.StoragePathID
	} else if picked, ok := s.integration.Hooks().pickStoragePath(ctx); ok {
		spID = picked
	} else if settings.DefaultStoragePathID != nil {
		spID = *settings.DefaultStoragePathID
	} else {
		ids := s.integration.Mapper().StoragePathIDs()
		if len(ids) == 0 {
			return 0, "", "", nil, apperrors.NewValidationError("no path mapping configured (Settings > Torrents)")
		}
		spID = ids[0]
	}
	savePath, ok := s.integration.Mapper().QbitRoot(spID)
	if !ok {
		return 0, "", "", nil, apperrors.NewValidationErrorWithField("storage_path_id", "this storage path is not mapped to a qBittorrent path")
	}
	sp, err := s.storagePathRepo.GetByID(spID)
	if err != nil || sp == nil {
		return 0, "", "", nil, apperrors.NewValidationErrorWithField("storage_path_id", "unknown storage path")
	}
	if sp.ReadOnly {
		return 0, "", "", nil, apperrors.NewValidationErrorWithField("storage_path_id", "this storage path is read-only")
	}
	category = settings.DefaultCategory
	if item.Category != nil {
		category = strings.TrimSpace(*item.Category)
	}
	if err := validateCategoryName(category, true); err != nil {
		return 0, "", "", nil, err
	}
	tags, err = cleanTags(item.Tags)
	if err != nil {
		return 0, "", "", nil, err
	}
	// a missing category (the default one on a fresh qBittorrent) is created first, without a
	// save path (a category path only applies to automatic torrents)
	if category != "" {
		if _, ok := s.integration.Snapshot().Categories[category]; !ok {
			if err := client.CreateCategory(ctx, category, ""); err != nil && !errors.Is(err, qbittorrent.ErrConflict) {
				return 0, "", "", nil, mapClientError(err)
			}
		}
	}
	return spID, savePath, category, tags, nil
}

// addFile adds an inspected .torrent: stopped, file selection applied, then started.
func (s *TorrentAddService) addFile(ctx context.Context, client qbittorrent.Client, access *UserAccess, item TorrentAddItem, res *TorrentAddResult) error {
	userID := access.UserID
	entry, ok := s.takeEntry(item.Token, userID)
	if !ok {
		return apperrors.NewValidationError("this .torrent expired or is unknown: inspect it again")
	}
	meta := entry.meta
	res.TorrentID, res.Name = meta.ID(), meta.Name
	failed := true
	defer func() {
		if failed {
			s.putBack(item.Token, entry)
		}
	}()
	if lt, ok := s.integration.Snapshot().Torrent(meta.ID()); ok {
		res.ID = lt.DBID
		return apperrors.NewConflictError("torrent", "qBittorrent already has this torrent")
	}
	spID, savePath, category, tags, err := s.target(ctx, client, item)
	if err != nil {
		return err
	}
	plan := &TorrentAddPlan{
		UserID: userID, Meta: meta, TorrentID: meta.ID(), Priorities: map[int]int{}, Start: true,
		Mode: item.Mode, SavePath: savePath, StoragePathID: spID, Category: category, Tags: tags,
	}
	if item.Selected == nil {
		for _, f := range meta.Files {
			plan.Priorities[f.Index] = qbittorrent.PriorityNormal
		}
	} else {
		valid := map[int]bool{}
		for _, f := range meta.Files {
			valid[f.Index] = true
			plan.Priorities[f.Index] = qbittorrent.PriorityDoNotDownload
		}
		for _, idx := range item.Selected {
			if !valid[idx] {
				return apperrors.NewValidationErrorWithField("selected", fmt.Sprintf("unknown file index %d", idx))
			}
			plan.Priorities[idx] = qbittorrent.PriorityNormal
		}
		if len(item.Selected) == 0 {
			return apperrors.NewValidationErrorWithField("selected", "select at least one file")
		}
	}
	var mode TorrentAddMode
	switch item.Mode {
	case "", TorrentModeStart:
		plan.Mode = TorrentModeStart
	case TorrentModeStopped:
		plan.Start = false
	default:
		m, ok := s.integration.Hooks().addMode(item.Mode)
		if !ok {
			return apperrors.NewValidationErrorWithField("mode", "unknown start mode")
		}
		if m.Permission != "" && !access.Has(m.Permission) {
			return apperrors.NewForbiddenError("this start mode needs the " + m.Permission + " permission")
		}
		mode = m
		if m.Apply != nil {
			if err := m.Apply(ctx, plan); err != nil {
				return err
			}
		}
	}
	// a start mode may choose another save path (adoption of files already in the library)
	savePath, spID = plan.SavePath, plan.StoragePathID

	if err := s.integration.Hooks().runPreAddChecks(ctx, plan); err != nil {
		return err
	}
	if err := client.Add(ctx, qbittorrent.AddRequest{
		Files:    []qbittorrent.AddTorrentFile{{Filename: safeUploadName(meta.Name), Data: entry.data}},
		SavePath: savePath, UseDownloadPath: plan.UseDownloadPath, Category: category, Tags: tags, Stopped: true, ContentLayout: "Original",
		SequentialDownload: item.SequentialDownload, FirstLastPiecePrio: item.FirstLastPiecePrio,
	}); err != nil {
		return mapClientError(err)
	}
	failed = false
	info, err := s.waitForTorrent(ctx, client, meta.ID())
	if err != nil {
		return err
	}
	var skipped []int
	byPrio := map[int][]int{}
	for idx, p := range plan.Priorities {
		if p == qbittorrent.PriorityDoNotDownload {
			skipped = append(skipped, idx)
		} else if p != qbittorrent.PriorityNormal {
			byPrio[p] = append(byPrio[p], idx)
		}
	}
	if len(skipped) > 0 {
		if err := setPrioritiesChunked(ctx, client, meta.ID(), skipped, qbittorrent.PriorityDoNotDownload); err != nil {
			return fmt.Errorf("the torrent was added stopped but its file selection failed (select the files and start it from its page): %w", mapClientError(err))
		}
	}
	for p, idxs := range byPrio {
		if err := setPrioritiesChunked(ctx, client, meta.ID(), idxs, p); err != nil {
			return fmt.Errorf("the torrent was added stopped but its file priorities failed: %w", mapClientError(err))
		}
	}
	if plan.Start {
		if err := client.Start(ctx, []string{meta.ID()}); err != nil {
			return fmt.Errorf("the torrent was added but could not be started: %w", mapClientError(err))
		}
	}
	dbID := s.record(info, entry.data, meta, userID)
	res.ID = dbID
	if mode.AfterAdd != nil {
		if err := mode.AfterAdd(ctx, client, plan); err != nil {
			return fmt.Errorf("the torrent was added but its start mode failed: %w", err)
		}
	}
	selected := plan.SelectedIndexes()
	if item.Selected == nil {
		selected = nil
	}
	s.integration.Hooks().runUserAdd(ctx, &TorrentUserAdd{
		TorrentDBID: dbID, TorrentID: meta.ID(), UserID: userID, Meta: meta, Selected: selected,
		Mode: plan.Mode, StoragePathID: spID, SavePath: savePath,
	})
	s.integration.RefreshFiles(meta.ID())
	s.logger.Info("Torrent added", zap.Uint("user_id", userID), zap.String("torrent_id", meta.ID()), zap.String("name", meta.Name),
		zap.Int("files", len(meta.Files)), zap.Int("skipped", len(skipped)), zap.String("mode", plan.Mode))
	return nil
}

// safeUploadName is the file name sent to qBittorrent for an upload.
func safeUploadName(name string) string {
	n := sanitizeTorrentFileName(name)
	if n == "" {
		n = "upload"
	}
	return n + ".torrent"
}

// waitForTorrent polls qBittorrent until the added torrent is listed.
func (s *TorrentAddService) waitForTorrent(ctx context.Context, client qbittorrent.Client, id string) (*qbittorrent.TorrentInfo, error) {
	deadline := s.now().Add(torrentAppearTimeout)
	for {
		list, err := client.Torrents(ctx, qbittorrent.TorrentFilter{Hashes: []string{id}})
		if err == nil {
			for i := range list {
				if strings.EqualFold(list[i].Hash, id) {
					return &list[i], nil
				}
			}
		}
		if s.now().After(deadline) {
			return nil, apperrors.ErrQBittorrent("qBittorrent did not list the added torrent in time (check it in qBittorrent)", err)
		}
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-time.After(s.pollEvery):
		}
	}
}

// record writes the row of an added torrent at once (archive, who added it). Returns its id
// (0 when it could not be written: the sync will create it).
func (s *TorrentAddService) record(info *qbittorrent.TorrentInfo, raw []byte, meta *torrentmeta.Torrent, userID uint) uint {
	lt := &LiveTorrent{Info: *info}
	if _, spID, ok := s.integration.Mapper().ToLocal(info.SavePath); ok {
		lt.StoragePathID = &spID
	}
	s.integration.rowWritten(info.Hash)
	defer s.integration.rowWritten(info.Hash)
	ids, err := s.repo.UpsertSyncStates([]data.TorrentSyncState{syncStateOf(lt)}, s.now())
	if err != nil {
		s.logger.Warn("Failed to record an added torrent", zap.Error(err))
		return 0
	}
	id := ids[info.Hash]
	if id == 0 {
		return 0
	}
	if meta != nil {
		if err := s.repo.SaveMetainfo(id, metaInfoOf(meta, raw)); err != nil {
			s.logger.Warn("Failed to archive an added torrent", zap.Error(err))
		}
	}
	if userID != 0 {
		if err := s.repo.SetAddedBy(info.Hash, userID); err != nil {
			s.logger.Warn("Failed to record who added a torrent", zap.Error(err))
		}
	}
	return id
}

// addMagnet adds a magnet link: qBittorrent stops it once the metadata is received (stop
// condition), then it is started (mode "start", every file) or left stopped for the user to
// choose the files.
func (s *TorrentAddService) addMagnet(ctx context.Context, client qbittorrent.Client, access *UserAccess, item TorrentAddItem, res *TorrentAddResult) error {
	m, err := torrentmeta.ParseMagnet(strings.TrimSpace(item.Magnet))
	if err != nil {
		return apperrors.NewValidationError("not a valid magnet link")
	}
	res.TorrentID, res.Name = m.ID(), m.Name
	if lt, ok := s.integration.Snapshot().Torrent(m.ID()); ok {
		res.ID = lt.DBID
		return apperrors.NewConflictError("torrent", "qBittorrent already has this torrent")
	}
	start := true
	switch item.Mode {
	case "", TorrentModeStart:
	case TorrentModeStopped:
		start = false
	default:
		return apperrors.NewValidationErrorWithField("mode", "this start mode needs the file list: add the .torrent file instead")
	}
	if item.Selected != nil {
		return apperrors.NewValidationErrorWithField("selected", "the files of a magnet link are chosen once its metadata is received")
	}
	_, savePath, category, tags, err := s.target(ctx, client, item)
	if err != nil {
		return err
	}
	s.mu.Lock()
	s.pending[m.ID()] = pendingMagnet{userID: access.UserID, start: start, mode: item.Mode, expires: s.now().Add(torrentPendingTTL)}
	s.mu.Unlock()
	if err := client.Add(ctx, qbittorrent.AddRequest{
		URLs: []string{strings.TrimSpace(item.Magnet)}, SavePath: savePath, Category: category, Tags: tags,
		StopCondition: "MetadataReceived", ContentLayout: "Original",
		SequentialDownload: item.SequentialDownload, FirstLastPiecePrio: item.FirstLastPiecePrio,
	}); err != nil {
		s.mu.Lock()
		delete(s.pending, m.ID())
		s.mu.Unlock()
		return mapClientError(err)
	}
	if info, err := s.waitForTorrent(ctx, client, m.ID()); err == nil {
		res.ID = s.record(info, nil, nil, access.UserID)
	}
	s.logger.Info("Magnet added", zap.Uint("user_id", access.UserID), zap.String("torrent_id", m.ID()), zap.Bool("start_after_metadata", start))
	return nil
}

// onSync starts the magnets waiting for their metadata once qBittorrent stopped them with
// the metadata received, and archives their .torrent.
func (s *TorrentAddService) onSync(ctx context.Context, snap *TorrentSnapshot) {
	s.mu.Lock()
	if len(s.pending) == 0 {
		s.mu.Unlock()
		return
	}
	ready := map[string]pendingMagnet{}
	for id, p := range s.pending {
		lt, ok := snap.Torrent(id)
		if !ok || !lt.Info.HasMetadata || !lt.Stopped() {
			continue
		}
		ready[id] = p
		delete(s.pending, id)
	}
	s.mu.Unlock()
	if len(ready) == 0 {
		return
	}
	client, err := s.integration.Client()
	if err != nil {
		return
	}
	ids := make([]string, 0, len(ready))
	for id := range ready {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	for _, id := range ids {
		p := ready[id]
		lt, _ := snap.Torrent(id)
		if lt.DBID != 0 && p.userID != 0 {
			if err := s.repo.SetAddedBy(id, p.userID); err != nil {
				s.logger.Warn("Failed to record who added a magnet", zap.Error(err))
			}
		}
		if p.start {
			if err := client.Start(ctx, []string{id}); err != nil && !errors.Is(err, context.Canceled) {
				s.logger.Warn("Failed to start a magnet after its metadata", zap.String("torrent_id", id), zap.Error(err))
			}
		}
		s.integration.RefreshFiles(id)
		s.integration.Hooks().runUserAdd(ctx, &TorrentUserAdd{TorrentDBID: lt.DBID, TorrentID: id, UserID: p.userID, Mode: p.mode})
	}
	s.integration.RequestSync()
}
