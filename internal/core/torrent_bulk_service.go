package core

import (
	"context"
	"fmt"
	"strings"

	"goonhub/internal/apperrors"
	"goonhub/internal/infrastructure/qbittorrent"

	"go.uber.org/zap"
)

// Bulk actions of POST /torrents/bulk.
const (
	TorrentBulkStart       = "start"
	TorrentBulkStop        = "stop"
	TorrentBulkRecheck     = "recheck"
	TorrentBulkReannounce  = "reannounce"
	TorrentBulkCategory    = "set_category"
	TorrentBulkAddTags     = "add_tags"
	TorrentBulkRemoveTags  = "remove_tags"
	TorrentBulkShareLimits = "share_limits"
	TorrentBulkRemove      = "remove"
)

// torrentBulkChunk bounds the hashes of one qBittorrent call (a var for the tests).
var torrentBulkChunk = 200

// TorrentBulkRequest is POST /torrents/bulk: one action on many torrents (database ids, at
// most 5000; the list page sends the ids of every torrent matching its filter for "apply to
// all"). Remove keeps the files unless DeleteFiles: then torrents:delete_files, Confirm and
// ExpectedCount (the count the user typed in the confirmation) are required.
type TorrentBulkRequest struct {
	Action        string              `json:"action"`
	IDs           []uint              `json:"ids"`
	Category      *string             `json:"category"`
	Tags          []string            `json:"tags"`
	ShareLimits   *TorrentShareLimits `json:"share_limits"`
	DeleteFiles   bool                `json:"delete_files"`
	Confirm       bool                `json:"confirm"`
	ExpectedCount int                 `json:"expected_count"`
}

// TorrentBulkResult is the result of the action on one torrent.
type TorrentBulkResult struct {
	ID    uint   `json:"id"`
	Name  string `json:"name,omitempty"`
	OK    bool   `json:"ok"`
	Error string `json:"error,omitempty"`
}

// TorrentBulkResponse lists the per-torrent results.
type TorrentBulkResponse struct {
	Action    string              `json:"action"`
	Results   []TorrentBulkResult `json:"results"`
	Succeeded int                 `json:"succeeded"`
	Failed    int                 `json:"failed"`
}

func (r *TorrentBulkResponse) add(id uint, name string, err error) {
	res := TorrentBulkResult{ID: id, Name: name, OK: err == nil}
	if err != nil {
		res.Error = err.Error()
		r.Failed++
	} else {
		r.Succeeded++
	}
	r.Results = append(r.Results, res)
}

// TorrentBulkService runs bulk actions with per-torrent results: torrents missing from
// qBittorrent or refused (automatic management for a category change, data outside a
// writable mapped storage path for a delete with files) fail alone, the others go to
// qBittorrent in chunks.
type TorrentBulkService struct {
	torrents *TorrentService
	logger   *zap.Logger
}

// NewTorrentBulkService creates the service.
func NewTorrentBulkService(torrents *TorrentService, logger *zap.Logger) *TorrentBulkService {
	if logger == nil {
		logger = zap.NewNop()
	}
	return &TorrentBulkService{torrents: torrents, logger: logger.With(zap.String("component", "torrent_bulk"))}
}

// bulkPermission is the permission an action needs.
func bulkPermission(req TorrentBulkRequest) (string, error) {
	switch req.Action {
	case TorrentBulkStart, TorrentBulkStop, TorrentBulkRecheck, TorrentBulkReannounce, TorrentBulkCategory,
		TorrentBulkAddTags, TorrentBulkRemoveTags, TorrentBulkShareLimits:
		return PermTorrentsManage, nil
	case TorrentBulkRemove:
		if req.DeleteFiles {
			return PermTorrentsDeleteFiles, nil
		}
		return PermTorrentsDelete, nil
	}
	return "", apperrors.NewValidationErrorWithField("action", "unknown action")
}

// Run runs a bulk action.
func (s *TorrentBulkService) Run(ctx context.Context, access *UserAccess, req TorrentBulkRequest) (*TorrentBulkResponse, error) {
	integration := s.torrents.Integration()
	client, err := integration.Client()
	if err != nil {
		return nil, err
	}
	perm, err := bulkPermission(req)
	if err != nil {
		return nil, err
	}
	if !access.Has(perm) {
		return nil, apperrors.NewForbiddenError("this action needs the " + perm + " permission")
	}
	if req.Action == TorrentBulkRemove && req.DeleteFiles && !access.Has(PermTorrentsDelete) {
		return nil, apperrors.NewForbiddenError("this action needs the " + PermTorrentsDelete + " permission")
	}
	ids := uniqueTorrentIDs(req.IDs)
	if len(ids) == 0 {
		return nil, apperrors.NewValidationErrorWithField("ids", "no torrent given")
	}
	if len(ids) > torrentMaxBulk {
		return nil, apperrors.NewValidationErrorWithField("ids", fmt.Sprintf("at most %d torrents at once", torrentMaxBulk))
	}
	var tags []string
	switch req.Action {
	case TorrentBulkCategory:
		if req.Category == nil {
			return nil, apperrors.NewValidationErrorWithField("category", "category is required (\"\" clears it)")
		}
		cat := strings.TrimSpace(*req.Category)
		if err := validateCategoryName(cat, true); err != nil {
			return nil, err
		}
		if _, ok := integration.Snapshot().Categories[cat]; cat != "" && !ok {
			return nil, apperrors.NewValidationErrorWithField("category", "unknown category")
		}
		req.Category = &cat
	case TorrentBulkAddTags, TorrentBulkRemoveTags:
		if tags, err = cleanTags(req.Tags); err != nil {
			return nil, err
		}
		if len(tags) == 0 {
			return nil, apperrors.NewValidationErrorWithField("tags", "no tag given")
		}
	case TorrentBulkShareLimits:
		l := req.ShareLimits
		if l == nil || l.RatioLimit < -2 || l.SeedingTimeLimit < -2 || l.InactiveSeedingTimeLimit < -2 ||
			(l.RatioLimit < 0 && l.RatioLimit != -1 && l.RatioLimit != -2) {
			return nil, apperrors.NewValidationError("share limits must be -2 (global), -1 (unlimited) or a positive value")
		}
	case TorrentBulkRemove:
		if req.DeleteFiles {
			if !req.Confirm {
				return nil, apperrors.ErrConfirmRequired("deleting the files of torrents needs an explicit confirmation")
			}
			if req.ExpectedCount != len(ids) {
				return nil, apperrors.ErrConfirmRequired(fmt.Sprintf("the confirmation names %d torrents but %d were sent: confirm again", req.ExpectedCount, len(ids)))
			}
		}
	}

	out := &TorrentBulkResponse{Action: req.Action, Results: make([]TorrentBulkResult, 0, len(ids))}
	byDBID := map[uint]*LiveTorrent{}
	for _, lt := range integration.Snapshot().Torrents {
		if lt.DBID != 0 {
			byDBID[lt.DBID] = lt
		}
	}
	// results in the order of the request
	errs := make(map[uint]error, len(ids))
	var targets []*LiveTorrent
	for _, id := range ids {
		lt, ok := byDBID[id]
		if !ok {
			errs[id] = apperrors.NewNotFoundError("torrent in qBittorrent", id)
			continue
		}
		if err := s.refuse(req, lt); err != nil {
			errs[id] = err
			continue
		}
		targets = append(targets, lt)
	}
	for start := 0; start < len(targets); start += torrentBulkChunk {
		chunk := targets[start:min(start+torrentBulkChunk, len(targets))]
		err := mapClientError(s.call(ctx, client, req, tags, hashesOf(chunk)))
		for _, t := range chunk {
			errs[t.DBID] = err
		}
	}
	for _, id := range ids {
		name := ""
		if lt, ok := byDBID[id]; ok {
			name = lt.Info.Name
		}
		out.add(id, name, errs[id])
	}
	s.logger.Info("Torrent bulk action", zap.String("action", req.Action), zap.Uint("user_id", access.UserID),
		zap.Bool("delete_files", req.DeleteFiles), zap.Int("succeeded", out.Succeeded), zap.Int("failed", out.Failed))
	if out.Succeeded > 0 {
		integration.RequestSync()
	}
	return out, nil
}

// refuse checks one torrent before the action (category of an automatic torrent, data of a
// delete with files outside a writable mapped storage path).
func (s *TorrentBulkService) refuse(req TorrentBulkRequest, lt *LiveTorrent) error {
	switch req.Action {
	case TorrentBulkCategory:
		return refuseAutoTMM([]*LiveTorrent{lt}, "changing the category")
	case TorrentBulkRemove:
		if req.DeleteFiles {
			return s.torrents.checkDeletable([]*LiveTorrent{lt})
		}
	}
	return nil
}

// call sends one chunk of the action to qBittorrent.
func (s *TorrentBulkService) call(ctx context.Context, client qbittorrent.Client, req TorrentBulkRequest, tags, hashes []string) error {
	switch req.Action {
	case TorrentBulkStart:
		return client.Start(ctx, hashes)
	case TorrentBulkStop:
		return client.Stop(ctx, hashes)
	case TorrentBulkRecheck:
		return client.Recheck(ctx, hashes)
	case TorrentBulkReannounce:
		return client.Reannounce(ctx, hashes)
	case TorrentBulkCategory:
		return client.SetCategory(ctx, hashes, *req.Category)
	case TorrentBulkAddTags:
		return client.AddTags(ctx, hashes, tags)
	case TorrentBulkRemoveTags:
		return client.RemoveTags(ctx, hashes, tags)
	case TorrentBulkShareLimits:
		l := req.ShareLimits
		return client.SetShareLimits(ctx, hashes, l.RatioLimit, l.SeedingTimeLimit, l.InactiveSeedingTimeLimit)
	case TorrentBulkRemove:
		return client.Delete(ctx, hashes, req.DeleteFiles)
	}
	return apperrors.NewValidationErrorWithField("action", "unknown action")
}

// uniqueTorrentIDs removes duplicates, keeping the order.
func uniqueTorrentIDs(ids []uint) []uint {
	seen := make(map[uint]bool, len(ids))
	out := make([]uint, 0, len(ids))
	for _, id := range ids {
		if id != 0 && !seen[id] {
			seen[id] = true
			out = append(out, id)
		}
	}
	return out
}
