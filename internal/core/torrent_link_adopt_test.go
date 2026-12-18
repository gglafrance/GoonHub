package core

import (
	"strings"
	"testing"

	"goonhub/internal/data"
)

// adoptionMapper maps /downloads -> storage path 2 (/media/data) and /downloads2 -> storage
// path 3 (/media/data2), like production.
func adoptionMapper() *TorrentPathMapper {
	return NewTorrentPathMapper(
		data.QBittorrentPathMappings{{QbitPath: "/downloads", StoragePathID: 2}, {QbitPath: "/downloads2", StoragePathID: 3}},
		[]data.StoragePath{{ID: 2, Path: "/media/data"}, {ID: 3, Path: "/media/data2"}, {ID: 4, Path: "/media/other"}})
}

func existsIn(paths ...string) func(string) bool {
	set := map[string]bool{}
	for _, p := range paths {
		set[p] = true
	}
	return func(p string) bool { return set[p] }
}

func sampledMatch(index int, sceneID uint, path string) libraryMatch {
	return libraryMatch{Index: index, SceneID: sceneID, Path: path, Method: data.TorrentLinkPieces, Level: data.TorrentLinkLevelSampled}
}

func hasRefusal(p *adoptionPlanInternal, part string) bool {
	for _, r := range p.refusals {
		if strings.Contains(r, part) {
			return true
		}
	}
	return false
}

func TestPlanAdoptionNaturalRootNoRename(t *testing.T) {
	entries := []adoptionEntry{{Index: 0, Path: "Pack/a.mkv"}, {Index: 1, Path: "Pack/b.mkv"}, {Index: 2, Path: "Pack/c.jpg"}}
	p := planTorrentAdoption(adoptionInput{
		Entries: entries, Mapper: adoptionMapper(), Exists: existsIn("/media/data2/Pack/a.mkv", "/media/data2/Pack/b.mkv"),
		Matches: map[int]libraryMatch{
			0: {Index: 0, SceneID: 1, Path: "/media/data2/Pack/a.mkv", Method: data.TorrentLinkPath},
			1: sampledMatch(1, 2, "/media/data2/Pack/b.mkv"),
		},
	})
	if len(p.refusals) != 0 || p.savePath != "/downloads2" || p.storagePathID != 3 || len(p.renames) != 0 || len(p.adopted) != 2 {
		t.Fatalf("plan %+v", p)
	}
}

func TestPlanAdoptionRenamesIntoCommonDir(t *testing.T) {
	entries := []adoptionEntry{{Index: 0, Path: "Pack/a.mkv"}, {Index: 1, Path: "Pack/sub/b.mkv"}, {Index: 2, Path: "Pack/c.mkv"}}
	p := planTorrentAdoption(adoptionInput{
		Entries: entries, Mapper: adoptionMapper(),
		Exists: existsIn("/media/data2/Studio/X/scene a.mkv", "/media/data2/Studio/Y/scene b.mkv"),
		Matches: map[int]libraryMatch{
			0: sampledMatch(0, 1, "/media/data2/Studio/X/scene a.mkv"),
			1: sampledMatch(1, 2, "/media/data2/Studio/Y/scene b.mkv"),
		},
	})
	if len(p.refusals) != 0 || p.savePath != "/downloads2/Studio" || len(p.renames) != 2 {
		t.Fatalf("plan %+v", p)
	}
	want := map[int]string{0: "X/scene a.mkv", 1: "Y/scene b.mkv"}
	for _, r := range p.renames {
		if want[r.Index] != r.To || r.From != entries[r.Index].Path {
			t.Fatalf("rename %+v", r)
		}
	}
	if len(p.files) != 2 || !p.files[0].Rename {
		t.Fatalf("files %+v", p.files)
	}
}

func TestPlanAdoptionRefusals(t *testing.T) {
	m := adoptionMapper()
	entries := []adoptionEntry{{Index: 0, Path: "P/a.mkv"}, {Index: 1, Path: "P/b.mkv"}}

	// files under two storage paths: no single save path
	p := planTorrentAdoption(adoptionInput{Entries: entries, Mapper: m, Exists: existsIn("/media/data/x/a.mkv", "/media/data2/y/b.mkv"),
		Matches: map[int]libraryMatch{0: sampledMatch(0, 1, "/media/data/x/a.mkv"), 1: sampledMatch(1, 2, "/media/data2/y/b.mkv")}})
	if !hasRefusal(p, "different storage paths") {
		t.Fatalf("two storage paths: %+v", p.refusals)
	}

	// not under a mapped path: skipped, then nothing left
	p = planTorrentAdoption(adoptionInput{Entries: entries, Mapper: m, Exists: existsIn("/media/other/a.mkv"),
		Matches: map[int]libraryMatch{0: sampledMatch(0, 1, "/media/other/a.mkv")}})
	if !hasRefusal(p, "No file") || len(p.skipped) != 1 || !strings.Contains(p.skipped[0].Reason, "not under a path mapped") {
		t.Fatalf("unmapped: %+v %+v", p.refusals, p.skipped)
	}

	// matched by oshash or by hand without piece verification: not adopted
	p = planTorrentAdoption(adoptionInput{Entries: entries, Mapper: m, Exists: existsIn("/media/data/a.mkv"),
		Matches: map[int]libraryMatch{0: {Index: 0, SceneID: 1, Path: "/media/data/a.mkv", Method: data.TorrentLinkOshash}}})
	if !hasRefusal(p, "No file") || !strings.Contains(p.skipped[0].Reason, "not verified") {
		t.Fatalf("unverified: %+v %+v", p.refusals, p.skipped)
	}

	// the library file is gone
	p = planTorrentAdoption(adoptionInput{Entries: entries, Mapper: m, Exists: existsIn(),
		Matches: map[int]libraryMatch{0: sampledMatch(0, 1, "/media/data/a.mkv")}})
	if !hasRefusal(p, "No file") || !strings.Contains(p.skipped[0].Reason, "missing") {
		t.Fatalf("missing: %+v %+v", p.refusals, p.skipped)
	}

	// a file exists where the renamed entry currently points: renaming would move it
	p = planTorrentAdoption(adoptionInput{Entries: entries, Mapper: m,
		Exists:  existsIn("/media/data/lib/a.mkv", "/media/data/lib/b.mkv", "/media/data/lib/P/a.mkv"),
		Matches: map[int]libraryMatch{0: sampledMatch(0, 1, "/media/data/lib/a.mkv"), 1: sampledMatch(1, 2, "/media/data/lib/b.mkv")}})
	if !hasRefusal(p, "already exists") {
		t.Fatalf("source exists: %+v", p.refusals)
	}

	// two entries matched to the same library file
	p = planTorrentAdoption(adoptionInput{Entries: entries, Mapper: m, Exists: existsIn("/media/data/lib/a.mkv"),
		Matches: map[int]libraryMatch{0: sampledMatch(0, 1, "/media/data/lib/a.mkv"), 1: sampledMatch(1, 1, "/media/data/lib/a.mkv")}})
	if !hasRefusal(p, "same library file") {
		t.Fatalf("duplicate target: %+v", p.refusals)
	}

	// an unadopted entry would sit on an adopted target
	collide := []adoptionEntry{{Index: 0, Path: "x/a.mkv"}, {Index: 1, Path: "b.mkv"}}
	p = planTorrentAdoption(adoptionInput{Entries: collide, Mapper: m, Exists: existsIn("/media/data/d/b.mkv"),
		Matches: map[int]libraryMatch{0: sampledMatch(0, 1, "/media/data/d/b.mkv")}})
	if !hasRefusal(p, "would point at the library file") {
		t.Fatalf("collision: %+v", p.refusals)
	}
}

func TestPlanAdoptionExistingTorrent(t *testing.T) {
	m := adoptionMapper()
	entries := []adoptionEntry{{Index: 0, Path: "P/a.mkv"}, {Index: 1, Path: "P/b.mkv"}, {Index: 2, Path: "P/c.mkv"}}
	in := adoptionInput{
		Entries: entries, Mapper: m, FixedSavePath: "/downloads2",
		Missing: map[int]bool{0: true, 1: true},
		Exists:  existsIn("/media/data2/kept/a.mkv", "/media/data/elsewhere/b.mkv", "/media/data2/P/c.mkv"),
		Matches: map[int]libraryMatch{
			0: sampledMatch(0, 1, "/media/data2/kept/a.mkv"),
			1: sampledMatch(1, 2, "/media/data/elsewhere/b.mkv"), // other storage path: outside the save path
			2: sampledMatch(2, 3, "/media/data2/P/c.mkv"),        // present: nothing to adopt
		},
	}
	p := planTorrentAdoption(in)
	if len(p.refusals) != 0 || p.savePath != "/downloads2" || len(p.adopted) != 1 || p.adopted[0] != 0 {
		t.Fatalf("plan %+v", p)
	}
	if len(p.renames) != 1 || p.renames[0].From != "P/a.mkv" || p.renames[0].To != "kept/a.mkv" {
		t.Fatalf("renames %+v", p.renames)
	}
	if len(p.skipped) != 1 || p.skipped[0].Index != 1 || !strings.Contains(p.skipped[0].Reason, "outside the torrent's save path") {
		t.Fatalf("skipped %+v", p.skipped)
	}

	// nothing under the save path at all
	in.Matches = map[int]libraryMatch{1: in.Matches[1]}
	if p := planTorrentAdoption(in); !hasRefusal(p, "outside the save path") {
		t.Fatalf("outside: %+v", p.refusals)
	}
}

func TestAdoptionPlanViewRedaction(t *testing.T) {
	p := planTorrentAdoption(adoptionInput{Entries: []adoptionEntry{{Index: 0, Path: "a.mkv"}}, Mapper: adoptionMapper(),
		Exists: existsIn("/media/data/x/a.mkv"), Matches: map[int]libraryMatch{0: sampledMatch(0, 7, "/media/data/x/a.mkv")}})
	v := p.view(userAccess(1, PermTorrentsLink), map[uint]string{7: "Scene"})
	if !v.OK || v.SavePath != nil || v.Files[0].Target != nil || v.Files[0].SceneTitle != nil {
		t.Fatalf("redacted view %+v", v)
	}
	v = p.view(userAccess(1, PermTorrentsLink, PermFilesViewPaths, PermScenesView), map[uint]string{7: "Scene"})
	if v.SavePath == nil || *v.SavePath != "/downloads/x" || v.Files[0].Target == nil || *v.Files[0].SceneTitle != "Scene" {
		t.Fatalf("full view %+v", v)
	}
}

func TestCommonDirAndRelPaths(t *testing.T) {
	if got := commonDir([]string{"/d/a/x.mkv", "/d/a/b/y.mkv"}); got != "/d/a" {
		t.Fatalf("commonDir %q", got)
	}
	if got := commonDir([]string{"/d/x.mkv", "/e/y.mkv"}); got != "/" {
		t.Fatalf("commonDir root %q", got)
	}
	if relUnder("/d/a/x", "/d") != "a/x" || relUnder("/dx/a", "/d") != "" || relUnder("/d", "/d") != "" {
		t.Fatal("relUnder")
	}
	for _, bad := range []string{"", "/a", "a/../b", "a//b", "./a", `a\b`} {
		if validRelPath(bad) {
			t.Fatalf("validRelPath(%q)", bad)
		}
	}
	if !validRelPath("a/b c.mkv") {
		t.Fatal("validRelPath ok")
	}
}
