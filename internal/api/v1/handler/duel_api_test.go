package handler

import (
	"fmt"
	"slices"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"go.uber.org/zap"

	"goonhub/internal/config"
	"goonhub/internal/core"
	"goonhub/internal/data"
)

// newRankingAPI serves the duels and the tier lists over their real services.
func newRankingAPI(t *testing.T) (*apiFixture, *apiRouter) {
	t.Helper()
	f := newAPIFixture(t)
	repo, lists, tags := data.NewDuelRepository(f.db), data.NewTierListRepository(f.db), data.NewTagRepository(f.db)
	playlists := core.NewPlaylistService(data.NewPlaylistRepository(f.db), data.NewSceneRepository(f.db), tags, data.NewSocialRepository(f.db), config.PlaylistsConfig{}, zap.NewNop())
	pools := core.NewRankedPools(repo, lists, playlists, data.NewSavedSearchRepository(f.db), nil, tags)
	defaults := data.DefaultDuelSettings()
	if err := repo.SaveSettings(&defaults); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = repo.SaveSettings(&defaults) })
	duels := NewDuelHandler(core.NewDuelService(repo, pools, zap.NewNop()))
	tiers := NewTierListHandler(core.NewTierListService(lists, repo, pools, playlists, core.NewEventBus(zap.NewNop()), zap.NewNop()))
	return f, newAPIRouter(func(g *gin.RouterGroup) {
		duels.RegisterDuelRoutes(g)
		tiers.RegisterTierListRoutes(g)
	})
}

func (f *apiFixture) likedScenes(t *testing.T, viewer *core.UserAccess, n int) []uint {
	t.Helper()
	ids := make([]uint, n)
	for i := range ids {
		ids[i] = f.scene(t, fmt.Sprintf("%d-s%02d", viewer.UserID, i)).ID
		f.create(t, &data.UserSceneLike{UserID: viewer.UserID, SceneID: ids[i]})
	}
	return ids
}

func TestDuelAPI(t *testing.T) {
	f, api := newRankingAPI(t)
	perms := []string{core.PermScenesView, core.PermDuelsUse}
	viewer, other := f.viewer(t, "duelist", perms...), f.viewer(t, "other", perms...)
	admin := f.viewer(t, "admin", core.PermSettingsManage)
	ids := f.likedScenes(t, viewer, 3)
	liked := gin.H{"item_type": "scene", "pool": gin.H{"source": "liked"}}

	api.ok(t, viewer, 200, "GET", "/duels/config", nil).want(t, map[string]any{
		"duels_enabled": true, "tier_lists_enabled": true, "bracket_sizes": []any{8.0, 16.0, 32.0},
	})
	api.ok(t, viewer, 200, "POST", "/duels/pool-preview", liked).want(t, map[string]any{"items": 3.0, "total": 3.0, "label": "Liked videos"})

	started := api.ok(t, viewer, 201, "POST", "/duels/sessions", liked)
	started.want(t, map[string]any{"item_type": "scene", "mode": "endless", "items": 3.0, "duels": 0.0, "bracket": nil, "finished_at": nil,
		"pool": map[string]any{"source": "liked"}})
	session := "/duels/sessions/" + started.str("uuid")

	next := api.ok(t, viewer, 200, "POST", session+"/next", gin.H{"count": 1})
	left, right := next.id("pairs", 0, "left", "id"), next.id("pairs", 0, "right", "id")
	if left == right || !slices.Contains(ids, left) || !slices.Contains(ids, right) || next.get("exhausted") != false || next.str("pairs", 0, "left", "name") == "" {
		t.Fatalf("next = %s", next.raw)
	}
	// The client already has that pair: the next one is another
	again := api.ok(t, viewer, 200, "POST", session+"/next", gin.H{"count": 1, "exclude": [][2]uint{{left, right}}})
	if sameIDs([]uint{again.id("pairs", 0, "left", "id"), again.id("pairs", 0, "right", "id")}, []uint{left, right}) {
		t.Fatalf("the excluded pair came again: %s", again.raw)
	}

	answer := gin.H{"client_id": uuid.New(), "left_id": left, "right_id": right, "result": "right"}
	result := api.ok(t, viewer, 200, "POST", session+"/results", answer)
	before, after := result.get("right", "before").(float64), result.get("right", "after").(float64)
	if result.id("left", "id") != left || result.id("right", "id") != right || after <= before || result.get("left", "after").(float64) >= before {
		t.Fatalf("the right one won: %s", result.raw)
	}
	// The same answer sent twice counts once
	if twice := api.ok(t, viewer, 200, "POST", session+"/results", answer); twice.id("duel_id") != result.id("duel_id") {
		t.Fatalf("sent twice: %s then %s", result.raw, twice.raw)
	}
	api.ok(t, viewer, 200, "GET", session, nil).want(t, map[string]any{"duels": 1.0})

	ranking := api.ok(t, viewer, 200, "GET", "/duels/ranking/scene?limit=1", nil)
	ranking.want(t, map[string]any{"total": 2.0, "reliable_total": 0.0})
	if ranking.id("items", 0, "item", "id") != right || len(ranking.ids("wins", "items")) != 1 || ranking.id("items", 0, "wins") != 1 {
		t.Fatalf("ranking = %s", ranking.raw)
	}
	api.ok(t, viewer, 200, "GET", fmt.Sprintf("/duels/rank/scene/%d", left), nil).want(t, map[string]any{"duels": 1.0, "losses": 1.0})
	api.ok(t, other, 200, "GET", fmt.Sprintf("/duels/rank/scene/%d", left), nil).want(t, map[string]any{"duels": 0.0, "rank": nil})

	undo := api.ok(t, viewer, 200, "POST", session+"/undo", gin.H{"duel_id": 0})
	undo.want(t, map[string]any{"result": "right", "session.duels": 0.0})
	if undo.id("pair", "left", "id") != left {
		t.Fatalf("undo = %s", undo.raw)
	}

	// Never shown again, then again
	api.ok(t, viewer, 200, "POST", session+"/results", gin.H{"client_id": uuid.New(), "left_id": left, "right_id": right, "result": "hide_left"})
	if hidden := api.ok(t, viewer, 200, "GET", "/duels/hidden/scene", nil); !slices.Equal(hidden.ids("id", "items"), []uint{left}) {
		t.Fatalf("hidden = %s", hidden.raw)
	}
	api.ok(t, viewer, 204, "DELETE", fmt.Sprintf("/duels/hidden/scene/%d", left), nil)
	if hidden := api.ok(t, viewer, 200, "GET", "/duels/hidden/scene", nil); hidden.raw != `{"items":[]}` {
		t.Fatalf("hidden after = %s", hidden.raw)
	}

	// The stars: only those not rated meanwhile
	applied := api.ok(t, viewer, 200, "POST", "/duels/ranking/scene/ratings", gin.H{"changes": []gin.H{
		{"id": left, "current": 0, "rating": 2.5}, {"id": right, "current": 4, "rating": 1},
	}})
	applied.want(t, map[string]any{"applied": 1.0})
	var stars []data.UserSceneRating
	f.db.Where("user_id = ?", viewer.UserID).Find(&stars)
	if len(stars) != 1 || stars[0].SceneID != left || stars[0].Rating != 2.5 {
		t.Fatalf("stars = %+v", stars)
	}

	empty := gin.H{}
	api.checkRefused(t, []refused{
		{"signed out", nil, "GET", "/duels/sessions", nil, 401, "User not authenticated"},
		{"not allowed to duel", f.viewer(t, "watcher", core.PermScenesView), "GET", "/duels/sessions", nil, 403, "Insufficient permissions"},
		{"not allowed to see the scenes", f.viewer(t, "blind", core.PermDuelsUse), "GET", "/duels/sessions", nil, 403, "Insufficient permissions"},
		{"settings of the instance", viewer, "PUT", "/admin/duel-settings", empty, 403, "Insufficient permissions"},
		{"broken body", viewer, "POST", "/duels/sessions", `{"item_type":`, 400, "invalid request body"},
		{"unknown type", viewer, "POST", "/duels/sessions", gin.H{"item_type": "tag", "pool": gin.H{"source": "liked"}}, 400, "VALIDATION_ERROR"},
		{"unknown mode", viewer, "POST", "/duels/sessions", gin.H{"item_type": "scene", "mode": "league", "pool": gin.H{"source": "liked"}}, 400, "VALIDATION_ERROR"},
		{"tournament size", viewer, "POST", "/duels/sessions", gin.H{"item_type": "scene", "mode": "bracket", "size": 7, "pool": gin.H{"source": "liked"}}, 400, "VALIDATION_ERROR"},
		{"too few entrants", viewer, "POST", "/duels/sessions", gin.H{"item_type": "scene", "mode": "bracket", "size": 8, "pool": gin.H{"source": "liked"}}, 400, "DUEL_POOL_TOO_SMALL"},
		{"empty pool", other, "POST", "/duels/sessions", liked, 400, "DUEL_POOL_TOO_SMALL"},
		{"session id", viewer, "GET", "/duels/sessions/12", nil, 400, "VALIDATION_ERROR"},
		{"session of another", other, "GET", session, nil, 404, "DUEL_SESSION_NOT_FOUND"},
		{"answer in the session of another", other, "POST", session + "/results", answer, 404, "DUEL_SESSION_NOT_FOUND"},
		{"unknown answer", viewer, "POST", session + "/results", gin.H{"client_id": uuid.New(), "left_id": left, "right_id": right, "result": "both"}, 400, "VALIDATION_ERROR"},
		{"nothing to undo", viewer, "POST", session + "/undo", gin.H{"duel_id": 999999999}, 404, "DUEL_NOTHING_TO_UNDO"},
		{"rank of a word", viewer, "GET", "/duels/rank/scene/first", nil, 400, "VALIDATION_ERROR"},
		{"rank of zero", viewer, "GET", "/duels/rank/scene/0", nil, 400, "VALIDATION_ERROR"},
		{"stars that are no number", viewer, "GET", "/duels/ranking/scene/ratings?min=low", nil, 400, "VALIDATION_ERROR"},
		{"stars for markers", viewer, "GET", "/duels/ranking/marker/ratings", nil, 400, "VALIDATION_ERROR"},
		{"setting out of bounds", admin, "PUT", "/admin/duel-settings", gin.H{"max_pool_items": 9}, 400, "VALIDATION_ERROR"},
	})

	api.ok(t, viewer, 204, "DELETE", session, nil)
	if a := api.call(viewer, "GET", session, nil); a.code != 404 {
		t.Fatalf("deleted session = %d %s", a.code, a.raw)
	}
	if a := api.ok(t, viewer, 200, "GET", "/duels/sessions", nil); a.raw != `{"sessions":[]}` {
		t.Fatalf("sessions = %s", a.raw)
	}

	// Turned off: said by the configuration, refused by the routes; the refused change above did nothing
	api.ok(t, admin, 200, "PUT", "/admin/duel-settings", gin.H{"duels_enabled": false}).want(t, map[string]any{
		"settings.duels_enabled": false, "settings.tier_lists_enabled": true, "settings.max_pool_items": float64(data.DefaultDuelSettings().MaxPoolItems),
		"defaults.duels_enabled": true, "bounds.max_pool_items.min": 10.0,
	})
	api.ok(t, viewer, 200, "GET", "/duels/config", nil).want(t, map[string]any{"duels_enabled": false})
	if a := api.call(viewer, "POST", "/duels/sessions", liked); a.code != 403 {
		t.Fatalf("start when turned off = %d %s", a.code, a.raw)
	}
}

func TestDuelAPI_Tournament(t *testing.T) {
	f, api := newRankingAPI(t)
	viewer := f.viewer(t, "champion", core.PermScenesView, core.PermDuelsUse)
	ids := f.likedScenes(t, viewer, 9)
	started := api.ok(t, viewer, 201, "POST", "/duels/sessions", gin.H{"item_type": "scene", "mode": "bracket", "size": 8, "pool": gin.H{"source": "liked"}})
	entrants := started.ids("id", "bracket", "items")
	if len(entrants) != 8 || len(started.get("bracket", "winners").([]any)) != 7 {
		t.Fatalf("bracket = %s", started.raw)
	}
	for _, id := range entrants {
		if !slices.Contains(ids, id) {
			t.Fatalf("entrant %d is not in the pool", id)
		}
	}
	session := "/duels/sessions/" + started.str("uuid")
	for match := range 7 {
		next := api.ok(t, viewer, 200, "POST", session+"/next", gin.H{"count": 1})
		if next.get("pairs", 0, "match") != float64(match) {
			t.Fatalf("match %d = %s", match, next.raw)
		}
		left := next.id("pairs", 0, "left", "id")
		result := api.ok(t, viewer, 200, "POST", session+"/results", gin.H{"client_id": uuid.New(), "left_id": left, "right_id": next.id("pairs", 0, "right", "id"), "result": "left"})
		if got := result.get("winners").([]any)[match]; got != float64(left) {
			t.Fatalf("winner of the match %d = %v, want %d", match, got, left)
		}
		if finished := result.get("finished_at") != nil; finished != (match == 6) {
			t.Fatalf("after the match %d: finished = %v", match, finished)
		}
	}
	if next := api.ok(t, viewer, 200, "POST", session+"/next", gin.H{"count": 1}); len(next.get("pairs").([]any)) != 0 {
		t.Fatalf("a pair after the final: %s", next.raw)
	}
}

func TestTierListAPI(t *testing.T) {
	f, api := newRankingAPI(t)
	perms := []string{core.PermScenesView, core.PermTierListsView, core.PermTierListsCreate, core.PermPlaylistsCreate}
	owner := f.viewer(t, "owner", append(perms, core.PermTierListsShare, core.PermTierListsPublish)...)
	other := f.viewer(t, "other", perms...)
	moderator := f.viewer(t, "moderator", core.PermScenesView, core.PermTierListsView, core.PermTierListsModerate)
	ids := f.likedScenes(t, owner, 3)

	created := api.ok(t, owner, 201, "POST", "/tier-lists", gin.H{"item_type": "scene", "name": " Mine ", "item_ids": ids[:2]})
	created.want(t, map[string]any{"name": "Mine", "visibility": "private", "mine": true, "item_type": "scene", "unavailable": 0.0})
	if !sameIDs(created.ids("id", "items"), ids[:2]) || created.str("items", 0, "tier") != "" {
		t.Fatalf("created = %s", created.raw)
	}
	list := "/tier-lists/" + created.str("uuid")

	added := api.ok(t, owner, 200, "POST", list+"/items", gin.H{"item_ids": ids})
	added.want(t, map[string]any{"added": 1.0, "skipped": 2.0})
	moved := api.ok(t, owner, 200, "POST", list+"/items/move", gin.H{"item_ids": []uint{ids[2], ids[0]}, "tier": "s"})
	if !slices.Equal(moved.ids("id", "items"), []uint{ids[2], ids[0], ids[1]}) || moved.str("items", 1, "tier") != "s" || moved.str("items", 2, "tier") != "" || moved.get("items", 0, "manual") != true {
		t.Fatalf("moved = %s", moved.raw)
	}
	api.ok(t, owner, 200, "POST", list+"/items/unpin", gin.H{"item_ids": []uint{ids[2]}})
	api.ok(t, owner, 200, "POST", list+"/items/remove", gin.H{"item_ids": []uint{ids[1]}})
	got := api.ok(t, owner, 200, "GET", list, nil)
	if !slices.Equal(got.ids("id", "items"), []uint{ids[2], ids[0]}) || got.get("items", 0, "manual") != false || got.get("items", 1, "manual") != true {
		t.Fatalf("list = %s", got.raw)
	}

	// The name on the current version; then on the version before
	version := got.get("version")
	api.ok(t, owner, 200, "PUT", list, gin.H{"expected_version": version, "name": "Best", "visibility": "public"}).want(t, map[string]any{"name": "Best", "visibility": "public"})
	conflict := refused{"an old version", owner, "PUT", list, gin.H{"expected_version": version, "name": "Old"}, 409, "TIER_LIST_VERSION_CONFLICT"}

	// Public: seen, copied and compared by somebody else, not changed
	seen := api.ok(t, other, 200, "GET", list, nil)
	seen.want(t, map[string]any{"mine": false, "name": "Best"})
	if seen.id("owner", "id") != owner.UserID {
		t.Fatalf("owner = %s", seen.raw)
	}
	mine := api.ok(t, owner, 200, "GET", "/tier-lists", nil)
	if mine.id("total") != 1 || mine.str("lists", 0, "uuid") != created.str("uuid") || mine.id("lists", 0, "item_count") != 2 {
		t.Fatalf("my lists = %s", mine.raw)
	}
	if theirs := api.ok(t, other, 200, "GET", fmt.Sprintf("/tier-lists?scope=others&user_id=%d", owner.UserID), nil); theirs.id("total") != 1 {
		t.Fatalf("lists of the owner = %s", theirs.raw)
	}
	duplicate := api.ok(t, other, 201, "POST", list+"/duplicate", gin.H{"name": "Copy"})
	duplicate.want(t, map[string]any{"name": "Copy", "mine": true, "visibility": "private"})
	copied := "/tier-lists/" + duplicate.str("uuid")
	compared := api.ok(t, other, 200, "GET", copied+"/compare/"+created.str("uuid"), nil)
	compared.want(t, map[string]any{"agreement": 100.0, "only_list": 0.0, "only_other": 0.0, "list.mine": true, "other.mine": false})

	playlist := api.ok(t, owner, 201, "POST", list+"/playlist", gin.H{"tiers": []string{"s"}, "name": "From S"})
	playlist.want(t, map[string]any{"name": "From S"})
	var items int64
	f.db.Raw(`SELECT count(*) FROM playlist_scenes ps JOIN playlists p ON p.id = ps.playlist_id WHERE p.uuid = ?`, playlist.str("uuid")).Scan(&items)
	if items != 2 {
		t.Fatalf("%d scenes in the playlist, want 2", items)
	}

	// Everything of the pool goes, on the preview only
	pool := api.ok(t, owner, 201, "POST", "/tier-lists", gin.H{"item_type": "scene", "name": "Pool", "pool": gin.H{"source": "liked"}})
	refresh := "/tier-lists/" + pool.str("uuid") + "/refresh"
	preview := api.ok(t, owner, 200, "GET", refresh, nil)
	preview.want(t, map[string]any{"applied": false})
	if len(preview.ids("from", "moves")) != 3 || preview.str("hash") == "" {
		t.Fatalf("preview = %s", preview.raw)
	}
	api.ok(t, owner, 200, "POST", refresh, gin.H{"hash": preview.str("hash")}).want(t, map[string]any{"applied": true})

	api.checkRefused(t, []refused{
		conflict,
		{"signed out", nil, "GET", list, nil, 401, "User not authenticated"},
		{"not allowed to see lists", f.viewer(t, "watcher", core.PermScenesView), "GET", list, nil, 403, "Insufficient permissions"},
		{"not allowed to make lists", moderator, "POST", "/tier-lists", gin.H{"item_type": "scene", "name": "x"}, 403, "Insufficient permissions"},
		{"a private list of another", owner, "GET", copied, nil, 404, "TIER_LIST_NOT_FOUND"},
		{"changing the list of another", other, "PUT", list, gin.H{"expected_version": 1, "name": "x"}, 404, "TIER_LIST_NOT_FOUND"},
		{"deleting the list of another", other, "DELETE", list, nil, 404, "TIER_LIST_NOT_FOUND"},
		{"sharing without the permission", other, "POST", "/tier-lists", gin.H{"item_type": "scene", "name": "x", "visibility": "friends"}, 403, "TIER_LIST_SHARE_FORBIDDEN"},
		{"moderating without the permission", other, "POST", list + "/unpublish", nil, 403, "Insufficient permissions"},
		{"no name", owner, "POST", "/tier-lists", gin.H{"item_type": "scene", "name": "  "}, 400, "VALIDATION_ERROR"},
		{"a refresh without its preview", owner, "POST", refresh, gin.H{}, 400, "VALIDATION_ERROR"},
		{"a refresh of another preview", owner, "POST", refresh, gin.H{"hash": "old"}, 409, "TIER_LIST_PLAN_CHANGED"},
		{"owner that is no number", owner, "GET", "/tier-lists?user_id=me", nil, 400, "VALIDATION_ERROR"},
		{"broken body", owner, "POST", list + "/items", `[`, 400, "invalid request body"},
	})

	api.ok(t, moderator, 204, "POST", list+"/unpublish", nil)
	if a := api.call(other, "GET", list, nil); a.code != 404 {
		t.Fatalf("list made private by a moderator = %d", a.code)
	}
	api.ok(t, owner, 204, "DELETE", list, nil)
	if a := api.call(owner, "GET", list, nil); a.code != 404 {
		t.Fatalf("deleted list = %d", a.code)
	}
}
