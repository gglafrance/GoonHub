package core

import (
	"context"
	"errors"
	"fmt"
	"os"
	"time"

	"goonhub/internal/apperrors"
	"goonhub/internal/data"
	"goonhub/internal/infrastructure/qbittorrent"

	"go.uber.org/zap"
)

// Video peeks (docs/TORRENTS.md, "Previews"): the beginning (and end) of a video that is not
// downloaded is fetched to extract a few frames. qBittorrent has no piece selection API, so a
// peek raises the file's priority, turns on sequential download and first/last piece priority,
// watches torrents/pieceStates until the pieces covering the first N MiB and the last pieces
// are there, then sets the file's priority back (0 when the user had not selected it) and
// extracts frames with ffmpeg from the partial file. The partial file stays on disk (the
// scanner guard keeps it out of the library) until the user discards it explicitly.

// peekFilePriority is the priority of a peeked file: High, not Maximal. libtorrent picks the
// pieces of the top priority (7) before the sequential order and in no particular order, so a
// file at 7 downloads almost entirely before its beginning is there (measured on qBittorrent
// 5.2.3 / libtorrent 2.0.11). At 6 the first/last piece priority (qBittorrent sets those
// pieces to 7) brings the ends first, then the sequential order the beginning.
const peekFilePriority = qbittorrent.PriorityHigh

// TorrentPeekView is the state of a peek.
type TorrentPeekView struct {
	Status     string     `json:"status"`
	Error      string     `json:"error,omitempty"`
	Frames     int        `json:"frames"`
	HeadBytes  int64      `json:"head_bytes"`
	TailBytes  int64      `json:"tail_bytes"`
	Progress   float64    `json:"progress"`
	StartedAt  *time.Time `json:"started_at,omitempty"`
	FinishedAt *time.Time `json:"finished_at,omitempty"`
	UpdatedAt  time.Time  `json:"updated_at"`
}

func peekView(p *data.TorrentPeek) *TorrentPeekView {
	v := &TorrentPeekView{Status: p.Status, Error: p.Error, Frames: p.FrameCount, HeadBytes: p.HeadBytes, TailBytes: p.TailBytes,
		StartedAt: p.StartedAt, FinishedAt: p.FinishedAt, UpdatedAt: p.UpdatedAt}
	if p.Status == data.TorrentPeekReady || p.Status == data.TorrentPeekExtracting {
		v.Progress = 1
	}
	return v
}

// peekProgress is the share of the peek's pieces downloaded (worker, in memory).
func (s *TorrentPreviewService) peekProgress(id uint) (float64, bool) {
	s.peekMu.Lock()
	defer s.peekMu.Unlock()
	v, ok := s.progress[id]
	return v, ok
}

func (s *TorrentPreviewService) setPeekProgress(id uint, v float64, keep bool) {
	s.peekMu.Lock()
	defer s.peekMu.Unlock()
	if keep {
		s.progress[id] = v
	} else {
		delete(s.progress, id)
		delete(s.flpAt, id)
		delete(s.flpDone, id)
	}
}

// TorrentPeeksResponse is GET /torrents/:id/preview/peeks.
type TorrentPeeksResponse struct {
	Peeks map[int]*TorrentPeekView `json:"peeks"`
}

// Peeks returns the peeks of a torrent by file index (Files tab badges).
func (s *TorrentPreviewService) Peeks(id uint) (*TorrentPeeksResponse, error) {
	if _, err := s.integration.Client(); err != nil {
		return nil, err
	}
	row, _, err := s.previewTarget(id)
	if err != nil {
		return nil, err
	}
	peeks, err := s.repo.ListPeeks(row.ID)
	if err != nil {
		return nil, apperrors.NewInternalError("failed to list the peeks", err)
	}
	out := &TorrentPeeksResponse{Peeks: map[int]*TorrentPeekView{}}
	for i := range peeks {
		out.Peeks[peeks[i].FileIndex] = s.peekViewOf(&peeks[i])
	}
	return out, nil
}

func (s *TorrentPreviewService) peekViewOf(p *data.TorrentPeek) *TorrentPeekView {
	v := peekView(p)
	if p.Status == data.TorrentPeekDownloading {
		if pr, ok := s.peekProgress(p.ID); ok {
			v.Progress = pr
		}
	}
	return v
}

// RequestPeek queues the peek of a video file of a torrent.
func (s *TorrentPreviewService) RequestPeek(ctx context.Context, access *UserAccess, id uint, index int) (*TorrentPeekView, error) {
	if _, err := s.integration.Client(); err != nil {
		return nil, err
	}
	row, lt, err := s.previewTarget(id)
	if err != nil {
		return nil, err
	}
	if lt == nil {
		return nil, apperrors.NewConflictError("torrent", "the torrent is not in qBittorrent")
	}
	f, err := s.torrentFileAt(ctx, row, lt, index)
	if err != nil {
		return nil, err
	}
	if !isPreviewVideo(f.Name) {
		return nil, apperrors.NewValidationError("only a video can be peeked")
	}
	settings := s.Settings()
	s.opMu.Lock()
	defer s.opMu.Unlock()
	old, err := s.repo.GetPeek(row.ID, index)
	if err != nil {
		return nil, apperrors.NewInternalError("failed to read the peek", err)
	}
	if old != nil && (old.Active() || old.Raised) {
		return nil, apperrors.NewConflictError("peek", "this video is already being peeked")
	}
	if err := s.cache.RemovePeek(row.ID, index); err != nil {
		s.logger.Warn("Failed to clear old peek frames", zap.Error(err))
	}
	user := access.UserID
	p := &data.TorrentPeek{TorrentID: row.ID, FileIndex: index, UserID: &user, Status: data.TorrentPeekQueued,
		HeadBytes: int64(settings.PeekHeadMiB) << 20, TailBytes: int64(settings.PeekTailMiB) << 20}
	if old != nil {
		p.ID, p.CreatedAt = old.ID, s.now()
	}
	if err := s.savePeek(p); err != nil {
		return nil, apperrors.NewInternalError("failed to save the peek", err)
	}
	s.logger.Info("Video peek requested", zap.Uint("user_id", access.UserID), zap.Uint("torrent", row.ID), zap.Int("index", index))
	s.wakePeeks()
	return peekView(p), nil
}

func (s *TorrentPreviewService) wakePeeks() {
	select {
	case s.wake <- struct{}{}:
	default:
	}
}

// CancelPeek cancels a running peek (the file priority is set back) or forgets a finished
// one; its frames are removed from the cache. The data on disk is kept.
func (s *TorrentPreviewService) CancelPeek(ctx context.Context, id uint, index int) error {
	client, err := s.integration.Client()
	if err != nil {
		return err
	}
	row, lt, err := s.previewTarget(id)
	if err != nil {
		return err
	}
	s.opMu.Lock()
	defer s.opMu.Unlock()
	p, err := s.repo.GetPeek(row.ID, index)
	if err != nil {
		return apperrors.NewInternalError("failed to read the peek", err)
	}
	if p == nil {
		return apperrors.NewNotFoundError("peek", index)
	}
	s.peekMu.Lock()
	if cancel, ok := s.extracting[p.ID]; ok {
		cancel()
	}
	s.peekMu.Unlock()
	if p.Raised && lt != nil {
		if err := s.restorePeekPriority(ctx, client, lt.ID(), p); err != nil {
			return err
		}
	}
	if err := s.repo.DeletePeek(p.ID); err != nil {
		return apperrors.NewInternalError("failed to delete the peek", err)
	}
	s.setPeekProgress(p.ID, 0, false)
	if err := s.cache.RemovePeek(row.ID, index); err != nil {
		s.logger.Warn("Failed to remove peek frames", zap.Error(err))
	}
	if lt != nil {
		if err := s.settleTorrent(ctx, client, lt.ID(), row.ID); err != nil {
			s.logger.Warn("Failed to settle the torrent after a peek", zap.Uint("torrent", row.ID), zap.Error(err))
		}
	}
	return nil
}

// PeekFrame returns the path of frame n of a ready peek.
func (s *TorrentPreviewService) PeekFrame(id uint, index, n int) (string, error) {
	if _, err := s.integration.Client(); err != nil {
		return "", err
	}
	row, _, err := s.previewTarget(id)
	if err != nil {
		return "", err
	}
	p, err := s.repo.GetPeek(row.ID, index)
	if err != nil {
		return "", apperrors.NewInternalError("failed to read the peek", err)
	}
	if p == nil || p.Status != data.TorrentPeekReady || n < 0 || n >= p.FrameCount {
		return "", apperrors.NewNotFoundError("peek frame", n)
	}
	path := s.cache.PeekFrame(row.ID, index, n)
	if _, err := os.Stat(path); err != nil {
		return "", apperrors.NewNotFoundError("peek frame", n)
	}
	return path, nil
}

// TorrentPeekDiscardRequest is POST /torrents/:id/preview/peeks/:index/discard.
type TorrentPeekDiscardRequest struct {
	Confirm bool `json:"confirm"`
}

// DiscardPeek deletes the partial file a peek left on disk: an explicit user action with
// confirmation, only for a finished peek whose file is incomplete, not selected for download,
// not linked to a scene, under a mapped writable storage path. qBittorrent then rechecks the
// torrent (the pieces of the file are no longer there). Nothing else is deleted.
func (s *TorrentPreviewService) DiscardPeek(ctx context.Context, access *UserAccess, id uint, index int, req TorrentPeekDiscardRequest) error {
	client, err := s.integration.Client()
	if err != nil {
		return err
	}
	if !req.Confirm {
		return apperrors.ErrConfirmRequired("discarding the peek data deletes a partial file from disk: confirm it")
	}
	row, lt, err := s.previewTarget(id)
	if err != nil {
		return err
	}
	if lt == nil {
		return apperrors.NewConflictError("torrent", "the torrent is not in qBittorrent")
	}
	s.opMu.Lock()
	defer s.opMu.Unlock()
	p, err := s.repo.GetPeek(row.ID, index)
	if err != nil {
		return apperrors.NewInternalError("failed to read the peek", err)
	}
	if p == nil {
		return apperrors.NewNotFoundError("peek", index)
	}
	if p.Active() || p.Raised {
		return apperrors.NewConflictError("peek", "the peek is still running: cancel it first")
	}
	files, err := liveFiles(ctx, client, lt)
	if err != nil {
		return err
	}
	var f *qbittorrent.TorrentFile
	for i := range files {
		if files[i].Index == index {
			f = &files[i]
		}
	}
	if f == nil {
		return apperrors.NewNotFoundError("torrent file", index)
	}
	if f.Progress >= 1 {
		return apperrors.ErrTorrentUnsafe("the file is completely downloaded: it is not peek data")
	}
	if f.Priority > 0 {
		return apperrors.ErrTorrentUnsafe("the file is selected for download: skip it first")
	}
	stored, err := s.torrentRepo.ListFiles(row.ID)
	if err != nil {
		return apperrors.NewInternalError("failed to list the torrent files", err)
	}
	for _, sf := range stored {
		if sf.FileIndex == index && sf.SceneID != nil {
			return apperrors.ErrTorrentUnsafe("the file is linked to a scene")
		}
	}
	local, spID, err := s.localTorrentFile(lt, row, f.Name)
	if err != nil {
		if apperrors.IsNotFound(err) {
			// nothing on disk: forget the peek
			return s.forgetPeek(p)
		}
		return err
	}
	if !s.writableStoragePaths()[spID] {
		return apperrors.ErrTorrentUnsafe("the file is under a read-only storage path")
	}
	if err := os.Remove(local); err != nil && !errors.Is(err, os.ErrNotExist) {
		return apperrors.NewInternalError("failed to delete the partial file", err)
	}
	s.logger.Info("Peek data discarded", zap.Uint("user_id", access.UserID), zap.Uint("torrent", row.ID), zap.Int("index", index),
		zap.String("file", f.Name))
	if err := client.Recheck(ctx, []string{lt.ID()}); err != nil {
		s.logger.Warn("Failed to recheck the torrent after discarding peek data", zap.Uint("torrent", row.ID), zap.Error(err))
	}
	s.integration.RefreshFiles(lt.ID())
	s.integration.RequestSync()
	return s.forgetPeek(p)
}

func (s *TorrentPreviewService) forgetPeek(p *data.TorrentPeek) error {
	if err := s.repo.DeletePeek(p.ID); err != nil {
		return apperrors.NewInternalError("failed to delete the peek", err)
	}
	if err := s.cache.RemovePeek(p.TorrentID, p.FileIndex); err != nil {
		s.logger.Warn("Failed to remove peek frames", zap.Error(err))
	}
	return nil
}

// --- Worker ---

// runPeeks is the peek worker (background task of the integration): it starts the queued
// peeks within the concurrency bound, watches the downloading ones and extracts the frames.
func (s *TorrentPreviewService) runPeeks(ctx context.Context) {
	ticker := time.NewTicker(s.tick)
	defer ticker.Stop()
	defer s.wg.Wait()
	for {
		s.peekTick(ctx)
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		case <-s.wake:
		}
	}
}

// peekLatencyFactor: two passes of the peek worker are at least this many times the
// average qBittorrent latency apart.
const peekLatencyFactor = 10

// savePeek records a peek and tells the worker that there may be one to follow.
func (s *TorrentPreviewService) savePeek(p *data.TorrentPeek) error {
	err := s.repo.SavePeek(p)
	s.noActivePeek.Store(false)
	return err
}

// peekTick runs one pass of the worker.
func (s *TorrentPreviewService) peekTick(ctx context.Context) {
	client, err := s.integration.Client()
	if err != nil {
		return
	}
	// Every peek is saved through savePeek: once none is active, nothing is read until the
	// next save. The flag is set before the read, so that a save during the read clears it.
	if s.noActivePeek.Swap(true) {
		return
	}
	peeks, err := s.repo.ListActivePeeks()
	if err != nil {
		s.noActivePeek.Store(false)
		s.logger.Warn("Failed to list the peeks", zap.Error(err))
		return
	}
	if len(peeks) == 0 {
		return
	}
	s.noActivePeek.Store(false)
	// a few requests per running peek and pass: none while qBittorrent is busy, and spaced
	// out when it answers slowly (docs/TORRENTS.md, "Load on qBittorrent")
	load := s.integration.Load()
	if load.Busy || time.Since(s.lastPeekPass) < time.Duration(peekLatencyFactor*load.LatencyMS)*time.Millisecond {
		return
	}
	s.lastPeekPass = time.Now()
	settings := s.Settings()
	running := 0
	for _, p := range peeks {
		if p.Status == data.TorrentPeekDownloading || p.Status == data.TorrentPeekExtracting {
			running++
		}
	}
	// sequential download wanted per torrent: on while a peek waits for its beginning, off
	// while the peeks only wait for their end
	wantSeq := map[uint]bool{}
	for i := range peeks {
		if ctx.Err() != nil {
			return
		}
		p := peeks[i]
		switch p.Status {
		case data.TorrentPeekQueued:
			if running >= settings.MaxConcurrentPeeks {
				continue
			}
			if s.withPeek(p, func(cur *data.TorrentPeek) { s.startPeek(ctx, client, cur, settings) }) {
				running++
			}
		case data.TorrentPeekDownloading:
			s.withPeek(p, func(cur *data.TorrentPeek) {
				if phase := s.checkPeek(ctx, client, cur, settings); phase != peekPhaseDone {
					wantSeq[cur.TorrentID] = wantSeq[cur.TorrentID] || phase == peekPhaseHead
				}
			})
		case data.TorrentPeekExtracting:
			s.spawnExtraction(ctx, p)
		default:
			// finished but its priority is still raised (qBittorrent was unreachable)
			s.withPeek(p, func(cur *data.TorrentPeek) {
				if lt, ok := s.integration.Snapshot().ByDBID(cur.TorrentID); ok {
					if err := s.restorePeekPriority(ctx, client, lt.ID(), cur); err == nil {
						_ = s.settleTorrent(ctx, client, lt.ID(), cur.TorrentID)
					}
				}
			})
		}
	}
	for torrentID, seq := range wantSeq {
		s.applySequential(ctx, client, torrentID, seq)
	}
}

// applySequential sets the sequential download of a torrent with running peeks (the value
// before the peeks is recorded once, set back by settleTorrent).
func (s *TorrentPreviewService) applySequential(ctx context.Context, client qbittorrent.Client, torrentID uint, on bool) {
	s.opMu.Lock()
	defer s.opMu.Unlock()
	lt, ok := s.integration.Snapshot().ByDBID(torrentID)
	if !ok {
		return
	}
	state, err := s.repo.GetState(torrentID)
	if err != nil || state == nil {
		return
	}
	info, err := freshInfo(ctx, client, lt.ID())
	if err != nil || info.SeqDl == on {
		return
	}
	if state.SequentialBefore == nil {
		before := info.SeqDl
		state.SequentialBefore = &before
		if err := s.repo.SaveState(state); err != nil {
			return
		}
	}
	if err := client.ToggleSequentialDownload(ctx, []string{lt.ID()}); err != nil {
		s.logger.Warn("Peek: failed to toggle sequential download", zap.Uint("torrent", torrentID), zap.Error(err))
	}
}

// withPeek runs fn under opMu on the current row of a peek, when it did not change since the
// worker listed it. It reports whether fn ran.
func (s *TorrentPreviewService) withPeek(p data.TorrentPeek, fn func(cur *data.TorrentPeek)) bool {
	s.opMu.Lock()
	defer s.opMu.Unlock()
	cur, err := s.repo.GetPeek(p.TorrentID, p.FileIndex)
	if err != nil || cur == nil || cur.ID != p.ID || cur.Status != p.Status {
		return false
	}
	fn(cur)
	return true
}

// startPeek raises the file (High), turns on sequential download and first/last piece
// priority, and starts the torrent; what it changes is recorded first. Must hold opMu.
func (s *TorrentPreviewService) startPeek(ctx context.Context, client qbittorrent.Client, p *data.TorrentPeek, settings data.TorrentPreviewSettings) {
	lt, ok := s.integration.Snapshot().ByDBID(p.TorrentID)
	if !ok {
		s.failPeekLocked(p, "the torrent is not in qBittorrent")
		return
	}
	files, err := client.Files(ctx, lt.ID())
	if err != nil {
		s.logger.Warn("Peek: failed to read the files", zap.Uint("torrent", p.TorrentID), zap.Error(err))
		return
	}
	f := fileByIndex(files, p.FileIndex)
	if f == nil {
		s.failPeekLocked(p, "the file is no longer in the torrent")
		return
	}
	now := s.now()
	p.StartedAt = &now
	p.HeadBytes, p.TailBytes = int64(settings.PeekHeadMiB)<<20, int64(settings.PeekTailMiB)<<20
	if f.Progress >= 1 {
		p.Status = data.TorrentPeekExtracting
		if err := s.savePeek(p); err == nil {
			s.spawnExtraction(ctx, *p)
		}
		return
	}
	state, err := s.repo.GetState(p.TorrentID)
	if err != nil {
		return
	}
	if state == nil {
		state = &data.TorrentPreviewState{TorrentID: p.TorrentID, SavedPriorities: data.TorrentFilePriorities{}}
	}
	info, err := freshInfo(ctx, client, lt.ID())
	if err != nil {
		s.logger.Warn("Peek: failed to read the torrent", zap.Uint("torrent", p.TorrentID), zap.Error(err))
		return
	}
	// recorded before changing qBittorrent: a crash in between still restores
	p.OriginalPriority, p.Raised, p.Status = f.Priority, true, data.TorrentPeekDownloading
	if err := s.savePeek(p); err != nil {
		s.logger.Warn("Peek: failed to save", zap.Error(err))
		return
	}
	// sequential download is set by the worker for the phase (applySequential)
	toggleFL, start := !info.FLPiecePrio, IsStoppedState(info.State)
	if state.FirstLastBefore == nil && toggleFL {
		before := info.FLPiecePrio
		state.FirstLastBefore = &before
	}
	state.WasStopped = state.WasStopped || start
	if err := s.repo.SaveState(state); err != nil {
		s.logger.Warn("Peek: failed to save the preview state", zap.Error(err))
		return
	}
	hash := lt.ID()
	err = setPrioritiesChunked(ctx, client, hash, []int{p.FileIndex}, peekFilePriority)
	if err == nil && toggleFL {
		err = client.ToggleFirstLastPiecePrio(ctx, []string{hash})
	}
	if err == nil && start {
		err = client.Start(ctx, []string{hash})
	}
	if err != nil {
		s.failPeekLocked(p, "qBittorrent refused the peek: "+mapClientError(err).Error())
		return
	}
	s.setPeekProgress(p.ID, 0, true)
	s.integration.RefreshFiles(hash)
	s.integration.RequestSync()
}

func fileByIndex(files []qbittorrent.TorrentFile, index int) *qbittorrent.TorrentFile {
	for i := range files {
		if files[i].Index == index {
			return &files[i]
		}
	}
	return nil
}

// peekSpansOf computes the head and tail pieces of a peek, from the stored file (offset) or
// the live piece range.
func (s *TorrentPreviewService) peekSpansOf(ctx context.Context, client qbittorrent.Client, lt *LiveTorrent, p *data.TorrentPeek, f qbittorrent.TorrentFile) (*pieceSpan, *pieceSpan) {
	row, err := s.torrentRepo.GetByID(p.TorrentID)
	pieceLength := int64(0)
	if err == nil {
		pieceLength = row.PieceLength
	}
	if pieceLength <= 0 {
		if props, err := client.Properties(ctx, lt.ID()); err == nil {
			pieceLength = props.PieceSize
		}
	}
	if pieceLength <= 0 {
		return nil, nil
	}
	if stored, err := s.torrentRepo.ListFiles(p.TorrentID); err == nil {
		for _, sf := range stored {
			if sf.FileIndex == p.FileIndex && sf.Size == f.Size && (sf.Offset > 0 || sf.FirstPiece == 0) {
				return peekSpans(sf.Offset, sf.Size, pieceLength, p.HeadBytes, p.TailBytes)
			}
		}
	}
	if len(f.PieceRange) == 2 {
		return peekSpansFromRange(f.PieceRange[0], f.PieceRange[1], f.Size, pieceLength, p.HeadBytes, p.TailBytes)
	}
	return nil, nil
}

// reapplyFirstLast turns the first/last piece priority off and on again, a second after the
// peek started and then every 30 s: libtorrent 2 applies a file priority change
// asynchronously and that resets the piece priorities qBittorrent set for the first and last
// pieces (measured on qBittorrent 5.2.3: without it the ends come in random order).
func (s *TorrentPreviewService) reapplyFirstLast(ctx context.Context, client qbittorrent.Client, hash string, peekID uint) {
	s.peekMu.Lock()
	last, seen := s.flpAt[peekID]
	now := time.Now()
	if !seen {
		s.flpAt[peekID] = now
		s.peekMu.Unlock()
		return
	}
	due := (last.IsZero() || now.Sub(last) >= 30*time.Second) || (!s.flpDone[peekID] && now.Sub(last) >= time.Second)
	if due {
		s.flpAt[peekID] = now
		s.flpDone[peekID] = true
	}
	s.peekMu.Unlock()
	if !due {
		return
	}
	info, err := freshInfo(ctx, client, hash)
	if err != nil || !info.FLPiecePrio {
		return
	}
	if err := client.ToggleFirstLastPiecePrio(ctx, []string{hash}); err == nil {
		_ = client.ToggleFirstLastPiecePrio(ctx, []string{hash})
	}
}

// Phases of a downloading peek.
const (
	peekPhaseHead = iota // waiting for the beginning (sequential download on)
	peekPhaseTail        // waiting for the end (sequential off: the first/last pieces come first)
	peekPhaseDone
)

// checkPeek watches a downloading peek: timeout; the beginning first (sequential order), then
// the end when the container needs it (an MP4 whose index is not in the beginning, picked by
// the first/last piece priority with sequential off); then the priority is set back and the
// frames extracted. It returns the phase. Must hold opMu.
func (s *TorrentPreviewService) checkPeek(ctx context.Context, client qbittorrent.Client, p *data.TorrentPeek, settings data.TorrentPreviewSettings) int {
	lt, ok := s.integration.Snapshot().ByDBID(p.TorrentID)
	if !ok {
		s.failPeekLocked(p, "the torrent is not in qBittorrent")
		return peekPhaseDone
	}
	if p.StartedAt != nil && s.now().Sub(*p.StartedAt) > time.Duration(settings.PeekTimeoutMinutes)*time.Minute {
		s.failPeekLocked(p, fmt.Sprintf("timed out after %d minutes (no peer has the beginning of the file?)", settings.PeekTimeoutMinutes))
		return peekPhaseDone
	}
	files, err := client.Files(ctx, lt.ID())
	if err != nil {
		return peekPhaseHead
	}
	f := fileByIndex(files, p.FileIndex)
	if f == nil {
		s.failPeekLocked(p, "the file is no longer in the torrent")
		return peekPhaseDone
	}
	phase := peekPhaseDone
	if f.Progress < 1 {
		head, tail := s.peekSpansOf(ctx, client, lt, p, *f)
		if head == nil {
			s.failPeekLocked(p, "the pieces of the file are unknown")
			return peekPhaseDone
		}
		states, err := client.PieceStates(ctx, lt.ID())
		if err != nil {
			return peekPhaseHead
		}
		have, total := spansProgress(states, spanList(head, tail))
		if total > 0 {
			s.setPeekProgress(p.ID, float64(have)/float64(total), true)
		}
		switch {
		case tail != nil && peekNeedsTail(f.Name) && !spansComplete(states, []pieceSpan{*tail}):
			phase = peekPhaseTail
		case !spansComplete(states, []pieceSpan{*head}):
			phase = peekPhaseHead
		}
	}
	if phase != peekPhaseDone {
		s.reapplyFirstLast(ctx, client, lt.ID(), p.ID)
		return phase
	}
	if err := s.restorePeekPriority(ctx, client, lt.ID(), p); err != nil {
		s.logger.Warn("Peek: failed to set the file priority back", zap.Uint("torrent", p.TorrentID), zap.Error(err))
		return peekPhaseTail
	}
	p.Status = data.TorrentPeekExtracting
	if err := s.savePeek(p); err != nil {
		return peekPhaseDone
	}
	s.setPeekProgress(p.ID, 0, false)
	if err := s.settleTorrent(ctx, client, lt.ID(), p.TorrentID); err != nil {
		s.logger.Warn("Peek: failed to settle the torrent", zap.Uint("torrent", p.TorrentID), zap.Error(err))
	}
	s.spawnExtraction(ctx, *p)
	return peekPhaseDone
}

// restorePeekPriority sets the file's priority back to what it was before the peek. Must
// hold opMu.
func (s *TorrentPreviewService) restorePeekPriority(ctx context.Context, client qbittorrent.Client, hash string, p *data.TorrentPeek) error {
	if !p.Raised {
		return nil
	}
	if err := setPrioritiesChunked(ctx, client, hash, []int{p.FileIndex}, p.OriginalPriority); err != nil {
		if !errors.Is(err, qbittorrent.ErrNotFound) {
			return mapClientError(err)
		}
	}
	p.Raised = false
	if err := s.savePeek(p); err != nil {
		return apperrors.NewInternalError("failed to save the peek", err)
	}
	s.integration.RefreshFiles(hash)
	return nil
}

// failPeekLocked marks a peek failed, setting its file priority back and settling the
// torrent when possible. Must hold opMu.
func (s *TorrentPreviewService) failPeekLocked(p *data.TorrentPeek, msg string) {
	now := s.now()
	p.Status, p.Error, p.FinishedAt = data.TorrentPeekFailed, msg, &now
	if err := s.savePeek(p); err != nil {
		s.logger.Warn("Peek: failed to save", zap.Error(err))
	}
	s.setPeekProgress(p.ID, 0, false)
	client, err := s.integration.Client()
	if err != nil {
		return
	}
	lt, ok := s.integration.Snapshot().ByDBID(p.TorrentID)
	if !ok {
		if p.Raised {
			p.Raised = false
			_ = s.savePeek(p)
		}
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	if err := s.restorePeekPriority(ctx, client, lt.ID(), p); err != nil {
		s.logger.Warn("Peek: failed to set the file priority back", zap.Uint("torrent", p.TorrentID), zap.Error(err))
		return
	}
	if err := s.settleTorrent(ctx, client, lt.ID(), p.TorrentID); err != nil {
		s.logger.Warn("Peek: failed to settle the torrent", zap.Uint("torrent", p.TorrentID), zap.Error(err))
	}
	s.logger.Info("Video peek failed", zap.Uint("torrent", p.TorrentID), zap.Int("index", p.FileIndex), zap.String("reason", msg))
}

// spawnExtraction extracts the frames of a peek on its own goroutine (once per peek; the
// number of running peeks is bounded by the worker).
func (s *TorrentPreviewService) spawnExtraction(ctx context.Context, p data.TorrentPeek) {
	s.peekMu.Lock()
	if _, running := s.extracting[p.ID]; running {
		s.peekMu.Unlock()
		return
	}
	ectx, cancel := context.WithCancel(ctx)
	s.extracting[p.ID] = cancel
	s.peekMu.Unlock()
	s.wg.Add(1)
	go func() {
		defer s.wg.Done()
		defer func() {
			s.peekMu.Lock()
			delete(s.extracting, p.ID)
			s.peekMu.Unlock()
			cancel()
		}()
		frames, err := s.extractFrames(ectx, &p)
		if ctx.Err() != nil {
			return // shutdown: extracted again at the next start
		}
		s.opMu.Lock()
		defer s.opMu.Unlock()
		cur, gerr := s.repo.GetPeek(p.TorrentID, p.FileIndex)
		if gerr != nil || cur == nil || cur.ID != p.ID || cur.Status != data.TorrentPeekExtracting {
			return // cancelled meanwhile
		}
		now := s.now()
		cur.FinishedAt = &now
		if err != nil {
			cur.Status, cur.Error = data.TorrentPeekFailed, err.Error()
		} else {
			cur.Status, cur.FrameCount, cur.Error = data.TorrentPeekReady, frames, ""
		}
		if err := s.savePeek(cur); err != nil {
			s.logger.Warn("Peek: failed to save", zap.Error(err))
		}
		s.logger.Info("Video peek finished", zap.Uint("torrent", cur.TorrentID), zap.Int("index", cur.FileIndex),
			zap.String("status", cur.Status), zap.Int("frames", frames))
	}()
}

// extractFrames writes the frames of a peek in the cache and returns how many.
func (s *TorrentPreviewService) extractFrames(ctx context.Context, p *data.TorrentPeek) (int, error) {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Minute)
	defer cancel()
	row, lt, err := s.previewTarget(p.TorrentID)
	if err != nil {
		return 0, err
	}
	if lt == nil {
		return 0, errors.New("the torrent is not in qBittorrent")
	}
	f, err := s.torrentFileAt(ctx, row, lt, p.FileIndex)
	if err != nil {
		return 0, err
	}
	local, _, err := s.localTorrentFile(lt, row, f.Name)
	if err != nil {
		return 0, fmt.Errorf("the partial file cannot be read: %w", err)
	}
	dir := s.cache.PeekDir(p.TorrentID, p.FileIndex)
	if err := os.RemoveAll(dir); err != nil {
		return 0, fmt.Errorf("failed to clear the frames: %w", err)
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return 0, fmt.Errorf("failed to create the frames directory: %w", err)
	}
	head := p.HeadBytes
	if f.Progress >= 1 {
		head = f.Size
	}
	duration, _ := s.tool.Duration(ctx, local)
	n := 0
	for _, at := range peekFrameTimes(duration, f.Size, head, s.Settings().PeekFrames) {
		if ctx.Err() != nil {
			return 0, ctx.Err()
		}
		out := s.cache.PeekFrame(p.TorrentID, p.FileIndex, n)
		if err := s.tool.ExtractFrame(ctx, local, out, at, previewFrameWidth, previewImageQuality); err != nil {
			_ = os.Remove(out)
			continue
		}
		if st, err := os.Stat(out); err != nil || st.Size() == 0 {
			_ = os.Remove(out)
			continue
		}
		n++
	}
	if n == 0 {
		return 0, errors.New("no frame could be read from the downloaded part (the video may need more data: try a larger peek size)")
	}
	return n, nil
}
