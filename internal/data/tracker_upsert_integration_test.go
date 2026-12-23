package data

import (
	"fmt"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/lib/pq"
	"gorm.io/gorm"
)

// referenceUpsert is the upsert of a known torrent written as one statement, whatever changed:
// UpsertTorrents must leave the same rows.
const referenceUpsert = `INSERT INTO tracker_torrents (` + upsertColumns + `)
VALUES (?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?::jsonb,?::jsonb,?,?,?,?)
ON CONFLICT (account_id, external_id) DO UPDATE SET
	seeders = EXCLUDED.seeders,
	leechers = EXCLUDED.leechers,
	snatched = GREATEST(tracker_torrents.snatched, EXCLUDED.snatched),
	freeleech = EXCLUDED.freeleech,
	last_seen_at = EXCLUDED.last_seen_at,
	excluded = tracker_torrents.excluded OR EXCLUDED.excluded,
	title = CASE WHEN EXCLUDED.title <> '' THEN EXCLUDED.title ELSE tracker_torrents.title END,
	category = CASE WHEN EXCLUDED.category <> '' THEN EXCLUDED.category ELSE tracker_torrents.category END,
	category_name = CASE WHEN EXCLUDED.category_name <> '' THEN EXCLUDED.category_name ELSE tracker_torrents.category_name END,
	subcategories = CASE WHEN cardinality(EXCLUDED.subcategories) > 0 THEN EXCLUDED.subcategories ELSE tracker_torrents.subcategories END,
	tags = CASE WHEN EXCLUDED.tags_known THEN EXCLUDED.tags ELSE tracker_torrents.tags END,
	tags_known = tracker_torrents.tags_known OR EXCLUDED.tags_known,
	description = CASE WHEN tracker_torrents.excluded OR EXCLUDED.excluded THEN ''
		WHEN tracker_torrents.details_fetched_at IS NULL AND EXCLUDED.description <> '' THEN EXCLUDED.description
		ELSE tracker_torrents.description END,
	images = CASE WHEN tracker_torrents.excluded OR EXCLUDED.excluded THEN '[]'::jsonb
		WHEN tracker_torrents.details_fetched_at IS NULL AND jsonb_array_length(EXCLUDED.images) > 0 THEN EXCLUDED.images
		ELSE tracker_torrents.images END,
	extra = CASE WHEN tracker_torrents.excluded OR EXCLUDED.excluded THEN '{}'::jsonb
		ELSE tracker_torrents.extra || EXCLUDED.extra END,
	size_bytes = CASE WHEN tracker_torrents.size_exact OR EXCLUDED.size_bytes = 0 THEN tracker_torrents.size_bytes ELSE EXCLUDED.size_bytes END,
	size_exact = tracker_torrents.size_exact OR EXCLUDED.size_exact,
	file_count = CASE WHEN EXCLUDED.file_count > 0 THEN EXCLUDED.file_count ELSE tracker_torrents.file_count END,
	uploader = CASE WHEN EXCLUDED.uploader <> '' THEN EXCLUDED.uploader ELSE tracker_torrents.uploader END,
	added_at = COALESCE(tracker_torrents.added_at, EXCLUDED.added_at)
RETURNING (xmax = 0) AS inserted`

func trackerTestAccount(t *testing.T, db *gorm.DB) uint {
	t.Helper()
	var id uint
	if err := db.Raw(`INSERT INTO tracker_accounts (tracker) VALUES (?) RETURNING id`, "test-"+uuid.NewString()[:8]).Scan(&id).Error; err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Exec(`DELETE FROM tracker_accounts WHERE id = ?`, id) })
	return id
}

func TestTrackerUpsertLeavesTheSameRows(t *testing.T) {
	db := importTestDB(t)
	repo := NewTrackerIndexRepository(db)
	day := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	later := day.Add(time.Hour)
	full := TrackerTorrentUpsert{Title: "Blue.Scene [1080p]", Category: "a", CategoryName: "Cat A", Subcategories: []string{"s1", "s2"},
		Tags: []string{"x", "y"}, TagsKnown: true, Description: "words", SizeBytes: 100, FileCount: 3, Seeders: 5, Leechers: 2,
		Snatched: 9, Uploader: "up", AddedAt: &day, Images: []TrackerImage{{Full: "i1"}}, Extra: map[string]string{"studio": "S"}}
	stored := map[string]TrackerTorrentUpsert{"full": full, "bare": {Title: "Bare"}}
	ex := full
	ex.Excluded = true
	stored["excluded"] = ex
	exact := full
	exact.SizeExact = true
	stored["exact"] = exact

	seen := map[string]func(*TrackerTorrentUpsert){
		"identical":     func(*TrackerTorrentUpsert) {},
		"live":          func(u *TrackerTorrentUpsert) { u.Seeders, u.Leechers, u.Snatched = 50, 0, 4 },
		"snatched":      func(u *TrackerTorrentUpsert) { u.Snatched = 400 },
		"freeleech":     func(u *TrackerTorrentUpsert) { u.Freeleech = true },
		"title":         func(u *TrackerTorrentUpsert) { u.Title = "Red" },
		"category":      func(u *TrackerTorrentUpsert) { u.Category = "b" },
		"category name": func(u *TrackerTorrentUpsert) { u.CategoryName = "Cat B" },
		"subcategories": func(u *TrackerTorrentUpsert) { u.Subcategories = []string{"s2", "s1"} },
		"tags":          func(u *TrackerTorrentUpsert) { u.Tags = []string{"z"} },
		"tags emptied":  func(u *TrackerTorrentUpsert) { u.Tags = nil },
		"tags unknown":  func(u *TrackerTorrentUpsert) { u.Tags, u.TagsKnown = []string{"z"}, false },
		"description":   func(u *TrackerTorrentUpsert) { u.Description = "other words" },
		"images":        func(u *TrackerTorrentUpsert) { u.Images = []TrackerImage{{Full: "i2"}} },
		"extra":         func(u *TrackerTorrentUpsert) { u.Extra = map[string]string{"starring": "P"} },
		"extra same":    func(u *TrackerTorrentUpsert) { u.Extra = map[string]string{"studio": "S"} },
		"size":          func(u *TrackerTorrentUpsert) { u.SizeBytes = 101 },
		"size exact":    func(u *TrackerTorrentUpsert) { u.SizeBytes, u.SizeExact = 102, true },
		"files":         func(u *TrackerTorrentUpsert) { u.FileCount = 4 },
		"uploader":      func(u *TrackerTorrentUpsert) { u.Uploader = "other" },
		"added":         func(u *TrackerTorrentUpsert) { u.AddedAt = &later },
		"excluded":      func(u *TrackerTorrentUpsert) { u.Excluded = true },
		"nothing given": func(u *TrackerTorrentUpsert) { *u = TrackerTorrentUpsert{ExternalID: u.ExternalID} },
	}
	// the state left by the details page of the torrent
	details := map[string]string{
		"none":    ``,
		"fetched": `UPDATE tracker_torrents SET details_fetched_at = NOW(), description = 'from the page', images = '[{"full": "page"}]' WHERE account_id IN (?, ?)`,
	}

	reference, account := trackerTestAccount(t, db), trackerTestAccount(t, db)
	var before, after []TrackerTorrentUpsert
	for d := range details {
		for from, base := range stored {
			for name, change := range seen {
				u := base
				u.ExternalID = strings.Join([]string{d, from, name}, "/")
				before = append(before, u)
				change(&u)
				after = append(after, u)
			}
		}
	}
	fresh := full
	fresh.ExternalID = "not known yet"
	after = append(after, fresh)

	args := func(u TrackerTorrentUpsert) []any {
		desc, images, extra := u.Description, jsonOr(u.Images, "[]"), jsonOr(u.Extra, "{}")
		if u.Excluded {
			desc, images, extra = "", "[]", "{}"
		}
		return []any{reference, u.ExternalID, u.Title, u.Category, u.CategoryName, pq.Array(nonNil(u.Subcategories)),
			pq.Array(nonNil(u.Tags)), u.TagsKnown, desc, u.SizeBytes, u.SizeExact, u.FileCount, u.Seeders, u.Leechers,
			u.Snatched, u.Uploader, u.AddedAt, u.Freeleech, images, extra, !u.Excluded, u.Excluded, time.Now(), time.Now()}
	}
	pass := func(rows []TrackerTorrentUpsert) {
		t.Helper()
		want := 0
		for _, u := range rows {
			var inserted bool
			if err := db.Raw(referenceUpsert, args(u)...).Scan(&inserted).Error; err != nil {
				t.Fatal(err)
			}
			if inserted {
				want++
			}
		}
		got, err := repo.UpsertTorrents(account, rows, true)
		if err != nil {
			t.Fatal(err)
		}
		if got != want {
			t.Fatalf("%d new torrents, want %d", got, want)
		}
	}
	dump := func(id uint) map[string]map[string]any {
		t.Helper()
		var rows []map[string]any
		if err := db.Raw(`SELECT external_id, title, category, category_name, subcategories::text AS subcategories, tags::text AS tags,
			tags_known, description, size_bytes, size_exact, file_count, seeders, leechers, snatched, uploader, added_at, freeleech,
			images::text AS images, extra::text AS extra, details_wanted, excluded, meta_text, search_tsv::text AS search_tsv,
			first_seen_at > NOW() - interval '1 hour' AS first_seen, last_seen_at > ? AS seen_now
			FROM tracker_torrents WHERE account_id = ?`, day, id).Scan(&rows).Error; err != nil {
			t.Fatal(err)
		}
		out := map[string]map[string]any{}
		for _, r := range rows {
			out[r["external_id"].(string)] = r
		}
		return out
	}
	compare := func(step string) {
		t.Helper()
		want, got := dump(reference), dump(account)
		if len(want) != len(got) {
			t.Fatalf("%s: %d rows, want %d", step, len(got), len(want))
		}
		for id, w := range want {
			if fmt.Sprint(w) != fmt.Sprint(got[id]) && !reflect.DeepEqual(w, got[id]) {
				t.Errorf("%s: %s\n got %v\nwant %v", step, id, got[id], w)
			}
		}
	}
	pass(before)
	compare("first pass")
	if err := db.Exec(details["fetched"]+` AND external_id LIKE 'fetched/%' AND NOT excluded`, reference, account).Error; err != nil {
		t.Fatal(err)
	}
	// last_seen_at of every row moves to now, also when nothing else changed
	db.Exec(`UPDATE tracker_torrents SET last_seen_at = ? WHERE account_id IN (?, ?)`, day.Add(-time.Hour), reference, account)
	pass(after)
	compare("second pass")
	pass(after)
	compare("third pass")
}
