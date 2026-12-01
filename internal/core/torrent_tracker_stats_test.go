package core

import (
	"strings"
	"testing"
	"time"

	"goonhub/internal/data"
	"goonhub/internal/infrastructure/qbittorrent"
)

func TestAggregateTrackerStats(t *testing.T) {
	policyA := basePolicy()
	policyA.ID, policyA.TrackerHost, policyA.MinSeedingMinutes = 7, "a.example", 120 // 7200 s
	torrents := []SeedTorrent{
		seedT("a1", running, managed, seedingTime(9000), func(t *SeedTorrent) { t.Uploaded, t.Downloaded, t.Size, t.Ratio = 300, 100, 100, 3 }),
		seedT("a2", seedingTime(100), func(t *SeedTorrent) { t.Uploaded, t.Downloaded, t.Size, t.Ratio = 0, 100, 100, 0 }),
		seedT("a3", seedingTime(7000), func(t *SeedTorrent) { t.Uploaded, t.Downloaded, t.Size, t.Ratio = 50, 100, 100, 0.5 }),
		seedT("a4", func(t *SeedTorrent) {
			t.Progress, t.State, t.Downloaded, t.Size = 0.4, qbittorrent.StateDownloading, 40, 100
		}),
		seedT("a5", seedingTime(8000), func(t *SeedTorrent) { t.State = qbittorrent.StateMissingFiles }),
		seedT("b1", host("b.example"), seedingTime(10), func(t *SeedTorrent) { t.Uploaded, t.Size, t.Ratio = 10, 7, 0 }),
	}
	messages := map[string]trackerMessage{
		"a3": {Unregistered: true, Msg: "Unregistered torrent"},
		"b1": {Error: true, Msg: "timed out"},
	}
	stats := aggregateTrackerStats(torrents, []data.TorrentSeedingPolicy{basePolicy(), policyA}, messages)
	if len(stats) != 2 || stats[0].Host != "a.example" || stats[1].Host != "b.example" {
		t.Fatalf("stats %+v", stats)
	}
	a := stats[0]
	if a.Torrents != 5 || a.Complete != 4 || a.Downloading != 1 || a.Seeding != 1 || a.Stopped != 2 || a.Managed != 1 {
		t.Fatalf("counts %+v", a)
	}
	if a.Policy.ID != 7 || a.Policy.Default || a.Policy.MinSeedingMinutes != 120 {
		t.Fatalf("policy %+v", a.Policy)
	}
	if a.uploaded != 350 || a.downloaded != 340 || a.totalSize != 500 || a.Ratio == nil || *a.Ratio < 1.02 || *a.Ratio > 1.03 {
		t.Fatalf("sums up %d down %d size %d ratio %v", a.uploaded, a.downloaded, a.totalSize, a.Ratio)
	}
	// complete: 9000, 100, 7000, 8000 -> total 24100, avg 6025, median (7000+8000)/2
	if a.SeedingTimeTotal != 24100 || a.SeedingTimeAvg != 6025 || a.SeedingTimeMedian != 7500 || a.MetMinimum != 2 {
		t.Fatalf("seeding times %+v", a)
	}
	// hit-and-run: a2 (remaining 7100) then a3 (200), not a1 (seeding, past the minimum)
	if a.HnRRiskCount != 2 || a.HnRRisk[0].Name != "T a2" || a.HnRRisk[0].Remaining != 7100 || a.HnRRisk[1].Remaining != 200 {
		t.Fatalf("hnr %+v", a.HnRRisk)
	}
	kinds := map[string]string{}
	for _, i := range a.Issues {
		kinds[i.Name] = i.Kind
	}
	if a.IssueCount != 2 || kinds["T a3"] != "unregistered" || kinds["T a5"] != "missing_files" {
		t.Fatalf("issues %+v", a.Issues)
	}
	b := stats[1]
	if !b.Policy.Default || b.Ratio != nil || b.IssueCount != 1 || b.Issues[0].Kind != "tracker_error" || b.HnRRiskCount != 1 {
		t.Fatalf("b %+v", b)
	}

	day := time.Date(2026, 12, 1, 23, 30, 0, 0, time.UTC)
	rows := trackerSnapshotRows(stats, day)
	if len(rows) != 2 || !rows[0].Day.Equal(time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)) || rows[0].TrackerHost != "a.example" ||
		rows[0].Uploaded != 350 || rows[0].Seeding != 1 || rows[0].HnrRisk != 2 || rows[0].SeedingTime != 24100 || rows[1].TotalSize != 7 {
		t.Fatalf("rows %+v", rows)
	}
}

func TestTrackerMessageOf(t *testing.T) {
	now := time.Now()
	announce := "https://t.example/announce/0123456789abcdef0123456789abcdef"
	tests := []struct {
		name         string
		trackers     []qbittorrent.Tracker
		unregistered bool
		err          bool
		msg          string
	}{
		{"working", []qbittorrent.Tracker{{URL: "** [DHT] **", Status: 4, Msg: "x"}, {URL: announce, Status: qbittorrent.TrackerWorking}}, false, false, ""},
		{"unregistered", []qbittorrent.Tracker{{URL: announce, Status: qbittorrent.TrackerNotWorking, Msg: "Unregistered torrent"}}, true, false, "Unregistered torrent"},
		{"not found", []qbittorrent.Tracker{{URL: announce, Status: qbittorrent.TrackerNotWorking, Msg: "torrent not found"}}, true, false, "torrent not found"},
		{"error with the passkey echoed", []qbittorrent.Tracker{{URL: announce, Status: qbittorrent.TrackerNotWorking, Msg: "failed to reach " + announce}}, false, true, "failed to reach [tracker]"},
		{"one tracker works", []qbittorrent.Tracker{{URL: announce, Status: qbittorrent.TrackerNotWorking, Msg: "timeout"}, {URL: "https://u.example/a", Status: qbittorrent.TrackerWorking}}, false, false, ""},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			m := trackerMessageOf(tc.trackers, now)
			if m.Unregistered != tc.unregistered || m.Error != tc.err || m.Msg != tc.msg {
				t.Fatalf("got %+v", m)
			}
		})
	}
}

func TestRedactSecrets(t *testing.T) {
	msg := redactTrackerMessage("passkey 0123456789abcdef0123456789abcdef is banned, see udp://x.example:80/ann?k=1")
	if strings.Contains(msg, "0123456789abcdef") || strings.Contains(msg, "x.example") {
		t.Fatalf("message not redacted: %q", msg)
	}
	tests := map[string]string{
		"https://t.example/details.php?id=12&passkey=abc":        "https://t.example/details.php?id=12&passkey=redacted",
		"https://t.example/rss/0123456789abcdef0123456789abcdef": "https://t.example/rss/redacted",
		"https://user:pw@t.example/t?torrent_pass=x&authkey=y":   "https://t.example/t?authkey=redacted&torrent_pass=redacted",
		"https://t.example/t?id=3":                               "https://t.example/t?id=3",
	}
	for in, want := range tests {
		if got := redactURL(in); got != want {
			t.Errorf("redactURL(%q) = %q, want %q", in, got, want)
		}
	}
}
