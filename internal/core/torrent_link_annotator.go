package core

import (
	"context"
	"fmt"
	"path"
	"strconv"
	"time"

	"goonhub/internal/data"
	"goonhub/pkg/torrentmeta"
)

// libraryMatch is a library file found for a file of a torrent being added.
type libraryMatch struct {
	Index   int
	SceneID uint
	Title   string
	// Path is the GoonHub path of the library file
	Path   string
	Method string
	// Level of piece verification ("" for a path match)
	Level  string
	IsCopy bool
}

type inspectMatchEntry struct {
	expires time.Time
	matches map[int]libraryMatch
}

func inspectKey(userID uint, torrentID string) string {
	return strconv.FormatUint(uint64(userID), 10) + ":" + torrentID
}

// defaultQbitRoot is the save path new torrents get (default storage path of the settings).
func (s *TorrentLinkService) defaultQbitRoot() string {
	settings := s.integration.Settings()
	mapper := s.integration.Mapper()
	if settings.DefaultStoragePathID != nil {
		if root, ok := mapper.QbitRoot(*settings.DefaultStoragePathID); ok {
			return root
		}
	}
	if ids := mapper.StoragePathIDs(); len(ids) > 0 {
		root, _ := mapper.QbitRoot(ids[0])
		return root
	}
	return ""
}

// matchMetaToLibrary finds the library files of the files of a torrent: a scene (or copy) at
// the exact place the file would be downloaded to (path), else a library file of the same
// size whose sampled pieces match (pieces), within a time budget.
func (s *TorrentLinkService) matchMetaToLibrary(ctx context.Context, meta *torrentmeta.Torrent, saveRoot string, budget time.Duration) (map[int]libraryMatch, error) {
	out := map[int]libraryMatch{}
	mapper := s.integration.Mapper()
	if saveRoot != "" {
		localOf := map[int]string{}
		var paths []string
		for _, f := range meta.Files {
			if local, _, ok := mapper.LocalFilePath(saveRoot, f.Path); ok {
				localOf[f.Index] = local
				paths = append(paths, local)
			}
		}
		if len(paths) > 0 {
			known, err := s.repo.FindLibraryByPaths(paths)
			if err != nil {
				return nil, err
			}
			for _, f := range meta.Files {
				if lf, ok := known[localOf[f.Index]]; ok && !lf.Trashed && lf.Size == f.Size {
					out[f.Index] = libraryMatch{Index: f.Index, SceneID: lf.SceneID, Title: lf.Title, Path: lf.Path, Method: data.TorrentLinkPath, IsCopy: lf.IsCopy}
				}
			}
		}
	}
	var sizes []int64
	seen := map[int64]bool{}
	for _, f := range meta.Files {
		if _, done := out[f.Index]; !done && f.Size > 0 && !seen[f.Size] {
			seen[f.Size] = true
			sizes = append(sizes, f.Size)
		}
	}
	if len(sizes) == 0 {
		return out, nil
	}
	candidates, err := s.repo.FindLibraryBySizes(sizes)
	if err != nil {
		return nil, err
	}
	bySize := map[int64][]data.LibraryFile{}
	for _, c := range candidates {
		bySize[c.Size] = append(bySize[c.Size], c)
	}
	vctx, cancel := context.WithTimeout(ctx, budget)
	defer cancel()
	for _, f := range meta.Files {
		if _, done := out[f.Index]; done || len(bySize[f.Size]) == 0 {
			continue
		}
		if vctx.Err() != nil {
			break
		}
		for i, c := range bySize[f.Size] {
			if i >= torrentLinkMaxCandidates {
				break
			}
			res, err := s.verify(vctx, meta, f, c.Path, false, nil)
			if err != nil || !res.Match {
				continue
			}
			out[f.Index] = libraryMatch{Index: f.Index, SceneID: c.SceneID, Title: c.Title, Path: c.Path, Method: res.Method, Level: res.Level, IsCopy: c.IsCopy}
			break
		}
	}
	return out, nil
}

// ID implements InspectAnnotator.
func (s *TorrentLinkService) ID() string { return "library" }

// Annotate marks each file of an inspected torrent: already in the library (deselected by
// default), already in another torrent GoonHub knows, or new; plus a torrent-level summary.
func (s *TorrentLinkService) Annotate(ctx context.Context, in *InspectContext) error {
	if in.Meta == nil {
		return nil
	}
	matches, err := s.matchMetaToLibrary(ctx, in.Meta, s.defaultQbitRoot(), torrentInspectBudget)
	if err != nil {
		return err
	}
	userID := uint(0)
	if in.Access != nil {
		userID = in.Access.UserID
	}
	s.mu.Lock()
	now := s.now()
	for k, e := range s.inspectMatches {
		if now.After(e.expires) {
			delete(s.inspectMatches, k)
		}
	}
	s.inspectMatches[inspectKey(userID, in.Meta.ID())] = &inspectMatchEntry{expires: now.Add(torrentInspectMatchTTL), matches: matches}
	s.mu.Unlock()

	seeScenes, seePaths, seeSize := in.Access.Has(PermScenesView), in.Access.Has(PermFilesViewPaths), in.Access.Has(PermFilesViewSize)
	// other torrents with a file of the same size (and the same merkle root or name)
	var sizes []int64
	for _, f := range in.Meta.Files {
		if _, ok := matches[f.Index]; !ok && f.Size > 0 {
			sizes = append(sizes, f.Size)
		}
	}
	others := map[int64][]data.TorrentSizeMatch{}
	if len(sizes) > 0 {
		rows, err := s.repo.TorrentFilesBySizes(sizes, in.Meta.ID())
		if err != nil {
			return err
		}
		for _, r := range rows {
			others[r.Size] = append(others[r.Size], r)
		}
	}
	var libIndexes []int
	var libBytes int64
	for _, f := range in.Meta.Files {
		if m, ok := matches[f.Index]; ok {
			a := TorrentAnnotation{Kind: "in_library", Label: "In library", Tone: AnnotationSuccess, Deselect: true,
				Data: map[string]any{"method": m.Method, "level": m.Level, "is_copy": m.IsCopy}}
			if m.Level != "" {
				a.Label = "In library (" + m.Level + ")"
			}
			if seeScenes {
				id := m.SceneID
				a.SceneID = &id
				a.Detail = m.Title
			}
			if seePaths {
				a.Data["path"] = m.Path
			}
			in.AnnotateFile(f.Index, a)
			libIndexes = append(libIndexes, f.Index)
			libBytes += f.Size
			continue
		}
		if o, ok := otherTorrentFile(f, others[f.Size]); ok {
			label := "In another torrent"
			if o.Removed {
				label = "In a removed torrent"
			}
			in.AnnotateFile(f.Index, TorrentAnnotation{Kind: "in_other_torrent", Label: label, Tone: AnnotationInfo, Detail: o.Name,
				Data: map[string]any{"torrent_db_id": o.TorrentDBID, "file_index": o.FileIndex}})
			continue
		}
		in.AnnotateFile(f.Index, TorrentAnnotation{Kind: "new", Label: "New", Tone: AnnotationInfo})
	}
	if len(libIndexes) > 0 {
		summary := TorrentAnnotation{Kind: "library_summary", Tone: AnnotationSuccess,
			Label:  fmt.Sprintf("%d of %d files already in your library", len(libIndexes), len(in.Meta.Files)),
			Detail: "They are deselected: skip the files you already have, or use the start mode \"Seed what I already have\" to seed them from the library",
			Data:   map[string]any{"indexes": libIndexes, "count": len(libIndexes)}}
		if seeSize {
			summary.Data["bytes"] = libBytes
		}
		in.AnnotateTorrent(summary)
	}
	return nil
}

// otherTorrentFile picks a file of another torrent that is the same file: same merkle root,
// or same size and name when a merkle root is missing.
func otherTorrentFile(f torrentmeta.File, candidates []data.TorrentSizeMatch) (data.TorrentSizeMatch, bool) {
	for _, c := range candidates {
		if f.PiecesRoot != "" && c.PiecesRoot != nil && *c.PiecesRoot != "" {
			if *c.PiecesRoot == f.PiecesRoot {
				return c, true
			}
			continue
		}
		if path.Base(c.Path) == path.Base(f.Path) {
			return c, true
		}
	}
	return data.TorrentSizeMatch{}, false
}

// takeInspectMatches returns (and forgets) the matches the inspect found for a torrent.
func (s *TorrentLinkService) takeInspectMatches(userID uint, torrentID string) (map[int]libraryMatch, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	e, ok := s.inspectMatches[inspectKey(userID, torrentID)]
	if !ok || s.now().After(e.expires) {
		return nil, false
	}
	return e.matches, true
}
