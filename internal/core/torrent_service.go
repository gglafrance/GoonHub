package core

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"

	"goonhub/internal/apperrors"
	"goonhub/internal/data"
	"goonhub/internal/infrastructure/qbittorrent"
	"goonhub/pkg/torrentmeta"

	"go.uber.org/zap"
	"gorm.io/gorm"
)

// torrentMaxBulk bounds the torrents of one bulk action.
const torrentMaxBulk = 5000

const (
	// torrentTabTimeout bounds the live reads of the detail tabs that have no stored
	// fallback (trackers, pieces): past it the request answers 503 QBITTORRENT_BUSY.
	torrentTabTimeout = 5 * time.Second
	// torrentPropsMaxAge: cached torrents/properties answered while qBittorrent is slow.
	torrentPropsMaxAge = 5 * time.Minute
)

// TorrentService serves the torrent pages: list, details, files, trackers, pieces, and the
// actions on torrents (docs/TORRENTS.md, "API"). File sizes and paths follow the files:view_*
// permissions, tracker URLs and the archive torrents:trackers.
type TorrentService struct {
	integration     *TorrentIntegration
	repo            data.TorrentRepository
	storagePathRepo data.StoragePathRepository
	logger          *zap.Logger
	// props caches the last torrents/properties per torrent (answers that came after the
	// request gave up included)
	props *liveCache[qbittorrent.TorrentProperties]
}

// NewTorrentService creates the service.
func NewTorrentService(integration *TorrentIntegration, repo data.TorrentRepository, storagePathRepo data.StoragePathRepository, logger *zap.Logger) *TorrentService {
	if logger == nil {
		logger = zap.NewNop()
	}
	return &TorrentService{integration: integration, repo: repo, storagePathRepo: storagePathRepo, logger: logger.With(zap.String("component", "torrent_service")),
		props: newLiveCache[qbittorrent.TorrentProperties](256)}
}

// Integration returns the runtime (feature services reach the client and snapshot with it).
func (s *TorrentService) Integration() *TorrentIntegration { return s.integration }

// TorrentListItem is one torrent of the list (live state over the stored row).
type TorrentListItem struct {
	ID            uint       `json:"id"`
	TorrentID     string     `json:"torrent_id"`
	InfoHashV1    string     `json:"info_hash_v1"`
	InfoHashV2    string     `json:"info_hash_v2"`
	Name          string     `json:"name"`
	State         string     `json:"state"`
	Progress      float64    `json:"progress"`
	DlSpeed       int64      `json:"dlspeed"`
	UpSpeed       int64      `json:"upspeed"`
	Eta           int64      `json:"eta"`
	Ratio         float64    `json:"ratio"`
	NumSeeds      int64      `json:"num_seeds"`
	NumLeechs     int64      `json:"num_leechs"`
	NumComplete   int64      `json:"num_complete"`
	NumIncomplete int64      `json:"num_incomplete"`
	Category      string     `json:"category"`
	Tags          []string   `json:"tags"`
	TrackerHost   string     `json:"tracker_host"`
	Private       bool       `json:"private"`
	AutoTMM       bool       `json:"auto_tmm"`
	SeedingTime   int64      `json:"seeding_time"`
	Availability  float64    `json:"availability"`
	AddedAt       *time.Time `json:"added_at"`
	CompletedAt   *time.Time `json:"completed_at"`
	FileCount     int        `json:"file_count"`
	LinkedCount   int        `json:"linked_count"`
	// Live: present in qBittorrent; Removed: gone from qBittorrent (row kept)
	Live          bool  `json:"live"`
	Removed       bool  `json:"removed"`
	AddedByUserID *uint `json:"added_by_user_id,omitempty"`
	// files:view_size
	Size       *int64 `json:"size,omitempty"`
	TotalSize  *int64 `json:"total_size,omitempty"`
	Downloaded *int64 `json:"downloaded,omitempty"`
	Uploaded   *int64 `json:"uploaded,omitempty"`
	AmountLeft *int64 `json:"amount_left,omitempty"`
	// files:view_paths
	SavePath      *string `json:"save_path,omitempty"`
	StoragePathID *uint   `json:"storage_path_id,omitempty"`
}

// TorrentListResponse is GET /torrents.
type TorrentListResponse struct {
	Torrents   []TorrentListItem        `json:"torrents"`
	Categories []qbittorrent.Category   `json:"categories"`
	Tags       []string                 `json:"tags"`
	Trackers   []string                 `json:"trackers"`
	Transfer   map[string]any           `json:"transfer"`
	Status     TorrentIntegrationStatus `json:"status"`
}

func i64(v int64) *int64 { return &v }

// listItem builds the item of a torrent from its live state (may be nil) and its row (may be
// nil), redacted for the access.
func listItem(lt *LiveTorrent, row *data.Torrent, stats data.TorrentFileStats, access *UserAccess) TorrentListItem {
	var it TorrentListItem
	var size, total, down, up, left int64
	var savePath string
	var spID *uint
	if row != nil {
		it = TorrentListItem{
			ID: row.ID, TorrentID: row.TorrentID, InfoHashV1: row.InfoHashV1, InfoHashV2: row.InfoHashV2,
			Name: row.Name, State: row.State, Progress: row.Progress, Ratio: row.Ratio, Category: row.Category,
			Tags: append([]string{}, row.Tags...), TrackerHost: row.TrackerHost, Private: row.IsPrivate,
			SeedingTime: row.SeedingTime, AddedAt: row.AddedAt, CompletedAt: row.CompletedAt,
			FileCount: row.FileCount, Removed: row.RemovedFromClientAt != nil, AddedByUserID: row.AddedByUserID,
		}
		total, down, up, savePath, spID = row.TotalSize, row.Downloaded, row.Uploaded, row.SavePath, row.StoragePathID
		size = total
	}
	if lt != nil {
		i := lt.Info
		it.TorrentID, it.Name, it.State, it.Progress = i.Hash, i.Name, i.State, i.Progress
		if i.InfohashV1 != "" {
			it.InfoHashV1 = i.InfohashV1
		}
		if i.InfohashV2 != "" {
			it.InfoHashV2 = i.InfohashV2
		}
		it.DlSpeed, it.UpSpeed, it.Eta, it.Ratio = i.DlSpeed, i.UpSpeed, i.Eta, i.Ratio
		it.NumSeeds, it.NumLeechs, it.NumComplete, it.NumIncomplete = i.NumSeeds, i.NumLeechs, i.NumComplete, i.NumIncomplete
		it.Category, it.Tags, it.AutoTMM, it.SeedingTime, it.Availability = i.Category, i.TagList(), i.AutoTMM, i.SeedingTime, i.Availability
		it.Private = it.Private || i.Private
		if host := torrentmeta.TrackerHost(i.Tracker); host != "" {
			it.TrackerHost = host
		}
		if i.AddedOn > 0 {
			t := time.Unix(i.AddedOn, 0)
			it.AddedAt = &t
		}
		if i.CompletionOn > 0 {
			t := time.Unix(i.CompletionOn, 0)
			it.CompletedAt = &t
		}
		if lt.DBID != 0 {
			it.ID = lt.DBID
		}
		it.Live, it.Removed = true, false
		size, total, down, up, left = i.Size, i.TotalSize, i.Downloaded, i.Uploaded, i.AmountLeft
		savePath, spID = i.SavePath, lt.StoragePathID
		if lt.Files != nil && it.FileCount == 0 {
			it.FileCount = len(lt.Files)
		}
	}
	if stats.FileCount > 0 {
		it.FileCount = stats.FileCount
	}
	it.LinkedCount = stats.LinkedCount
	if it.Tags == nil {
		it.Tags = []string{}
	}
	if access.Has(PermFilesViewSize) {
		it.Size, it.TotalSize, it.Downloaded, it.Uploaded, it.AmountLeft = i64(size), i64(total), i64(down), i64(up), i64(left)
	}
	if access.Has(PermFilesViewPaths) {
		sp := savePath
		it.SavePath, it.StoragePathID = &sp, spID
	}
	return it
}

// List returns every torrent of qBittorrent (and, with includeRemoved, those that left it),
// the categories, tags, tracker hosts and global transfer state.
func (s *TorrentService) List(access *UserAccess, includeRemoved bool) (*TorrentListResponse, error) {
	if _, err := s.integration.Client(); err != nil {
		return nil, err
	}
	snap := s.integration.Snapshot()
	rows, err := s.repo.List(true)
	if err != nil {
		return nil, apperrors.NewInternalError("failed to list torrents", err)
	}
	stats, err := s.repo.FileStats()
	if err != nil {
		return nil, apperrors.NewInternalError("failed to count torrent files", err)
	}
	byTorrentID := make(map[string]*data.Torrent, len(rows))
	for i := range rows {
		byTorrentID[rows[i].TorrentID] = &rows[i]
	}
	items := make([]TorrentListItem, 0, len(snap.Torrents))
	trackerSet := map[string]bool{}
	for hash, lt := range snap.Torrents {
		row := byTorrentID[hash]
		var st data.TorrentFileStats
		if row != nil {
			st = stats[row.ID]
		}
		it := listItem(lt, row, st, access)
		if it.TrackerHost != "" {
			trackerSet[it.TrackerHost] = true
		}
		items = append(items, it)
	}
	if includeRemoved {
		for i := range rows {
			row := &rows[i]
			if _, live := snap.Torrents[row.TorrentID]; live {
				continue
			}
			items = append(items, listItem(nil, row, stats[row.ID], access))
		}
	}
	sort.Slice(items, func(i, j int) bool {
		a, b := items[i].AddedAt, items[j].AddedAt
		if a != nil && b != nil && !a.Equal(*b) {
			return a.After(*b)
		}
		return items[i].ID > items[j].ID
	})
	resp := &TorrentListResponse{
		Torrents:   items,
		Categories: sortedCategories(snap.Categories),
		Tags:       append([]string{}, snap.Tags...),
		Trackers:   sortedKeys(trackerSet),
		Transfer:   transferOf(snap.Server, access),
		Status:     s.integration.Status(),
	}
	return resp, nil
}

func sortedCategories(m map[string]qbittorrent.Category) []qbittorrent.Category {
	out := make([]qbittorrent.Category, 0, len(m))
	for name, c := range m {
		if c.Name == "" {
			c.Name = name
		}
		out = append(out, c)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out
}

// transferOf is the global transfer state of the list.
func transferOf(st qbittorrent.ServerState, access *UserAccess) map[string]any {
	out := map[string]any{
		"dl_speed": st.DlInfoSpeed, "up_speed": st.UpInfoSpeed, "dl_limit": st.DlRateLimit,
		"up_limit": st.UpRateLimit, "alt_speed": st.UseAltSpeedLimits, "connection_status": st.ConnectionStatus,
		"free_space": st.FreeSpaceOnDisk,
	}
	if access.Has(PermFilesViewSize) {
		out["dl_session"], out["up_session"] = st.DlInfoData, st.UpInfoData
		out["alltime_dl"], out["alltime_ul"] = st.AllTimeDl, st.AllTimeUl
	}
	return out
}

// resolve finds a torrent by database id: its row and its live state (nil when not in
// qBittorrent).
func (s *TorrentService) resolve(id uint) (*data.Torrent, *LiveTorrent, error) {
	row, err := s.repo.GetByID(id)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil, apperrors.NewNotFoundError("torrent", id)
		}
		return nil, nil, apperrors.NewInternalError("failed to read the torrent", err)
	}
	lt, _ := s.integration.Snapshot().Torrent(row.TorrentID)
	return row, lt, nil
}

// TorrentDetail is GET /torrents/:id.
type TorrentDetail struct {
	TorrentListItem
	Comment      string     `json:"comment"`
	CreatedBy    string     `json:"created_by"`
	CreationDate *time.Time `json:"creation_date"`
	PieceLength  int64      `json:"piece_length"`
	HasMetainfo  bool       `json:"has_metainfo"`
	HasMetadata  bool       `json:"has_metadata"`
	SeqDl        bool       `json:"seq_dl"`
	FLPiecePrio  bool       `json:"f_l_piece_prio"`
	ForceStart   bool       `json:"force_start"`
	SuperSeeding bool       `json:"super_seeding"`
	DlLimit      int64      `json:"dl_limit"`
	UpLimit      int64      `json:"up_limit"`
	RatioLimit   float64    `json:"ratio_limit"`
	SeedingLimit int64      `json:"seeding_time_limit"`
	InactiveLim  int64      `json:"inactive_seeding_time_limit"`
	LastActivity int64      `json:"last_activity"`
	TimeActive   int64      `json:"time_active"`
	Popularity   float64    `json:"popularity"`
	// Properties is the live torrents/properties (nil when not in qBittorrent or unavailable:
	// the request waits at most torrentLiveTimeout for it, then answers the last one read in
	// the last minutes, if any); the paths in it are removed without files:view_paths
	Properties *qbittorrent.TorrentProperties `json:"properties,omitempty"`
	// files:view_paths: the GoonHub path of the content
	LocalContentPath *string `json:"local_content_path,omitempty"`
	// torrents:trackers: the magnet link (carries the trackers)
	MagnetURI *string `json:"magnet_uri,omitempty"`
}

// Get returns the details of a torrent.
func (s *TorrentService) Get(ctx context.Context, access *UserAccess, id uint) (*TorrentDetail, error) {
	client, err := s.integration.Client()
	if err != nil {
		return nil, err
	}
	row, lt, err := s.resolve(id)
	if err != nil {
		return nil, err
	}
	stats, _ := s.repo.FileStatsOf(row.ID)
	d := &TorrentDetail{
		TorrentListItem: listItem(lt, row, stats, access),
		Comment:         row.Comment, CreatedBy: row.CreatedBy, CreationDate: row.CreationDate,
		PieceLength: row.PieceLength, HasMetainfo: row.FileCount > 0 || row.PieceLength > 0,
	}
	if has, err := s.repo.HasMetainfo(row.ID); err == nil {
		d.HasMetainfo = has
	}
	if lt != nil {
		i := lt.Info
		d.HasMetadata, d.SeqDl, d.FLPiecePrio, d.ForceStart, d.SuperSeeding = i.HasMetadata, i.SeqDl, i.FLPiecePrio, i.ForceStart, i.SuperSeeding
		d.DlLimit, d.UpLimit, d.RatioLimit, d.SeedingLimit, d.InactiveLim = i.DlLimit, i.UpLimit, i.RatioLimit, i.SeedingTimeLimit, i.InactiveSeedingTimeLimit
		d.LastActivity, d.TimeActive, d.Popularity = i.LastActivity, i.TimeActive, i.Popularity
		if d.Comment == "" {
			d.Comment = i.Comment
		}
		if props, ok := s.properties(ctx, client, lt.ID()); ok {
			if !access.Has(PermFilesViewPaths) {
				props.SavePath, props.DownloadPath = "", ""
			}
			if !access.Has(PermFilesViewSize) {
				props.TotalSize, props.TotalDownloaded, props.TotalUploaded, props.TotalWasted = 0, 0, 0, 0
				props.TotalDownloadedSession, props.TotalUploadedSession = 0, 0
			}
			d.Properties = props
			if d.PieceLength == 0 {
				d.PieceLength = props.PieceSize
			}
			if d.CreatedBy == "" {
				d.CreatedBy = props.CreatedBy
			}
			if d.CreationDate == nil && props.CreationDate > 0 {
				t := time.Unix(props.CreationDate, 0)
				d.CreationDate = &t
			}
		}
		if access.Has(PermFilesViewPaths) && i.ContentPath != "" {
			if local, _, ok := s.integration.Mapper().ToLocal(i.ContentPath); ok {
				d.LocalContentPath = &local
			}
		}
		if access.Has(PermTorrentsTrackers) && i.MagnetURI != "" {
			m := i.MagnetURI
			d.MagnetURI = &m
		}
	}
	return d, nil
}

// properties reads torrents/properties for a request: live within torrentLiveTimeout, else
// the cached answer (a late answer is cached for the next request). The value is a copy.
func (s *TorrentService) properties(ctx context.Context, client qbittorrent.Client, hash string) (*qbittorrent.TorrentProperties, bool) {
	props, err := callWithin(qbittorrent.Interactive(ctx), torrentLiveTimeout, func(ctx context.Context) (*qbittorrent.TorrentProperties, error) {
		return client.Properties(ctx, hash)
	}, func(p *qbittorrent.TorrentProperties, err error) {
		if err == nil && p != nil {
			s.props.put(hash, *p)
		}
	})
	if err == nil && props != nil {
		s.props.put(hash, *props)
		cp := *props
		return &cp, true
	}
	if cached, ok := s.props.get(hash, torrentPropsMaxAge); ok {
		return &cached, true
	}
	return nil, false
}

// TorrentFileItem is one file of GET /torrents/:id/files.
type TorrentFileItem struct {
	Index        int     `json:"index"`
	Path         string  `json:"path"`
	Progress     float64 `json:"progress"`
	Priority     int     `json:"priority"`
	Availability float64 `json:"availability"`
	FirstPiece   int     `json:"first_piece"`
	LastPiece    int     `json:"last_piece"`
	SceneID      *uint   `json:"scene_id,omitempty"`
	LinkMethod   *string `json:"link_method,omitempty"`
	// SceneTrashed: the linked scene is in the trash (the watch page does not open it)
	SceneTrashed bool `json:"scene_trashed,omitempty"`
	// files:view_size
	Size *int64 `json:"size,omitempty"`
	// files:view_paths: GoonHub path of the file
	LocalPath *string `json:"local_path,omitempty"`
}

// TorrentFilesResponse is GET /torrents/:id/files.
type TorrentFilesResponse struct {
	Files []TorrentFileItem `json:"files"`
	// Live: read from qBittorrent now; else the sync snapshot (Source "snapshot") or the
	// stored rows (Source "stored")
	Live   bool   `json:"live"`
	Source string `json:"source"`
	// SyncedAt: when the files served were read from qBittorrent (snapshot), if known
	SyncedAt *time.Time `json:"synced_at,omitempty"`
}

// Files returns the files of a torrent (with the scene links of the stored rows): the sync
// snapshot's when recent enough or the torrent is complete, else live from qBittorrent
// within torrentLiveTimeout, falling back on the snapshot or the stored rows
// (TorrentIntegration.FilesOf).
func (s *TorrentService) Files(ctx context.Context, access *UserAccess, id uint) (*TorrentFilesResponse, error) {
	if _, err := s.integration.Client(); err != nil {
		return nil, err
	}
	row, lt, err := s.resolve(id)
	if err != nil {
		return nil, err
	}
	stored, err := s.repo.ListFiles(row.ID)
	if err != nil {
		return nil, apperrors.NewInternalError("failed to list torrent files", err)
	}
	storedByIndex := make(map[int]data.TorrentFile, len(stored))
	var sceneIDs []uint
	for _, f := range stored {
		storedByIndex[f.FileIndex] = f
		if f.SceneID != nil {
			sceneIDs = append(sceneIDs, *f.SceneID)
		}
	}
	unavailable, err := s.repo.UnavailableScenes(sceneIDs)
	if err != nil {
		return nil, apperrors.NewInternalError("failed to read the linked scenes", err)
	}
	// setLink copies the link of a stored row: a trashed scene is flagged, a deleted one is
	// left out (its link is stale until the next link pass)
	setLink := func(it *TorrentFileItem, sf data.TorrentFile) {
		if sf.SceneID == nil {
			return
		}
		switch unavailable[*sf.SceneID] {
		case data.SceneStateGone:
			return
		case data.SceneStateTrashed:
			it.SceneTrashed = true
		}
		it.SceneID, it.LinkMethod = sf.SceneID, sf.LinkMethod
	}
	seeSize, seePaths := access.Has(PermFilesViewSize), access.Has(PermFilesViewPaths)
	mapper := s.integration.Mapper()
	resp := &TorrentFilesResponse{Files: []TorrentFileItem{}, Source: "stored"}
	if lt != nil {
		files, live, err := s.integration.FilesOf(ctx, lt)
		if err == nil && files != nil {
			resp.Live = live
			if live {
				resp.Source = "live"
			} else {
				resp.Source = "snapshot"
				if !lt.FilesSyncedAt.IsZero() {
					at := lt.FilesSyncedAt
					resp.SyncedAt = &at
				}
			}
			for _, f := range files {
				it := TorrentFileItem{Index: f.Index, Path: f.Name, Progress: f.Progress, Priority: f.Priority, Availability: f.Availability}
				if len(f.PieceRange) == 2 {
					it.FirstPiece, it.LastPiece = f.PieceRange[0], f.PieceRange[1]
				}
				if sf, ok := storedByIndex[f.Index]; ok {
					setLink(&it, sf)
				}
				if seeSize {
					it.Size = i64(f.Size)
				}
				if seePaths {
					if local, _, ok := mapper.LocalFilePath(lt.Info.SavePath, f.Name); ok {
						it.LocalPath = &local
					}
				}
				resp.Files = append(resp.Files, it)
			}
			return resp, nil
		}
		if err != nil && !errors.Is(err, qbittorrent.ErrNotFound) {
			return nil, mapClientError(err)
		}
	}
	for _, f := range stored {
		it := TorrentFileItem{Index: f.FileIndex, Path: f.Path, Progress: f.Progress, Priority: f.Priority,
			FirstPiece: f.FirstPiece, LastPiece: f.LastPiece}
		setLink(&it, f)
		if seeSize {
			it.Size = i64(f.Size)
		}
		if seePaths {
			if local, _, ok := mapper.LocalFilePath(row.SavePath, f.Path); ok {
				it.LocalPath = &local
			}
		}
		resp.Files = append(resp.Files, it)
	}
	return resp, nil
}

// TorrentTrackerItem is one tracker of a torrent. URL is the full announce URL (passkey) with
// torrents:trackers, else only the host.
type TorrentTrackerItem struct {
	URL           string `json:"url"`
	Host          string `json:"host"`
	Status        int    `json:"status"`
	Tier          int    `json:"tier"`
	NumPeers      int64  `json:"num_peers"`
	NumSeeds      int64  `json:"num_seeds"`
	NumLeeches    int64  `json:"num_leeches"`
	NumDownloaded int64  `json:"num_downloaded"`
	Msg           string `json:"msg"`
}

// Trackers returns the trackers of a torrent in qBittorrent.
func (s *TorrentService) Trackers(ctx context.Context, access *UserAccess, id uint) ([]TorrentTrackerItem, error) {
	client, err := s.integration.Client()
	if err != nil {
		return nil, err
	}
	_, lt, err := s.resolve(id)
	if err != nil {
		return nil, err
	}
	out := []TorrentTrackerItem{}
	if lt == nil {
		return out, nil
	}
	tctx, cancel := context.WithTimeout(qbittorrent.Interactive(ctx), torrentTabTimeout)
	defer cancel()
	trackers, err := client.Trackers(tctx, lt.ID())
	if err != nil {
		return nil, mapClientError(err)
	}
	full := access.Has(PermTorrentsTrackers)
	for _, t := range trackers {
		host := torrentmeta.TrackerHost(t.URL)
		it := TorrentTrackerItem{URL: host, Host: host, Status: t.Status, Tier: t.Tier, NumPeers: t.NumPeers,
			NumSeeds: t.NumSeeds, NumLeeches: t.NumLeeches, NumDownloaded: t.NumDownloaded, Msg: t.Msg}
		if host == "" || full {
			it.URL = t.URL // DHT, PeX, LSD pseudo entries have no host
		}
		if !full && host != "" {
			it.Msg = redactPasskeys(t.Msg, t.URL)
		}
		out = append(out, it)
	}
	return out, nil
}

// redactPasskeys removes the announce URL from a tracker message (some trackers echo it).
func redactPasskeys(msg, announce string) string {
	if announce == "" {
		return msg
	}
	return strings.ReplaceAll(msg, announce, "[tracker]")
}

// TorrentPieces is GET /torrents/:id/pieces: one digit per piece (0 missing, 1 downloading,
// 2 have).
type TorrentPieces struct {
	PieceLength int64  `json:"piece_length"`
	States      string `json:"states"`
}

// Pieces returns the piece states of a torrent in qBittorrent.
func (s *TorrentService) Pieces(ctx context.Context, id uint) (*TorrentPieces, error) {
	client, err := s.integration.Client()
	if err != nil {
		return nil, err
	}
	row, lt, err := s.resolve(id)
	if err != nil {
		return nil, err
	}
	if lt == nil {
		return nil, apperrors.NewConflictError("torrent", "the torrent is not in qBittorrent")
	}
	pctx, cancel := context.WithTimeout(qbittorrent.Interactive(ctx), torrentTabTimeout)
	defer cancel()
	states, err := client.PieceStates(pctx, lt.ID())
	if err != nil {
		return nil, mapClientError(err)
	}
	var b strings.Builder
	b.Grow(len(states))
	for _, st := range states {
		if st < 0 || st > 2 {
			st = 0
		}
		b.WriteByte(byte('0' + st))
	}
	return &TorrentPieces{PieceLength: row.PieceLength, States: b.String()}, nil
}

// Metainfo returns the archived .torrent and its file name (torrents:trackers: it carries the
// passkeys). Exported from qBittorrent and archived when missing.
func (s *TorrentService) Metainfo(ctx context.Context, id uint) ([]byte, string, error) {
	row, lt, err := s.resolve(id)
	if err != nil {
		return nil, "", err
	}
	raw, err := s.repo.GetMetainfo(row.ID)
	if err != nil {
		return nil, "", apperrors.NewInternalError("failed to read the archived torrent", err)
	}
	if raw == nil {
		client, cerr := s.integration.Client()
		if cerr != nil {
			return nil, "", cerr
		}
		if lt == nil {
			return nil, "", apperrors.NewNotFoundError("archived torrent", id)
		}
		if exportIsExpensive(lt.Info) {
			return nil, "", apperrors.ErrTorrentUnsafe("exporting a v2 or hybrid torrent makes qBittorrent rebuild its merkle trees on its main thread, which freezes it for minutes: GoonHub does not export it (export it from qBittorrent itself if needed)")
		}
		raw, err = client.ExportTorrent(ctx, lt.ID())
		if err != nil {
			return nil, "", mapClientError(err)
		}
		if meta, perr := torrentmeta.Parse(raw); perr == nil {
			s.integration.rowWritten(row.TorrentID)
			if serr := s.repo.SaveMetainfo(row.ID, metaInfoOf(meta, raw)); serr != nil {
				s.logger.Warn("Failed to archive a torrent", zap.Uint("torrent", row.ID), zap.Error(serr))
			}
			s.integration.rowWritten(row.TorrentID)
		}
	}
	name := sanitizeTorrentFileName(row.Name)
	if name == "" {
		name = row.TorrentID
	}
	return raw, name + ".torrent", nil
}

// sanitizeTorrentFileName keeps a file name safe for a Content-Disposition header.
func sanitizeTorrentFileName(name string) string {
	var b strings.Builder
	for _, r := range name {
		switch {
		case r < 0x20 || r == 0x7f, strings.ContainsRune(`"\/:*?<>|`, r):
			b.WriteRune('_')
		default:
			b.WriteRune(r)
		}
	}
	out := strings.TrimSpace(b.String())
	if len(out) > 180 {
		out = out[:180]
	}
	return out
}

// liveTargets resolves database ids to live torrents (all must be in qBittorrent).
func (s *TorrentService) liveTargets(ids []uint) ([]*LiveTorrent, error) {
	if len(ids) == 0 {
		return nil, apperrors.NewValidationErrorWithField("ids", "no torrent given")
	}
	if len(ids) > torrentMaxBulk {
		return nil, apperrors.NewValidationErrorWithField("ids", fmt.Sprintf("at most %d torrents at once", torrentMaxBulk))
	}
	snap := s.integration.Snapshot()
	byDBID := make(map[uint]*LiveTorrent, len(snap.Torrents))
	for _, lt := range snap.Torrents {
		if lt.DBID != 0 {
			byDBID[lt.DBID] = lt
		}
	}
	seen := map[uint]bool{}
	out := make([]*LiveTorrent, 0, len(ids))
	for _, id := range ids {
		if seen[id] {
			continue
		}
		seen[id] = true
		lt, ok := byDBID[id]
		if !ok {
			return nil, apperrors.NewNotFoundError("torrent in qBittorrent", id)
		}
		out = append(out, lt)
	}
	return out, nil
}

func hashesOf(ts []*LiveTorrent) []string {
	out := make([]string, len(ts))
	for i, t := range ts {
		out[i] = t.ID()
	}
	return out
}

// TorrentAction names the simple bulk actions.
type TorrentAction string

const (
	TorrentActionStart      TorrentAction = "start"
	TorrentActionStop       TorrentAction = "stop"
	TorrentActionRecheck    TorrentAction = "recheck"
	TorrentActionReannounce TorrentAction = "reannounce"
	TorrentActionSequential TorrentAction = "toggle_sequential"
	TorrentActionFirstLast  TorrentAction = "toggle_first_last"
)

// Act runs a simple action on torrents.
func (s *TorrentService) Act(ctx context.Context, userID uint, action TorrentAction, ids []uint) error {
	client, err := s.integration.Client()
	if err != nil {
		return err
	}
	targets, err := s.liveTargets(ids)
	if err != nil {
		return err
	}
	hashes := hashesOf(targets)
	switch action {
	case TorrentActionStart:
		err = client.Start(ctx, hashes)
	case TorrentActionStop:
		err = client.Stop(ctx, hashes)
	case TorrentActionRecheck:
		err = client.Recheck(ctx, hashes)
	case TorrentActionReannounce:
		err = client.Reannounce(ctx, hashes)
	case TorrentActionSequential:
		err = client.ToggleSequentialDownload(ctx, hashes)
	case TorrentActionFirstLast:
		err = client.ToggleFirstLastPiecePrio(ctx, hashes)
	default:
		return apperrors.NewValidationErrorWithField("action", "unknown action")
	}
	if err != nil {
		return mapClientError(err)
	}
	s.logger.Info("Torrent action", zap.String("action", string(action)), zap.Uint("user_id", userID), zap.Int("torrents", len(hashes)))
	s.integration.RequestSync()
	return nil
}

// SetFilePriority sets the priority of files of a torrent (0 skips them: nothing is deleted,
// data already on disk stays).
func (s *TorrentService) SetFilePriority(ctx context.Context, id uint, indexes []int, priority int) error {
	client, err := s.integration.Client()
	if err != nil {
		return err
	}
	switch priority {
	case qbittorrent.PriorityDoNotDownload, qbittorrent.PriorityNormal, qbittorrent.PriorityHigh, qbittorrent.PriorityMaximal:
	default:
		return apperrors.NewValidationErrorWithField("priority", "priority must be 0, 1, 6 or 7")
	}
	if len(indexes) == 0 {
		return apperrors.NewValidationErrorWithField("indexes", "no file given")
	}
	_, lt, err := s.resolve(id)
	if err != nil {
		return err
	}
	if lt == nil {
		return apperrors.NewConflictError("torrent", "the torrent is not in qBittorrent")
	}
	for _, i := range indexes {
		if i < 0 {
			return apperrors.NewValidationErrorWithField("indexes", "invalid file index")
		}
	}
	if err := setPrioritiesChunked(ctx, client, lt.ID(), indexes, priority); err != nil {
		return mapClientError(err)
	}
	s.integration.RefreshFiles(lt.ID())
	return nil
}

// setPrioritiesChunked sends torrents/filePrio in chunks (long index lists).
func setPrioritiesChunked(ctx context.Context, client qbittorrent.Client, hash string, indexes []int, priority int) error {
	const chunk = 2000
	sorted := append([]int(nil), indexes...)
	sort.Ints(sorted)
	for start := 0; start < len(sorted); start += chunk {
		end := min(start+chunk, len(sorted))
		if err := client.SetFilePriority(ctx, hash, sorted[start:end], priority); err != nil {
			return err
		}
	}
	return nil
}

// refuseAutoTMM refuses an action that would make qBittorrent move the data of torrents in
// automatic management mode (category change, category path change).
func refuseAutoTMM(targets []*LiveTorrent, what string) error {
	var names []string
	for _, t := range targets {
		if t.Info.AutoTMM {
			names = append(names, t.Info.Name)
		}
	}
	if len(names) == 0 {
		return nil
	}
	if len(names) > 3 {
		names = append(names[:3], fmt.Sprintf("and %d more", len(names)-3))
	}
	return apperrors.ErrTorrentUnsafe(fmt.Sprintf("%s refused: qBittorrent would move the files of torrents in automatic management mode (%s)", what, strings.Join(names, ", ")))
}

// SetCategory sets the category of torrents (refused for torrents in automatic management
// mode: qBittorrent would move their files).
func (s *TorrentService) SetCategory(ctx context.Context, ids []uint, category string) error {
	client, err := s.integration.Client()
	if err != nil {
		return err
	}
	category = strings.TrimSpace(category)
	if err := validateCategoryName(category, true); err != nil {
		return err
	}
	targets, err := s.liveTargets(ids)
	if err != nil {
		return err
	}
	if err := refuseAutoTMM(targets, "changing the category"); err != nil {
		return err
	}
	if category != "" {
		if _, ok := s.integration.Snapshot().Categories[category]; !ok {
			return apperrors.NewValidationErrorWithField("category", "unknown category")
		}
	}
	if err := client.SetCategory(ctx, hashesOf(targets), category); err != nil {
		return mapClientError(err)
	}
	s.integration.RequestSync()
	return nil
}

// ChangeTags adds and removes tags on torrents.
func (s *TorrentService) ChangeTags(ctx context.Context, ids []uint, add, remove []string) error {
	client, err := s.integration.Client()
	if err != nil {
		return err
	}
	add, err = cleanTags(add)
	if err != nil {
		return err
	}
	remove, err = cleanTags(remove)
	if err != nil {
		return err
	}
	if len(add) == 0 && len(remove) == 0 {
		return apperrors.NewValidationErrorWithField("tags", "no tag given")
	}
	targets, err := s.liveTargets(ids)
	if err != nil {
		return err
	}
	hashes := hashesOf(targets)
	if len(add) > 0 {
		if err := client.AddTags(ctx, hashes, add); err != nil {
			return mapClientError(err)
		}
	}
	if len(remove) > 0 {
		if err := client.RemoveTags(ctx, hashes, remove); err != nil {
			return mapClientError(err)
		}
	}
	s.integration.RequestSync()
	return nil
}

// cleanTags trims tags, refuses commas and control characters, removes duplicates.
func cleanTags(in []string) ([]string, error) {
	seen := map[string]bool{}
	out := []string{}
	for _, t := range in {
		t = strings.TrimSpace(t)
		if t == "" {
			continue
		}
		if strings.ContainsAny(t, ",\x00\r\n") || len([]rune(t)) > 100 {
			return nil, apperrors.NewValidationErrorWithField("tags", "invalid tag: "+t)
		}
		if !seen[t] {
			seen[t] = true
			out = append(out, t)
		}
	}
	return out, nil
}

// TorrentShareLimits is POST /torrents/share-limits. Ratio: -2 global, -1 unlimited; times in
// minutes, -2 global, -1 unlimited.
type TorrentShareLimits struct {
	RatioLimit               float64 `json:"ratio_limit"`
	SeedingTimeLimit         int64   `json:"seeding_time_limit"`
	InactiveSeedingTimeLimit int64   `json:"inactive_seeding_time_limit"`
}

// SetShareLimits sets the share limits of torrents.
func (s *TorrentService) SetShareLimits(ctx context.Context, ids []uint, limits TorrentShareLimits) error {
	client, err := s.integration.Client()
	if err != nil {
		return err
	}
	if limits.RatioLimit < -2 || limits.SeedingTimeLimit < -2 || limits.InactiveSeedingTimeLimit < -2 ||
		(limits.RatioLimit < 0 && limits.RatioLimit != -1 && limits.RatioLimit != -2) {
		return apperrors.NewValidationError("share limits must be -2 (global), -1 (unlimited) or a positive value")
	}
	targets, err := s.liveTargets(ids)
	if err != nil {
		return err
	}
	if err := client.SetShareLimits(ctx, hashesOf(targets), limits.RatioLimit, limits.SeedingTimeLimit, limits.InactiveSeedingTimeLimit); err != nil {
		return mapClientError(err)
	}
	s.integration.RequestSync()
	return nil
}

// TorrentDeleteRequest is POST /torrents/delete. DeleteFiles removes the downloaded data from
// disk: it needs torrents:delete_files and Confirm.
type TorrentDeleteRequest struct {
	IDs         []uint `json:"ids"`
	DeleteFiles bool   `json:"delete_files"`
	Confirm     bool   `json:"confirm"`
}

// Delete removes torrents from qBittorrent. By default the files are kept; with DeleteFiles
// (torrents:delete_files, Confirm) qBittorrent deletes them, refused when a torrent's data is
// not under a mapped writable storage path.
func (s *TorrentService) Delete(ctx context.Context, access *UserAccess, req TorrentDeleteRequest) error {
	client, err := s.integration.Client()
	if err != nil {
		return err
	}
	targets, err := s.liveTargets(req.IDs)
	if err != nil {
		return err
	}
	if req.DeleteFiles {
		if !access.Has(PermTorrentsDeleteFiles) {
			return apperrors.NewForbiddenError("deleting the files of torrents needs the torrents:delete_files permission")
		}
		if !req.Confirm {
			return apperrors.ErrConfirmRequired("deleting the files of torrents needs an explicit confirmation")
		}
		if err := s.checkDeletable(targets); err != nil {
			return err
		}
	}
	if err := client.Delete(ctx, hashesOf(targets), req.DeleteFiles); err != nil {
		return mapClientError(err)
	}
	names := make([]string, 0, min(len(targets), 20))
	for i, t := range targets {
		if i == 20 {
			break
		}
		names = append(names, t.Info.Name)
	}
	userID := uint(0)
	if access != nil {
		userID = access.UserID
	}
	s.logger.Info("Torrents removed from qBittorrent", zap.Uint("user_id", userID), zap.Int("count", len(targets)),
		zap.Bool("delete_files", req.DeleteFiles), zap.Strings("names", names))
	s.integration.RequestSync()
	return nil
}

// checkDeletable refuses deleting the data of a torrent outside the mapped storage paths or
// under a read-only one.
func (s *TorrentService) checkDeletable(targets []*LiveTorrent) error {
	paths, err := s.storagePathRepo.List()
	if err != nil {
		return apperrors.NewInternalError("failed to list storage paths", err)
	}
	readOnly := map[uint]bool{}
	for _, p := range paths {
		readOnly[p.ID] = p.ReadOnly
	}
	mapper := s.integration.Mapper()
	for _, t := range targets {
		content := t.Info.ContentPath
		if content == "" {
			content = joinUnder(cleanSlashPath(t.Info.SavePath), t.Info.Name)
		}
		_, spID, ok := mapper.ToLocal(content)
		if !ok {
			return apperrors.ErrTorrentUnsafe(fmt.Sprintf("the files of %q are not under a mapped storage path: delete them from qBittorrent itself", t.Info.Name))
		}
		if readOnly[spID] {
			return apperrors.ErrTorrentUnsafe(fmt.Sprintf("the files of %q are under a read-only storage path", t.Info.Name))
		}
	}
	return nil
}
