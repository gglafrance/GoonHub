package core

import (
	"testing"

	"goonhub/internal/apperrors"
	"goonhub/internal/data"
)

func testMapper() *TorrentPathMapper {
	return NewTorrentPathMapper(
		[]data.QBittorrentPathMapping{
			{QbitPath: "/downloads", StoragePathID: 2},
			{QbitPath: "/downloads2", StoragePathID: 3},
			{QbitPath: "/downloads2/special", StoragePathID: 4},
			{QbitPath: "/unknown", StoragePathID: 99},
		},
		[]data.StoragePath{
			{ID: 2, Path: "/media/stash/data"},
			{ID: 3, Path: "/media/stash/data2/"},
			{ID: 4, Path: "/mnt/special"},
		},
	)
}

func TestTorrentPathMapperToLocal(t *testing.T) {
	m := testMapper()
	cases := []struct {
		in    string
		want  string
		spID  uint
		found bool
	}{
		{"/downloads", "/media/stash/data", 2, true},
		{"/downloads/", "/media/stash/data", 2, true},
		{"/downloads/A Movie/file.mkv", "/media/stash/data/A Movie/file.mkv", 2, true},
		{"/downloads2/x.mp4", "/media/stash/data2/x.mp4", 3, true},
		{"/downloads2/special/y.mp4", "/mnt/special/y.mp4", 4, true}, // longest prefix
		{"/downloads2special/y.mp4", "", 0, false},                   // component boundary
		{"/downloads/../etc/passwd", "", 0, false},                   // cleaned before matching
		{"/unknown/a", "", 0, false},                                 // unknown storage path ignored
		{"", "", 0, false},
		{`\downloads\win\file.mkv`, "/media/stash/data/win/file.mkv", 2, true},
	}
	for _, c := range cases {
		got, sp, ok := m.ToLocal(c.in)
		if got != c.want || sp != c.spID || ok != c.found {
			t.Errorf("ToLocal(%q) = %q, %d, %v; want %q, %d, %v", c.in, got, sp, ok, c.want, c.spID, c.found)
		}
	}
}

func TestTorrentPathMapperToQbitAndRoots(t *testing.T) {
	m := testMapper()
	if got, ok := m.ToQbit("/media/stash/data/A/b.mkv"); !ok || got != "/downloads/A/b.mkv" {
		t.Fatalf("ToQbit = %q, %v", got, ok)
	}
	if got, ok := m.ToQbit("/media/stash/data2"); !ok || got != "/downloads2" {
		t.Fatalf("ToQbit root = %q, %v", got, ok)
	}
	if _, ok := m.ToQbit("/media/stash/data3/x"); ok {
		t.Fatal("expected no mapping for a sibling directory")
	}
	if root, ok := m.QbitRoot(3); !ok || root != "/downloads2" {
		t.Fatalf("QbitRoot(3) = %q, %v", root, ok)
	}
	if _, ok := m.QbitRoot(99); ok {
		t.Fatal("unknown storage path must have no root")
	}
	if ids := m.StoragePathIDs(); len(ids) != 3 || ids[0] != 2 || ids[1] != 3 || ids[2] != 4 {
		t.Fatalf("StoragePathIDs = %v", ids)
	}
	if local, sp, ok := m.LocalFilePath("/downloads", "Name/sub/f.mp4"); !ok || sp != 2 || local != "/media/stash/data/Name/sub/f.mp4" {
		t.Fatalf("LocalFilePath = %q %d %v", local, sp, ok)
	}
	var nilMapper *TorrentPathMapper
	if _, _, ok := nilMapper.ToLocal("/downloads"); ok {
		t.Fatal("nil mapper maps nothing")
	}
}

func TestValidateTorrentPathMappings(t *testing.T) {
	paths := []data.StoragePath{{ID: 2, Path: "/media/a"}, {ID: 3, Path: "/media/b"}}
	out, err := ValidateTorrentPathMappings([]data.QBittorrentPathMapping{
		{QbitPath: " /downloads/ ", StoragePathID: 2},
		{QbitPath: `C:\Torrents`, StoragePathID: 3},
	}, paths)
	if err != nil || len(out) != 2 || out[0].QbitPath != "/downloads" || out[1].QbitPath != "C:/Torrents" {
		t.Fatalf("got %+v, %v", out, err)
	}
	bad := [][]data.QBittorrentPathMapping{
		{{QbitPath: "relative", StoragePathID: 2}},
		{{QbitPath: "", StoragePathID: 2}},
		{{QbitPath: "/a", StoragePathID: 9}},
		{{QbitPath: "/a", StoragePathID: 2}, {QbitPath: "/a/", StoragePathID: 3}},
	}
	for _, b := range bad {
		if _, err := ValidateTorrentPathMappings(b, paths); !apperrors.IsValidation(err) {
			t.Errorf("%+v: expected a validation error, got %v", b, err)
		}
	}
}

func TestNormalizeQBittorrentURL(t *testing.T) {
	ok := map[string]string{
		"":                           "",
		"http://qbit:8080/":          "http://qbit:8080",
		" https://host.example/qbt/": "https://host.example/qbt",
	}
	for in, want := range ok {
		if got, err := NormalizeQBittorrentURL(in); err != nil || got != want {
			t.Errorf("%q -> %q, %v; want %q", in, got, err, want)
		}
	}
	for _, in := range []string{"ftp://x", "qbit:8080", "http://user:pw@host", "http://host/?a=1", "http://"} {
		if _, err := NormalizeQBittorrentURL(in); err == nil {
			t.Errorf("%q: expected an error", in)
		}
	}
}
