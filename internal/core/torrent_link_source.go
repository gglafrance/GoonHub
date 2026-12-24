package core

import (
	"context"
	"sort"

	"goonhub/internal/apperrors"
)

// TorrentSourceFile is a file of a torrent linked to the scene (scene Source tab).
type TorrentSourceFile struct {
	Index      int     `json:"index"`
	Path       string  `json:"path"`
	Size       *int64  `json:"size,omitempty"`
	LocalPath  *string `json:"local_path,omitempty"`
	LinkMethod *string `json:"link_method"`
	LinkLevel  *string `json:"link_level"`
	Priority   int     `json:"priority"`
	Progress   float64 `json:"progress"`
	IsCopy     bool    `json:"is_copy"`
}

// TorrentSourceItem is a torrent holding the scene's file(s).
type TorrentSourceItem struct {
	ID          uint                `json:"id"`
	TorrentID   string              `json:"torrent_id"`
	Name        string              `json:"name"`
	State       string              `json:"state"`
	Progress    float64             `json:"progress"`
	Ratio       float64             `json:"ratio"`
	SeedingTime int64               `json:"seeding_time"`
	Uploaded    *int64              `json:"uploaded,omitempty"`
	TrackerHost string              `json:"tracker_host"`
	Category    string              `json:"category"`
	InClient    bool                `json:"in_client"`
	Files       []TorrentSourceFile `json:"files"`
}

// SceneSource returns the torrents holding the files of a scene (its main file and copies),
// with their live state. Paths need files:view_paths and sizes files:view_size.
func (s *TorrentLinkService) SceneSource(ctx context.Context, access *UserAccess, sceneID uint) ([]TorrentSourceItem, error) {
	refs, err := s.integration.Hooks().SceneLinks(ctx, sceneID)
	if err != nil {
		return nil, apperrors.NewInternalError("failed to list the torrents of the scene", err)
	}
	byTorrent := map[uint]map[int]bool{}
	for _, r := range refs {
		if byTorrent[r.TorrentDBID] == nil {
			byTorrent[r.TorrentDBID] = map[int]bool{}
		}
		byTorrent[r.TorrentDBID][r.FileIndex] = true
	}
	seeSize, seePaths := access.Has(PermFilesViewSize), access.Has(PermFilesViewPaths)
	snap := s.integration.Snapshot()
	out := []TorrentSourceItem{}
	for dbID, indexes := range byTorrent {
		row, err := s.torrents.GetByID(dbID)
		if err != nil {
			continue
		}
		item := TorrentSourceItem{ID: row.ID, TorrentID: row.TorrentID, Name: row.Name, State: row.State, Progress: row.Progress,
			Ratio: row.Ratio, SeedingTime: row.SeedingTime, TrackerHost: row.TrackerHost, Category: row.Category, Files: []TorrentSourceFile{}}
		uploaded := row.Uploaded
		if lt, ok := snap.Torrent(row.TorrentID); ok {
			item.InClient = true
			item.State, item.Progress, item.Ratio, item.SeedingTime, item.Category = lt.Info.State, lt.Info.Progress, lt.Info.Ratio, lt.Info.SeedingTime, lt.Info.Category
			uploaded = lt.Info.Uploaded
		}
		if seeSize {
			item.Uploaded = &uploaded
		}
		files, err := s.repo.ListLinkFiles(row.ID)
		if err != nil {
			return nil, apperrors.NewInternalError("failed to list the torrent files", err)
		}
		for _, f := range files {
			if !indexes[f.FileIndex] {
				continue
			}
			sf := TorrentSourceFile{Index: f.FileIndex, Path: f.Path, LinkMethod: f.LinkMethod, LinkLevel: f.LinkLevel,
				Priority: f.Priority, Progress: f.Progress, IsCopy: f.IsCopy}
			if seeSize {
				sf.Size = i64(f.Size)
			}
			if seePaths && f.LinkedPath != nil {
				p := *f.LinkedPath
				sf.LocalPath = &p
			}
			item.Files = append(item.Files, sf)
		}
		out = append(out, item)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].InClient != out[j].InClient {
			return out[i].InClient
		}
		return out[i].ID < out[j].ID
	})
	return out, nil
}
