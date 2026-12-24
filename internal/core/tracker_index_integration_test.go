package core

import (
	"context"
	"os"
	"strings"
	"testing"

	"goonhub/internal/data"
	"goonhub/internal/infrastructure/persistence/migrator"
	"goonhub/internal/infrastructure/trackers"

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
	svc := NewTrackerIndexService(repo, nil, nil, nil, zap.NewNop())
	fake := &fakeDriver{n: 10}
	svc.drivers = map[string]trackers.Driver{"fake": fake}
	ctx := context.Background()
	cookies := "sid=x"
	view, err := svc.SaveAccount(ctx, 0, "fake", TrackerAccountInput{Enabled: true, AuthKind: "cookie", Cookies: &cookies, UserAgent: "test-agent",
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
	if err != nil || !row.SizeExact || row.SizeBytes != (3<<30)+7 || len(row.Tags) != 2 || !row.TagsKnown {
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

	// a kept search does not outlive a change of the index
	for i := range 2 {
		title := []string{"zebra one", "plain one"}[i]
		up := toUpsert(fake.torrent(3), nil)
		up.Title = title
		if _, err := repo.UpsertTorrents(accountID, []data.TrackerTorrentUpsert{up}, true); err != nil {
			t.Fatal(err)
		}
		if got := search(TrackerSearchRequest{Query: "zebra"}); got.Total != 1-i {
			t.Fatalf("zebra after the title %q = %d", title, got.Total)
		}
	}
	if _, err := repo.UpsertTorrents(accountID, []data.TrackerTorrentUpsert{toUpsert(fake.torrent(3), nil)}, true); err != nil {
		t.Fatal(err)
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

	// wishlist: add (from the index), again (same item), marked in the search, deleted on the
	// tracker (checker), removed
	var userID uint
	if err := db.Raw(`INSERT INTO users (username, password, role) VALUES ('tix-wish', 'x', 'user') RETURNING id`).Scan(&userID).Error; err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Exec(`DELETE FROM users WHERE id = ?`, userID) })
	w1, err := svc.AddToWishlist(ctx, userID, TrackerWishlistInput{Tracker: "fake", ExternalID: "t008", Note: "later"})
	if err != nil || w1.Title == "" || w1.Status != "wanted" || w1.Torrent == nil || w1.Note != "later" {
		t.Fatalf("wishlist add = %+v, %v", w1, err)
	}
	if again, err := svc.AddToWishlist(ctx, userID, TrackerWishlistInput{Tracker: "fake", ExternalID: "t008"}); err != nil || again.ID != w1.ID {
		t.Fatalf("wishlist add again = %+v, %v", again, err)
	}
	marked, err := svc.Search(ctx, TrackerSearchRequest{UserID: userID})
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, it := range marked.Index.Items {
		if it.ExternalID == "t008" {
			found = it.Wishlisted && it.WishlistID == w1.ID
		} else if it.Wishlisted {
			t.Fatalf("%s marked wishlisted", it.ExternalID)
		}
	}
	if !found {
		t.Fatal("t008 not marked wishlisted")
	}
	fake.missing = "t008"
	db.Exec(`UPDATE tracker_wishlist SET last_checked_at = NOW() - interval '7 hours' WHERE id = ?`, w1.ID)
	svc.checkWishlist(ctx)
	list, _ := svc.Wishlist(ctx, userID)
	if len(list) != 1 || list[0].Status != "gone" || list[0].GoneAt == nil {
		t.Fatalf("after check = %+v", list)
	}
	fake.missing = ""
	if err := svc.RemoveFromWishlist(ctx, userID, w1.ID); err != nil {
		t.Fatal(err)
	}
	if list, _ = svc.Wishlist(ctx, userID); len(list) != 0 {
		t.Fatalf("after remove = %+v", list)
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

// Saved searches against PostgreSQL: per user, unknown keys dropped, one default, unique names.
func TestTrackerSavedSearchesIntegration(t *testing.T) {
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
	var userID uint
	if err := db.Raw(`INSERT INTO users (username, password, role) VALUES ('tix-saved', 'x', 'user') RETURNING id`).Scan(&userID).Error; err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Exec(`DELETE FROM users WHERE id = ?`, userID) })
	svc := NewTrackerIndexService(data.NewTrackerIndexRepository(db), nil, nil, nil, zap.NewNop())
	ctx := context.Background()

	a, err := svc.SaveSearch(ctx, userID, 0, TrackerSavedSearchInput{Name: "Bears HD", IsDefault: true,
		Params: map[string][]string{"q": {"bear"}, "categories": {"17", "12"}, "page": {"4"}, "evil": {"x"}}})
	if err != nil || !a.IsDefault || len(a.Params) != 2 || len(a.Params["categories"]) != 2 {
		t.Fatalf("create = %+v, %v", a, err)
	}
	b, err := svc.SaveSearch(ctx, userID, 0, TrackerSavedSearchInput{Name: "Fresh", IsDefault: true, Params: map[string][]string{"sort": {"added"}}})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.SaveSearch(ctx, userID, 0, TrackerSavedSearchInput{Name: "bears hd"}); err == nil {
		t.Fatal("duplicate name accepted")
	}
	list, _ := svc.SavedSearches(ctx, userID)
	if len(list) != 2 || list[0].ID != a.ID || list[0].IsDefault || !list[1].IsDefault || list[1].ID != b.ID {
		t.Fatalf("list = %+v", list)
	}
	if err := svc.DeleteSearch(ctx, userID+1000, a.ID); err == nil {
		t.Fatal("deleted the search of another user")
	}
	if err := svc.DeleteSearch(ctx, userID, a.ID); err != nil {
		t.Fatal(err)
	}
}

// coverDensitySQL ranks like ts_rank_cd: random documents with words of the weights the index uses, repeated
// or not, against queries of one to six words.
func TestCoverDensityMatchesTsRankCd(t *testing.T) {
	dsn := os.Getenv("GOONHUB_TEST_IMPORT_POSTGRES_DSN")
	if dsn == "" {
		t.Skip("set GOONHUB_TEST_IMPORT_POSTGRES_DSN (disposable database) to run tracker index integration tests")
	}
	db, err := gorm.Open(postgres.Open(dsn), &gorm.Config{Logger: logger.Default.LogMode(logger.Silent)})
	if err != nil {
		t.Fatal(err)
	}
	for _, tokens := range [][]string{{"alpha"}, {"alpha", "beta"}, {"alpha", "beta", "gamma"}, {"alpha", "beta", "gamma", "delta"},
		{"alpha", "beta", "gamma", "delta", "eps", "zeta"}, {"al", "alpha"}, {"a1", "beta"}, {"beta", "beta"}} {
		ors := make([]string, len(tokens))
		for i, tok := range tokens {
			ors[i] = "'" + tok + "':*"
		}
		tsq := strings.Join(ors, " | ")
		density, args := coverDensitySQL(tokens, tsq)
		var out struct{ Rows, Ranked, Different int64 }
		if err := db.Raw(`WITH t AS MATERIALIZED (
			SELECT string_agg(word || ':' || pos || weight, ' ')::tsvector AS search_tsv FROM (
				SELECT d, (ARRAY['alpha','alphabet','beta','gamma','delta','eps','zeta','other','a1'])[1 + floor(random() * 9)::int] AS word,
					1 + floor(random() * 60)::int AS pos, (ARRAY['A','B','C','C','C'])[1 + floor(random() * 5)::int] AS weight
				FROM generate_series(1, 4000) d, generate_series(1, 1 + d % 9) w) x
			GROUP BY d)
			SELECT COUNT(*) AS rows, COUNT(*) FILTER (WHERE exact > 0) AS ranked, COUNT(*) FILTER (WHERE exact <> fast) AS different
			FROM (SELECT ts_rank_cd(t.search_tsv, to_tsquery('simple', ?)) AS exact, (`+density+`) AS fast FROM t) r`,
			append([]any{tsq}, args...)...).Scan(&out).Error; err != nil {
			t.Fatalf("%v: %v", tokens, err)
		}
		if out.Rows != 4000 || out.Ranked == 0 || out.Different != 0 {
			t.Fatalf("%v: %+v", tokens, out)
		}
	}
}
