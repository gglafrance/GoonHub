package handler

import (
	"fmt"
	"maps"
	"strings"
	"testing"

	"goonhub/internal/api/middleware"
	"goonhub/internal/core"
	"goonhub/internal/data"

	"github.com/gin-gonic/gin"
	"go.uber.org/zap"
)

type indexerAPI struct {
	*apiFixture
	*apiRouter
	repo    *data.TrackerIndexRepositoryImpl
	service *core.TrackerIndexService
	tracker string
	manager *core.UserAccess
	user    *core.UserAccess
	account gin.H
}

// newIndexerAPI serves the tracker index. No tracker is ever contacted: the service is not
// started, the searches read the index, and the account goes through a proxy that does not
// exist, on this machine.
func newIndexerAPI(t *testing.T) *indexerAPI {
	f := newAPIFixture(t)
	clean := func() {
		f.db.Exec("DELETE FROM tracker_exclusions")
		f.db.Exec("DELETE FROM tracker_accounts")
		f.db.Exec("DELETE FROM tracker_proxies")
	}
	clean()
	t.Cleanup(clean)
	info := core.TrackerDrivers()[0].Info()
	a := &indexerAPI{apiFixture: f, repo: data.NewTrackerIndexRepository(f.db), tracker: info.ID}
	a.service = core.NewTrackerIndexService(a.repo, nil, nil, nil, zap.NewNop())
	h := &TorrentIndexerHandler{Service: a.service}
	a.apiRouter = newAPIRouter(func(g *gin.RouterGroup) {
		h.RegisterTorrentRoutes(TorrentRoutes{Torrents: g.Group("/torrents"), Admin: g.Group("/admin/torrents"), Perm: middleware.RequirePermission})
	})
	a.user = f.viewer(t, "user", core.PermTorrentsIndexer)
	a.manager = f.viewer(t, "manager", core.PermTorrentsIndexer, core.PermTorrentsIndexerManage)
	dead := &data.TrackerProxy{Name: "nowhere", Scheme: "http", Host: "127.0.0.1", Port: 1}
	if err := a.repo.SaveProxy(dead); err != nil {
		t.Fatal(err)
	}
	a.account = gin.H{"enabled": true, "index_enabled": true, "proxy_id": dead.ID, "auth_kind": string(info.Auth[0]), "username": "secret-name", "password": "secret-password",
		"cookies": "sid=secret-cookie", "user_agent": "test-agent", "request_interval_ms": 1000, "refresh_minutes": 30, "details_mode": "new"}
	return a
}

func (a *indexerAPI) path(suffix string) string { return "/admin/torrents/indexer" + suffix }

// with returns the account settings with changes (nil removes a field).
func (a *indexerAPI) with(changes gin.H) gin.H {
	out := maps.Clone(a.account)
	for k, v := range changes {
		if v == nil {
			delete(out, k)
		} else {
			out[k] = v
		}
	}
	return out
}

func noSecret(t *testing.T, answers ...apiAnswer) {
	t.Helper()
	for _, answer := range answers {
		if strings.Contains(answer.raw, "secret") {
			t.Fatalf("a secret is sent: %s", answer.raw)
		}
	}
}

func TestTorrentIndexerAPI_AccountsAndProxies(t *testing.T) {
	a := newIndexerAPI(t)
	proxy := gin.H{"name": "Out", "scheme": "SOCKS5", "host": "proxy.test", "port": 1080, "username": "u", "password": "secret-proxy"}
	created := a.ok(t, a.manager, 200, "POST", a.path("/proxies"), proxy)
	created.want(t, map[string]any{"scheme": "socks5", "has_password": true, "used_by": []any{}})
	proxyPath := fmt.Sprintf("%s/%d", a.path("/proxies"), created.id("id"))

	accountPath := a.path("/accounts/" + a.tracker)
	saved := a.ok(t, a.manager, 200, "PUT", accountPath, a.with(gin.H{"proxy_id": created.id("id")}))
	saved.want(t, map[string]any{"configured": true, "enabled": true, "has_username": true, "has_password": true, "has_cookies": true})
	noSecret(t, created, saved, a.ok(t, a.manager, 200, "GET", a.path("/accounts"), nil), a.ok(t, a.manager, 200, "GET", a.path("/proxies"), nil))

	// The secrets left out are kept, and a proxy in use is not deleted
	a.ok(t, a.manager, 200, "PUT", accountPath, a.with(gin.H{"proxy_id": created.id("id"), "username": nil, "password": nil, "cookies": nil}))
	a.ok(t, a.manager, 200, "PUT", proxyPath, gin.H{"name": "Out", "scheme": "http", "host": "proxy.test", "port": 3128}).
		want(t, map[string]any{"scheme": "http", "has_password": true, "used_by": []any{a.tracker}})
	stored, err := a.repo.GetAccountByTracker(a.tracker)
	if err != nil || stored.Username != "secret-name" || stored.Password != "secret-password" || stored.Cookies != "sid=secret-cookie" {
		t.Fatalf("stored account = %+v, %v", stored, err)
	}

	bad := func(name string, change gin.H) refused {
		return refused{name, a.manager, "PUT", accountPath, a.with(change), 400, "VALIDATION_ERROR"}
	}
	a.checkRefused(t, []refused{
		{"accounts for a user", a.user, "GET", a.path("/accounts"), nil, 403, "Insufficient permissions"},
		{"proxies for a user", a.user, "POST", a.path("/proxies"), proxy, 403, "Insufficient permissions"},
		{"unknown tracker", a.manager, "PUT", a.path("/accounts/nowhere"), a.account, 404, "NOT_FOUND"},
		bad("sign-in method", gin.H{"auth_kind": "magic"}),
		bad("too many requests", gin.H{"request_interval_ms": 10}),
		bad("refresh too often", gin.H{"refresh_minutes": 1}),
		bad("details", gin.H{"details_mode": "some"}),
		bad("unknown proxy", gin.H{"proxy_id": 999999999}),
		{"proxy in use", a.manager, "DELETE", proxyPath, nil, 409, "CONFLICT"},
		{"proxy name taken", a.manager, "POST", a.path("/proxies"), proxy, 409, "CONFLICT"},
		{"proxy without a name", a.manager, "POST", a.path("/proxies"), gin.H{"scheme": "http", "host": "x", "port": 1}, 400, "VALIDATION_ERROR"},
		{"proxy scheme", a.manager, "POST", a.path("/proxies"), gin.H{"name": "y", "scheme": "ftp", "host": "x", "port": 1}, 400, "VALIDATION_ERROR"},
		{"unknown proxy to change", a.manager, "PUT", a.path("/proxies/999999999"), proxy, 404, "NOT_FOUND"},
		{"unknown proxy to test", a.manager, "POST", a.path("/proxies/test"), gin.H{"id": 999999999}, 404, "NOT_FOUND"},
		{"proxy id", a.manager, "DELETE", a.path("/proxies/0"), nil, 400, "VALIDATION_ERROR"},
	})
	a.ok(t, a.manager, 200, "PUT", accountPath, a.account) // back to the other proxy
	a.ok(t, a.manager, 200, "DELETE", proxyPath, nil)
	a.checkRefused(t, []refused{{"proxy deleted twice", a.manager, "DELETE", proxyPath, nil, 404, "NOT_FOUND"}})
}

// indexed creates the account with its torrents.
func (a *indexerAPI) indexed(t *testing.T) uint {
	t.Helper()
	id := a.ok(t, a.manager, 200, "PUT", a.path("/accounts/"+a.tracker), a.account).id("id")
	rows := []data.TrackerTorrentUpsert{
		{ExternalID: "1", Title: "Red one", Category: "5", CategoryName: "Clips", Tags: []string{"red"}, TagsKnown: true, SizeBytes: 100, Seeders: 3, Uploader: "ann"},
		{ExternalID: "2", Title: "Blue two", Category: "6", CategoryName: "Films", Tags: []string{"blue"}, TagsKnown: true, SizeBytes: 900, Uploader: "bob"},
	}
	if _, err := a.repo.UpsertTorrents(id, rows, true); err != nil {
		t.Fatal(err)
	}
	return id
}

func TestTorrentIndexerAPI_SearchAndExclusions(t *testing.T) {
	a := newIndexerAPI(t)
	id := a.indexed(t)
	found := func(query string) []string {
		t.Helper()
		res := a.ok(t, a.user, 200, "GET", "/torrents/indexer/search?sort=size&order=asc"+query, nil)
		noSecret(t, res)
		if live, _ := res.get("live").([]any); len(live) != 0 {
			t.Fatalf("the search asked the tracker: %s", res.raw)
		}
		out := []string{}
		items, _ := res.get("index", "items").([]any)
		for i := range items {
			out = append(out, res.str("index", "items", i, "external_id"))
		}
		return out
	}
	for query, want := range map[string]string{
		"": "1,2", "&q=blue": "2", "&tags=red": "1", "&exclude_tags=red": "2", "&size_min=500": "2", "&size_max=500": "1",
		"&min_seeders=1": "1", "&categories=5,6": "1,2", "&categories=6": "2", "&trackers=" + a.tracker: "1,2",
	} {
		if got := strings.Join(found(query), ","); got != want {
			t.Errorf("search %q = %s, want %s", query, got, want)
		}
	}

	// A user sees the state of the index, not the settings of the account nor its errors
	if err := a.db.Exec("UPDATE tracker_accounts SET account_name = 'secret-member', last_error = 'secret-error' WHERE id = ?", id).Error; err != nil {
		t.Fatal(err)
	}
	accountOf := func(viewer *core.UserAccess) map[string]any {
		t.Helper()
		list, _ := a.ok(t, viewer, 200, "GET", "/torrents/indexer/status", nil).get("accounts").([]any)
		for _, o := range list {
			if m, _ := o.(map[string]any); m["tracker"] == a.tracker {
				return m
			}
		}
		t.Fatalf("no account %s", a.tracker)
		return nil
	}
	if got := accountOf(a.user); got["account_name"] != "" || got["last_error"] != "" || got["user_agent"] != "" || got["enabled"] != true {
		t.Fatalf("status for a user = %v", got)
	}
	if got := accountOf(a.manager); got["account_name"] != "secret-member" || got["last_error"] != "secret-error" || got["user_agent"] != "test-agent" {
		t.Fatalf("status for a manager = %v", got)
	}

	rule := gin.H{"tracker": a.tracker, "field": "tag", "value": " Red ", "scope": "search"}
	rules := a.path("/exclusions")
	a.ok(t, a.manager, 200, "POST", rules, gin.H{"field": "tag", "value": "red", "scope": "search", "dry_run": true}).want(t, map[string]any{"matching": 1.0})
	if got := found(""); len(got) != 2 {
		t.Fatalf("a dry run excluded something: %v", got)
	}
	a.ok(t, a.manager, 200, "POST", rules, rule)
	a.checkRefused(t, []refused{
		{"same rule", a.manager, "POST", rules, rule, 409, "CONFLICT"},
		{"field", a.manager, "POST", rules, gin.H{"field": "size", "value": "1"}, 400, "VALIDATION_ERROR"},
		{"scope", a.manager, "POST", rules, gin.H{"field": "tag", "value": "x", "scope": "all"}, 400, "VALIDATION_ERROR"},
		{"value", a.manager, "POST", rules, gin.H{"field": "tag", "value": " "}, 400, "VALIDATION_ERROR"},
		{"user", a.user, "POST", rules, rule, 403, "Insufficient permissions"},
		{"unknown rule", a.manager, "DELETE", rules + "/999999999", nil, 404, "NOT_FOUND"},
	})
	if got := found(""); strings.Join(got, ",") != "2" {
		t.Fatalf("with the rule = %v", got)
	}
	list := a.ok(t, a.manager, 200, "GET", rules, nil)
	if list.str("exclusions", 0, "value") != "red" || list.str("exclusions", 0, "tracker") != a.tracker {
		t.Fatalf("rules = %s", list.raw)
	}
	a.ok(t, a.manager, 200, "DELETE", fmt.Sprintf("%s/%d", rules, list.id("exclusions", 0, "id")), nil)
	if got := found(""); len(got) != 2 {
		t.Fatalf("without the rule = %v", got)
	}

	crawl := a.path("/accounts/" + a.tracker + "/crawl")
	a.ok(t, a.manager, 200, "POST", crawl, gin.H{"action": "pause"})
	if st, err := a.repo.GetCrawlState(id); err != nil || !st.Paused {
		t.Fatalf("crawl state = %+v, %v", st, err)
	}
	a.checkRefused(t, []refused{
		{"purge without a confirmation", a.manager, "POST", crawl, gin.H{"action": "purge"}, 400, "CONFIRM_REQUIRED"},
		{"picture of another site", a.user, "GET", "/torrents/indexer/image?tr=" + a.tracker + "&u=aHR0cDovL3g&s=00", nil, 403, "FORBIDDEN"},
	})
	a.ok(t, a.manager, 200, "POST", crawl, gin.H{"action": "purge", "confirm": true}).want(t, map[string]any{"deleted": 2.0})
}

// The wishlist and the saved searches are personal.
func TestTorrentIndexerAPI_Personal(t *testing.T) {
	a := newIndexerAPI(t)
	a.indexed(t)
	const wishes, searches = "/torrents/indexer/wishlist", "/torrents/indexer/saved-searches"

	wish := gin.H{"tracker": a.tracker, "external_id": "2", "note": " later "}
	item := a.ok(t, a.user, 200, "POST", wishes, wish)
	item.want(t, map[string]any{"title": "Blue two", "size": 900.0, "category_name": "Films", "note": "later"})
	if again := a.ok(t, a.user, 200, "POST", wishes, wish); again.id("id") != item.id("id") {
		t.Fatalf("wished twice: %s", again.raw)
	}
	itemPath := fmt.Sprintf("%s/%d", wishes, item.id("id"))
	a.ok(t, a.user, 200, "PATCH", itemPath, gin.H{"note": "soon"})
	search := a.ok(t, a.user, 200, "POST", searches, gin.H{"name": "Mine", "params": gin.H{"q": []string{"blue"}, "page": []string{"3"}}})
	searchPath := fmt.Sprintf("%s/%d", searches, search.id("id"))
	a.ok(t, a.user, 200, "PUT", searchPath, gin.H{"name": "Mine 2", "params": gin.H{"q": []string{"red"}}})

	a.checkRefused(t, []refused{
		{"note of somebody else", a.manager, "PATCH", itemPath, gin.H{"note": "x"}, 404, "NOT_FOUND"},
		{"wish of somebody else", a.manager, "DELETE", itemPath, nil, 404, "NOT_FOUND"},
		{"search of somebody else", a.manager, "PUT", searchPath, gin.H{"name": "x"}, 404, "NOT_FOUND"},
		{"search of somebody else to delete", a.manager, "DELETE", searchPath, nil, 404, "NOT_FOUND"},
		{"long note", a.user, "PATCH", itemPath, gin.H{"note": strings.Repeat("a", 501)}, 400, "VALIDATION_ERROR"},
		{"unknown tracker", a.user, "POST", wishes, gin.H{"tracker": "nowhere", "external_id": "1"}, 404, "NOT_FOUND"},
		{"no torrent", a.user, "POST", wishes, gin.H{"tracker": a.tracker}, 400, "VALIDATION_ERROR"},
		{"wish id", a.user, "DELETE", wishes + "/x", nil, 400, "VALIDATION_ERROR"},
		{"no name", a.user, "POST", searches, gin.H{"name": " "}, 400, "VALIDATION_ERROR"},
	})
	if mine := a.ok(t, a.user, 200, "GET", wishes, nil); mine.str("items", 0, "note") != "soon" || mine.get("items", 1) != nil {
		t.Fatalf("wishlist = %s", mine.raw)
	}
	if theirs := a.ok(t, a.manager, 200, "GET", wishes, nil); len(theirs.ids("id", "items")) != 0 {
		t.Fatalf("wishlist of the other user = %s", theirs.raw)
	}
	if mine := a.ok(t, a.user, 200, "GET", searches, nil); mine.str("searches", 0, "name") != "Mine 2" || mine.str("searches", 0, "params", "q", 0) != "red" {
		t.Fatalf("saved searches = %s", mine.raw)
	}
	a.ok(t, a.user, 200, "DELETE", itemPath, nil)
	a.ok(t, a.user, 200, "DELETE", searchPath, nil)
	if left := a.ok(t, a.user, 200, "GET", wishes, nil); len(left.ids("id", "items")) != 0 {
		t.Fatalf("wishlist after = %s", left.raw)
	}
}
