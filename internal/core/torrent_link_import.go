package core

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"path"
	"strconv"
	"strings"
	"time"

	"goonhub/internal/data"
	"goonhub/internal/infrastructure/qbittorrent"

	"go.uber.org/zap"
)

// importJob is a completed torrent file to import into the library.
type importJob struct {
	hash     string
	index    int
	attempts int
	notAfter time.Time
}

// TorrentSceneEditor applies inherited metadata to a scene newly imported from a torrent.
type TorrentSceneEditor interface {
	AddSceneTags(sceneID uint, names []string) error
	SetSceneStudio(sceneID uint, name string) error
	SetSceneSourceURL(sceneID uint, sourceURL string) error
	SetSceneTitle(sceneID uint, title string) error
	SetSceneDescription(sceneID uint, description string) error
}

// importExtensionAllowed tells whether a file name has one of the extensions.
func importExtensionAllowed(name string, exts []string) bool {
	ext := strings.ToLower(path.Ext(name))
	if ext == "" {
		return false
	}
	for _, e := range exts {
		if e == ext {
			return true
		}
	}
	return false
}

func (s *TorrentLinkService) queueImport(j importJob) {
	select {
	case s.imports <- j:
	default:
		s.logger.Warn("Torrent import queue full: the file will be picked up by a library scan", zap.String("torrent_id", j.hash), zap.Int("file", j.index))
	}
}

// onFileCompleted queues the import of a completed file (auto import).
func (s *TorrentLinkService) onFileCompleted(_ context.Context, lt *LiveTorrent, f qbittorrent.TorrentFile) {
	st := s.currentSettings()
	if !st.AutoImport || f.Priority == qbittorrent.PriorityDoNotDownload || !importExtensionAllowed(f.Name, st.ImportExtensions) {
		return
	}
	s.queueImport(importJob{hash: lt.ID(), index: f.Index})
}

// fileDone reports whether a file of a torrent is complete: its own progress, or the torrent is
// complete and the file is wanted. The file list of the snapshot can lag behind the torrent
// (files of a downloading torrent are read at most every 10 s, and a restart reuses the stored
// ones), so a completed torrent must not wait for its file progress to catch up.
func fileDone(lt *LiveTorrent, f qbittorrent.TorrentFile) bool {
	return f.Progress >= 1 || (lt.Complete() && f.Priority != qbittorrent.PriorityDoNotDownload)
}

// onTorrentCompleted queues the import of every wanted file of a completed torrent (file events
// can be missed when the files were not synced in between) and reads its files again when their
// progress lags.
func (s *TorrentLinkService) onTorrentCompleted(_ context.Context, lt *LiveTorrent) {
	s.queueCompletedFiles(lt)
}

// queueCompletedFiles queues the import of the wanted files of a complete torrent; returns
// whether a wanted file still had a stale progress (its files are then read again).
func (s *TorrentLinkService) queueCompletedFiles(lt *LiveTorrent) bool {
	st := s.currentSettings()
	stale := false
	for _, f := range lt.Files {
		if f.Priority == qbittorrent.PriorityDoNotDownload {
			continue
		}
		if f.Progress < 1 {
			stale = true
		}
		if st.AutoImport && fileDone(lt, f) && importExtensionAllowed(f.Name, st.ImportExtensions) {
			s.queueImport(importJob{hash: lt.ID(), index: f.Index})
		}
	}
	if stale && s.integration != nil {
		s.integration.RefreshFiles(lt.ID())
	}
	return stale
}

// catchUpCompleted handles, once per torrent and process, the complete torrents whose stored
// files still show a wanted file below 100%: their completion was missed (it happened while the
// files lagged, or before a restart, after which complete torrents fire no event). Their files
// are read again and the wanted ones queued for import (a known path is left alone, a missing
// file is skipped).
func (s *TorrentLinkService) catchUpCompleted(snap *TorrentSnapshot) {
	var todo []*LiveTorrent
	s.mu.Lock()
	for hash, lt := range snap.Torrents {
		if lt.Files == nil || !lt.Complete() || s.completeChecked[hash] {
			continue
		}
		s.completeChecked[hash] = true
		for _, f := range lt.Files {
			if f.Priority != qbittorrent.PriorityDoNotDownload && f.Progress < 1 {
				todo = append(todo, lt)
				break
			}
		}
	}
	s.mu.Unlock()
	for _, lt := range todo {
		s.queueCompletedFiles(lt)
	}
	if len(todo) > 0 {
		s.logger.Info("Complete torrents with lagging file progress: files read again and queued for import", zap.Int("torrents", len(todo)))
	}
}

// runImports is the import worker: it imports queued files in small batches, retrying while
// a library scan runs or the file is not reported complete yet.
func (s *TorrentLinkService) runImports(ctx context.Context) {
	var waiting []importJob
	ticker := time.NewTicker(5 * time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case j := <-s.imports:
			batch := []importJob{j}
			for len(batch) < 50 {
				select {
				case more := <-s.imports:
					batch = append(batch, more)
					continue
				default:
				}
				break
			}
			waiting = append(waiting, s.importBatch(ctx, batch)...)
		case <-ticker.C:
			now := s.now()
			var due, later []importJob
			for _, j := range waiting {
				if now.After(j.notAfter) {
					due = append(due, j)
				} else {
					later = append(later, j)
				}
			}
			waiting = later
			if len(due) > 0 {
				waiting = append(waiting, s.importBatch(ctx, due)...)
			}
		}
	}
}

// importBatch imports a batch; returns the jobs to retry later.
func (s *TorrentLinkService) importBatch(ctx context.Context, batch []importJob) []importJob {
	if s.importer == nil {
		return nil
	}
	snap := s.integration.Snapshot()
	mapper := s.integration.Mapper()
	type target struct {
		job  importJob
		lt   *LiveTorrent
		file qbittorrent.TorrentFile
		path string
	}
	seen := map[string]bool{}
	var targets []target
	var retry []importJob
	for _, j := range batch {
		key := j.hash + "/" + strconv.Itoa(j.index)
		if seen[key] {
			continue
		}
		seen[key] = true
		lt, ok := snap.Torrent(j.hash)
		if !ok {
			continue
		}
		var file *qbittorrent.TorrentFile
		for i := range lt.Files {
			if lt.Files[i].Index == j.index {
				file = &lt.Files[i]
			}
		}
		if file == nil || !fileDone(lt, *file) {
			retry = append(retry, s.retryImport(j))
			continue
		}
		local, _, ok := mapper.LocalFilePath(lt.Info.SavePath, file.Name)
		if !ok {
			continue // not under a mapped path: nothing GoonHub can import
		}
		targets = append(targets, target{job: j, lt: lt, file: *file, path: local})
	}
	if len(targets) == 0 {
		return compactJobs(retry)
	}
	paths := make([]string, len(targets))
	for i, t := range targets {
		paths[i] = t.path
	}
	results, err := s.importer.ImportFiles(ctx, paths, s.repo)
	if err != nil {
		if !errors.Is(err, ErrScanRunning) && ctx.Err() == nil {
			s.logger.Warn("Torrent import failed", zap.Error(err))
		}
		for _, t := range targets {
			retry = append(retry, s.retryImport(t.job))
		}
		return compactJobs(retry)
	}
	byPath := map[string]ImportedFile{}
	for _, r := range results {
		byPath[r.Path] = r
	}
	for _, t := range targets {
		r, ok := byPath[t.path]
		if !ok {
			continue
		}
		if r.SceneID == 0 {
			if r.Skipped == "the download is not complete" {
				retry = append(retry, s.retryImport(t.job))
			} else if r.Skipped != "" {
				s.logger.Info("Torrent file not imported", zap.String("torrent_id", t.lt.ID()), zap.Int("file", t.file.Index), zap.String("reason", r.Skipped))
			}
			continue
		}
		s.linkImported(t.lt, t.file, r, t.path)
		if r.Created {
			s.applyInheritance(t.lt, t.file, r.SceneID)
		}
	}
	return compactJobs(retry)
}

func compactJobs(jobs []importJob) []importJob {
	out := jobs[:0]
	for _, j := range jobs {
		if j.hash != "" {
			out = append(out, j)
		}
	}
	return out
}

// retryImport schedules a job again (dropped after torrentImportMaxAttempts).
func (s *TorrentLinkService) retryImport(j importJob) importJob {
	j.attempts++
	if j.attempts > torrentImportMaxAttempts {
		return importJob{}
	}
	j.notAfter = s.now().Add(torrentImportRetry)
	return j
}

// linkImported links an imported torrent file to its scene (method path: the file is at the
// torrent's own location).
func (s *TorrentLinkService) linkImported(lt *LiveTorrent, f qbittorrent.TorrentFile, r ImportedFile, local string) {
	if lt.DBID == 0 {
		return
	}
	files, err := s.repo.ListLinkFiles(lt.DBID)
	if err != nil {
		return
	}
	for _, row := range files {
		if row.FileIndex == f.Index && row.SceneID == nil {
			if err := s.repo.SetLinks([]data.TorrentFileLink{{FileID: row.ID, SceneID: r.SceneID, Method: data.TorrentLinkPath, LinkedPath: local}}); err != nil {
				s.logger.Warn("Failed to link an imported torrent file", zap.Error(err))
			}
			return
		}
	}
}

// inheritSource is what a scene inherits from.
type inheritSource struct {
	Name        string
	Category    string
	Tags        []string
	TrackerHost string
	Comment     string
	// VideoCount is the number of files of the torrent with an import extension
	VideoCount int
	// FileTitle is the title the scan gave the scene (its file name without extension)
	FileTitle string
}

// inheritedMetadata is what the rules give a new scene.
type inheritedMetadata struct {
	Tags        []string
	Studio      string
	SourceURL   string
	Title       string
	Description string
}

// inheritanceFor applies the inheritance rules (pure).
func inheritanceFor(rules data.TorrentInheritanceRules, src inheritSource) inheritedMetadata {
	var out inheritedMetadata
	seen := map[string]bool{}
	addTag := func(t string) {
		t = strings.TrimSpace(t)
		if t == "" {
			return
		}
		key := strings.ToLower(t)
		if !seen[key] {
			seen[key] = true
			out.Tags = append(out.Tags, t)
		}
	}
	if rules.CategoryAsTag && src.Category != "" {
		addTag(rules.TagPrefix + src.Category)
	}
	if rules.TagsAsTags {
		for _, t := range src.Tags {
			if strings.TrimSpace(t) != "" {
				addTag(rules.TagPrefix + strings.TrimSpace(t))
			}
		}
	}
	host := strings.ToLower(src.TrackerHost)
	for _, r := range rules.TrackerRules {
		if host == "" || (r.Host != host && !strings.HasSuffix(host, "."+r.Host)) {
			continue
		}
		for _, t := range r.Tags {
			addTag(t)
		}
		if out.Studio == "" && r.Studio != "" {
			out.Studio = r.Studio
		}
	}
	if rules.CommentAsSourceURL {
		c := strings.TrimSpace(src.Comment)
		if u, err := url.Parse(c); err == nil && (u.Scheme == "http" || u.Scheme == "https") && u.Host != "" && !strings.ContainsAny(c, " \n\t") {
			out.SourceURL = c
		}
	}
	name := strings.TrimSpace(src.Name)
	if name != "" {
		switch rules.TorrentName {
		case data.TorrentNameTitle:
			base := strings.TrimSuffix(name, path.Ext(name))
			if len(path.Ext(name)) > 6 || strings.Contains(path.Ext(name), " ") {
				base = name // not an extension ("Some.Name 2024")
			}
			if src.VideoCount <= 1 {
				out.Title = base
			} else if src.FileTitle != "" && !strings.EqualFold(src.FileTitle, base) {
				out.Title = base + " - " + src.FileTitle
			}
		case data.TorrentNameDescription:
			out.Description = "Torrent: " + name
		}
	}
	return out
}

// applyInheritance gives a scene newly imported from a torrent its inherited metadata (only
// called for scenes the import created: user edits are never overwritten).
func (s *TorrentLinkService) applyInheritance(lt *LiveTorrent, f qbittorrent.TorrentFile, sceneID uint) {
	if s.editor == nil {
		return
	}
	st := s.currentSettings()
	src := inheritSource{Name: lt.Info.Name, Category: lt.Info.Category, Tags: lt.Info.TagList(), Comment: lt.Info.Comment}
	base := path.Base(f.Name)
	src.FileTitle = strings.TrimSuffix(base, path.Ext(base))
	for _, other := range lt.Files {
		if importExtensionAllowed(other.Name, st.ImportExtensions) {
			src.VideoCount++
		}
	}
	if row, err := s.torrents.GetByTorrentID(lt.ID()); err == nil && row != nil {
		src.TrackerHost = row.TrackerHost
		if src.Comment == "" {
			src.Comment = row.Comment
		}
	}
	m := inheritanceFor(st.Inheritance, src)
	logErr := func(what string, err error) {
		if err != nil {
			s.logger.Warn("Failed to apply inherited metadata", zap.String("what", what), zap.Uint("scene_id", sceneID), zap.Error(err))
		}
	}
	if len(m.Tags) > 0 {
		logErr("tags", s.editor.AddSceneTags(sceneID, m.Tags))
	}
	if m.Studio != "" {
		logErr("studio", s.editor.SetSceneStudio(sceneID, m.Studio))
	}
	if m.SourceURL != "" {
		logErr("source_url", s.editor.SetSceneSourceURL(sceneID, m.SourceURL))
	}
	if m.Title != "" {
		logErr("title", s.editor.SetSceneTitle(sceneID, m.Title))
	}
	if m.Description != "" {
		logErr("description", s.editor.SetSceneDescription(sceneID, m.Description))
	}
}

// ImportPaths imports local files right away (the "Import" repair of the Health page): the same
// targeted import as on completion, without the queue. The files are linked by path at the
// next sync of their torrent or by the backfill. Refused with ErrScanRunning while a library
// scan runs.
func (s *TorrentLinkService) ImportPaths(ctx context.Context, paths []string) error {
	if s.importer == nil {
		return errors.New("no importer configured")
	}
	if len(paths) == 0 {
		return nil
	}
	if _, err := s.importer.ImportFiles(ctx, paths, s.repo); err != nil {
		return fmt.Errorf("failed to import %d torrent files: %w", len(paths), err)
	}
	s.integration.RequestSync()
	return nil
}
