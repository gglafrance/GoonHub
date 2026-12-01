package core

import (
	"reflect"
	"testing"
	"time"

	"goonhub/internal/apperrors"
	"goonhub/internal/data"
)

func TestInheritanceFor(t *testing.T) {
	rules := data.TorrentInheritanceRules{
		CategoryAsTag: true, TagsAsTags: true, TagPrefix: "qb:",
		TrackerRules: []data.TorrentTrackerRule{
			{Host: "tracker.example.org", Tags: []string{"Private", "qb:goonhub"}, Studio: "Example Studio"},
			{Host: "other.org", Tags: []string{"Never"}},
		},
		CommentAsSourceURL: true, TorrentName: data.TorrentNameTitle,
	}
	src := inheritSource{Name: "Great Scene 2024.mkv", Category: "goonhub", Tags: []string{"hd", " ", "fav"},
		TrackerHost: "tracker.example.org", Comment: "https://site.example/scene/42", VideoCount: 1, FileTitle: "great.scene"}
	got := inheritanceFor(rules, src)
	if !reflect.DeepEqual(got.Tags, []string{"qb:goonhub", "qb:hd", "qb:fav", "Private"}) {
		t.Fatalf("tags %v", got.Tags)
	}
	if got.Studio != "Example Studio" || got.SourceURL != "https://site.example/scene/42" || got.Title != "Great Scene 2024" || got.Description != "" {
		t.Fatalf("inherited %+v", got)
	}

	// subdomains of a rule host match; several videos: torrent name + file title
	src.TrackerHost, src.VideoCount = "www.tracker.example.org", 3
	got = inheritanceFor(rules, src)
	if got.Studio != "Example Studio" || got.Title != "Great Scene 2024 - great.scene" {
		t.Fatalf("subdomain / multi video %+v", got)
	}

	// a comment that is not an http(s) URL is ignored; description mode; nothing else on
	rules = data.TorrentInheritanceRules{CommentAsSourceURL: true, TorrentName: data.TorrentNameDescription}
	for _, c := range []string{"ftp://x.example/a", "see https://x.example", "javascript:alert(1)", ""} {
		src.Comment = c
		if got := inheritanceFor(rules, src); got.SourceURL != "" || got.Description != "Torrent: Great Scene 2024.mkv" || len(got.Tags) != 0 || got.Studio != "" || got.Title != "" {
			t.Fatalf("comment %q: %+v", c, got)
		}
	}

	// a name whose "extension" is not one stays whole
	got = inheritanceFor(data.TorrentInheritanceRules{TorrentName: data.TorrentNameTitle}, inheritSource{Name: "Some.Name Part 2", VideoCount: 1})
	if got.Title != "Some.Name Part 2" {
		t.Fatalf("title %q", got.Title)
	}
	if got := inheritanceFor(data.TorrentInheritanceRules{TorrentName: data.TorrentNameOff}, src); got.Title != "" || got.Description != "" {
		t.Fatalf("off %+v", got)
	}
}

func TestNormalizeLinkSettings(t *testing.T) {
	st, err := normalizeLinkSettings(TorrentLinkSettingsView{
		AutoImport: true, DeletionSync: data.TorrentDeletionSyncDeselectStop,
		ImportExtensions: []string{"MP4", ".mkv", " .mkv ", ""},
		Inheritance:      data.TorrentInheritanceRules{TagPrefix: "  t: ", TrackerRules: []data.TorrentTrackerRule{{Host: " Tracker.Example.ORG ", Tags: []string{" a ", ""}}}},
	})
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual([]string(st.ImportExtensions), []string{".mp4", ".mkv"}) || st.Inheritance.TagPrefix != "t:" ||
		st.Inheritance.TorrentName != data.TorrentNameOff || st.Inheritance.TrackerRules[0].Host != "tracker.example.org" ||
		!reflect.DeepEqual(st.Inheritance.TrackerRules[0].Tags, []string{"a"}) {
		t.Fatalf("normalized %+v", st)
	}
	bad := []TorrentLinkSettingsView{
		{DeletionSync: "delete"},
		{DeletionSync: "off", ImportExtensions: []string{".m p4"}},
		{DeletionSync: "off", Inheritance: data.TorrentInheritanceRules{TorrentName: "filename"}},
		{DeletionSync: "off", Inheritance: data.TorrentInheritanceRules{TrackerRules: []data.TorrentTrackerRule{{Host: " "}}}},
	}
	for _, b := range bad {
		if _, err := normalizeLinkSettings(b); !apperrors.IsValidation(err) {
			t.Fatalf("%+v: %v", b, err)
		}
	}
}

func TestImportExtensionAllowed(t *testing.T) {
	exts := data.DefaultTorrentImportExtensions
	for name, want := range map[string]bool{"a/b.MKV": true, "x.mp4": true, "thumbs/a.jpg": false, "noext": false, "a.mkv.part": false} {
		if importExtensionAllowed(name, exts) != want {
			t.Fatalf("%s", name)
		}
	}
}

func TestDeselectBackoff(t *testing.T) {
	if deselectBackoff(1) != time.Minute || deselectBackoff(3) != 4*time.Minute || deselectBackoff(40) > 6*60*time.Minute {
		t.Fatal("backoff")
	}
}
