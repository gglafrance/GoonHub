package core

import (
	"context"
	"os"
	"testing"

	"goonhub/internal/data"
	"goonhub/internal/infrastructure/trackers"
	"goonhub/internal/infrastructure/persistence/migrator"

	"go.uber.org/zap"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

// Tracker index against PostgreSQL (GOONHUB_TEST_IMPORT_POSTGRES_DSN, a disposable database):
// crawl with a fake driver (refresh, details of the new torrents, backfill), smart search
// (prefix, typo, tag:, exclusion), filters, search and index exclusion rules (tombstones and
// revival), facets, live mode, purge.
func TestTrackerIndexIntegration(t *testing.T) {
	dsn := os.Getenv("GOONHUB_TEST_IMPORT_POSTGRES_DSN")
	if dsn == "" {
		t.Skip("set GOONHUB_TEST_IMPORT_POSTGRES_DSN (disposable database) to run tracker index integration tests")
	}
	if err := migrator.Run(dsn); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	db, err := gorm.Open(postgres.Open(dsn), &gorm.Config{Logger: logger.Default.LogMode(logger.Silent)})
	if err != nil {
		t.Fatal(err)
	}
	db.Exec(`DELETE FROM tracker_accounts WHERE tracker = 'fake'`)
	t.Cleanup(func() {
		db.Exec(`DELETE FROM tracker_exclusions`)
		db.Exec(`DELETE FROM tracker_accounts WHERE tracker = 'fake'`)
	})
	repo := data.NewTrackerIndexRepository(db)
	svc := NewTrackerIndexService(repo, nil, nil, zap.NewNop())
	fake := &fakeDriver{n: 10}
	svc.drivers = map[string]trackers.Driver{"fake": fake}
	ctx := context.Background()
	cookies := "sid=x"
	view, err := svc.SaveAccount(ctx, 0, "fake", TrackerAccountInput{Enabled: true, AuthKind: "cookie", Cookies: &cookies,
		IndexEnabled: true, RequestIntervalMS: 1000, RefreshMinutes: 30, DetailsMode: "new", ResyncDays: 14})
	if err != nil {
		t.Fatal(err)
	}
	accountID := view.ID

	step := func() {
		t.Helper()
		a, err := repo.GetAccount(accountID)
		if err != nil {
			t.Fatal(err)
		}
		st, err := repo.GetCrawlState(accountID)
		if err != nil {
			t.Fatal(err)
		}
		ts, err := svc.sessionFor(accountID)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := svc.crawlStep(ctx, &crawlWorker{}, ts, a, st); err != nil {
			t.Fatal(err)
		}
	}
	// first refresh: one page (3 newest), their details are wanted
	step()
	stats, _ := repo.IndexStats(accountID)
	if stats.Torrents != 3 || stats.DetailsQueued != 3 {
		t.Fatalf("after refresh: %+v", stats)
	}
	for i := 0; i < 3; i++ {
		step()
	}
	if fake.details != 3 {
		t.Fatalf("details read = %d", fake.details)
	}
	// backfill: 4 pages (the first one again), then nothing (details_mode new)
	for i := 0; i < 4; i++ {
		step()
	}
	st, _ := repo.GetCrawlState(accountID)
	stats, _ = repo.IndexStats(accountID)
	if !st.BackfillDone || stats.Torrents != 10 || stats.WithDetails != 3 || st.RemoteTotal != 10 {
		t.Fatalf("after backfill: state %+v stats %+v", st, stats)
	}
	// the details stored the exact size and the tags
	row, err := repo.GetTorrent(accountID, "t009")
	if err != nil || !row.SizeExact || row.SizeBytes != (10<<20)+7 || len(row.Tags) != 2 || !row.TagsKnown {
		t.Fatalf("row with details = %+v, %v", row, err)
	}

	search := func(req TrackerSearchRequest) *TrackerIndexSection {
		t.Helper()
		res, err := svc.Search(ctx, req)
		if err != nil {
			t.Fatal(err)
		}
		if res.Index == nil {
			t.Fatalf("no index section: %+v", res)
		}
		return res.Index
	}
	if got := search(TrackerSearchRequest{Query: "blue"}); got.Total != 1 || got.Items[0].ExternalID != "t004" {
		t.Fatalf("search blue = %+v", got)
	}
	if got := search(TrackerSearchRequest{Query: "blu"}); got.Total != 1 {
		t.Fatalf("prefix blu = %d", got.Total)
	}
	if got := search(TrackerSearchRequest{Query: "harrd rock"}); got.Total < 1 || got.Items[0].ExternalID != "t004" {
		t.Fatalf("typo = %+v", got)
	}
	if got := search(TrackerSearchRequest{Query: "scene -blue"}); got.Total != 9 {
		t.Fatalf("exclusion in query = %d", got.Total)
	}
	if got := search(TrackerSearchRequest{Query: "tag:muscle"}); got.Total != 3 {
		t.Fatalf("tag:muscle = %d", got.Total)
	}
	if got := search(TrackerSearchRequest{Categories: []string{"bareback"}}); got.Total != 1 {
		t.Fatalf("subcategory filter = %d", got.Total)
	}
	if got := search(TrackerSearchRequest{MinSeeders: 3, Sort: "size", Desc: true}); got.Total != 2 || got.Items[0].ExternalID != "t007" {
		t.Fatalf("min seeders sorted = %+v", got)
	}
	if got := search(TrackerSearchRequest{}); got.Items[0].ExternalID != "t009" || len(got.Items[0].Images) != 1 ||
		got.Items[0].Images[0].Thumb == "" || got.Items[0].Key != "fake:t009" {
		t.Fatalf("default sort = %+v", got.Items[0])
	}

	// a search rule hides, show_excluded shows
	if _, err := svc.AddExclusion(ctx, 0, TrackerExclusionInput{Field: "keyword", Value: "Studio 1", Scope: "search"}); err != nil {
		t.Fatal(err)
	}
	if got := search(TrackerSearchRequest{}); got.Total != 8 {
		t.Fatalf("with search rule = %d", got.Total)
	}
	if got := search(TrackerSearchRequest{ShowExcluded: true}); got.Total != 10 {
		t.Fatalf("show excluded = %d", got.Total)
	}
	// an index rule tombstones the matching torrents, and its removal revives them
	res, err := svc.AddExclusion(ctx, 0, TrackerExclusionInput{Tracker: "fake", Field: "category", Value: "Bareback", Scope: "index"})
	if err != nil || res.Excluded != 1 {
		t.Fatalf("index rule = %+v, %v", res, err)
	}
	if got := search(TrackerSearchRequest{ShowExcluded: true}); got.Total != 9 {
		t.Fatalf("after index rule = %d", got.Total)
	}
	tomb, _ := repo.GetTorrent(accountID, "t004")
	if !tomb.Excluded || tomb.Description != "" || string(tomb.Images) != "[]" {
		t.Fatalf("tombstone = %+v", tomb)
	}
	// the crawl keeps it a tombstone
	fake2 := fake.torrent(4)
	if _, err := repo.UpsertTorrents(accountID, []data.TrackerTorrentUpsert{toUpsert(fake2, nil)}, true); err != nil {
		t.Fatal(err)
	}
	if tomb, _ = repo.GetTorrent(accountID, "t004"); !tomb.Excluded || tomb.Description != "" {
		t.Fatalf("tombstone after upsert = %+v", tomb)
	}
	rules, _ := svc.Exclusions(ctx)
	for _, r := range rules {
		if _, err := svc.DeleteExclusion(ctx, r.ID); err != nil {
			t.Fatal(err)
		}
	}
	if tomb, _ = repo.GetTorrent(accountID, "t004"); tomb.Excluded || !tomb.DetailsWanted {
		t.Fatalf("revived = %+v", tomb)
	}

	facets, err := svc.Facets(ctx)
	if err != nil || len(facets.Categories) != 1 || facets.Categories[0].Counts["1"] != 10 || len(facets.Tags) == 0 {
		t.Fatalf("facets = %+v, %v", facets, err)
	}

	// details of an indexed torrent come from the index once read; files are stored
	det, err := svc.Details(ctx, "fake", "t009", false)
	if err != nil || det.Description == "" || !det.HasDetails {
		t.Fatalf("details = %+v, %v", det, err)
	}
	files, err := svc.Files(ctx, "fake", "t009")
	if err != nil || len(files) != 1 {
		t.Fatalf("files = %+v, %v", files, err)
	}
	if row, _ = repo.GetTorrent(accountID, "t009"); row.FilesFetchedAt == nil {
		t.Fatal("files not stored")
	}

	// live mode: the index of the account is off
	acc, _ := repo.GetAccount(accountID)
	acc.IndexEnabled = false
	if err := repo.SaveAccount(acc); err != nil {
		t.Fatal(err)
	}
	svc.reload(accountID)
	live, err := svc.Search(ctx, TrackerSearchRequest{Query: `blue -"scene number"`})
	if err != nil || live.Index != nil || len(live.Live) != 1 || fake.query != "blue" || len(live.Live[0].Items) != 0 || live.Live[0].Filtered != 3 || live.Live[0].Next != "3" {
		t.Fatalf("live = %+v %q, %v", live, fake.query, err)
	}

	// purge
	out, err := svc.ControlCrawl(ctx, "fake", CrawlPurge, false)
	if err == nil {
		t.Fatalf("purge without confirm = %v", out)
	}
	if out, err = svc.ControlCrawl(ctx, "fake", CrawlPurge, true); err != nil || out["deleted"].(int64) != 10 {
		t.Fatalf("purge = %v, %v", out, err)
	}
}
