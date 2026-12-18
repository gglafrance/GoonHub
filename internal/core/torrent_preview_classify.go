package core

import (
	"path"
	"sort"
	"strings"
	"unicode"
)

// Classification of torrent files for the previews (docs/TORRENTS.md, "Previews"): images
// (by the extensions of the settings), videos, the kind of an image folder (contact sheets,
// thumbnails, other) and the video an image is about.

// previewVideoExtensions are the video extensions of the previews (peek, matching).
var previewVideoExtensions = map[string]bool{
	"mp4": true, "mkv": true, "avi": true, "mov": true, "wmv": true, "flv": true, "webm": true, "m4v": true,
	"mpg": true, "mpeg": true, "ts": true, "m2ts": true, "vob": true, "3gp": true, "ogv": true, "mts": true,
	"divx": true, "rmvb": true, "f4v": true,
}

// previewFileExt is the lower-case extension of a "/" path, without the dot ("" when none).
func previewFileExt(name string) string {
	base := path.Base(strings.ReplaceAll(name, "\\", "/"))
	dot := strings.LastIndexByte(base, '.')
	if dot <= 0 || dot == len(base)-1 {
		return ""
	}
	return strings.ToLower(base[dot+1:])
}

// isPreviewVideo reports whether a file is a video.
func isPreviewVideo(name string) bool { return previewVideoExtensions[previewFileExt(name)] }

// previewExtSet builds the set of image extensions (lower case, no dot).
func previewExtSet(exts []string) map[string]bool {
	out := make(map[string]bool, len(exts))
	for _, e := range exts {
		e = strings.ToLower(strings.TrimPrefix(strings.TrimSpace(e), "."))
		if e != "" {
			out[e] = true
		}
	}
	return out
}

// Kinds of image folders, in display order.
const (
	PreviewFolderSheets = "sheets"
	PreviewFolderThumbs = "thumbs"
	PreviewFolderOther  = "other"
)

var previewSheetWords = map[string]bool{
	"contact": true, "contacts": true, "sheet": true, "sheets": true, "contactsheet": true, "contactsheets": true,
	"screens": true, "screen": true, "screenshot": true, "screenshots": true, "screencap": true, "screencaps": true,
	"caps": true, "scr": true, "scrs": true, "storyboard": true, "mosaic": true, "overview": true, "grid": true,
	"preview": true, "previews": true, "cs": true,
}

var previewThumbWords = map[string]bool{
	"thumb": true, "thumbs": true, "thumbnail": true, "thumbnails": true, "pics": true, "pic": true,
	"pictures": true, "images": true, "imgs": true, "img": true, "photos": true, "photo": true, "stills": true,
	"snapshots": true, "snaps": true, "covers": true, "cover": true, "posters": true, "poster": true,
	"gallery": true, "galleries": true, "samples": true, "sample": true, "set": true, "imageset": true,
}

// previewWords splits a name into lower-case alphanumeric words.
func previewWords(s string) []string {
	return strings.FieldsFunc(strings.ToLower(s), func(r rune) bool {
		return !unicode.IsLetter(r) && !unicode.IsDigit(r)
	})
}

func hasPreviewWord(s string, words map[string]bool, prefixes ...string) bool {
	for _, w := range previewWords(s) {
		if words[w] {
			return true
		}
		for _, p := range prefixes {
			if strings.HasPrefix(w, p) {
				return true
			}
		}
	}
	return false
}

// isSheetName reports whether a file or folder name looks like a contact sheet / screens.
func isSheetName(s string) bool {
	return hasPreviewWord(s, previewSheetWords, "contactsheet", "screenshot", "screencap")
}

// isThumbName reports whether a folder name looks like a thumbnails / pictures folder.
func isThumbName(s string) bool { return hasPreviewWord(s, previewThumbWords, "thumbnail") }

// previewFolderKind classifies an image folder from its path and the names of its images:
// sheets when the folder (any component) or one of its images is named like a contact
// sheet, thumbs when the folder looks like a pictures folder, other otherwise.
func previewFolderKind(dir string, imageNames []string) string {
	for _, part := range strings.Split(dir, "/") {
		if isSheetName(part) {
			return PreviewFolderSheets
		}
	}
	for _, n := range imageNames {
		if isSheetName(strings.TrimSuffix(path.Base(n), path.Ext(n))) {
			return PreviewFolderSheets
		}
	}
	for _, part := range strings.Split(dir, "/") {
		if isThumbName(part) {
			return PreviewFolderThumbs
		}
	}
	return PreviewFolderOther
}

func previewFolderRank(kind string) int {
	switch kind {
	case PreviewFolderSheets:
		return 0
	case PreviewFolderThumbs:
		return 1
	}
	return 2
}

// previewNormalize keeps the lower-case letters and digits of a name.
func previewNormalize(s string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(s) {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			b.WriteRune(r)
		}
	}
	return b.String()
}

// previewStem is the normalized name of a file without its extension.
func previewStem(name string) string {
	base := path.Base(strings.ReplaceAll(name, "\\", "/"))
	return previewNormalize(strings.TrimSuffix(base, path.Ext(base)))
}

// previewMinStem is the shortest stem used to match images to videos.
const previewMinStem = 4

// previewVideoMatcher finds the video an image is about, from the names: the image (or one of
// its folders below the torrent's root folder) is named after the video ("Scene 12.mp4" and
// "Scene 12/001.jpg", "Scene 12_contact.jpg", "thumbs/Scene 12.jpg"). A torrent with one video
// matches every image to it.
type previewVideoMatcher struct {
	root   string // common root folder of the torrent ("" when none)
	videos []previewVideoStem
	single *int
}

type previewVideoStem struct {
	index int
	stem  string
}

// newPreviewVideoMatcher indexes the videos of a torrent (paths as qBittorrent names them).
func newPreviewVideoMatcher(paths map[int]string) *previewVideoMatcher {
	m := &previewVideoMatcher{root: previewCommonRoot(paths)}
	for idx, p := range paths {
		if !isPreviewVideo(p) {
			continue
		}
		if st := previewStem(p); len(st) >= previewMinStem {
			m.videos = append(m.videos, previewVideoStem{index: idx, stem: st})
		}
	}
	sort.Slice(m.videos, func(i, j int) bool { return m.videos[i].index < m.videos[j].index })
	videoCount := 0
	var only int
	for idx, p := range paths {
		if isPreviewVideo(p) {
			videoCount++
			only = idx
		}
	}
	if videoCount == 1 {
		m.single = &only
	}
	return m
}

// previewCommonRoot is the first path component shared by every file ("" when a file is at
// the top or the files differ).
func previewCommonRoot(paths map[int]string) string {
	root := ""
	first := true
	for _, p := range paths {
		p = strings.ReplaceAll(p, "\\", "/")
		i := strings.IndexByte(p, '/')
		if i <= 0 {
			return ""
		}
		if first {
			root, first = p[:i], false
		} else if p[:i] != root {
			return ""
		}
	}
	return root
}

// Match returns the index of the video an image is about, or nil.
func (m *previewVideoMatcher) Match(imagePath string) *int {
	if m.single != nil {
		v := *m.single
		return &v
	}
	if len(m.videos) == 0 {
		return nil
	}
	p := strings.ReplaceAll(imagePath, "\\", "/")
	parts := strings.Split(p, "/")
	if m.root != "" && len(parts) > 1 && parts[0] == m.root {
		parts = parts[1:]
	}
	candidates := []string{previewStem(parts[len(parts)-1])}
	for _, dir := range parts[:len(parts)-1] {
		if isSheetName(dir) || isThumbName(dir) {
			continue
		}
		candidates = append(candidates, previewNormalize(dir))
	}
	// 1. exact name, 2. the image name starts with the video name (longest video name wins),
	// 3. the video name starts with a folder or image name (only when unambiguous)
	for _, c := range candidates {
		for _, v := range m.videos {
			if c == v.stem {
				idx := v.index
				return &idx
			}
		}
	}
	best := -1
	for _, c := range candidates {
		for i, v := range m.videos {
			if strings.HasPrefix(c, v.stem) && (best < 0 || len(v.stem) > len(m.videos[best].stem)) {
				best = i
			}
		}
	}
	if best >= 0 {
		idx := m.videos[best].index
		return &idx
	}
	for _, c := range candidates {
		if len(c) < 6 {
			continue
		}
		found := -1
		ambiguous := false
		for i, v := range m.videos {
			if strings.HasPrefix(v.stem, c) {
				if found >= 0 {
					ambiguous = true
					break
				}
				found = i
			}
		}
		if found >= 0 && !ambiguous {
			idx := m.videos[found].index
			return &idx
		}
	}
	return nil
}

// naturalLess compares names with their digit runs as numbers ("2.jpg" before "10.jpg").
func naturalLess(a, b string) bool {
	a, b = strings.ToLower(a), strings.ToLower(b)
	for a != "" && b != "" {
		ad, bd := isASCIIDigit(a[0]), isASCIIDigit(b[0])
		if ad && bd {
			na, ra := splitDigits(a)
			nb, rb := splitDigits(b)
			ta, tb := strings.TrimLeft(na, "0"), strings.TrimLeft(nb, "0")
			if len(ta) != len(tb) {
				return len(ta) < len(tb)
			}
			if ta != tb {
				return ta < tb
			}
			a, b = ra, rb
			continue
		}
		if a[0] != b[0] {
			return a[0] < b[0]
		}
		a, b = a[1:], b[1:]
	}
	return len(a) < len(b)
}

func isASCIIDigit(c byte) bool { return c >= '0' && c <= '9' }

func splitDigits(s string) (string, string) {
	i := 0
	for i < len(s) && isASCIIDigit(s[i]) {
		i++
	}
	return s[:i], s[i:]
}
