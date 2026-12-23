package core

import (
	"fmt"
	"math/rand"
	"sort"
	"strings"
	"testing"
)

func TestPreviewFileClassification(t *testing.T) {
	set := previewExtSet([]string{"jpg", ".PNG", " webp "})
	isImage := func(n string) bool { return set[previewFileExt(n)] && !isPreviewVideo(n) }
	cases := []struct {
		name         string
		image, video bool
	}{
		{"Pack/thumbs/001.JPG", true, false},
		{"Pack/cover.png", true, false},
		{"a.webp", true, false},
		{"Pack/video.MP4", false, true},
		{"Pack/clip.m2ts", false, true},
		{"Pack/readme.txt", false, false},
		{"Pack/noext", false, false},
		{"Pack/.jpg", false, false},
		{"Pack/x.gif", false, false}, // not in this set
	}
	for _, c := range cases {
		if got := isImage(c.name); got != c.image {
			t.Errorf("isImage(%q) = %v", c.name, got)
		}
		if got := isPreviewVideo(c.name); got != c.video {
			t.Errorf("isPreviewVideo(%q) = %v", c.name, got)
		}
	}
}

func TestPreviewFolderKind(t *testing.T) {
	cases := []struct {
		dir    string
		images []string
		want   string
	}{
		{"Pack/Contact Sheets", []string{"a.jpg"}, PreviewFolderSheets},
		{"Pack/screens", []string{"1.jpg"}, PreviewFolderSheets},
		{"Pack/thumbs", []string{"1.jpg"}, PreviewFolderThumbs},
		{"Pack/Thumbnails/Scene 1", []string{"1.jpg"}, PreviewFolderThumbs},
		{"Pack/pics", []string{"1.jpg"}, PreviewFolderThumbs},
		{"Pack", []string{"Scene 1_contactsheet.jpg"}, PreviewFolderSheets},
		{"Pack", []string{"Scene 1 - screenshots.jpg"}, PreviewFolderSheets},
		{"Pack/extras", []string{"poster.jpg"}, PreviewFolderOther},
		{"", []string{"cover.jpg"}, PreviewFolderOther},
	}
	for _, c := range cases {
		if got := previewFolderKind(c.dir, c.images); got != c.want {
			t.Errorf("previewFolderKind(%q, %v) = %s, want %s", c.dir, c.images, got, c.want)
		}
	}
	if !(previewFolderRank(PreviewFolderSheets) < previewFolderRank(PreviewFolderThumbs) &&
		previewFolderRank(PreviewFolderThumbs) < previewFolderRank(PreviewFolderOther)) {
		t.Fatal("sheets first, then thumbs, then the others")
	}
}

func TestPreviewVideoMatcher(t *testing.T) {
	paths := map[int]string{
		0: "Pack/Scene 1.mp4",
		1: "Pack/Scene 12.mp4",
		2: "Pack/Another Long Title 1080p.mkv",
		3: "Pack/thumbs/Scene 1.jpg",             // exact name
		4: "Pack/thumbs/Scene 12_contact.jpg",    // longest prefix wins
		5: "Pack/Scene 1/001.jpg",                // folder named after the video
		6: "Pack/screens/Another Long Title.jpg", // the video name starts with it (unambiguous)
		7: "Pack/thumbs/random.jpg",              // nothing
		8: "Pack/thumbs/Scene.jpg",               // too generic: Scene 1 and Scene 12
	}
	m := newPreviewVideoMatcher(paths)
	want := map[int]int{3: 0, 4: 1, 5: 0, 6: 2}
	for idx, p := range paths {
		if isPreviewVideo(p) {
			continue
		}
		got := m.Match(p)
		w, ok := want[idx]
		switch {
		case !ok && got != nil:
			t.Errorf("%s matched video %d, want none", p, *got)
		case ok && (got == nil || *got != w):
			t.Errorf("%s matched %v, want %d", p, got, w)
		}
	}
	// the torrent's root folder is not a candidate (it is often named like the pack)
	single := newPreviewVideoMatcher(map[int]string{0: "Movie/Movie.mp4", 1: "Movie/thumbs/x.jpg"})
	if got := single.Match("Movie/thumbs/x.jpg"); got == nil || *got != 0 {
		t.Fatalf("a torrent with one video matches every image to it: %v", got)
	}
	none := newPreviewVideoMatcher(map[int]string{0: "a.jpg"})
	if none.Match("a.jpg") != nil {
		t.Fatal("no video, no match")
	}
}

// referencePreviewMatch is the rule of previewVideoMatcher.Match written as plain loops over the
// videos in the order of their index: exact name, longest video name the candidate starts with,
// the only video whose name starts with the candidate.
func referencePreviewMatch(m *previewVideoMatcher, candidates []string) int {
	videos := append([]previewVideoStem(nil), m.videos...)
	sort.Slice(videos, func(i, j int) bool { return videos[i].index < videos[j].index })
	for _, c := range candidates {
		for _, v := range videos {
			if c == v.stem {
				return v.index
			}
		}
	}
	best := -1
	for _, c := range candidates {
		for i, v := range videos {
			if strings.HasPrefix(c, v.stem) && (best < 0 || len(v.stem) > len(videos[best].stem)) {
				best = i
			}
		}
	}
	if best >= 0 {
		return videos[best].index
	}
	for _, c := range candidates {
		if len(c) < 6 {
			continue
		}
		var found []int
		for _, v := range videos {
			if strings.HasPrefix(v.stem, c) {
				found = append(found, v.index)
			}
		}
		if len(found) == 1 {
			return found[0]
		}
	}
	return -1
}

func TestPreviewVideoMatcherMatchesReference(t *testing.T) {
	rng := rand.New(rand.NewSource(7))
	word := func() string {
		b := make([]byte, 3+rng.Intn(6))
		for i := range b {
			b[i] = "ab"[rng.Intn(2)]
		}
		return string(b)
	}
	matched := 0
	for round := range 300 {
		paths := map[int]string{}
		for i := range 2 + rng.Intn(40) {
			paths[i] = "Pack/" + word() + ".mp4"
		}
		m := newPreviewVideoMatcher(paths)
		for range 30 {
			dir, name := word(), word()
			want := referencePreviewMatch(m, []string{name, dir})
			got := -1
			if v := m.Match(fmt.Sprintf("Pack/%s/%s.jpg", dir, name)); v != nil {
				got = *v
			}
			if got != want {
				t.Fatalf("round %d: %s/%s matched %d, want %d (%v)", round, dir, name, got, want, paths)
			}
			if got >= 0 {
				matched++
			}
		}
	}
	if matched == 0 {
		t.Fatal("no name matched, the test proves nothing")
	}
}

func TestNaturalLess(t *testing.T) {
	names := []string{"img10.jpg", "img2.jpg", "Img1.jpg", "img02b.jpg", "a.jpg"}
	sort.Slice(names, func(i, j int) bool { return naturalLess(names[i], names[j]) })
	want := []string{"a.jpg", "Img1.jpg", "img2.jpg", "img02b.jpg", "img10.jpg"}
	for i := range want {
		if names[i] != want[i] {
			t.Fatalf("natural order %v, want %v", names, want)
		}
	}
}
