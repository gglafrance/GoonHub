package core

import (
	"context"
	"errors"
	"fmt"
	"os"

	"goonhub/internal/data"

	"go.uber.org/zap"
)

// ErrScanRunning is returned by ImportFiles while a library scan runs (retry later: the scan
// may pick the files up itself).
var ErrScanRunning = errors.New("a library scan is running")

// ScanImportLookup finds the library files a targeted import compares a new file with
// (data.TorrentLinkRepository implements it).
type ScanImportLookup interface {
	FindLibraryByPaths(paths []string) (map[string]data.LibraryFile, error)
	FindLibraryBySizes(sizes []int64) ([]data.LibraryFile, error)
}

// ImportedFile is the outcome of importing one file.
type ImportedFile struct {
	Path    string
	SceneID uint
	// Created: a new scene was created; Copy: the file was recorded as a copy of SceneID;
	// Existing: the path already was a scene (or copy) of the library
	Created  bool
	Copy     bool
	Existing bool
	// Skipped explains why nothing was done ("" otherwise)
	Skipped string
}

// ImportFiles imports given files into the library exactly as a scan would for these files:
// a path already known is left alone, a file with the same size and oshash as a live scene is
// recorded as one of its copies, any other file becomes a new scene (indexed, then submitted
// for processing with the on_import triggers). Files of incomplete torrent downloads are
// skipped. Refused with ErrScanRunning while a scan runs; holds the scan lock meanwhile so a
// scan cannot start in the middle (its index then includes the new scenes). The files are only
// read (oshash).
func (s *ScanService) ImportFiles(ctx context.Context, paths []string, lookup ScanImportLookup) ([]ImportedFile, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.currentScan != nil && s.currentScan.Status == "running" {
		return nil, ErrScanRunning
	}
	storagePaths, err := s.storagePathService.List()
	if err != nil {
		return nil, fmt.Errorf("failed to list storage paths: %w", err)
	}
	known, err := lookup.FindLibraryByPaths(paths)
	if err != nil {
		return nil, err
	}
	out := make([]ImportedFile, 0, len(paths))
	for _, path := range paths {
		if err := ctx.Err(); err != nil {
			return out, err
		}
		res := ImportedFile{Path: path}
		if lf, ok := known[path]; ok {
			res.SceneID, res.Existing, res.Copy = lf.SceneID, true, lf.IsCopy
			out = append(out, res)
			continue
		}
		s.importOne(path, storagePaths, lookup, &res)
		out = append(out, res)
	}
	return out, nil
}

func (s *ScanService) importOne(path string, storagePaths []data.StoragePath, lookup ScanImportLookup, res *ImportedFile) {
	if !validScanPath(path) {
		res.Skipped = "the path is not valid UTF-8"
		return
	}
	if s.torrentGuard != nil && s.torrentGuard.IsIncomplete(path) {
		res.Skipped = "the download is not complete"
		return
	}
	info, err := os.Stat(path)
	if err != nil || !info.Mode().IsRegular() {
		res.Skipped = "the file is not readable"
		return
	}
	var storagePath *data.StoragePath
	for i := range storagePaths {
		if pathWithin(path, storagePaths[i].Path) {
			storagePath = &storagePaths[i]
			break
		}
	}
	if storagePath == nil {
		res.Skipped = "the file is not under a storage path"
		return
	}

	// copy detection: a live scene (or copy) of the same size with the same oshash
	if info.Size() > 0 {
		candidates, err := lookup.FindLibraryBySizes([]int64{info.Size()})
		if err != nil {
			res.Skipped = "the library could not be read"
			s.logger.Warn("Targeted import: candidate lookup failed", zap.String("path", path), zap.Error(err))
			return
		}
		if len(candidates) > 0 {
			hash, err := s.hashFile(path)
			if err == nil {
				for _, c := range candidates {
					if c.Path == path {
						continue
					}
					candidateHash := c.Oshash
					if candidateHash == "" {
						if candidateHash, err = s.hashFile(c.Path); err != nil {
							continue
						}
					}
					if candidateHash != hash {
						continue
					}
					spID := storagePath.ID
					if err := s.sceneCopyRepo.CreateBatch([]*data.SceneCopy{{SceneID: c.SceneID, StoredPath: path, StoragePathID: &spID, Size: info.Size(), Oshash: hash}}); err != nil {
						res.Skipped = "the copy could not be recorded"
						s.logger.Error("Targeted import: failed to record a copy", zap.String("path", path), zap.Error(err))
						return
					}
					res.SceneID, res.Copy = c.SceneID, true
					s.logger.Info("Copy of an existing scene recognised", zap.Uint("scene_id", c.SceneID), zap.String("path", path))
					return
				}
			}
		}
	}

	scene := newScannedSceneRecord(path, info, &storagePath.ID)
	created, failed, err := createScenesResilient(s.sceneRepo, []*data.Scene{scene}, 1)
	if len(failed) > 0 || len(created) == 0 {
		res.Skipped = "the scene could not be created"
		s.logger.Error("Targeted import: failed to create a scene", zap.String("stored_path", path), zap.Error(err))
		return
	}
	res.SceneID, res.Created = scene.ID, true
	s.logger.Info("Scene record created", zap.Uint("scene_id", scene.ID), zap.String("stored_path", path), zap.String("title", scene.Title))
	s.publishEvent("scan:scene_added", map[string]any{"scene_id": scene.ID, "scene_path": scene.StoredPath, "title": scene.Title})
	if s.indexer != nil {
		if err := s.indexer.BulkUpdateSceneIndex([]data.Scene{*scene}); err != nil {
			s.logger.Warn("Failed to index an imported scene", zap.Uint("scene_id", scene.ID), zap.Error(err))
		}
	}
	if s.processingService != nil {
		if err := s.processingService.SubmitScene(scene.ID, scene.StoredPath); err != nil {
			s.logger.Warn("Failed to submit scene for processing", zap.Uint("scene_id", scene.ID), zap.Error(err))
		}
	}
}
