package core

import (
	"fmt"
	"os"
	"reflect"
	"slices"
	"testing"
	"time"

	"go.uber.org/zap"

	"goonhub/internal/data"
	"goonhub/internal/infrastructure/meilisearch"
	"goonhub/internal/searchquery"
)

// fakeTextRepo is the exact mode SQL side: fixed answers (the SQL itself is tested in
// internal/data, scene_text_repository_integration_test.go).
type fakeTextRepo struct {
	ids      []uint
	excluded []uint
	last     data.ExactTextQuery
}

func (f *fakeTextRepo) ExactSceneIDs(q data.ExactTextQuery) ([]uint, error) {
	f.last = q
	return f.ids, nil
}

func (f *fakeTextRepo) ExactExcludedSceneIDs(q data.ExactTextQuery) ([]uint, error) {
	f.last = q
	return f.excluded, nil
}

// TestSearchText_Integration runs the text modes against a real Meilisearch: what Smart and
// All words really match (whole words, prefix, typos, symbols), exclusions, fields, OR, the
// file permission, filters and pages, and the exact mode pipeline. Set
// GOONHUB_TEST_MEILISEARCH_URL (and GOONHUB_TEST_MEILISEARCH_KEY when the instance has a master
// key) to run it; it uses a throwaway index.
func TestSearchText_Integration(t *testing.T) {
	host := os.Getenv("GOONHUB_TEST_MEILISEARCH_URL")
	if host == "" {
		t.Skip("GOONHUB_TEST_MEILISEARCH_URL not set")
	}
	client, err := meilisearch.NewClient(host, os.Getenv("GOONHUB_TEST_MEILISEARCH_KEY"),
		fmt.Sprintf("test_search_text_%d", time.Now().UnixNano()), 1000, zap.NewNop())
	if err != nil {
		t.Fatalf("NewClient: %v", err)
	}
	t.Cleanup(func() {
		if err := client.DeleteIndex(); err != nil {
			t.Logf("delete test index: %v", err)
		}
	})

	doc := func(id uint, title string) meilisearch.SceneDocument {
		return meilisearch.SceneDocument{
			ID: id, Title: title, Path: fmt.Sprintf("/m/%d.mp4", id), Actors: []string{}, ActorAliases: []string{},
			TagIDs: []uint{}, TagNames: []string{}, AlternativeTitles: []string{}, Duration: 200, CreatedAt: int64(id),
		}
	}
	docs := []meilisearch.SceneDocument{}
	add := func(d meilisearch.SceneDocument, edit func(*meilisearch.SceneDocument)) {
		if edit != nil {
			edit(&d)
		}
		docs = append(docs, d)
	}
	add(doc(1, "[MEN] Big Party"), func(d *meilisearch.SceneDocument) {
		d.TagNames, d.Studio, d.Duration = []string{"gay"}, "Brazzers", 600
	})
	add(doc(2, "The mentor returns"), nil)
	add(doc(3, "Menu of the day"), nil)
	add(doc(4, "Men at work"), func(d *meilisearch.SceneDocument) { d.Studio = "Brazzers" })
	add(doc(5, "Show S01E02 pilot"), nil)
	add(doc(6, "Show S01E03"), nil)
	add(doc(7, "clip 1080p x264-HD"), func(d *meilisearch.SceneDocument) {
		d.OriginalFilename, d.Path = "clip.1080p.x264-HD.mp4", "/m/clip.1080p.x264-HD.mp4"
	})
	add(doc(8, "Woman"), func(d *meilisearch.SceneDocument) { d.Description = "men trailer" })
	add(doc(9, "[MEN] trailer cut"), func(d *meilisearch.SceneDocument) { d.Duration = 600 })
	add(doc(10, "mne typo"), nil)
	add(doc(11, "Holiday special"), func(d *meilisearch.SceneDocument) { d.Description = "great holidays" })
	add(doc(12, "mens room"), nil)
	add(doc(13, "Pilot episode"), func(d *meilisearch.SceneDocument) { d.Actors = []string{"Mena Suvari"} })
	add(doc(14, "Plain"), func(d *meilisearch.SceneDocument) { d.Path = "/media/secret-men/x.mp4" })
	add(doc(15, "Studio one"), func(d *meilisearch.SceneDocument) { d.Studio = "Men Studios" })
	add(doc(16, "blonde scene"), func(d *meilisearch.SceneDocument) { d.TagNames = []string{"blonde"} })
	add(doc(17, "brunette scene"), func(d *meilisearch.SceneDocument) { d.TagNames = []string{"brunette"} })
	if err := client.BulkIndex(docs); err != nil {
		t.Fatalf("BulkIndex: %v", err)
	}
	deadline := time.Now().Add(30 * time.Second)
	for {
		res, err := client.Search(meilisearch.SearchParams{Limit: 1})
		if err == nil && res.TotalCount == int64(len(docs)) {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("documents not indexed: %v %+v", err, res)
		}
		time.Sleep(50 * time.Millisecond)
	}

	text := &fakeTextRepo{}
	svc := NewSearchService(client, nil, nil, nil, nil, nil, zap.NewNop())
	svc.SetTextRepository(text)
	search := func(p data.SceneSearchParams) *SearchIDsResult {
		t.Helper()
		if p.Page == 0 {
			p.Page, p.Limit = 1, 100
		}
		res, err := svc.SearchIDs(p)
		if err != nil {
			t.Fatalf("SearchIDs(%+v): %v", p, err)
		}
		return res
	}
	ids := func(p data.SceneSearchParams) []uint {
		t.Helper()
		out := append([]uint{}, search(p).IDs...)
		slices.Sort(out)
		return out
	}
	set := func(v ...uint) []uint {
		out := append([]uint{}, v...)
		slices.Sort(out)
		return out
	}
	all := make([]uint, 0, len(docs))
	for _, d := range docs {
		all = append(all, d.ID)
	}

	cases := []struct {
		name string
		p    data.SceneSearchParams
		want []uint
	}{
		{"all words: whole words only, symbols ignored", data.SceneSearchParams{Query: "[MEN]", MatchMode: "words"}, set(1, 4, 8, 9, 14, 15)},
		{"all words: legacy strict", data.SceneSearchParams{Query: "men", MatchMode: "strict"}, set(1, 4, 8, 9, 14, 15)},
		{"all words: no typo", data.SceneSearchParams{Query: "holidat", MatchMode: "words"}, set()},
		{"smart: typo", data.SceneSearchParams{Query: "holidat"}, set(11)},
		{"all words: no prefix", data.SceneSearchParams{Query: "holiday", MatchMode: "words"}, set(11)},
		{"all words: s01e02 exactly", data.SceneSearchParams{Query: "s01e02", MatchMode: "words"}, set(5)},
		{"all words: every word", data.SceneSearchParams{Query: "men work", MatchMode: "words"}, set(4)},
		{"exclusion", data.SceneSearchParams{Query: "men -trailer", MatchMode: "words"}, set(1, 4, 14, 15)},
		{"exclusion only, in the title", data.SceneSearchParams{Query: "-trailer", SearchIn: []string{"title"}}, without(all, 9)},
		{"prefix and exclusion", data.SceneSearchParams{Query: `title:"[MEN]" -trailer`, MatchMode: "words"}, set(1, 4)},
		{"excluded field", data.SceneSearchParams{Query: "men -tag:gay", MatchMode: "words"}, set(4, 8, 9, 14, 15)},
		{"or across fields", data.SceneSearchParams{Query: `tag:gay OR studio:"men studios"`}, set(1, 15)},
		{"or", data.SceneSearchParams{Query: "blonde OR brunette", MatchMode: "words"}, set(16, 17)},
		{"or and a word", data.SceneSearchParams{Query: "scene blonde OR brunette", MatchMode: "words"}, set(16, 17)},
		{"studio is searchable", data.SceneSearchParams{Query: "brazzers", MatchMode: "words"}, set(1, 4)},
		{"scope", data.SceneSearchParams{Query: "men", MatchMode: "words", SearchIn: []string{"description"}}, set(8)},
		{"file scope", data.SceneSearchParams{Query: "men", MatchMode: "words", SearchIn: []string{"file"}}, set(14)},
		{"paths are searched with the permission", data.SceneSearchParams{Query: "secret", MatchMode: "words"}, set(14)},
		{"never without it", data.SceneSearchParams{Query: "secret", MatchMode: "words", HideFilePaths: true}, set()},
		{"nor by prefix", data.SceneSearchParams{Query: "file:secret plain", MatchMode: "words", HideFilePaths: true}, set(14)},
		{"nor by scope", data.SceneSearchParams{Query: "secret", SearchIn: []string{"file"}, HideFilePaths: true}, set()},
		{"text and filters", data.SceneSearchParams{Query: "men", MatchMode: "words", Studio: "Brazzers"}, set(1, 4)},
	}
	for _, tc := range cases {
		if got := ids(tc.p); !reflect.DeepEqual(got, tc.want) {
			t.Errorf("%s: %+v = %v, want %v", tc.name, tc.p, got, tc.want)
		}
	}

	// Smart keeps the prefix of the last word ("men" finds mentor, menu, mens, Mena)
	smart := ids(data.SceneSearchParams{Query: "men"})
	for _, id := range []uint{2, 3, 12, 13} {
		if !slices.Contains(smart, id) {
			t.Errorf("smart men = %v, missing %d", smart, id)
		}
	}
	// A page of a text search with a filter
	page := search(data.SceneSearchParams{Query: "men", MatchMode: "words", Studio: "Brazzers", Page: 2, Limit: 1})
	if !reflect.DeepEqual(page.IDs, []uint{1}) || page.Total != 2 {
		t.Errorf("page 2 = %+v", page)
	}
	// The understood text is returned
	if res := search(data.SceneSearchParams{Query: "[MEN] -x", MatchMode: "strict"}); res.Text == nil ||
		res.Text.Mode != searchquery.ModeWords || res.Text.Hint == nil || res.Text.Hint.Text != "[MEN]" {
		t.Errorf("text = %+v", res.Text)
	}

	// Exact text: the SQL IDs pre-filter the search, every filter and sort applies, sorted by
	// relevance the SQL order is kept
	text.ids = []uint{9, 1, 4, 7}
	got := search(data.SceneSearchParams{Query: "[MEN]", MatchMode: "exact", Sort: "relevance", MinDuration: 300})
	if !reflect.DeepEqual(got.IDs, []uint{9, 1}) || got.Total != 2 {
		t.Errorf("exact relevance = %+v", got)
	}
	if !text.last.Ranked || len(text.last.Scope) != len(searchquery.AllFields) {
		t.Errorf("exact query = %+v", text.last)
	}
	got = search(data.SceneSearchParams{Query: "[MEN]", MatchMode: "exact", Sort: "relevance", MinDuration: 300, Page: 2, Limit: 1})
	if !reflect.DeepEqual(got.IDs, []uint{1}) || got.Total != 2 {
		t.Errorf("exact relevance page 2 = %+v", got)
	}
	got = search(data.SceneSearchParams{Query: "[MEN]", MatchMode: "exact", Sort: "title_asc", MinDuration: 300})
	if !reflect.DeepEqual(got.IDs, []uint{1, 9}) {
		t.Errorf("exact by title = %+v", got)
	}
	if text.last.Ranked {
		t.Error("the SQL rank is only needed for the relevance sort")
	}
	// The scope without file permission
	search(data.SceneSearchParams{Query: "[MEN]", MatchMode: "exact", HideFilePaths: true})
	if slices.Contains(text.last.Scope, searchquery.FieldFile) {
		t.Errorf("exact scope without permission = %v", text.last.Scope)
	}
	// Nothing matches in SQL: nothing at all
	text.ids = []uint{}
	if got := search(data.SceneSearchParams{Query: "zzz", MatchMode: "exact"}); len(got.IDs) != 0 || got.Total != 0 {
		t.Errorf("exact without match = %+v", got)
	}
	// Exclusions only: removed from the whole library
	text.excluded = []uint{1, 9}
	if got := ids(data.SceneSearchParams{Query: "-[MEN]", MatchMode: "exact"}); !reflect.DeepEqual(got, without(all, 1, 9)) {
		t.Errorf("exact exclusions = %v", got)
	}
}

// without returns ids minus some.
func without(ids []uint, drop ...uint) []uint {
	out := []uint{}
	for _, id := range ids {
		if !slices.Contains(drop, id) {
			out = append(out, id)
		}
	}
	return out
}
