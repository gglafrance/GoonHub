package core

import (
	"context"
	"fmt"
	"goonhub/internal/data"
	"goonhub/pkg/oshash"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/lib/pq"
	"go.uber.org/zap"
)

const (
	// scanBatchSize is the number of new scenes to collect before flushing to DB
	scanBatchSize = 50
	// progressDBInterval is the minimum interval between DB progress writes
	progressDBInterval = 2 * time.Second
	// progressEventInterval is the minimum interval between SSE progress events
	progressEventInterval = 2 * time.Second
	// progressEventBatchSize is the number of files between SSE progress events
	progressEventBatchSize = 100
)

// ScanStatus represents the current state of a scan operation
type ScanStatus struct {
	Running     bool              `json:"running"`
	CurrentScan *data.ScanHistory `json:"current_scan,omitempty"`
}

// pendingScene holds data for a new scene that has not yet been flushed to DB
type pendingScene struct {
	scene       *data.Scene
	storagePath string
}

// scanLookupIndex provides in-memory lookup structures built once before a scan
type scanLookupIndex struct {
	// knownPaths is the set of stored_path values for non-deleted scenes, trashed ones included
	knownPaths map[string]struct{}
	// knownCopyPaths is the set of paths recorded as copies of a scene (scene_copies)
	knownCopyPaths map[string]struct{}
	// lookupByKey maps "size:filename" -> []ScanLookupEntry for move detection
	lookupByKey map[string][]data.ScanLookupEntry
	// bySize maps a file size to the live scenes (not trashed, not deleted) of that size, for
	// copy detection; scenes created by the running scan are added as they are found
	bySize map[int64][]copyCandidate
}

// copyCandidate is a live scene whose file may have the same content as a new file.
type copyCandidate struct {
	sceneID uint
	path    string
	// pending is set for a scene found by the running scan: its ID is known once its batch
	// is flushed
	pending *data.Scene
}

// oshashCache computes the oshash of each file at most once per scan.
type oshashCache struct {
	hashFile func(path string) (string, error)
	results  map[string]oshashResult
}

type oshashResult struct {
	hash string
	err  error
}

func newOshashCache(hashFile func(path string) (string, error)) *oshashCache {
	return &oshashCache{hashFile: hashFile, results: make(map[string]oshashResult)}
}

func (c *oshashCache) get(path string) (string, error) {
	if r, ok := c.results[path]; ok {
		return r.hash, r.err
	}
	hash, err := c.hashFile(path)
	c.results[path] = oshashResult{hash: hash, err: err}
	return hash, err
}

func buildScanLookupKey(size int64, filename string) string {
	return fmt.Sprintf("%d:%s", size, filename)
}

// ScanService handles scanning storage paths for new scene files
type ScanService struct {
	storagePathService *StoragePathService
	sceneRepo          data.SceneRepository
	sceneCopyRepo      data.SceneCopyRepository
	scanHistoryRepo    data.ScanHistoryRepository
	processingService  *SceneProcessingService
	eventBus           *EventBus
	logger             *zap.Logger
	indexer            SceneIndexer
	// hashFile computes the oshash of a file (oshash.FromFile; replaced in tests)
	hashFile func(path string) (string, error)
	// torrentGuard skips the files of incomplete torrent downloads (docs/TORRENTS.md); nil =
	// no guard
	torrentGuard TorrentFileGuard

	mu          sync.Mutex
	currentScan *data.ScanHistory
	cancelFunc  context.CancelFunc
}

// NewScanService creates a new scan service
func NewScanService(
	storagePathService *StoragePathService,
	sceneRepo data.SceneRepository,
	sceneCopyRepo data.SceneCopyRepository,
	scanHistoryRepo data.ScanHistoryRepository,
	processingService *SceneProcessingService,
	eventBus *EventBus,
	logger *zap.Logger,
) *ScanService {
	return &ScanService{
		storagePathService: storagePathService,
		sceneRepo:          sceneRepo,
		sceneCopyRepo:      sceneCopyRepo,
		scanHistoryRepo:    scanHistoryRepo,
		processingService:  processingService,
		eventBus:           eventBus,
		logger:             logger.With(zap.String("component", "scan_service")),
		hashFile:           oshash.FromFile,
	}
}

// ListSceneCopies returns the files recorded as copies of a scene (read-only information).
func (s *ScanService) ListSceneCopies(sceneID uint) ([]data.SceneCopy, error) {
	copies, err := s.sceneCopyRepo.ListBySceneID(sceneID)
	if err != nil {
		return nil, fmt.Errorf("failed to list scene copies: %w", err)
	}
	return copies, nil
}

// SetTorrentFileGuard sets the guard skipping the files of incomplete torrent downloads.
func (s *ScanService) SetTorrentFileGuard(guard TorrentFileGuard) {
	s.torrentGuard = guard
}

// SetIndexer sets the scene indexer for search index updates
func (s *ScanService) SetIndexer(indexer SceneIndexer) {
	s.indexer = indexer
}

// RecoverInterruptedScans marks any scans left in running state as failed
func (s *ScanService) RecoverInterruptedScans() {
	if err := s.scanHistoryRepo.MarkInterruptedAsFailedOnStartup(); err != nil {
		s.logger.Error("Failed to recover interrupted scans", zap.Error(err))
	} else {
		s.logger.Info("Recovered interrupted scans on startup")
	}
}

// StartScan initiates a new scan of all storage paths
func (s *ScanService) StartScan(_ context.Context) (*data.ScanHistory, error) {
	s.mu.Lock()
	if s.currentScan != nil && s.currentScan.Status == data.ScanStatusRunning {
		s.mu.Unlock()
		return nil, fmt.Errorf("a scan is already running")
	}

	// Create new scan record
	now := time.Now()
	scan := &data.ScanHistory{
		Status:    data.ScanStatusRunning,
		StartedAt: now,
		CreatedAt: now,
	}

	if err := s.scanHistoryRepo.Create(scan); err != nil {
		s.mu.Unlock()
		return nil, fmt.Errorf("failed to create scan record: %w", err)
	}

	s.currentScan = scan

	// Create cancellable context from background - NOT from request context
	// The scan runs as a background job and should not be cancelled when the HTTP request completes
	scanCtx, cancel := context.WithCancel(context.Background())
	s.cancelFunc = cancel
	started := *scan // the scan itself changes under s.mu while it runs
	s.mu.Unlock()

	// Publish start event
	s.publishEvent("scan:started", &started)

	// Run scan in background
	go s.runScan(scanCtx, scan)

	return &started, nil
}

// CancelScan cancels the currently running scan
func (s *ScanService) CancelScan() error {
	s.mu.Lock()
	defer s.mu.Unlock()

	if s.currentScan == nil || s.currentScan.Status != data.ScanStatusRunning {
		return fmt.Errorf("no scan is currently running")
	}

	if s.cancelFunc != nil {
		s.cancelFunc()
	}

	return nil
}

// GetStatus returns the current scan status
func (s *ScanService) GetStatus() ScanStatus {
	s.mu.Lock()
	defer s.mu.Unlock()

	if s.currentScan != nil && s.currentScan.Status == data.ScanStatusRunning {
		current := *s.currentScan
		return ScanStatus{
			Running:     true,
			CurrentScan: &current,
		}
	}

	return ScanStatus{Running: false}
}

// GetHistory returns paginated scan history
func (s *ScanService) GetHistory(page, limit int) ([]data.ScanHistory, int64, error) {
	if page < 1 {
		page = 1
	}
	if limit < 1 {
		limit = 20
	}
	if limit > 100 {
		limit = 100
	}
	return s.scanHistoryRepo.List(page, limit)
}

// buildLookupIndex pre-loads all scene path and size/filename data into memory
// so that the walk loop can do in-memory lookups instead of per-file DB queries.
func (s *ScanService) buildLookupIndex() (*scanLookupIndex, error) {
	// Load known paths (non-deleted scenes)
	knownPaths, err := s.sceneRepo.GetAllStoredPathSet()
	if err != nil {
		return nil, fmt.Errorf("failed to load stored path set: %w", err)
	}

	// Load scan lookup entries (all scenes, including soft-deleted) for move detection
	entries, err := s.sceneRepo.GetScanLookupEntries()
	if err != nil {
		return nil, fmt.Errorf("failed to load scan lookup entries: %w", err)
	}

	// Load the paths already recorded as copies of a scene
	knownCopyPaths, err := s.sceneCopyRepo.GetAllStoredPathSet()
	if err != nil {
		return nil, fmt.Errorf("failed to load scene copy paths: %w", err)
	}

	lookupByKey := make(map[string][]data.ScanLookupEntry, len(entries))
	bySize := make(map[int64][]copyCandidate)
	for _, e := range entries {
		// A scene in the trash keeps its file until it is deleted for good: its path stays
		// known, so a scan skips the file instead of adding it again as a new scene
		if e.IsTrashed && !e.IsDeleted && e.StoredPath != "" {
			knownPaths[e.StoredPath] = struct{}{}
		}
		key := buildScanLookupKey(e.Size, e.OriginalFilename)
		lookupByKey[key] = append(lookupByKey[key], e)
		if !e.IsDeleted && !e.IsTrashed && e.Size > 0 && e.StoredPath != "" {
			bySize[e.Size] = append(bySize[e.Size], copyCandidate{sceneID: e.ID, path: e.StoredPath})
		}
	}

	s.logger.Info("Scan lookup index built",
		zap.Int("known_paths", len(knownPaths)),
		zap.Int("known_copy_paths", len(knownCopyPaths)),
		zap.Int("lookup_entries", len(entries)),
	)

	return &scanLookupIndex{
		knownPaths:     knownPaths,
		knownCopyPaths: knownCopyPaths,
		lookupByKey:    lookupByKey,
		bySize:         bySize,
	}, nil
}

// matchCopy looks for a live scene whose file has the same content as the file at path: same
// size (size index) and same oshash. A candidate whose file cannot be read (missing,
// unreadable) is never matched. A candidate found earlier in the same scan gets its ID by
// flushing the pending batch. Returns the scene ID and the oshash of the file.
func matchCopy(path string, size int64, idx *scanLookupIndex, hashes *oshashCache, flush func()) (uint, string, bool) {
	candidates := idx.bySize[size]
	if len(candidates) == 0 {
		return 0, "", false
	}
	hash, err := hashes.get(path)
	if err != nil {
		return 0, "", false
	}
	for _, c := range candidates {
		if c.path == path {
			continue
		}
		candidateHash, err := hashes.get(c.path)
		if err != nil || candidateHash != hash {
			continue
		}
		id := c.sceneID
		if c.pending != nil {
			if c.pending.ID == 0 {
				flush()
			}
			id = c.pending.ID
		}
		if id == 0 {
			continue // the scene could not be created
		}
		return id, hash, true
	}
	return 0, "", false
}

// runScan performs the actual scan operation
func (s *ScanService) runScan(ctx context.Context, scan *data.ScanHistory) {
	// Get all storage paths
	paths, err := s.storagePathService.List()
	if err != nil {
		s.completeScan(scan, data.ScanStatusFailed, fmt.Sprintf("failed to get storage paths: %v", err))
		return
	}

	if len(paths) == 0 {
		s.completeScan(scan, data.ScanStatusCompleted, "")
		return
	}

	var filesFound, scenesAdded, scenesSkipped, scenesRemoved, scenesMoved, copiesFound, scanErrors int
	lastProgressDBWrite := time.Now()
	lastProgressEvent := time.Now()

	// Phase 1: Detect missing files (scenes whose source files no longer exist)
	scenesRemoved = s.detectMissingFiles(ctx, scan, paths)
	if ctx.Err() != nil {
		s.completeScan(scan, data.ScanStatusCancelled, "")
		return
	}

	// Pre-load lookup data into memory (eliminates ~80k+ per-file DB queries). Built after
	// phase 1 so that a scene just marked missing is seen as soft-deleted: a move then
	// restores it, and it is not a copy candidate.
	lookupIdx, err := s.buildLookupIndex()
	if err != nil {
		s.completeScan(scan, data.ScanStatusFailed, fmt.Sprintf("failed to build lookup index: %v", err))
		return
	}

	// Pending batch for new scenes
	var pendingBatch []pendingScene
	// Copies of existing scenes found by this scan, and the already recorded copies seen
	var pendingCopies []*data.SceneCopy
	var seenCopyPaths []string
	hashes := newOshashCache(s.hashFile)

	// flushBatch writes pending scenes to DB, indexes them, and submits for processing
	flushBatch := func() {
		if len(pendingBatch) == 0 {
			return
		}

		batch := pendingBatch
		pendingBatch = nil

		// Collect scene pointers for batch create
		scenes := make([]*data.Scene, len(batch))
		for i := range batch {
			scenes[i] = batch[i].scene
		}

		// Batch create in DB; a failed batch is retried scene by scene so that one bad row
		// does not drop the others
		created, failed, err := createScenesResilient(s.sceneRepo, scenes, scanBatchSize)
		if err != nil {
			s.logger.Warn("Scan batch insert failed, scenes inserted one by one", zap.Error(err), zap.Int("count", len(scenes)), zap.Int("failed", len(failed)))
		}
		for _, sc := range failed {
			s.logger.Error("Failed to create scene", zap.String("stored_path", sc.StoredPath))
		}
		scanErrors += len(failed)
		scenesAdded -= len(failed)
		scenes = created
		if len(scenes) == 0 {
			return
		}

		// Add newly created paths to the lookup index so duplicates within
		// the same scan are correctly skipped
		for _, sc := range scenes {
			lookupIdx.knownPaths[sc.StoredPath] = struct{}{}
		}

		// Log each created scene and publish events
		for _, sc := range scenes {
			s.logger.Info("Scene record created",
				zap.Uint("scene_id", sc.ID),
				zap.String("stored_path", sc.StoredPath),
				zap.String("title", sc.Title),
			)
			s.publishEvent("scan:scene_added", map[string]any{
				"scene_id":   sc.ID,
				"scene_path": sc.StoredPath,
				"title":      sc.Title,
			})
		}

		// Batch index in search engine
		if s.indexer != nil {
			sceneValues := make([]data.Scene, len(scenes))
			for i, sc := range scenes {
				sceneValues[i] = *sc
			}
			if err := s.indexer.BulkUpdateSceneIndex(sceneValues); err != nil {
				s.logger.Warn("Failed to batch index scenes for search", zap.Error(err), zap.Int("count", len(scenes)))
			}
		}

		// Submit for processing
		if s.processingService != nil {
			for _, sc := range scenes {
				if err := s.processingService.SubmitScene(sc.ID, sc.StoredPath); err != nil {
					s.logger.Warn("Failed to submit scene for processing",
						zap.Uint("scene_id", sc.ID),
						zap.Error(err),
					)
				}
			}
		}
	}

	// flushCopies records the copies found since the last flush (rows only: the files are
	// never touched)
	flushCopies := func() {
		if len(pendingCopies) == 0 {
			return
		}
		copies := pendingCopies
		pendingCopies = nil
		if err := s.sceneCopyRepo.CreateBatch(copies); err != nil {
			s.logger.Error("Failed to record scene copies", zap.Error(err), zap.Int("count", len(copies)))
			scanErrors += len(copies)
			copiesFound -= len(copies)
		}
	}

	// flushAll writes everything the scan has pending: new scenes, new copies, and the
	// last_seen_at of the copies already recorded (one batched update)
	flushAll := func() {
		flushBatch()
		flushCopies()
		if len(seenCopyPaths) > 0 {
			if err := s.sceneCopyRepo.TouchLastSeen(seenCopyPaths, time.Now()); err != nil {
				s.logger.Warn("Failed to update last_seen_at of scene copies", zap.Error(err), zap.Int("count", len(seenCopyPaths)))
			}
			seenCopyPaths = nil
		}
	}

	publishProgress := func(currentPath, currentFile string) {
		s.publishEvent("scan:progress", map[string]any{
			"files_found":    filesFound,
			"videos_added":   scenesAdded,
			"videos_skipped": scenesSkipped,
			"videos_removed": scenesRemoved,
			"videos_moved":   scenesMoved,
			"copies_found":   copiesFound,
			"errors":         scanErrors,
			"current_path":   currentPath,
			"current_file":   currentFile,
			// Legacy keys, kept for existing listeners
			"scenes_added":   scenesAdded,
			"scenes_skipped": scenesSkipped,
			"scenes_removed": scenesRemoved,
			"scenes_moved":   scenesMoved,
		})
		lastProgressEvent = time.Now()
	}

	for _, storagePath := range paths {
		select {
		case <-ctx.Done():
			// Flush any remaining pending scenes and copies before cancelling
			flushAll()
			s.completeScan(scan, data.ScanStatusCancelled, "")
			return
		default:
		}

		// Update current path (in-memory only, DB write is batched)
		s.updateScanProgressInMemory(scan, &storagePath.Path, nil, scan.PathsScanned, filesFound, scenesAdded, scenesSkipped, scenesRemoved, scenesMoved, copiesFound, scanErrors)

		err := filepath.WalkDir(storagePath.Path, func(path string, d os.DirEntry, walkErr error) error {
			select {
			case <-ctx.Done():
				return ctx.Err()
			default:
			}

			if walkErr != nil {
				s.logger.Warn("Error walking path",
					zap.String("path", path),
					zap.Error(walkErr),
				)
				scanErrors++
				return nil // Continue walking
			}

			if d.IsDir() {
				return nil
			}

			// Check if it's a video file
			ext := strings.ToLower(filepath.Ext(d.Name()))
			if !isVideoExtension(ext) {
				return nil
			}

			// A path in a legacy encoding cannot be stored (PostgreSQL text is UTF-8)
			if !validScanPath(path) {
				s.logger.Warn("Skipped a video whose path is not valid UTF-8 (rename the file to add it)",
					zap.String("path", strings.ToValidUTF8(path, "?")),
				)
				scanErrors++
				return nil
			}

			// A file of an incomplete torrent download never becomes a scene (it is picked up by
			// a later scan once complete)
			if s.torrentGuard != nil && s.torrentGuard.IsIncomplete(path) {
				scenesSkipped++
				return nil
			}

			filesFound++
			currentFile := path

			// Batched progress: update in-memory always, write to DB periodically
			s.updateScanProgressInMemory(scan, &storagePath.Path, &currentFile, scan.PathsScanned, filesFound, scenesAdded, scenesSkipped, scenesRemoved, scenesMoved, copiesFound, scanErrors)
			if time.Since(lastProgressDBWrite) > progressDBInterval {
				s.flushScanProgressToDB(scan)
				lastProgressDBWrite = time.Now()
			}

			// Send batched SSE progress events
			if filesFound%progressEventBatchSize == 0 || time.Since(lastProgressEvent) > progressEventInterval {
				publishProgress(storagePath.Path, currentFile)
			}

			// In-memory check: does scene already exist at this path?
			if _, exists := lookupIdx.knownPaths[path]; exists {
				scenesSkipped++
				return nil
			}

			// In-memory check: is this path a recorded copy of a scene?
			if _, exists := lookupIdx.knownCopyPaths[path]; exists {
				copiesFound++
				seenCopyPaths = append(seenCopyPaths, path)
				return nil
			}

			// Get file info from DirEntry (cached, no extra syscall)
			info, err := d.Info()
			if err != nil {
				s.logger.Warn("Error getting file info",
					zap.String("path", path),
					zap.Error(err),
				)
				scanErrors++
				return nil
			}

			// In-memory move detection: check if size+filename matches a known scene
			filename := filepath.Base(path)
			lookupKey := buildScanLookupKey(info.Size(), filename)
			if candidates, ok := lookupIdx.lookupByKey[lookupKey]; ok {
				if handled := s.handleMovedFile(candidates, path, info, &storagePath, &scenesMoved, &scanErrors); handled {
					// Also add the new path to knownPaths so we don't re-process it
					lookupIdx.knownPaths[path] = struct{}{}
					return nil
				}
			}

			// Copy detection: a live scene of the same size whose file has the same oshash.
			// The file is recorded as a copy of that scene instead of becoming a new scene.
			if sceneID, hash, ok := matchCopy(path, info.Size(), lookupIdx, hashes, flushBatch); ok {
				spID := storagePath.ID
				pendingCopies = append(pendingCopies, &data.SceneCopy{
					SceneID:       sceneID,
					StoredPath:    path,
					StoragePathID: &spID,
					Size:          info.Size(),
					Oshash:        hash,
				})
				lookupIdx.knownCopyPaths[path] = struct{}{}
				copiesFound++
				s.logger.Info("Copy of an existing scene recognised",
					zap.Uint("scene_id", sceneID),
					zap.String("path", path),
				)
				if len(pendingCopies) >= scanBatchSize {
					flushCopies()
				}
				return nil
			}

			// New scene: build record and add to pending batch
			scene := s.buildSceneRecord(path, info, &storagePath)
			pendingBatch = append(pendingBatch, pendingScene{scene: scene, storagePath: storagePath.Path})
			scenesAdded++
			// A later file of the same scan with the same content becomes a copy of this scene
			if scene.Size > 0 {
				lookupIdx.bySize[scene.Size] = append(lookupIdx.bySize[scene.Size], copyCandidate{path: path, pending: scene})
			}

			// Flush batch if it's full
			if len(pendingBatch) >= scanBatchSize {
				flushBatch()
			}

			return nil
		})

		if err != nil {
			if err == context.Canceled {
				flushAll()
				s.completeScan(scan, data.ScanStatusCancelled, "")
				return
			}
			s.logger.Error("Error scanning storage path",
				zap.String("path", storagePath.Path),
				zap.Error(err),
			)
			scanErrors++
		}

		s.updateScanProgressInMemory(scan, scan.CurrentPath, scan.CurrentFile, scan.PathsScanned+1, filesFound, scenesAdded, scenesSkipped, scenesRemoved, scenesMoved, copiesFound, scanErrors)
	}

	// Flush any remaining pending scenes and copies
	flushAll()

	// Update final stats
	s.updateScanProgressInMemory(scan, scan.CurrentPath, scan.CurrentFile, scan.PathsScanned, filesFound, scenesAdded, scenesSkipped, scenesRemoved, scenesMoved, copiesFound, scanErrors)

	s.completeScan(scan, data.ScanStatusCompleted, "")
}

// handleMovedFile checks lookup candidates and handles a moved/restored file.
// Returns true if the file was handled as a move (caller should skip creation).
func (s *ScanService) handleMovedFile(candidates []data.ScanLookupEntry, newPath string, info fs.FileInfo, storagePath *data.StoragePath, scenesMoved, scanErrors *int) bool {
	for _, candidate := range candidates {
		wasSoftDeleted := candidate.IsDeleted
		oldPathMissing := false
		if !wasSoftDeleted {
			if _, statErr := os.Stat(candidate.StoredPath); os.IsNotExist(statErr) {
				oldPathMissing = true
			}
		}

		if !wasSoftDeleted && !oldPathMissing {
			continue // Old file still exists - this is a copy, not a move
		}

		oldPath := candidate.StoredPath

		// Restore soft-deleted scene first
		if wasSoftDeleted {
			if err := s.sceneRepo.Restore(candidate.ID); err != nil {
				s.logger.Warn("Error restoring soft-deleted scene",
					zap.Uint("scene_id", candidate.ID),
					zap.Error(err),
				)
				*scanErrors++
				return true
			}
		}

		// Update the stored path
		if err := s.sceneRepo.UpdateStoredPath(candidate.ID, newPath, &storagePath.ID); err != nil {
			s.logger.Warn("Error updating moved scene path",
				zap.Uint("scene_id", candidate.ID),
				zap.String("old_path", oldPath),
				zap.String("new_path", newPath),
				zap.Error(err),
			)
			*scanErrors++
			return true
		}

		// Re-index the scene
		if s.indexer != nil {
			// Fetch full scene for indexing (moved files are rare, so individual fetch is acceptable)
			if scene, err := s.sceneRepo.GetByID(candidate.ID); err == nil {
				if err := s.indexer.IndexScene(scene); err != nil {
					s.logger.Warn("Failed to re-index restored scene",
						zap.Uint("scene_id", candidate.ID),
						zap.Error(err),
					)
				}
			}
		}

		*scenesMoved++
		s.logger.Info("Scene file moved/restored detected",
			zap.Uint("scene_id", candidate.ID),
			zap.String("old_path", oldPath),
			zap.String("new_path", newPath),
			zap.Bool("was_soft_deleted", wasSoftDeleted),
		)

		s.publishEvent("scan:scene_moved", map[string]any{
			"scene_id": candidate.ID,
			"old_path": oldPath,
			"new_path": newPath,
		})

		return true
	}

	return false
}

// detectMissingFiles checks all scenes with storage paths and soft-deletes those whose files no longer exist.
// Uses lightweight ScenePathInfo instead of full Scene objects.
func (s *ScanService) detectMissingFiles(ctx context.Context, scan *data.ScanHistory, storagePaths []data.StoragePath) int {
	// Build a set of valid storage path IDs
	validPathIDs := make(map[uint]struct{})
	for _, sp := range storagePaths {
		validPathIDs[sp.ID] = struct{}{}
	}

	// Get lightweight scene path info (only id, stored_path, storage_path_id, title)
	sceneInfos, err := s.sceneRepo.GetScenePathsForMissingDetection()
	if err != nil {
		s.logger.Error("Failed to get scenes for missing file detection", zap.Error(err))
		return 0
	}

	var scenesRemoved int
	for _, info := range sceneInfos {
		select {
		case <-ctx.Done():
			return scenesRemoved
		default:
		}

		// Skip scenes not in our scanned storage paths
		if _, ok := validPathIDs[info.StoragePathID]; !ok {
			continue
		}

		// Check if file exists
		if _, err := os.Stat(info.StoredPath); os.IsNotExist(err) {
			// File doesn't exist - soft-delete the scene
			if err := s.sceneRepo.MarkAsMissing(info.ID); err != nil {
				s.logger.Warn("Failed to soft-delete missing scene",
					zap.Uint("scene_id", info.ID),
					zap.String("stored_path", info.StoredPath),
					zap.Error(err),
				)
				continue
			}

			// Remove from search index
			if s.indexer != nil {
				if err := s.indexer.DeleteSceneIndex(info.ID); err != nil {
					s.logger.Warn("Failed to remove missing scene from search index",
						zap.Uint("scene_id", info.ID),
						zap.Error(err),
					)
				}
			}

			scenesRemoved++
			s.logger.Info("Scene file missing - soft deleted",
				zap.Uint("scene_id", info.ID),
				zap.String("stored_path", info.StoredPath),
				zap.String("title", info.Title),
			)

			s.publishEvent("scan:scene_removed", map[string]any{
				"scene_id":   info.ID,
				"scene_path": info.StoredPath,
				"title":      info.Title,
			})
		}
	}

	return scenesRemoved
}

// buildSceneRecord creates a Scene struct from file path and info without writing to DB.
func (s *ScanService) buildSceneRecord(path string, info fs.FileInfo, storagePath *data.StoragePath) *data.Scene {
	return newScannedSceneRecord(path, info, &storagePath.ID)
}

// newScannedSceneRecord builds the record of a scene found on disk, as the scan creates it.
func newScannedSceneRecord(path string, info fs.FileInfo, storagePathID *uint) *data.Scene {
	filename := filepath.Base(path)
	title := strings.TrimSuffix(filename, filepath.Ext(filename))

	scene := &data.Scene{
		Title:            title,
		OriginalFilename: filename,
		StoredPath:       path,
		Size:             info.Size(),
		ProcessingStatus: "pending",
		Tags:             pq.StringArray{},
		Actors:           pq.StringArray{},
		StoragePathID:    storagePathID,
	}

	modTime := info.ModTime()
	scene.FileCreatedAt = &modTime

	return scene
}

// updateScanProgressInMemory updates the in-memory scan state without writing to DB.
// This allows status queries to return current progress while batching DB writes.
func (s *ScanService) updateScanProgressInMemory(scan *data.ScanHistory, currentPath, currentFile *string, pathsScanned, filesFound, scenesAdded, scenesSkipped, scenesRemoved, scenesMoved, copiesFound, errors int) {
	s.mu.Lock()
	defer s.mu.Unlock()

	scan.CurrentPath = currentPath
	scan.CurrentFile = currentFile
	scan.PathsScanned = pathsScanned
	scan.FilesFound = filesFound
	scan.VideosAdded = scenesAdded
	scan.VideosSkipped = scenesSkipped
	scan.VideosRemoved = scenesRemoved
	scan.VideosMoved = scenesMoved
	scan.CopiesFound = copiesFound
	scan.Errors = errors
}

// flushScanProgressToDB writes the current in-memory scan state to the database.
func (s *ScanService) flushScanProgressToDB(scan *data.ScanHistory) {
	s.mu.Lock()
	defer s.mu.Unlock()

	if err := s.scanHistoryRepo.Update(scan); err != nil {
		s.logger.Warn("Failed to update scan progress", zap.Error(err))
	}
}

// completeScan marks the scan as complete
func (s *ScanService) completeScan(scan *data.ScanHistory, status string, errorMessage string) {
	s.mu.Lock()
	defer s.mu.Unlock()

	// Only the current scan releases the cancel function: the next scan can start from here on,
	// and sets its own.
	if s.currentScan == scan && s.cancelFunc != nil {
		s.cancelFunc()
		s.cancelFunc = nil
	}

	now := time.Now()
	scan.Status = status
	scan.CompletedAt = &now
	scan.CurrentPath = nil
	scan.CurrentFile = nil

	if errorMessage != "" {
		scan.ErrorMessage = &errorMessage
	}

	if err := s.scanHistoryRepo.Update(scan); err != nil {
		s.logger.Error("Failed to update scan completion status", zap.Error(err))
	}

	// Publish completion event
	eventType := "scan:completed"
	if status == data.ScanStatusFailed {
		eventType = "scan:failed"
	} else if status == data.ScanStatusCancelled {
		eventType = "scan:cancelled"
	}

	s.publishEvent(eventType, scan)

	s.logger.Info("Scan completed",
		zap.Uint("scan_id", scan.ID),
		zap.String("status", status),
		zap.Int("files_found", scan.FilesFound),
		zap.Int("scenes_added", scan.VideosAdded),
		zap.Int("scenes_skipped", scan.VideosSkipped),
		zap.Int("scenes_removed", scan.VideosRemoved),
		zap.Int("scenes_moved", scan.VideosMoved),
		zap.Int("copies_found", scan.CopiesFound),
		zap.Int("errors", scan.Errors),
	)
}

// publishEvent publishes an event to the event bus
func (s *ScanService) publishEvent(eventType string, data any) {
	if s.eventBus == nil {
		return
	}

	s.eventBus.Publish(SceneEvent{
		Type:    eventType,
		SceneID: 0, // Scan events are not scene-specific
		Data:    data,
	})
}

// isVideoExtension checks if the extension is a valid video extension
func isVideoExtension(ext string) bool {
	switch ext {
	case ".mp4", ".mkv", ".avi", ".mov", ".webm", ".wmv", ".m4v":
		return true
	default:
		return false
	}
}
