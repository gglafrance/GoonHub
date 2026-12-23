package core

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"goonhub/internal/apperrors"
	"goonhub/internal/data"
	"goonhub/internal/infrastructure/qbittorrent"

	"go.uber.org/zap"
	"gorm.io/gorm"
)

// TorrentPreviewService is the preview feature of the qBittorrent integration
// (docs/TORRENTS.md, "Previews"): the images first mode (Add dialog start mode and "Fetch
// previews" on a torrent, then "Done previewing"), the gallery of the downloaded images with
// resized cached copies, and the video peeks (torrent_peek_service.go). Everything it changes
// in qBittorrent (file priorities, started torrent, sequential and first/last piece toggles)
// is recorded in torrent_preview_states / torrent_peeks and undone when the preview ends,
// also after a restart. It never deletes a media file, except "Discard peek data", an explicit
// confirmed user action on a partial file (DiscardPeek).
type TorrentPreviewService struct {
	integration     *TorrentIntegration
	repo            data.TorrentPreviewRepository
	torrentRepo     data.TorrentRepository
	storagePathRepo data.StoragePathRepository
	cache           *torrentPreviewCache
	tool            previewMediaTool
	logger          *zap.Logger
	now             func() time.Time
	// tick is the interval of the peek worker; lastPeekPass is when it last read
	// qBittorrent (worker goroutine only)
	tick         time.Duration
	lastPeekPass time.Time

	settingsMu sync.RWMutex
	settings   *data.TorrentPreviewSettings

	// opMu serializes the changes of the preview states and peeks (API and worker)
	opMu sync.Mutex

	pendingMu sync.Mutex
	pending   map[*TorrentAddPlan]pendingImagesAdd

	peekMu     sync.Mutex
	extracting map[uint]context.CancelFunc
	progress   map[uint]float64
	flpAt      map[uint]time.Time
	flpDone    map[uint]bool
	wake       chan struct{}
	// noActivePeek: the last pass of the worker found no peek to follow and none was saved since
	noActivePeek atomic.Bool
	wg           sync.WaitGroup
}

type pendingImagesAdd struct {
	wanted []int
	saved  map[int]int
	at     time.Time
}

// TorrentImagesFirstMode is the id of the images first start mode of the Add dialog.
const TorrentImagesFirstMode = "images_first"

// Sizes of the resized images.
const (
	previewThumbSize    = 360
	previewLargeSize    = 1600
	previewImageQuality = 78
	previewFrameWidth   = 480
	previewGenerations  = 4
)

// NewTorrentPreviewService creates the service and registers it on the integration: the
// images first start mode, the peek worker (background task) and the removal hook.
func NewTorrentPreviewService(integration *TorrentIntegration, repo data.TorrentPreviewRepository, torrentRepo data.TorrentRepository,
	storagePathRepo data.StoragePathRepository, cacheDir string, logger *zap.Logger) *TorrentPreviewService {
	if logger == nil {
		logger = zap.NewNop()
	}
	s := &TorrentPreviewService{
		integration: integration, repo: repo, torrentRepo: torrentRepo, storagePathRepo: storagePathRepo,
		tool: ffmpegPreviewTool{}, logger: logger.With(zap.String("component", "torrent_preview")),
		now: time.Now, tick: 2 * time.Second, pending: map[*TorrentAddPlan]pendingImagesAdd{},
		extracting: map[uint]context.CancelFunc{}, progress: map[uint]float64{}, flpAt: map[uint]time.Time{}, flpDone: map[uint]bool{}, wake: make(chan struct{}, 1),
	}
	settings := s.Settings()
	s.cache = newTorrentPreviewCache(cacheDir, int64(settings.CacheMaxMiB)<<20, previewGenerations)
	h := integration.Hooks()
	h.RegisterAddMode(TorrentAddMode{
		ID: TorrentImagesFirstMode, Label: "Preview first (images only)",
		Description: "Download only the images (thumbnails, contact sheets) first; choose the videos from the gallery, then \"Done previewing\" applies your selection",
		Permission:  PermTorrentsPreview, Apply: s.applyImagesFirst, AfterAdd: s.afterImagesFirst,
	})
	h.AddBackgroundTask("torrent_peeks", s.runPeeks)
	h.OnTorrentRemoved(s.onTorrentRemoved)
	return s
}

// SetMediaTool replaces ffmpeg (tests).
func (s *TorrentPreviewService) SetMediaTool(t previewMediaTool) { s.tool = t }

// Settings returns the preview settings (cached; defaults when unreadable).
func (s *TorrentPreviewService) Settings() data.TorrentPreviewSettings {
	s.settingsMu.RLock()
	cur := s.settings
	s.settingsMu.RUnlock()
	if cur == nil {
		row, err := s.repo.GetSettings()
		if err != nil || row == nil {
			if err != nil {
				s.logger.Warn("Failed to read the preview settings, using the defaults", zap.Error(err))
			}
			d := data.DefaultTorrentPreviewSettings()
			row = &d
		}
		s.settingsMu.Lock()
		s.settings = row
		s.settingsMu.Unlock()
		cur = row
	}
	out := *cur
	out.ImageExtensions = append([]string(nil), cur.ImageExtensions...)
	return out
}

// TorrentPreviewSettingsUpdate is PUT /admin/torrents/preview-settings.
type TorrentPreviewSettingsUpdate struct {
	PeekHeadMiB        int      `json:"peek_head_mib"`
	PeekTailMiB        int      `json:"peek_tail_mib"`
	PeekFrames         int      `json:"peek_frames"`
	MaxConcurrentPeeks int      `json:"max_concurrent_peeks"`
	PeekTimeoutMinutes int      `json:"peek_timeout_minutes"`
	CacheMaxMiB        int      `json:"cache_max_mib"`
	ImageExtensions    []string `json:"image_extensions"`
}

// TorrentPreviewSettingsView is the settings with the cache usage.
type TorrentPreviewSettingsView struct {
	data.TorrentPreviewSettings
	CacheBytes int64 `json:"cache_bytes"`
}

// SettingsView returns the settings and the cache usage.
func (s *TorrentPreviewService) SettingsView() TorrentPreviewSettingsView {
	return TorrentPreviewSettingsView{TorrentPreviewSettings: s.Settings(), CacheBytes: s.cache.Size()}
}

// UpdateSettings validates and stores the preview settings.
func (s *TorrentPreviewService) UpdateSettings(userID uint, in TorrentPreviewSettingsUpdate) (*TorrentPreviewSettingsView, error) {
	check := func(field string, v, lo, hi int) error {
		if v < lo || v > hi {
			return apperrors.NewValidationErrorWithField(field, fmt.Sprintf("must be between %d and %d", lo, hi))
		}
		return nil
	}
	for _, c := range []struct {
		f         string
		v, lo, hi int
	}{
		{"peek_head_mib", in.PeekHeadMiB, 1, 1024}, {"peek_tail_mib", in.PeekTailMiB, 0, 256}, {"peek_frames", in.PeekFrames, 1, 24},
		{"max_concurrent_peeks", in.MaxConcurrentPeeks, 1, 16}, {"peek_timeout_minutes", in.PeekTimeoutMinutes, 1, 1440},
		{"cache_max_mib", in.CacheMaxMiB, 64, 1048576},
	} {
		if err := check(c.f, c.v, c.lo, c.hi); err != nil {
			return nil, err
		}
	}
	exts, err := cleanPreviewExtensions(in.ImageExtensions)
	if err != nil {
		return nil, err
	}
	row := &data.TorrentPreviewSettings{
		ID: 1, PeekHeadMiB: in.PeekHeadMiB, PeekTailMiB: in.PeekTailMiB, PeekFrames: in.PeekFrames,
		MaxConcurrentPeeks: in.MaxConcurrentPeeks, PeekTimeoutMinutes: in.PeekTimeoutMinutes, CacheMaxMiB: in.CacheMaxMiB,
		ImageExtensions: exts, UpdatedBy: &userID, UpdatedAt: s.now(),
	}
	if err := s.repo.SaveSettings(row); err != nil {
		return nil, apperrors.NewInternalError("failed to save the preview settings", err)
	}
	s.settingsMu.Lock()
	s.settings = row
	s.settingsMu.Unlock()
	s.cache.SetMaxBytes(int64(row.CacheMaxMiB) << 20)
	s.logger.Info("Preview settings updated", zap.Uint("user_id", userID))
	view := s.SettingsView()
	return &view, nil
}

// cleanPreviewExtensions validates the image extensions: lower case, no dot, 1 to 50 of
// them, never a video extension (a video must not be served as an image).
func cleanPreviewExtensions(in []string) ([]string, error) {
	seen := map[string]bool{}
	out := []string{}
	for _, e := range in {
		e = strings.ToLower(strings.TrimPrefix(strings.TrimSpace(e), "."))
		if e == "" || seen[e] {
			continue
		}
		if data.ImageExtensionsRegex([]string{e}) == "" {
			return nil, apperrors.NewValidationErrorWithField("image_extensions", "invalid extension: "+e)
		}
		if previewVideoExtensions[e] {
			return nil, apperrors.NewValidationErrorWithField("image_extensions", "a video extension cannot be an image extension: "+e)
		}
		seen[e] = true
		out = append(out, e)
	}
	if len(out) == 0 || len(out) > 50 {
		return nil, apperrors.NewValidationErrorWithField("image_extensions", "give between 1 and 50 extensions")
	}
	return out, nil
}

// isImageFunc returns the image test of the current settings.
func (s *TorrentPreviewService) isImageFunc() func(string) bool {
	set := previewExtSet(s.Settings().ImageExtensions)
	return func(name string) bool {
		ext := previewFileExt(name)
		return set[ext] && !previewVideoExtensions[ext]
	}
}

// --- Images first: Add dialog start mode ---

func (s *TorrentPreviewService) applyImagesFirst(_ context.Context, plan *TorrentAddPlan) error {
	if plan.Meta == nil {
		return apperrors.NewValidationErrorWithField("mode", "the images first mode needs the .torrent file")
	}
	names := make(map[int]string, len(plan.Meta.Files))
	for _, f := range plan.Meta.Files {
		names[f.Index] = f.Path
	}
	prios, wanted, saved, ok := planImagesFirstAdd(names, plan.Priorities, s.isImageFunc())
	if !ok {
		return apperrors.NewValidationErrorWithField("mode", "this torrent has no image files: choose another start mode")
	}
	plan.Priorities = prios
	plan.Start = true
	s.pendingMu.Lock()
	defer s.pendingMu.Unlock()
	for p, v := range s.pending {
		if s.now().Sub(v.at) > 10*time.Minute {
			delete(s.pending, p)
		}
	}
	s.pending[plan] = pendingImagesAdd{wanted: wanted, saved: saved, at: s.now()}
	return nil
}

func (s *TorrentPreviewService) afterImagesFirst(_ context.Context, _ qbittorrent.Client, plan *TorrentAddPlan) error {
	s.pendingMu.Lock()
	p, ok := s.pending[plan]
	delete(s.pending, plan)
	s.pendingMu.Unlock()
	if !ok {
		return errors.New("the images first plan was lost")
	}
	row, err := s.torrentRepo.GetByTorrentID(plan.TorrentID)
	if err != nil {
		return fmt.Errorf("failed to read the added torrent: %w", err)
	}
	s.opMu.Lock()
	defer s.opMu.Unlock()
	state, err := s.repo.GetState(row.ID)
	if err != nil {
		return err
	}
	if state == nil {
		state = &data.TorrentPreviewState{TorrentID: row.ID}
	}
	now := s.now()
	user := plan.UserID
	state.ImagesActive, state.ImagesMode, state.ImagesUserID, state.ImagesStartedAt = true, data.TorrentPreviewModeAdd, &user, &now
	state.SavedPriorities, state.WantedIndexes = p.saved, data.TorrentFileIndexes(p.wanted)
	if err := s.repo.SaveState(state); err != nil {
		return err
	}
	s.logger.Info("Torrent added in images first mode", zap.Uint("user_id", plan.UserID), zap.Uint("torrent", row.ID),
		zap.Int("images", len(p.saved)))
	return nil
}

// --- Torrent lookups ---

// previewTarget resolves a torrent by database id: its row and live state (nil when it is
// not in qBittorrent).
func (s *TorrentPreviewService) previewTarget(id uint) (*data.Torrent, *LiveTorrent, error) {
	row, err := s.torrentRepo.GetByID(id)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil, apperrors.NewNotFoundError("torrent", id)
		}
		return nil, nil, apperrors.NewInternalError("failed to read the torrent", err)
	}
	lt, _ := s.integration.Snapshot().Torrent(row.TorrentID)
	return row, lt, nil
}

// liveFiles reads the files of a torrent from qBittorrent.
func liveFiles(ctx context.Context, client qbittorrent.Client, lt *LiveTorrent) ([]qbittorrent.TorrentFile, error) {
	files, err := client.Files(ctx, lt.ID())
	if err != nil {
		return nil, mapClientError(err)
	}
	return files, nil
}

// storedFiles turns the stored rows into qBittorrent files (torrent not in qBittorrent).
func storedFiles(rows []data.TorrentFile) []qbittorrent.TorrentFile {
	out := make([]qbittorrent.TorrentFile, len(rows))
	for i, r := range rows {
		out[i] = qbittorrent.TorrentFile{Index: r.FileIndex, Name: r.Path, Size: r.Size, Progress: r.Progress,
			Priority: r.Priority, PieceRange: []int{r.FirstPiece, r.LastPiece}}
	}
	return out
}

// freshInfo reads the live info of a torrent (the snapshot may be a poll late).
func freshInfo(ctx context.Context, client qbittorrent.Client, hash string) (*qbittorrent.TorrentInfo, error) {
	infos, err := client.Torrents(ctx, qbittorrent.TorrentFilter{Hashes: []string{hash}})
	if err != nil {
		return nil, mapClientError(err)
	}
	if len(infos) == 0 {
		return nil, apperrors.NewNotFoundError("torrent in qBittorrent", hash)
	}
	return &infos[0], nil
}

// --- Images first on an existing torrent ---

// StartImages raises the priority of the images of a torrent that are not downloaded yet
// ("Fetch previews"): the other files keep their priority; the torrent is started when it
// was stopped. "Done previewing" restores the saved priorities.
func (s *TorrentPreviewService) StartImages(ctx context.Context, access *UserAccess, id uint) (*TorrentPreviewView, error) {
	client, err := s.integration.Client()
	if err != nil {
		return nil, err
	}
	if err := s.startImages(ctx, client, access.UserID, id); err != nil {
		return nil, err
	}
	return s.View(ctx, access, id)
}

func (s *TorrentPreviewService) startImages(ctx context.Context, client qbittorrent.Client, userID, id uint) error {
	row, lt, err := s.previewTarget(id)
	if err != nil {
		return err
	}
	if lt == nil {
		return apperrors.NewConflictError("torrent", "the torrent is not in qBittorrent")
	}
	s.opMu.Lock()
	defer s.opMu.Unlock()
	files, err := liveFiles(ctx, client, lt)
	if err != nil {
		return err
	}
	isImage := s.isImageFunc()
	hasImage := false
	for _, f := range files {
		if isImage(f.Name) {
			hasImage = true
			break
		}
	}
	if !hasImage {
		return apperrors.NewValidationError("this torrent has no image files")
	}
	state, err := s.repo.GetState(row.ID)
	if err != nil {
		return apperrors.NewInternalError("failed to read the preview state", err)
	}
	if state == nil {
		state = &data.TorrentPreviewState{TorrentID: row.ID, SavedPriorities: data.TorrentFilePriorities{}}
	}
	if !state.ImagesActive {
		state.ImagesMode, state.SavedPriorities, state.WantedIndexes = data.TorrentPreviewModeFetch, data.TorrentFilePriorities{}, nil
		now := s.now()
		user := userID
		state.ImagesUserID, state.ImagesStartedAt = &user, &now
	}
	raise, saved := planFetchPreviews(files, isImage)
	for idx, p := range saved {
		if _, known := state.SavedPriorities[idx]; !known {
			state.SavedPriorities[idx] = p
		}
	}
	state.ImagesActive = true
	// recorded before changing qBittorrent: a crash in between still restores
	if err := s.repo.SaveState(state); err != nil {
		return apperrors.NewInternalError("failed to save the preview state", err)
	}
	if len(raise) > 0 {
		if err := setPrioritiesChunked(ctx, client, lt.ID(), raise, previewImagePriority); err != nil {
			return mapClientError(err)
		}
	}
	if err := s.ensureRunning(ctx, client, lt.ID(), state); err != nil {
		return err
	}
	if err := s.repo.SaveState(state); err != nil {
		return apperrors.NewInternalError("failed to save the preview state", err)
	}
	s.integration.RefreshFiles(lt.ID())
	s.integration.RequestSync()
	s.logger.Info("Torrent previews fetched", zap.Uint("user_id", userID), zap.Uint("torrent", row.ID), zap.Int("images", len(raise)))
	return nil
}

// ensureRunning starts a stopped torrent for a preview, remembering it (stopped again when
// the previews end and nothing else is wanted). Must hold opMu.
func (s *TorrentPreviewService) ensureRunning(ctx context.Context, client qbittorrent.Client, hash string, state *data.TorrentPreviewState) error {
	info, err := freshInfo(ctx, client, hash)
	if err != nil {
		return err
	}
	if !IsStoppedState(info.State) {
		return nil
	}
	if err := client.Start(ctx, []string{hash}); err != nil {
		return mapClientError(err)
	}
	state.WasStopped = true
	return nil
}

// TorrentPreviewDoneRequest is POST /torrents/:id/preview/done. Selected (optional) is the
// list of the files to download from now on (gallery); without it the add mode applies the
// Add dialog selection and the fetch mode restores the priorities of the images.
type TorrentPreviewDoneRequest struct {
	Selected *[]int `json:"selected"`
}

// Done ends the images first session of a torrent: the priorities are restored or the
// selection applied, the torrent keeps running when a wanted file is incomplete, else it is
// stopped again when the preview started it.
func (s *TorrentPreviewService) Done(ctx context.Context, access *UserAccess, id uint, req TorrentPreviewDoneRequest) (*TorrentPreviewView, error) {
	client, err := s.integration.Client()
	if err != nil {
		return nil, err
	}
	row, lt, err := s.previewTarget(id)
	if err != nil {
		return nil, err
	}
	if lt == nil {
		return nil, apperrors.NewConflictError("torrent", "the torrent is not in qBittorrent")
	}
	s.opMu.Lock()
	state, err := s.repo.GetState(row.ID)
	if err != nil {
		s.opMu.Unlock()
		return nil, apperrors.NewInternalError("failed to read the preview state", err)
	}
	if state == nil || !state.ImagesActive {
		s.opMu.Unlock()
		return nil, apperrors.NewConflictError("preview", "no preview is running on this torrent")
	}
	if req.Selected != nil && !s.canApplySelection(access, state) {
		s.opMu.Unlock()
		return nil, apperrors.NewForbiddenError("choosing the files to download needs the torrents:manage permission")
	}
	files, err := liveFiles(ctx, client, lt)
	if err != nil {
		s.opMu.Unlock()
		return nil, err
	}
	err = s.finishImages(ctx, client, lt, state, files, req.Selected)
	s.opMu.Unlock()
	if err != nil {
		return nil, err
	}
	s.logger.Info("Torrent preview done", zap.Uint("user_id", access.UserID), zap.Uint("torrent", row.ID),
		zap.Bool("selection", req.Selected != nil))
	return s.View(ctx, access, id)
}

// canApplySelection: torrents:manage, or the user who added the torrent in images first mode.
func (s *TorrentPreviewService) canApplySelection(access *UserAccess, state *data.TorrentPreviewState) bool {
	if access.Has(PermTorrentsManage) {
		return true
	}
	return state.ImagesMode == data.TorrentPreviewModeAdd && state.ImagesUserID != nil && *state.ImagesUserID == access.UserID
}

// finishImages applies the end of an images session. Must hold opMu.
func (s *TorrentPreviewService) finishImages(ctx context.Context, client qbittorrent.Client, lt *LiveTorrent, state *data.TorrentPreviewState,
	files []qbittorrent.TorrentFile, selected *[]int) error {
	valid := make(map[int]bool, len(files))
	for _, f := range files {
		valid[f.Index] = true
	}
	var sel []int
	hasSelection := false
	switch {
	case selected != nil:
		for _, i := range *selected {
			if !valid[i] {
				return apperrors.NewValidationErrorWithField("selected", fmt.Sprintf("unknown file index %d", i))
			}
		}
		sel, hasSelection = *selected, true
	case state.ImagesMode == data.TorrentPreviewModeAdd && state.WantedIndexes != nil:
		sel, hasSelection = state.WantedIndexes, true
	}
	// files a running peek raised count with their priority before the peek; the peek sets
	// them to the new priority when it finishes
	peeks, err := s.repo.ListPeeks(state.TorrentID)
	if err != nil {
		return apperrors.NewInternalError("failed to list the peeks", err)
	}
	raised := map[int]*data.TorrentPeek{}
	for i := range peeks {
		if peeks[i].Raised {
			raised[peeks[i].FileIndex] = &peeks[i]
		}
	}
	planned := append([]qbittorrent.TorrentFile(nil), files...)
	for i := range planned {
		if p := raised[planned[i].Index]; p != nil {
			planned[i].Priority = p.OriginalPriority
		}
	}
	changes, needsDownload := planPreviewDone(planned, state.SavedPriorities, sel, hasSelection)
	for idx, p := range raised {
		target, changed := changes[idx]
		if !changed {
			continue
		}
		p.OriginalPriority = target
		if err := s.savePeek(p); err != nil {
			return apperrors.NewInternalError("failed to save the peek", err)
		}
		delete(changes, idx)
	}
	for prio, idxs := range groupPrioritiesByValue(changes) {
		if err := setPrioritiesChunked(ctx, client, lt.ID(), idxs, prio); err != nil {
			return mapClientError(err)
		}
	}
	state.ImagesActive, state.SavedPriorities, state.WantedIndexes = false, data.TorrentFilePriorities{}, nil
	if needsDownload {
		// the user wants files: the torrent stays started
		state.WasStopped = false
		if info, err := freshInfo(ctx, client, lt.ID()); err == nil && IsStoppedState(info.State) {
			if err := client.Start(ctx, []string{lt.ID()}); err != nil {
				return mapClientError(err)
			}
		}
	}
	if err := s.repo.SaveState(state); err != nil {
		return apperrors.NewInternalError("failed to save the preview state", err)
	}
	s.integration.RefreshFiles(lt.ID())
	s.integration.RequestSync()
	return s.settleTorrent(ctx, client, lt.ID(), state.TorrentID)
}

// settleTorrent undoes the torrent-wide changes of the previews once none is running on the
// torrent (no images session, no peek downloading): sequential download and first/last piece
// priority get back the value they had before the peeks, and a torrent the previews started is stopped
// again unless the user wants an incomplete file. The state row is then removed. Must hold
// opMu.
func (s *TorrentPreviewService) settleTorrent(ctx context.Context, client qbittorrent.Client, hash string, torrentID uint) error {
	state, err := s.repo.GetState(torrentID)
	if err != nil || state == nil {
		return err
	}
	if state.ImagesActive {
		return nil
	}
	peeks, err := s.repo.ListPeeks(torrentID)
	if err != nil {
		return err
	}
	for _, p := range peeks {
		if p.Raised || p.Status == data.TorrentPeekQueued || p.Status == data.TorrentPeekDownloading {
			return nil
		}
	}
	info, err := freshInfo(ctx, client, hash)
	if err != nil {
		if apperrors.IsNotFound(err) {
			return s.repo.DeleteState(torrentID)
		}
		return err
	}
	if state.SequentialBefore != nil && info.SeqDl != *state.SequentialBefore {
		if err := client.ToggleSequentialDownload(ctx, []string{hash}); err != nil {
			return mapClientError(err)
		}
	}
	if state.FirstLastBefore != nil && info.FLPiecePrio != *state.FirstLastBefore {
		if err := client.ToggleFirstLastPiecePrio(ctx, []string{hash}); err != nil {
			return mapClientError(err)
		}
	}
	if state.WasStopped && !IsStoppedState(info.State) {
		files, err := client.Files(ctx, hash)
		if err != nil {
			return mapClientError(err)
		}
		wanted := false
		for _, f := range files {
			if f.Priority > 0 && f.Progress < 1 {
				wanted = true
				break
			}
		}
		if !wanted {
			if err := client.Stop(ctx, []string{hash}); err != nil {
				return mapClientError(err)
			}
		}
	}
	s.integration.RequestSync()
	return s.repo.DeleteState(torrentID)
}

// onTorrentRemoved forgets the preview state of a torrent that left qBittorrent (nothing to
// restore any more); its running peeks fail.
func (s *TorrentPreviewService) onTorrentRemoved(_ context.Context, lt *LiveTorrent) {
	if lt.DBID == 0 {
		return
	}
	s.opMu.Lock()
	defer s.opMu.Unlock()
	if err := s.repo.DeleteState(lt.DBID); err != nil {
		s.logger.Warn("Failed to clear the preview state", zap.Uint("torrent", lt.DBID), zap.Error(err))
	}
	peeks, err := s.repo.ListPeeks(lt.DBID)
	if err != nil {
		return
	}
	for i := range peeks {
		if peeks[i].Active() {
			s.failPeekLocked(&peeks[i], "the torrent was removed from qBittorrent")
		}
	}
}

// --- Gallery ---

// TorrentPreviewImage is one image of the gallery.
type TorrentPreviewImage struct {
	Index    int     `json:"index"`
	Name     string  `json:"name"`
	Complete bool    `json:"complete"`
	Progress float64 `json:"progress"`
	Priority int     `json:"priority"`
	// VideoIndex is the video the image is about (name heuristics)
	VideoIndex *int   `json:"video_index,omitempty"`
	Size       *int64 `json:"size,omitempty"`
}

// TorrentPreviewFolder is a folder of images (contact sheets and thumbnails first).
type TorrentPreviewFolder struct {
	Path     string                `json:"path"`
	Kind     string                `json:"kind"`
	Images   []TorrentPreviewImage `json:"images"`
	Complete int                   `json:"complete"`
	// VideoIndex is the video every image of the folder is about
	VideoIndex *int `json:"video_index,omitempty"`
}

// TorrentPreviewVideo is one video of the torrent with its peek.
type TorrentPreviewVideo struct {
	Index      int              `json:"index"`
	Path       string           `json:"path"`
	Progress   float64          `json:"progress"`
	Priority   int              `json:"priority"`
	SceneID    *uint            `json:"scene_id,omitempty"`
	ImageCount int              `json:"image_count"`
	Peek       *TorrentPeekView `json:"peek,omitempty"`
	// Discardable: the peek data of the file may be discarded (partial, unwanted, not linked,
	// under a writable storage path)
	Discardable bool   `json:"discardable"`
	Size        *int64 `json:"size,omitempty"`
}

// TorrentPreviewSessionView is the images first session.
type TorrentPreviewSessionView struct {
	Active    bool       `json:"active"`
	Mode      string     `json:"mode"`
	UserID    *uint      `json:"user_id,omitempty"`
	StartedAt *time.Time `json:"started_at,omitempty"`
	// CanApplySelection: the user may send a selection with Done
	CanApplySelection bool `json:"can_apply_selection"`
}

// TorrentPreviewView is GET /torrents/:id/preview.
type TorrentPreviewView struct {
	TorrentID uint                      `json:"torrent_id"`
	Live      bool                      `json:"live"`
	Session   TorrentPreviewSessionView `json:"session"`
	Images    struct {
		Total    int    `json:"total"`
		Complete int    `json:"complete"`
		Wanted   int    `json:"wanted"`
		Size     *int64 `json:"size,omitempty"`
		Done     *int64 `json:"done,omitempty"`
	} `json:"images"`
	Folders []TorrentPreviewFolder `json:"folders"`
	Videos  []TorrentPreviewVideo  `json:"videos"`
	// Selection is the selection "for the user" (without what the preview raised)
	Selection []int `json:"selection"`
	// Active: something is downloading for the preview (refresh the view)
	Active bool `json:"active"`
}

// View returns the gallery of a torrent: its image folders, its videos and their peeks, the
// images first session.
func (s *TorrentPreviewService) View(ctx context.Context, access *UserAccess, id uint) (*TorrentPreviewView, error) {
	if _, err := s.integration.Client(); err != nil {
		return nil, err
	}
	row, lt, err := s.previewTarget(id)
	if err != nil {
		return nil, err
	}
	stored, err := s.torrentRepo.ListFiles(row.ID)
	if err != nil {
		return nil, apperrors.NewInternalError("failed to list the torrent files", err)
	}
	var files []qbittorrent.TorrentFile
	live := false
	if lt != nil {
		// snapshot or live within the request timeout (TorrentIntegration.FilesOf); live
		// here means "files of the torrent in qBittorrent" (not the stored rows)
		if fs, _, err := s.integration.FilesOf(ctx, lt); err == nil && fs != nil {
			files, live = fs, true
		} else if err != nil && !errors.Is(err, qbittorrent.ErrNotFound) {
			return nil, mapClientError(err)
		}
	}
	if files == nil {
		files = storedFiles(stored)
	}
	state, err := s.repo.GetState(row.ID)
	if err != nil {
		return nil, apperrors.NewInternalError("failed to read the preview state", err)
	}
	peeks, err := s.repo.ListPeeks(row.ID)
	if err != nil {
		return nil, apperrors.NewInternalError("failed to list the peeks", err)
	}
	peekByIndex := make(map[int]*data.TorrentPeek, len(peeks))
	for i := range peeks {
		peekByIndex[peeks[i].FileIndex] = &peeks[i]
	}
	sceneByIndex := map[int]*uint{}
	for _, f := range stored {
		sceneByIndex[f.FileIndex] = f.SceneID
	}
	seeSize := access.Has(PermFilesViewSize)
	isImage := s.isImageFunc()

	out := &TorrentPreviewView{TorrentID: row.ID, Live: live, Folders: []TorrentPreviewFolder{}, Videos: []TorrentPreviewVideo{}}
	if state != nil && state.ImagesActive {
		out.Session = TorrentPreviewSessionView{Active: true, Mode: state.ImagesMode, UserID: state.ImagesUserID,
			StartedAt: state.ImagesStartedAt, CanApplySelection: s.canApplySelection(access, state)}
	} else {
		out.Session.CanApplySelection = access.Has(PermTorrentsManage)
	}
	sel := previewSelection(files, state)
	// a running peek raised its file: the user's priority is the original one
	selected := map[int]bool{}
	for _, i := range sel {
		selected[i] = true
	}
	for _, p := range peeks {
		if p.Raised {
			selected[p.FileIndex] = p.OriginalPriority > 0
		}
	}
	out.Selection = []int{}
	for i, ok := range selected {
		if ok {
			out.Selection = append(out.Selection, i)
		}
	}
	sort.Ints(out.Selection)

	paths := make(map[int]string, len(files))
	for _, f := range files {
		paths[f.Index] = f.Name
	}
	matcher := newPreviewVideoMatcher(paths)
	folders := map[string]*TorrentPreviewFolder{}
	imageCount := map[int]int{}
	var imgSize, imgDone int64
	writable := s.writableStoragePaths()
	for _, f := range files {
		switch {
		case isImage(f.Name):
			dir, name := splitPreviewPath(f.Name)
			folder := folders[dir]
			if folder == nil {
				folder = &TorrentPreviewFolder{Path: dir, Images: []TorrentPreviewImage{}}
				folders[dir] = folder
			}
			img := TorrentPreviewImage{Index: f.Index, Name: name, Complete: f.Progress >= 1, Progress: f.Progress,
				Priority: f.Priority, VideoIndex: matcher.Match(f.Name)}
			if img.VideoIndex != nil {
				imageCount[*img.VideoIndex]++
			}
			if seeSize {
				img.Size = i64(f.Size)
			}
			folder.Images = append(folder.Images, img)
			out.Images.Total++
			imgSize += f.Size
			imgDone += int64(float64(f.Size) * f.Progress)
			if img.Complete {
				out.Images.Complete++
				folder.Complete++
			}
			if f.Priority > 0 {
				out.Images.Wanted++
				if !img.Complete && live {
					out.Active = true
				}
			}
		case isPreviewVideo(f.Name):
			v := TorrentPreviewVideo{Index: f.Index, Path: f.Name, Progress: f.Progress, Priority: f.Priority, SceneID: sceneByIndex[f.Index]}
			if seeSize {
				v.Size = i64(f.Size)
			}
			if p := peekByIndex[f.Index]; p != nil {
				v.Peek = s.peekViewOf(p)
				if p.Active() {
					out.Active = true
				}
				v.Discardable = live && !p.Active() && !p.Raised && f.Progress < 1 && f.Priority == 0 && v.SceneID == nil &&
					lt != nil && s.underWritable(lt, f.Name, writable)
			}
			out.Videos = append(out.Videos, v)
		}
	}
	// without a session, wanted images are a normal download, not a preview
	out.Active = (out.Session.Active && out.Active) || anyActivePeek(peeks)
	for i := range out.Videos {
		out.Videos[i].ImageCount = imageCount[out.Videos[i].Index]
	}
	if seeSize {
		out.Images.Size, out.Images.Done = i64(imgSize), i64(imgDone)
	}
	for _, folder := range folders {
		names := make([]string, len(folder.Images))
		for i, img := range folder.Images {
			names[i] = img.Name
		}
		folder.Kind = previewFolderKind(folder.Path, names)
		sort.Slice(folder.Images, func(i, j int) bool { return naturalLess(folder.Images[i].Name, folder.Images[j].Name) })
		var common *int
		for i, img := range folder.Images {
			if img.VideoIndex == nil || (i > 0 && (common == nil || *common != *img.VideoIndex)) {
				common = nil
				break
			}
			v := *img.VideoIndex
			common = &v
		}
		folder.VideoIndex = common
		out.Folders = append(out.Folders, *folder)
	}
	sort.Slice(out.Folders, func(i, j int) bool {
		a, b := out.Folders[i], out.Folders[j]
		if ra, rb := previewFolderRank(a.Kind), previewFolderRank(b.Kind); ra != rb {
			return ra < rb
		}
		return naturalLess(a.Path, b.Path)
	})
	return out, nil
}

func anyActivePeek(peeks []data.TorrentPeek) bool {
	for i := range peeks {
		if peeks[i].Active() {
			return true
		}
	}
	return false
}

// splitPreviewPath splits a "/" path into its folder ("" at the top) and name.
func splitPreviewPath(p string) (string, string) {
	p = strings.ReplaceAll(p, "\\", "/")
	if i := strings.LastIndexByte(p, '/'); i >= 0 {
		return p[:i], p[i+1:]
	}
	return "", p
}

// TorrentImageCountsResponse is GET /torrents/preview-summary: the image counts by torrent
// database id (torrents with images only).
type TorrentImageCountsResponse struct {
	Torrents map[uint]data.TorrentImageCount `json:"torrents"`
}

// ImageCounts counts the images of every torrent (list icon).
func (s *TorrentPreviewService) ImageCounts() (*TorrentImageCountsResponse, error) {
	counts, err := s.repo.ImageCounts(s.Settings().ImageExtensions)
	if err != nil {
		return nil, apperrors.NewInternalError("failed to count the torrent images", err)
	}
	return &TorrentImageCountsResponse{Torrents: counts}, nil
}

// --- Image serving ---

// Image variants.
const (
	PreviewImageThumb = "thumb"
	PreviewImageLarge = "large"
)

// safeTorrentFileName refuses a torrent file name that could leave the torrent's folder.
func safeTorrentFileName(name string) bool {
	if name == "" || strings.ContainsRune(name, 0) {
		return false
	}
	n := strings.ReplaceAll(name, "\\", "/")
	if strings.HasPrefix(n, "/") || (len(n) > 1 && n[1] == ':') {
		return false
	}
	for _, part := range strings.Split(n, "/") {
		if part == ".." {
			return false
		}
	}
	return true
}

// localTorrentFile resolves the GoonHub path of a torrent file through the path mappings:
// the download path first for an incomplete torrent using one, then the save path. The file
// name must stay inside the torrent, the resolved path (symlinks followed) inside the storage
// path it maps to, and it must be a regular file.
func (s *TorrentPreviewService) localTorrentFile(lt *LiveTorrent, row *data.Torrent, name string) (string, uint, error) {
	if !safeTorrentFileName(name) {
		return "", 0, apperrors.NewForbiddenError("this file name is not allowed")
	}
	var roots []string
	if lt != nil {
		if lt.Info.DownloadPath != "" && lt.Info.Progress < 1 {
			roots = append(roots, lt.Info.DownloadPath)
		}
		roots = append(roots, lt.Info.SavePath)
	} else if row != nil {
		roots = append(roots, row.SavePath)
	}
	mapper := s.integration.Mapper()
	paths, _ := s.storagePathRepo.List()
	rootOf := make(map[uint]string, len(paths))
	for _, p := range paths {
		rootOf[p.ID] = p.Path
	}
	mapped := false
	for _, root := range roots {
		local, spID, ok := mapper.LocalFilePath(root, name)
		if !ok {
			continue
		}
		mapped = true
		st, err := os.Lstat(local)
		if err != nil {
			continue
		}
		real, err := filepath.EvalSymlinks(local)
		if err != nil {
			continue
		}
		base, err := filepath.EvalSymlinks(rootOf[spID])
		if err != nil || rootOf[spID] == "" {
			return "", 0, apperrors.NewForbiddenError("the storage path of this file is unavailable")
		}
		if !pathHasPrefix(filepath.ToSlash(real), filepath.ToSlash(base)) {
			return "", 0, apperrors.NewForbiddenError("this file is outside its storage path")
		}
		if st.Mode()&os.ModeSymlink == 0 && !st.Mode().IsRegular() {
			return "", 0, apperrors.NewForbiddenError("this is not a regular file")
		}
		if rst, err := os.Stat(real); err != nil || !rst.Mode().IsRegular() {
			return "", 0, apperrors.NewForbiddenError("this is not a regular file")
		}
		return real, spID, nil
	}
	if !mapped {
		return "", 0, apperrors.NewConflictError("file", "the file is not under a mapped storage path")
	}
	return "", 0, apperrors.NewNotFoundError("file on disk", name)
}

// torrentFileAt returns the file of a torrent by index (live, else stored).
func (s *TorrentPreviewService) torrentFileAt(ctx context.Context, row *data.Torrent, lt *LiveTorrent, index int) (qbittorrent.TorrentFile, error) {
	if index < 0 {
		return qbittorrent.TorrentFile{}, apperrors.NewNotFoundError("torrent file", index)
	}
	var files []qbittorrent.TorrentFile
	if lt != nil {
		// the snapshot's entry when it is complete already (each image of the gallery is a
		// request: they must not each read the files from qBittorrent), else the files
		// through TorrentIntegration.FilesOf (live within the request timeout unless
		// qBittorrent is busy)
		for _, f := range lt.Files {
			if f.Index == index && f.Progress >= 1 {
				return f, nil
			}
		}
		if fs, _, err := s.integration.FilesOf(ctx, lt); err == nil {
			files = fs
		}
	}
	if files == nil {
		stored, err := s.torrentRepo.ListFiles(row.ID)
		if err != nil {
			return qbittorrent.TorrentFile{}, apperrors.NewInternalError("failed to list the torrent files", err)
		}
		files = storedFiles(stored)
	}
	for _, f := range files {
		if f.Index == index {
			return f, nil
		}
	}
	return qbittorrent.TorrentFile{}, apperrors.NewNotFoundError("torrent file", index)
}

// ImageFile returns the path of the resized image (WebP) of an image file of a torrent: only
// a file of that torrent (by index), only an image extension, only once completely
// downloaded, resolved through the path mappings; generated once and cached.
func (s *TorrentPreviewService) ImageFile(ctx context.Context, id uint, index int, variant string) (string, error) {
	if _, err := s.integration.Client(); err != nil {
		return "", err
	}
	maxDim := previewThumbSize
	switch variant {
	case "", PreviewImageThumb:
		variant = PreviewImageThumb
	case PreviewImageLarge:
		maxDim = previewLargeSize
	default:
		return "", apperrors.NewValidationErrorWithField("size", "size must be thumb or large")
	}
	row, lt, err := s.previewTarget(id)
	if err != nil {
		return "", err
	}
	f, err := s.torrentFileAt(ctx, row, lt, index)
	if err != nil {
		return "", err
	}
	if !s.isImageFunc()(f.Name) {
		return "", apperrors.NewValidationError("this file is not an image")
	}
	if f.Progress < 1 {
		return "", apperrors.NewConflictError("image", "the image is not downloaded yet")
	}
	local, _, err := s.localTorrentFile(lt, row, f.Name)
	if err != nil {
		return "", err
	}
	st, err := os.Stat(local)
	if err != nil {
		return "", apperrors.NewNotFoundError("file on disk", f.Name)
	}
	key := imageKey(row.TorrentID, index, st.Size(), st.ModTime(), variant)
	out, err := s.cache.Image(ctx, key, func(ctx context.Context, tmp string) error {
		gctx, cancel := context.WithTimeout(ctx, time.Minute)
		defer cancel()
		return s.tool.ResizeImage(gctx, local, tmp, maxDim, previewImageQuality)
	})
	if err != nil {
		if ctx.Err() != nil {
			return "", ctx.Err()
		}
		s.logger.Debug("Failed to resize a torrent image", zap.Uint("torrent", row.ID), zap.Int("index", index), zap.Error(err))
		return "", apperrors.NewValidationError("this image could not be read")
	}
	return out, nil
}

// writableStoragePaths returns the storage paths that are not read-only.
func (s *TorrentPreviewService) writableStoragePaths() map[uint]bool {
	out := map[uint]bool{}
	paths, err := s.storagePathRepo.List()
	if err != nil {
		return out
	}
	for _, p := range paths {
		if !p.ReadOnly {
			out[p.ID] = true
		}
	}
	return out
}

// underWritable reports whether a file of a live torrent maps to a writable storage path.
func (s *TorrentPreviewService) underWritable(lt *LiveTorrent, name string, writable map[uint]bool) bool {
	root := lt.Info.SavePath
	if lt.Info.DownloadPath != "" && lt.Info.Progress < 1 {
		root = lt.Info.DownloadPath
	}
	_, spID, ok := s.integration.Mapper().LocalFilePath(root, name)
	return ok && writable[spID]
}
