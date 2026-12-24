package core

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"goonhub/internal/data"
	"goonhub/pkg/torrentmeta"

	"github.com/google/uuid"
	"go.uber.org/zap"
	"gorm.io/gorm"
)

// memFollowRepo is an in-memory data.TorrentRSSFollowRepository.
type memFollowRepo struct {
	mu     sync.Mutex
	nextID uint
	rows   map[uint]data.TorrentRSSFollow
}

func newMemFollowRepo() *memFollowRepo {
	return &memFollowRepo{rows: map[uint]data.TorrentRSSFollow{}}
}

func (r *memFollowRepo) List() ([]data.TorrentRSSFollow, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	var out []data.TorrentRSSFollow
	for id := uint(1); id <= r.nextID; id++ {
		if f, ok := r.rows[id]; ok {
			out = append(out, f)
		}
	}
	return out, nil
}

func (r *memFollowRepo) GetByID(id uint) (*data.TorrentRSSFollow, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	f, ok := r.rows[id]
	if !ok {
		return nil, gorm.ErrRecordNotFound
	}
	return &f, nil
}

func (r *memFollowRepo) GetByActor(actorID uint) (*data.TorrentRSSFollow, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, f := range r.rows {
		if f.ActorID == actorID {
			return &f, nil
		}
	}
	return nil, nil
}

func (r *memFollowRepo) Create(f *data.TorrentRSSFollow) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.nextID++
	f.ID = r.nextID
	r.rows[f.ID] = *f
	return nil
}

func (r *memFollowRepo) UpdateSync(f *data.TorrentRSSFollow) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	row := r.rows[f.ID]
	row.SyncedNames, row.SyncedAt, row.SyncError = f.SyncedNames, f.SyncedAt, f.SyncError
	r.rows[f.ID] = row
	return nil
}

func (r *memFollowRepo) Delete(id uint) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	delete(r.rows, id)
	return nil
}

// memActors serves actors by id.
type memActors struct {
	mu     sync.Mutex
	actors map[uint]*data.Actor
}

func (m *memActors) GetByID(id uint) (*data.Actor, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	a, ok := m.actors[id]
	if !ok {
		return nil, gorm.ErrRecordNotFound
	}
	cp := *a
	cp.Aliases = append([]string{}, a.Aliases...)
	return &cp, nil
}

func (m *memActors) setAliases(id uint, aliases ...string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.actors[id].Aliases = aliases
}

const testFeedURL = "https://tracker.example.org/rss?passkey=0123456789abcdef0123456789abcdef"

func newRSSEnv(t *testing.T, articles []map[string]any) (*torrentTestEnv, *TorrentRSSService, *memActors, *memFollowRepo) {
	t.Helper()
	env := newTorrentTestEnv(t, nil)
	env.fake.SetRSSItems(map[string]any{
		"Trackers": map[string]any{
			"Main": map[string]any{"uid": "{1}", "url": testFeedURL, "title": "Main feed", "isLoading": false, "hasError": false, "articles": articles},
		},
	})
	actors := &memActors{actors: map[uint]*data.Actor{7: {ID: 7, UUID: uuid.New(), Name: "Jane Doe", Aliases: []string{"JD"}}}}
	follows := newMemFollowRepo()
	add := NewTorrentAddService(env.ti, env.repo, env.paths, zap.NewNop())
	svc := &TorrentRSSService{integration: env.ti, add: add, follows: follows, actors: actors, storage: env.paths,
		httpClient: http.DefaultClient, logger: zap.NewNop()}
	waitFor(t, "connected", func() bool { return env.ti.Status().Connected })
	return env, svc, actors, follows
}

func TestTorrentRSSServiceFeedsRulesAndFollows(t *testing.T) {
	raw, _ := buildTestTorrent(t, "Jane.Doe.Scene", torrentmeta.BuildFile{Path: "v.mp4", Data: make([]byte, 40000)})
	var hits int
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits++
		if r.URL.Query().Get("passkey") != "secret0123456789abcdef0123456789" {
			http.Error(w, "no", http.StatusForbidden)
			return
		}
		_, _ = w.Write(raw)
	}))
	defer srv.Close()
	articles := []map[string]any{
		{"id": "1", "title": "Brand.24.01.01.Jane.Doe.XXX.1080p", "date": "Mon, 01 Jan 2024 00:00:00 +0000", "isRead": false,
			"torrentURL": srv.URL + "/dl/1?passkey=secret0123456789abcdef0123456789", "link": "https://tracker.example.org/details.php?id=1&passkey=abc"},
		{"id": "2", "title": "Janet Doe Something", "isRead": true, "torrentURL": srv.URL + "/dl/2?passkey=bad"},
		{"id": "3", "title": "Jane Doe 720p", "torrentURL": "magnet:?xt=urn:btih:0123456789abcdef0123456789abcdef01234567&dn=x"},
	}
	env, svc, actors, follows := newRSSEnv(t, articles)
	ctx := context.Background()
	access := userAccess(1, PermTorrentsRSS, PermTorrentsAdd)

	ov, err := svc.Overview(ctx, access)
	if err != nil {
		t.Fatal(err)
	}
	if len(ov.Feeds) != 1 || ov.Feeds[0].Path != `Trackers\Main` || ov.Feeds[0].ArticleCount != 3 || ov.Feeds[0].UnreadCount != 2 || ov.Feeds[0].Articles != nil {
		t.Fatalf("feeds %+v", ov.Feeds)
	}
	feeds, err := svc.Articles(ctx, `Trackers\Main`, 0)
	if err != nil || len(feeds[0].Articles) != 3 {
		t.Fatalf("articles %+v, %v", feeds, err)
	}
	a1 := feeds[0].Articles[0]
	if !a1.HasTorrent || a1.IsMagnet || strings.Contains(a1.Link, "abc") || !feeds[0].Articles[2].IsMagnet {
		t.Fatalf("article %+v", a1)
	}

	// rules: explicit save path of the storage path, never automatic management
	sp := uint(2)
	cat := "goonhub"
	rule, err := svc.SetRule(ctx, access, TorrentRSSRuleInput{Name: "Jane", Enabled: true, MustContain: "jane*doe", MustNotContain: "720p",
		Feeds: []string{testFeedURL}, StoragePathID: &sp, Category: &cat, AddStopped: true})
	if err != nil {
		t.Fatal(err)
	}
	if rule.StoragePathID == nil || *rule.StoragePathID != 2 || rule.SavePath != nil || rule.AddStopped == nil || !*rule.AddStopped {
		t.Fatalf("rule view %+v", rule)
	}
	stored := env.fake.RSSRules()["Jane"]
	if stored.TorrentParams["save_path"] != "/downloads" || stored.TorrentParams["use_auto_tmm"] != false ||
		stored.TorrentParams["stopped"] != true || stored.TorrentParams["category"] != "goonhub" || stored.SavePath != "/downloads" {
		t.Fatalf("stored rule %+v", stored)
	}
	ro := uint(3)
	if _, err := svc.SetRule(ctx, access, TorrentRSSRuleInput{Name: "RO", StoragePathID: &ro}); err == nil {
		t.Fatal("a read-only storage path was accepted")
	}
	if _, err := svc.SetRule(ctx, access, TorrentRSSRuleInput{Name: "X", Feeds: []string{"https://other/feed"}}); err == nil {
		t.Fatal("an unknown feed was accepted")
	}
	prev, err := svc.PreviewRule(ctx, TorrentRSSRuleInput{MustContain: "jane?doe", MustNotContain: "720p"})
	if err != nil || prev.Total != 1 || prev.Matches[0].ArticleID != "1" || prev.Scanned != 3 {
		t.Fatalf("preview %+v, %v", prev, err)
	}

	// follow: the rule is built from the name and aliases (too short "JD" skipped)
	f, err := svc.Follow(ctx, access, TorrentRSSFollowInput{ActorID: 7, Feeds: []string{testFeedURL}, StoragePathID: &sp})
	if err != nil {
		t.Fatal(err)
	}
	if f.RuleName != "GoonHub follow: Jane Doe" || strings.Join(f.SyncedNames, "|") != "Jane Doe" || f.OutOfDate {
		t.Fatalf("follow %+v", f)
	}
	fr := env.fake.RSSRules()[f.RuleName]
	if !fr.UseRegex || fr.MustContain != BuildFollowExpression([]string{"Jane Doe"}) || !fr.Enabled {
		t.Fatalf("follow rule %+v", fr)
	}
	prev, _ = svc.PreviewRule(ctx, TorrentRSSRuleInput{MustContain: fr.MustContain, UseRegex: true})
	if prev.Total != 2 { // "Janet Doe" does not match
		t.Fatalf("follow preview %+v", prev)
	}
	rules, _ := svc.Rules(ctx, access)
	if len(rules) != 2 || rules[0].FollowActorID == nil || *rules[0].FollowActorID != 7 {
		t.Fatalf("rules %+v", rules)
	}

	// an alias is added: the sync rebuilds "must contain", keeps the rest
	actors.setAliases(7, "Janie Dee")
	if n := svc.SyncFollows(ctx, false); n != 1 {
		t.Fatalf("synced %d", n)
	}
	fr = env.fake.RSSRules()[f.RuleName]
	if fr.MustContain != BuildFollowExpression([]string{"Jane Doe", "Janie Dee"}) || fr.TorrentParams["save_path"] != "/downloads" {
		t.Fatalf("synced rule %+v", fr)
	}
	if n := svc.SyncFollows(ctx, false); n != 0 {
		t.Fatalf("nothing should change, synced %d", n)
	}
	// the rule is removed in qBittorrent: reported, not recreated
	client, _ := env.ti.Client()
	_ = client.RSSRemoveRule(ctx, f.RuleName)
	svc.SyncFollows(ctx, true)
	list, _ := svc.ListFollows()
	if len(list) != 1 || list[0].SyncError == "" {
		t.Fatalf("follows %+v", list)
	}
	if _, ok := env.fake.RSSRules()[f.RuleName]; ok {
		t.Fatal("the removed rule was recreated")
	}
	if err := svc.Unfollow(ctx, 1, list[0].ID, true); err != nil {
		t.Fatal(err)
	}
	if rows, _ := follows.List(); len(rows) != 0 {
		t.Fatal("follow not deleted")
	}

	// articles: the torrent is downloaded server side and inspected (token for the add)
	items, err := svc.InspectArticle(ctx, access, `Trackers\Main`, "1")
	if err != nil || len(items) != 1 || items[0].Token == "" || items[0].Name != "Jane.Doe.Scene" {
		t.Fatalf("inspect %+v, %v", items, err)
	}
	if _, err := svc.InspectArticle(ctx, access, `Trackers\Main`, "2"); err == nil || strings.Contains(err.Error(), "passkey") || strings.Contains(err.Error(), srv.URL) {
		t.Fatalf("download error leaks the URL or is missing: %v", err)
	}
	items, err = svc.InspectArticle(ctx, access, `Trackers\Main`, "3")
	if err != nil || len(items) != 1 || items[0].Source != "magnet" {
		t.Fatalf("magnet inspect %+v, %v", items, err)
	}
	if err := svc.AddArticle(ctx, 1, TorrentRSSArticleAdd{Feed: `Trackers\Main`, ArticleID: "1", StoragePathID: &sp}); err != nil {
		t.Fatal(err)
	}
	added := env.fake.Added()
	last := added[len(added)-1]
	if !strings.Contains(strings.Join(last.URLs, ""), "/dl/1") || last.Form.Get("savepath") != "/downloads" || last.Form.Get("autoTMM") != "false" || last.Form.Get("stopped") != "true" {
		t.Fatalf("add call %+v", last)
	}

	// feeds: add (name required), remove
	if err := svc.AddFeed(ctx, 1, "ftp://x", "X"); err == nil {
		t.Fatal("non-http feed accepted")
	}
	if err := svc.AddFeed(ctx, 1, "https://t.example/rss?k=1", ""); err == nil {
		t.Fatal("feed without a name accepted")
	}
	if err := svc.AddFeed(ctx, 1, "https://t.example/rss?k=1", "Second"); err != nil {
		t.Fatal(err)
	}
	if err := svc.RemoveFeed(ctx, 1, "Second"); err != nil {
		t.Fatal(err)
	}
	if err := svc.RemoveRule(ctx, 1, "Jane"); err != nil {
		t.Fatal(err)
	}
	if hits != 2 {
		t.Fatalf("downloads %d", hits)
	}
}
