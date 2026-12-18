package core

import (
	"context"
	"errors"
	"sort"
	"strconv"
	"time"

	"goonhub/internal/data"
	"goonhub/internal/infrastructure/qbittorrent"

	"go.uber.org/zap"
)

// Reasons of a deselection.
const (
	deselectReasonTrashed = "trashed"
	deselectReasonDeleted = "deleted"
)

// deselectBackoff is the delay before the next attempt of a failed deselection.
func deselectBackoff(attempts int) time.Duration {
	d := time.Minute
	for i := 1; i < attempts && d < 6*time.Hour; i++ {
		d *= 2
	}
	if d > 6*time.Hour {
		d = 6 * time.Hour
	}
	return d
}

// SceneTrashed (MediaFileListener) queues the deselection of the torrent files linked to a
// scene moved to the trash.
func (s *TorrentLinkService) SceneTrashed(sceneID uint) {
	st := s.currentSettings()
	if st.DeletionSync == data.TorrentDeletionSyncOff || sceneID == 0 {
		return
	}
	refs, err := s.repo.FilesOfScene(sceneID)
	if err != nil {
		s.logger.Warn("Deletion sync: failed to find the torrent files of a trashed scene", zap.Uint("scene_id", sceneID), zap.Error(err))
		return
	}
	s.queueDeselects(refs, sceneID, deselectReasonTrashed, st.DeletionSync == data.TorrentDeletionSyncDeselectStop)
}

// MediaFileRemoved (MediaFileListener) queues the deselection of the torrent files linked to
// a deleted media file (by its path, so it works after the scene is gone; links without a
// path are found by scene).
func (s *TorrentLinkService) MediaFileRemoved(sceneID uint, path string) {
	st := s.currentSettings()
	if st.DeletionSync == data.TorrentDeletionSyncOff {
		return
	}
	refs, err := s.repo.FilesByLinkedPaths([]string{path})
	if err != nil {
		s.logger.Warn("Deletion sync: failed to find the torrent files of a deleted file", zap.Error(err))
		return
	}
	if sceneID != 0 {
		byScene, err := s.repo.FilesOfScene(sceneID)
		if err == nil {
			for _, r := range byScene {
				if r.LinkedPath == nil || *r.LinkedPath == path {
					refs = append(refs, r)
				}
			}
		}
	}
	s.queueDeselects(refs, sceneID, deselectReasonDeleted, st.DeletionSync == data.TorrentDeletionSyncDeselectStop)
}

func (s *TorrentLinkService) queueDeselects(refs []data.TorrentFileRefRow, sceneID uint, reason string, stop bool) {
	if len(refs) == 0 {
		return
	}
	seen := map[string]bool{}
	entries := make([]data.TorrentDeselectEntry, 0, len(refs))
	for _, r := range refs {
		key := r.TorrentID + "/" + strconv.Itoa(r.FileIndex)
		if seen[key] {
			continue
		}
		seen[key] = true
		e := data.TorrentDeselectEntry{TorrentID: r.TorrentID, FileIndex: r.FileIndex, Reason: reason, StopWhenEmpty: stop}
		if sceneID != 0 {
			id := sceneID
			e.SceneID = &id
		}
		entries = append(entries, e)
	}
	if err := s.repo.EnqueueDeselects(entries); err != nil {
		s.logger.Error("Deletion sync: failed to queue deselections", zap.Error(err))
		return
	}
	s.logger.Info("Deletion sync: torrent files queued for deselection", zap.Uint("scene_id", sceneID), zap.String("reason", reason), zap.Int("files", len(entries)))
	select {
	case s.wake <- struct{}{}:
	default:
	}
}

// runDeselects processes the deselection queue (background task): every 30 s, or at once
// when something is queued.
func (s *TorrentLinkService) runDeselects(ctx context.Context) {
	ticker := time.NewTicker(torrentDeselectInterval)
	defer ticker.Stop()
	s.processDeselects(ctx)
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		case <-s.wake:
		}
		s.processDeselects(ctx)
	}
}

// processDeselects sets priority 0 on the queued files (never deletes anything), stops the
// torrents left without a wanted file when asked, and reschedules on failure.
func (s *TorrentLinkService) processDeselects(ctx context.Context) {
	client := s.clientOrNil()
	if client == nil || s.integration.Busy() {
		return // busy: the queue waits for the next round (docs/TORRENTS.md, "Load on qBittorrent")
	}
	due, err := s.repo.DueDeselects(s.now(), torrentDeselectBatch)
	if err != nil || len(due) == 0 {
		return
	}
	connected := s.integration.Status().Connected
	snap := s.integration.Snapshot()
	byTorrent := map[string][]data.TorrentDeselectEntry{}
	for _, e := range due {
		byTorrent[e.TorrentID] = append(byTorrent[e.TorrentID], e)
	}
	hashes := make([]string, 0, len(byTorrent))
	for h := range byTorrent {
		hashes = append(hashes, h)
	}
	sort.Strings(hashes)
	for _, hash := range hashes {
		if ctx.Err() != nil {
			return
		}
		entries := byTorrent[hash]
		ids := make([]uint, len(entries))
		indexes := make([]int, len(entries))
		stop := false
		for i, e := range entries {
			ids[i], indexes[i] = e.ID, e.FileIndex
			stop = stop || e.StopWhenEmpty
		}
		if _, ok := snap.Torrent(hash); !ok && connected && len(snap.Torrents) > 0 {
			// the torrent left qBittorrent: nothing to deselect
			_ = s.repo.DeleteDeselects(ids)
			continue
		}
		err := setPrioritiesChunked(ctx, client, hash, indexes, qbittorrent.PriorityDoNotDownload)
		if err == nil && stop {
			err = s.stopIfEmpty(ctx, client, hash)
		}
		if err != nil {
			if errors.Is(err, qbittorrent.ErrNotFound) {
				_ = s.repo.DeleteDeselects(ids)
				continue
			}
			for _, e := range entries {
				attempts := e.Attempts + 1
				if rerr := s.repo.RescheduleDeselect(e.ID, attempts, s.now().Add(deselectBackoff(attempts)), err.Error()); rerr != nil {
					s.logger.Warn("Deletion sync: failed to reschedule", zap.Error(rerr))
				}
			}
			s.logger.Warn("Deletion sync: qBittorrent refused or is unreachable, will retry", zap.String("torrent_id", hash), zap.Error(err))
			continue
		}
		if err := s.repo.DeleteDeselects(ids); err != nil {
			s.logger.Warn("Deletion sync: failed to clear the queue", zap.Error(err))
		}
		s.logger.Info("Deletion sync: torrent files deselected", zap.String("torrent_id", hash), zap.Ints("files", indexes), zap.Bool("stop_when_empty", stop))
		s.integration.RefreshFiles(hash)
	}
}

// stopIfEmpty stops a torrent that has no wanted file left.
func (s *TorrentLinkService) stopIfEmpty(ctx context.Context, client qbittorrent.Client, hash string) error {
	files, err := client.Files(ctx, hash)
	if err != nil {
		return err
	}
	for _, f := range files {
		if f.Priority != qbittorrent.PriorityDoNotDownload {
			return nil
		}
	}
	return client.Stop(ctx, []string{hash})
}
