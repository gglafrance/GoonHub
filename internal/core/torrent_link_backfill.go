package core

import (
	"context"
	"time"

	"goonhub/internal/apperrors"

	"go.uber.org/zap"
)

// TorrentBackfillCounts counts the links of a backfill by method.
type TorrentBackfillCounts struct {
	Path       int `json:"path"`
	Pieces     int `json:"pieces"`
	PiecesRoot int `json:"pieces_root"`
	Oshash     int `json:"oshash"`
}

// TorrentBackfillStatus is the state of the backfill (GET /torrents/link/backfill).
type TorrentBackfillStatus struct {
	Running       bool                  `json:"running"`
	Deep          bool                  `json:"deep"`
	Cancelled     bool                  `json:"cancelled"`
	StartedAt     *time.Time            `json:"started_at,omitempty"`
	FinishedAt    *time.Time            `json:"finished_at,omitempty"`
	TotalTorrents int                   `json:"total_torrents"`
	DoneTorrents  int                   `json:"done_torrents"`
	FilesChecked  int                   `json:"files_checked"`
	Linked        TorrentBackfillCounts `json:"linked"`
	Errors        int                   `json:"errors"`
	LastError     string                `json:"last_error,omitempty"`
}

// BackfillStatus returns the state of the backfill.
func (s *TorrentLinkService) BackfillStatus() TorrentBackfillStatus {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.backfill
}

// StartBackfill links every torrent with unlinked files: by path, and when deep by oshash
// and sampled pieces (reading at most two files at a time). It is resumable: linked files
// are skipped, and so are the files a previous deep pass found nothing for, unless recheck.
func (s *TorrentLinkService) StartBackfill(deep, recheck bool) (TorrentBackfillStatus, error) {
	if _, err := s.integration.Client(); err != nil {
		return TorrentBackfillStatus{}, err
	}
	s.mu.Lock()
	if s.backfill.Running {
		st := s.backfill
		s.mu.Unlock()
		return st, nil
	}
	parent := s.runCtx
	if parent == nil || parent.Err() != nil {
		s.mu.Unlock()
		return TorrentBackfillStatus{}, apperrors.NewConflictError("torrent", "the integration is starting, try again in a moment")
	}
	ctx, cancel := context.WithCancel(parent)
	now := s.now()
	s.backfill = TorrentBackfillStatus{Running: true, Deep: deep, StartedAt: &now}
	s.backfillStop = cancel
	s.mu.Unlock()
	go s.runBackfill(ctx, cancel, deep, recheck)
	return s.BackfillStatus(), nil
}

// CancelBackfill stops a running backfill (what was linked stays linked).
func (s *TorrentLinkService) CancelBackfill() TorrentBackfillStatus {
	s.mu.Lock()
	if s.backfill.Running && s.backfillStop != nil {
		s.backfillStop()
		s.backfill.Cancelled = true
	}
	st := s.backfill
	s.mu.Unlock()
	return st
}

func (s *TorrentLinkService) runBackfill(ctx context.Context, cancel context.CancelFunc, deep, recheck bool) {
	defer cancel()
	defer func() {
		now := s.now()
		s.mu.Lock()
		s.backfill.Running, s.backfill.FinishedAt = false, &now
		if ctx.Err() != nil {
			s.backfill.Cancelled = true
		}
		st := s.backfill
		s.mu.Unlock()
		s.logger.Info("Torrent link backfill finished", zap.Int("torrents", st.DoneTorrents), zap.Int("path", st.Linked.Path),
			zap.Int("pieces", st.Linked.Pieces), zap.Int("pieces_root", st.Linked.PiecesRoot), zap.Int("oshash", st.Linked.Oshash),
			zap.Int("errors", st.Errors), zap.Bool("cancelled", st.Cancelled))
	}()
	targets, err := s.repo.BackfillTargets()
	if err != nil {
		s.mu.Lock()
		s.backfill.Errors++
		s.backfill.LastError = err.Error()
		s.mu.Unlock()
		return
	}
	s.mu.Lock()
	s.backfill.TotalTorrents = len(targets)
	s.mu.Unlock()
	s.logger.Info("Torrent link backfill started", zap.Int("torrents", len(targets)), zap.Bool("deep", deep), zap.Bool("recheck", recheck))
	for _, t := range targets {
		if ctx.Err() != nil {
			return
		}
		counts := &linkCounts{}
		_, err := s.linkTorrent(ctx, t.ID, deep, recheck, counts)
		s.mu.Lock()
		s.backfill.DoneTorrents++
		s.backfill.FilesChecked += counts.checked
		s.backfill.Linked.Path += counts.path
		s.backfill.Linked.Pieces += counts.pieces
		s.backfill.Linked.PiecesRoot += counts.piecesRoot
		s.backfill.Linked.Oshash += counts.oshash
		if err != nil && ctx.Err() == nil {
			s.backfill.Errors++
			s.backfill.LastError = err.Error()
		}
		s.mu.Unlock()
	}
}
