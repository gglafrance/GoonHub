package handler

import (
	"bytes"
	"context"
	"fmt"
	"image"
	"image/png"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"
	"time"

	"goonhub/internal/core"
	"goonhub/internal/data"

	"github.com/gin-gonic/gin"
	"go.uber.org/zap"
)

// tvLibrary finds the scenes of the fixture whose title holds the query of a rule.
type tvLibrary struct{ f *apiFixture }

func (l tvLibrary) GetMaxTotalHits() int64 { return 1000 }

func (l tvLibrary) SearchIDs(p data.SceneSearchParams) (*core.SearchIDsResult, error) {
	ids := []uint{}
	err := l.f.db.Raw("SELECT id FROM scenes WHERE stored_path LIKE ? AND title LIKE ?", "/"+l.f.prefix+"/%", "%"+p.Query+"%").Scan(&ids).Error
	return &core.SearchIDsResult{IDs: ids, Total: int64(len(ids))}, err
}

type tvWatches struct{ watched []uint }

func (w *tvWatches) RecordWatchKeepResume(_, sceneID uint, _ int) error {
	w.watched = append(w.watched, sceneID)
	return nil
}

type tvAPI struct {
	*apiFixture
	*apiRouter
	service *core.TVService
	watches *tvWatches
	admin   *core.UserAccess
	user    *core.UserAccess
}

func newTVAPI(t *testing.T) *tvAPI {
	f := newAPIFixture(t)
	clean := func() {
		f.db.Exec("DELETE FROM tv_channels")
		f.db.Exec("UPDATE tv_settings SET settings = '{}'")
	}
	clean()
	t.Cleanup(clean)
	for i := range 40 {
		// the files do not exist: the service only looks for them when a programme starts
		f.scene(t, fmt.Sprintf("tv %d", i), func(s *data.Scene) { s.Duration = 1200 + 10*i })
	}
	a := &tvAPI{apiFixture: f, watches: &tvWatches{}}
	a.service = core.NewTVService(core.TVServiceDeps{Repo: data.NewTVRepository(f.db), Search: tvLibrary{f}, History: a.watches, Logger: zap.NewNop()})
	h := NewTVHandler(a.service)
	a.apiRouter = newAPIRouter(func(g *gin.RouterGroup) { h.RegisterRoutes(g) })
	a.user = f.viewer(t, "user", core.PermTVWatch, core.PermScenesView, core.PermTVPersonal)
	a.admin = f.viewer(t, "admin", core.PermTVWatch, core.PermScenesView, core.PermTVManageChannels, core.PermTVManageSettings)
	// no gap between the programmes: something is always on
	a.ok(t, a.admin, 200, "PUT", "/admin/tv/settings", gin.H{"enabled": true, "personal_enabled": true, "max_personal_per_user": 1, "gap_seconds": 0}).
		want(t, map[string]any{"settings.enabled": true})
	return a
}

func (a *tvAPI) channel(t *testing.T, body gin.H) apiAnswer {
	t.Helper()
	return a.ok(t, a.admin, http.StatusCreated, "POST", "/admin/tv/channels", body)
}

func tvPath(prefix string, id uint, suffix string) string {
	return fmt.Sprintf("%s/%d%s", prefix, id, suffix)
}

func TestTVAPI_EditTheChannels(t *testing.T) {
	a := newTVAPI(t)
	const editor = "/admin/tv/channels"
	one := a.channel(t, gin.H{"name": "One", "description": "first"})
	copied := a.ok(t, a.admin, http.StatusCreated, "POST", tvPath(editor, one.id("id"), "/duplicate"), nil)
	if copied.id("id") == one.id("id") || copied.str("description") != "first" || copied.get("number") == one.get("number") {
		t.Fatalf("copy = %s of %s", copied.raw, one.raw)
	}
	a.ok(t, a.admin, 200, "PUT", tvPath(editor, one.id("id"), ""), gin.H{"name": "Uno"}).
		want(t, map[string]any{"name": "Uno", "description": "first", "number": one.get("number")})
	order := a.ok(t, a.admin, 200, "PUT", editor+"/order", gin.H{"ids": []uint{copied.id("id"), one.id("id")}, "renumber": true})
	if order.id("channels", 0, "id") != copied.id("id") || order.get("channels", 0, "number") != 1.0 || order.get("channels", 1, "number") != 2.0 {
		t.Fatalf("order = %s", order.raw)
	}

	// A preview changes nothing; its seed gives the schedule it showed
	before := a.ok(t, a.admin, 200, "GET", tvPath(editor, one.id("id"), "/schedule?hours=4"), nil)
	preview := a.ok(t, a.admin, 200, "POST", tvPath(editor, one.id("id"), "/preview"), gin.H{"rules": gin.H{"filters": gin.H{"query": "tv 1"}}})
	if preview.get("scenes") == 0.0 || preview.get("seed") == nil {
		t.Fatalf("preview = %s", preview.raw)
	}
	if after := a.ok(t, a.admin, 200, "GET", tvPath(editor, one.id("id"), "/schedule?hours=4"), nil); after.str("entries", 0, "title") != before.str("entries", 0, "title") {
		t.Fatal("a preview changed the schedule")
	}
	if got := a.ok(t, a.admin, 200, "POST", editor+"/preview", gin.H{"name": "New"}); got.get("scenes") != 40.0 {
		t.Fatalf("preview of a new channel = %s", got.raw)
	}

	a.ok(t, a.admin, http.StatusNoContent, "DELETE", tvPath(editor, copied.id("id"), ""), nil)
	a.checkRefused(t, []refused{
		{"deleted channel", a.admin, "GET", tvPath(editor, copied.id("id"), ""), nil, 404, "TV_CHANNEL_NOT_FOUND"},
		{"channel id", a.admin, "GET", editor + "/x", nil, 404, "TV_CHANNEL_NOT_FOUND"},
		{"body", a.admin, "POST", editor, "[", 400, "VALIDATION_ERROR"},
		{"settings", a.admin, "PUT", "/admin/tv/settings", gin.H{"horizon_hours": 9999}, 400, "VALIDATION_ERROR"},
		{"unknown template", a.admin, "POST", editor + "/from-template", gin.H{"template": "none"}, 400, "VALIDATION_ERROR"},
		{"editor for a user", a.user, "POST", editor, gin.H{"name": "x"}, 403, "Insufficient permissions"},
		{"order without a channel", a.admin, "PUT", editor + "/order", gin.H{"ids": []uint{}}, 400, "VALIDATION_ERROR"},
	})
	a.ok(t, a.admin, http.StatusAccepted, "POST", "/admin/tv/regenerate", nil)
}

func TestTVAPI_Watch(t *testing.T) {
	a := newTVAPI(t)
	open := a.channel(t, gin.H{"name": "Open"})
	a.channel(t, gin.H{"name": "Mods", "audience": "roles", "roles": []string{"moderator"}})
	a.service.Tick(context.Background())
	// The programme on air started a while ago: a clock set back a little does not put it to come
	if err := a.db.Exec(`UPDATE tv_programmes SET starts_at = starts_at - interval '5 minutes'
		WHERE id = (SELECT id FROM tv_programmes WHERE channel_id = ? AND ends_at > starts_at ORDER BY starts_at LIMIT 1)`, open.id("id")).Error; err != nil {
		t.Fatal(err)
	}

	on := a.ok(t, a.user, 200, "GET", "/tv/channels", nil)
	if on.str("channels", 0, "name") != "Open" || on.get("channels", 1) != nil {
		t.Fatalf("channels = %s", on.raw)
	}
	tune := a.ok(t, a.user, 200, "GET", tvPath("/tv/channels", open.id("id"), ""), nil)
	scene := tune.id("programmes", 0, "scene_id")
	if scene == 0 || scene != on.id("channels", 0, "now", "scene_id") {
		t.Fatalf("tuned to %s, on now %s", tune.raw, on.raw)
	}
	from := time.Now().UTC().Truncate(time.Second)
	guide := a.ok(t, a.user, 200, "GET", "/tv/guide?hours=2&from="+url.QueryEscape(from.Format(time.RFC3339)), nil)
	if guide.str("channels", 0, "name") != "Open" && guide.str("channels", 0, "channel", "name") != "Open" {
		t.Fatalf("guide = %s", guide.raw)
	}

	watch := tvPath("/tv/channels", open.id("id"), "/watch")
	a.ok(t, a.user, 200, "POST", watch, gin.H{"scene_id": scene, "duration": 30}).want(t, map[string]any{"recorded": true})
	if len(a.watches.watched) != 1 || a.watches.watched[0] != scene {
		t.Fatalf("watched = %v, want %d", a.watches.watched, scene)
	}
	beat := tvPath("/tv/channels", open.id("id"), "/heartbeat")
	a.ok(t, a.user, 200, "POST", beat, gin.H{"tab_id": "tab"})
	a.ok(t, a.user, http.StatusNoContent, "POST", "/tv/leave", gin.H{"tab_id": "tab"})
	a.checkRefused(t, []refused{
		{"a scene that was not on", a.user, "POST", watch, gin.H{"scene_id": 999999999, "duration": 30}, 400, "VALIDATION_ERROR"},
		{"no tab", a.user, "POST", beat, gin.H{}, 400, "VALIDATION_ERROR"},
		{"date of the guide", a.user, "GET", "/tv/guide?from=yesterday", nil, 400, "VALIDATION_ERROR"},
		{"channel id", a.user, "GET", "/tv/channels/0", nil, 404, "TV_CHANNEL_NOT_FOUND"},
		{"nobody", nil, "GET", "/tv/channels", nil, 401, "User not authenticated"},
	})
}

// A personal channel belongs to its user: nobody else sees nor changes it.
func TestTVAPI_PersonalChannels(t *testing.T) {
	a := newTVAPI(t)
	const mine = "/tv/personal/channels"
	other := a.viewer(t, "other", core.PermTVWatch, core.PermScenesView, core.PermTVPersonal)
	instance := a.channel(t, gin.H{"name": "Instance"})
	own := a.ok(t, a.user, http.StatusCreated, "POST", mine, gin.H{"name": "Own"})
	a.checkRefused(t, []refused{
		{"one too many", a.user, "POST", mine, gin.H{"name": "Two"}, 400, "TV_CHANNEL_LIMIT"},
		{"channel of the instance", a.user, "PUT", tvPath(mine, instance.id("id"), ""), gin.H{"name": "x"}, 404, "TV_CHANNEL_NOT_FOUND"},
		{"channel of another user", other, "DELETE", tvPath(mine, own.id("id"), ""), nil, 404, "TV_CHANNEL_NOT_FOUND"},
		{"watched by another user", other, "GET", tvPath("/tv/channels", own.id("id"), ""), nil, 404, "TV_CHANNEL_NOT_FOUND"},
		{"by the administrators", a.admin, "GET", tvPath("/admin/tv/channels", own.id("id"), ""), nil, 404, "TV_CHANNEL_NOT_FOUND"},
	})
	list := a.ok(t, a.user, 200, "GET", mine, nil)
	list.want(t, map[string]any{"max_channels": 1.0, "roles": []any{}})
	if ids := list.ids("id", "channels"); !sameIDs(ids, []uint{own.id("id")}) {
		t.Fatalf("own channels = %v", ids)
	}
	a.ok(t, a.user, http.StatusNoContent, "DELETE", tvPath(mine, own.id("id"), ""), nil)
}

func TestTVAPI_Logo(t *testing.T) {
	a := newTVAPI(t)
	ch := a.channel(t, gin.H{"name": "One"})
	editor, shown := tvPath("/admin/tv/channels", ch.id("id"), "/logo"), tvPath("/tv/channels", ch.id("id"), "/logo")
	send := func(content []byte) *httptest.ResponseRecorder {
		var body bytes.Buffer
		form := multipart.NewWriter(&body)
		part, err := form.CreateFormFile("image", "logo.png")
		if err != nil {
			t.Fatal(err)
		}
		_, _ = part.Write(content)
		_ = form.Close()
		a.access = a.admin
		req := httptest.NewRequest(http.MethodPost, editor, &body)
		req.Header.Set("Content-Type", form.FormDataContentType())
		rec := httptest.NewRecorder()
		a.engine.ServeHTTP(rec, req)
		return rec
	}
	var picture bytes.Buffer
	if err := png.Encode(&picture, image.NewRGBA(image.Rect(0, 0, 300, 200))); err != nil {
		t.Fatal(err)
	}
	if rec := send([]byte("<svg onload=alert(1)>")); rec.Code != http.StatusBadRequest {
		t.Fatalf("a text as a logo = %d %s", rec.Code, rec.Body)
	}
	if rec := send(make([]byte, core.TVLogoMaxBytes+1)); rec.Code != http.StatusBadRequest {
		t.Fatalf("a large logo = %d %s", rec.Code, rec.Body)
	}
	if rec := send(picture.Bytes()); rec.Code != http.StatusOK || parseAnswer(rec).get("logo_version") == 0.0 {
		t.Fatalf("logo = %d %s", rec.Code, rec.Body)
	}
	a.access = a.user
	rec := httptest.NewRecorder()
	a.engine.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, shown, nil))
	if rec.Code != http.StatusOK || rec.Header().Get("Content-Type") != "image/jpeg" || rec.Header().Get("X-Content-Type-Options") != "nosniff" {
		t.Fatalf("logo served = %d %v", rec.Code, rec.Header())
	}
	a.ok(t, a.admin, 200, "DELETE", editor, nil).want(t, map[string]any{"logo_version": 0.0})
	if got := a.call(a.user, "GET", shown, nil); got.code != http.StatusNotFound {
		t.Fatalf("a deleted logo = %d", got.code)
	}
}
