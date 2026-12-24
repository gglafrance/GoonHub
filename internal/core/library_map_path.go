package core

import (
	"fmt"
	"strconv"
	"strings"
	"unicode/utf8"

	"goonhub/internal/apperrors"
	"goonhub/internal/data"
)

// Zone references of the library map (docs/LIBRARY_MAP.md): "tag:12", "actor:none",
// "site:example.com", "year:2020", "length:3", "folder:2:clips/2020" (a folder and its
// subfolders) and "files:2:clips/2020" (the files directly in it). The map is zoomed into a list
// of them, at most one per grouping.

// libraryMapNone is the value of the zone of the scenes without a tag, an actor...
const libraryMapNone = "none"

// libraryMapRef is a parsed reference.
type libraryMapRef struct {
	by   data.LibraryMapGrouping
	none bool
	// id: tag, actor, studio, storage path; number: year, length index
	id     uint
	number int
	site   string
	folder string
	direct bool
}

var libraryMapRefKinds = map[string]data.LibraryMapGrouping{
	"tag": data.LibraryMapByTag, "actor": data.LibraryMapByActor, "studio": data.LibraryMapByStudio,
	"site": data.LibraryMapBySite, "year": data.LibraryMapByYear, "length": data.LibraryMapByLength,
	"folder": data.LibraryMapByFolder,
}

func (r libraryMapRef) String() string {
	kind := ""
	for k, by := range libraryMapRefKinds {
		if by == r.by {
			kind = k
		}
	}
	if r.none {
		return kind + ":" + libraryMapNone
	}
	switch r.by {
	case data.LibraryMapBySite:
		return kind + ":" + r.site
	case data.LibraryMapByYear, data.LibraryMapByLength:
		return kind + ":" + strconv.Itoa(r.number)
	case data.LibraryMapByFolder:
		if r.direct {
			kind = "files"
		}
		return fmt.Sprintf("%s:%d:%s", kind, r.id, r.folder)
	}
	return kind + ":" + strconv.FormatUint(uint64(r.id), 10)
}

func libraryMapRefError(raw string) error {
	return apperrors.NewValidationErrorWithField("in", fmt.Sprintf("unknown zone %q", raw))
}

func parseLibraryMapRef(raw string) (libraryMapRef, error) {
	var r libraryMapRef
	kind, value, ok := strings.Cut(raw, ":")
	if !ok || value == "" || len(raw) > 2048 || !utf8.ValidString(raw) || strings.ContainsRune(raw, 0) {
		return r, libraryMapRefError(raw)
	}
	if kind == "files" {
		kind, r.direct = "folder", true
	}
	if r.by, ok = libraryMapRefKinds[kind]; !ok {
		return r, libraryMapRefError(raw)
	}
	if value == libraryMapNone && !r.direct {
		r.none = true
		return r, nil
	}
	switch r.by {
	case data.LibraryMapBySite:
		if r.site = NormalizeSourceSite(value); r.site == "" {
			return r, libraryMapRefError(raw)
		}
		return r, nil
	case data.LibraryMapByYear:
		n, err := strconv.Atoi(value)
		if err != nil || n < 1 || n > 9998 {
			return r, libraryMapRefError(raw)
		}
		r.number = n
		return r, nil
	case data.LibraryMapByLength:
		n, err := strconv.Atoi(value)
		if err != nil || n < 0 || n > len(data.LibraryMapLengthBounds) {
			return r, libraryMapRefError(raw)
		}
		r.number = n
		return r, nil
	case data.LibraryMapByFolder:
		id, folder, _ := strings.Cut(value, ":")
		value = id
		folder = strings.Trim(folder, "/")
		for _, part := range strings.Split(folder, "/") {
			if part == ".." || part == "." || (part == "" && folder != "") {
				return r, libraryMapRefError(raw)
			}
		}
		r.folder = folder
	}
	id, err := strconv.ParseUint(value, 10, 31)
	if err != nil || id == 0 {
		return r, libraryMapRefError(raw)
	}
	r.id = uint(id)
	return r, nil
}

func parseLibraryMapPath(raw []string) ([]libraryMapRef, error) {
	refs := make([]libraryMapRef, 0, len(raw))
	seen := map[data.LibraryMapGrouping]bool{}
	for _, v := range raw {
		r, err := parseLibraryMapRef(v)
		if err != nil {
			return nil, err
		}
		if seen[r.by] {
			return nil, apperrors.NewValidationErrorWithField("in", "a map is zoomed into one zone of each kind at most")
		}
		seen[r.by] = true
		refs = append(refs, r)
	}
	return refs, nil
}

func libraryMapPathKey(refs []libraryMapRef) string {
	parts := make([]string, len(refs))
	for i, r := range refs {
		parts[i] = r.String()
	}
	return strings.Join(parts, "\x00")
}

// LibraryMapGroupings are the groupings of the map, in display order.
var LibraryMapGroupings = []data.LibraryMapGrouping{
	data.LibraryMapByTag, data.LibraryMapByActor, data.LibraryMapByFolder, data.LibraryMapByStudio,
	data.LibraryMapBySite, data.LibraryMapByYear, data.LibraryMapByLength,
}

// libraryMapOverlaps: a scene can belong to several zones of the grouping.
func libraryMapOverlaps(by data.LibraryMapGrouping) bool {
	return by == data.LibraryMapByTag || by == data.LibraryMapByActor
}

var libraryMapLengthNames = []string{"Under 1 min", "1 to 5 min", "5 to 10 min", "10 to 20 min", "20 to 40 min", "40 to 60 min", "Over 1 hour"}

var libraryMapNoneNames = map[data.LibraryMapGrouping]string{
	data.LibraryMapByTag: "No tag", data.LibraryMapByActor: "No actor", data.LibraryMapByStudio: "No studio",
	data.LibraryMapBySite: "No known source", data.LibraryMapByYear: "No release date",
	data.LibraryMapByLength: "Unknown length", data.LibraryMapByFolder: "No storage path",
}

// libraryMapFilesName is the zone of the files directly in a folder.
const libraryMapFilesName = "Files in this folder"

// LibraryMapUsesFolders reports whether a request groups by folder or is zoomed into one: it
// shows paths.
func LibraryMapUsesFolders(by data.LibraryMapGrouping, path []string) bool {
	if by == data.LibraryMapByFolder {
		return true
	}
	for _, ref := range path {
		if strings.HasPrefix(ref, "folder:") || strings.HasPrefix(ref, "files:") {
			return true
		}
	}
	return false
}
