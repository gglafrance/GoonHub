package handler

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"go.uber.org/mock/gomock"
	"go.uber.org/zap"
	"gorm.io/gorm"

	"goonhub/internal/api/middleware"
	"goonhub/internal/core"
	"goonhub/internal/data"
	"goonhub/internal/mocks"
)

type watchLaterHandlerDeps struct {
	repo     *mocks.MockWatchLaterRepository
	scenes   *mocks.MockSceneRepository
	settings *mocks.MockUserSettingsRepository
	history  *mocks.MockWatchHistoryRepository
}

func newWatchLaterTestRouter(t *testing.T, access *core.UserAccess) (*gin.Engine, watchLaterHandlerDeps) {
	t.Helper()
	gin.SetMode(gin.TestMode)
	ctrl := gomock.NewController(t)
	deps := watchLaterHandlerDeps{
		repo:     mocks.NewMockWatchLaterRepository(ctrl),
		scenes:   mocks.NewMockSceneRepository(ctrl),
		settings: mocks.NewMockUserSettingsRepository(ctrl),
		history:  mocks.NewMockWatchHistoryRepository(ctrl),
	}
	svc := core.NewWatchLaterService(deps.repo, deps.scenes, deps.settings, core.NewEventBus(zap.NewNop()), 100, zap.NewNop())
	h := NewWatchLaterHandler(svc)
	history := NewWatchHistoryHandler(core.NewWatchHistoryService(deps.history, deps.scenes, nil, zap.NewNop()), nil)
	history.WatchLater = svc

	r := gin.New()
	r.Use(func(c *gin.Context) {
		middleware.SetAccess(c, access)
		c.Set("user", &core.UserPayload{UserID: access.UserID, Role: access.Role})
		c.Next()
	})
	r.GET("/watch-later", h.List)
	r.GET("/watch-later/ids", h.IDs)
	r.POST("/watch-later", h.Add)
	r.POST("/watch-later/remove", h.Remove)
	r.PUT("/watch-later/order", h.Reorder)
	r.DELETE("/watch-later", h.Clear)
	r.POST("/watch-later/markers/:markerId/watched", h.MarkerWatched)
	r.POST("/scenes/:id/watch", history.RecordWatch)
	return r, deps
}

func doWatchLater(r *gin.Engine, method, path, body string) *httptest.ResponseRecorder {
	w := httptest.NewRecorder()
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	r.ServeHTTP(w, req)
	return w
}

func watchLaterViewer(perms ...string) *core.UserAccess {
	return core.NewUserAccess(3, "user", false, append([]string{core.PermScenesView, core.PermWatchLaterUse}, perms...)...)
}

func TestWatchLaterHandler_MarkersNeedPermission(t *testing.T) {
	r, deps := newWatchLaterTestRouter(t, watchLaterViewer())
	if w := doWatchLater(r, http.MethodPost, "/watch-later", `{"marker_ids": [4]}`); w.Code != http.StatusForbidden {
		t.Fatalf("markers without watch_later:markers = %d %s", w.Code, w.Body.String())
	}
	// Lists and IDs leave the marker items out
	deps.repo.EXPECT().Refs(uint(3), false).Return([]uint{1}, []uint{}, nil)
	if w := doWatchLater(r, http.MethodGet, "/watch-later/ids", ""); w.Code != http.StatusOK ||
		!strings.Contains(w.Body.String(), `"scene_ids":[1]`) || !strings.Contains(w.Body.String(), `"count":1`) {
		t.Fatalf("ids = %d %s", w.Code, w.Body.String())
	}

	r, deps = newWatchLaterTestRouter(t, watchLaterViewer(core.PermWatchLaterMarkers))
	deps.settings.EXPECT().GetByUserID(uint(3)).Return(nil, gorm.ErrRecordNotFound)
	deps.repo.EXPECT().FilterVisibleMarkerIDs(uint(3), []uint{4}).Return([]uint{4}, nil)
	deps.repo.EXPECT().Add(uint(3), []data.WatchLaterRef{{MarkerID: 4}}, false, 100).Return(1, nil)
	if w := doWatchLater(r, http.MethodPost, "/watch-later", `{"marker_ids": [4]}`); w.Code != http.StatusOK ||
		!strings.Contains(w.Body.String(), `"changed":1`) {
		t.Fatalf("markers with the permission = %d %s", w.Code, w.Body.String())
	}
	// Bad requests
	if w := doWatchLater(r, http.MethodPost, "/watch-later", `{}`); w.Code != http.StatusBadRequest {
		t.Fatalf("empty add = %d", w.Code)
	}
	if w := doWatchLater(r, http.MethodPost, "/watch-later", `{"scene_ids": [1], "position": "middle"}`); w.Code != http.StatusBadRequest {
		t.Fatalf("bad position = %d", w.Code)
	}
	deps.repo.EXPECT().FilterLiveSceneIDs([]uint{9}).Return([]uint{}, nil)
	if w := doWatchLater(r, http.MethodPost, "/watch-later", `{"scene_ids": [9], "position": "top"}`); w.Code != http.StatusNotFound {
		t.Fatalf("trashed scene = %d", w.Code)
	}
}

func TestWatchLaterHandler_ListRedactsFiles(t *testing.T) {
	r, deps := newWatchLaterTestRouter(t, watchLaterViewer(core.PermWatchLaterMarkers))
	markerID, ts := uint(8), 12
	deps.repo.EXPECT().List(uint(3), true).Return([]data.WatchLaterRow{
		{ID: 1, SceneID: 5},
		{ID: 2, Position: 1, SceneID: 5, MarkerID: &markerID, Timestamp: &ts, Label: "Intro"},
	}, nil)
	deps.scenes.EXPECT().GetByIDs([]uint{5}).Return([]data.Scene{{ID: 5, Title: "Five", Size: 1234, StoredPath: "/media/five.mp4", VideoCodec: "h264"}}, nil)
	w := doWatchLater(r, http.MethodGet, "/watch-later", "")
	if w.Code != http.StatusOK {
		t.Fatalf("list = %d %s", w.Code, w.Body.String())
	}
	body := w.Body.String()
	for _, hidden := range []string{`"size"`, `"stored_path"`, `/media/five.mp4`, `"video_codec"`} {
		if strings.Contains(body, hidden) {
			t.Fatalf("list leaks %s: %s", hidden, body)
		}
	}
	var resp struct {
		Items []struct {
			ID     uint              `json:"id"`
			Kind   string            `json:"kind"`
			Scene  struct{ ID uint } `json:"scene"`
			Marker *struct {
				ID        uint `json:"id"`
				Timestamp int  `json:"timestamp"`
			} `json:"marker"`
		} `json:"items"`
		Count    int `json:"count"`
		MaxItems int `json:"max_items"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil {
		t.Fatalf("decode: %v", err)
	}
	items := resp.Items
	if len(items) != 2 || resp.Count != 2 || resp.MaxItems != 100 || items[0].Kind != "scene" ||
		items[0].Marker != nil || items[1].Kind != "marker" || items[1].Marker == nil ||
		items[1].Marker.Timestamp != 12 || items[1].Scene.ID != 5 {
		t.Fatalf("list = %s", body)
	}
}

func TestWatchLaterHandler_RemoveReorderClear(t *testing.T) {
	r, deps := newWatchLaterTestRouter(t, watchLaterViewer())
	deps.repo.EXPECT().RemoveItems(uint(3), []uint{7}).Return(int64(1), nil)
	deps.repo.EXPECT().Remove(uint(3), []data.WatchLaterRef{{SceneID: 2}}).Return(int64(0), nil)
	if w := doWatchLater(r, http.MethodPost, "/watch-later/remove", `{"item_ids": [7], "scene_ids": [2]}`); w.Code != http.StatusOK ||
		!strings.Contains(w.Body.String(), `"changed":1`) || !strings.Contains(w.Body.String(), `"skipped":1`) {
		t.Fatalf("remove = %d %s", w.Code, w.Body.String())
	}
	if w := doWatchLater(r, http.MethodPost, "/watch-later/remove", `{}`); w.Code != http.StatusBadRequest {
		t.Fatalf("empty remove = %d", w.Code)
	}
	deps.repo.EXPECT().Reorder(uint(3), []uint{3, 1}).Return(nil)
	if w := doWatchLater(r, http.MethodPut, "/watch-later/order", `{"item_ids": [3, 1]}`); w.Code != http.StatusNoContent {
		t.Fatalf("reorder = %d %s", w.Code, w.Body.String())
	}
	if w := doWatchLater(r, http.MethodPut, "/watch-later/order", `{}`); w.Code != http.StatusBadRequest {
		t.Fatalf("reorder without items = %d", w.Code)
	}
	deps.repo.EXPECT().ClearWatched(uint(3)).Return(int64(2), nil)
	if w := doWatchLater(r, http.MethodDelete, "/watch-later?watched_only=true", ""); w.Code != http.StatusOK ||
		!strings.Contains(w.Body.String(), `"removed":2`) {
		t.Fatalf("clear watched = %d %s", w.Code, w.Body.String())
	}
	deps.repo.EXPECT().Clear(uint(3)).Return(int64(0), nil)
	if w := doWatchLater(r, http.MethodDelete, "/watch-later", ""); w.Code != http.StatusOK {
		t.Fatalf("clear = %d", w.Code)
	}
	if w := doWatchLater(r, http.MethodPost, "/watch-later/markers/abc/watched", ""); w.Code != http.StatusBadRequest {
		t.Fatalf("bad marker id = %d", w.Code)
	}
	deps.settings.EXPECT().GetByUserID(uint(3)).Return(&data.UserSettings{WatchLaterAutoRemove: false}, nil)
	deps.repo.EXPECT().MarkWatched(uint(3), data.WatchLaterRef{MarkerID: 6}, gomock.Any()).Return(int64(1), nil)
	if w := doWatchLater(r, http.MethodPost, "/watch-later/markers/6/watched", ""); w.Code != http.StatusNoContent {
		t.Fatalf("marker watched = %d %s", w.Code, w.Body.String())
	}
}

// A completed watch removes the scene from the queue; a lobby watch (keep_resume) and an
// unfinished one do not touch it.
func TestRecordWatch_CompletedLeavesWatchLater(t *testing.T) {
	r, deps := newWatchLaterTestRouter(t, watchLaterViewer())
	deps.scenes.EXPECT().GetByID(uint(5)).Return(&data.Scene{ID: 5}, nil).AnyTimes()
	deps.history.EXPECT().RecordWatch(uint(3), uint(5), gomock.Any(), gomock.Any(), gomock.Any()).Return(nil).Times(2)
	deps.history.EXPECT().TryIncrementViewCount(uint(3), uint(5)).Return(false, nil).AnyTimes()
	deps.history.EXPECT().GetLastWatch(uint(3), uint(5)).Return(nil, gorm.ErrRecordNotFound)

	deps.settings.EXPECT().GetByUserID(uint(3)).Return(nil, gorm.ErrRecordNotFound)
	deps.repo.EXPECT().Remove(uint(3), []data.WatchLaterRef{{SceneID: 5}}).Return(int64(1), nil)
	if w := doWatchLater(r, http.MethodPost, "/scenes/5/watch", `{"duration": 60, "position": 600, "completed": true}`); w.Code != http.StatusOK {
		t.Fatalf("record completed = %d %s", w.Code, w.Body.String())
	}
	// keep_resume: the queue is left alone (no repository call expected)
	if w := doWatchLater(r, http.MethodPost, "/scenes/5/watch", `{"duration": 60, "position": 600, "completed": true, "keep_resume": true}`); w.Code != http.StatusOK {
		t.Fatalf("record keep resume = %d %s", w.Code, w.Body.String())
	}
}

// watch_later:changed is personal: delivered to its user only, a broadcast is dropped.
func TestSSEWatchLaterEventIsTargeted(t *testing.T) {
	owner := core.NewUserAccess(3, "user", false, core.PermWatchLaterUse)
	other := core.NewUserAccess(4, "admin", true)
	event := core.SceneEvent{Type: core.WatchLaterChangedEvent, UserID: 3}
	if _, ok := eventForUser(event, owner); !ok {
		t.Fatal("the owner did not get their event")
	}
	if _, ok := eventForUser(event, other); ok {
		t.Fatal("another user (even a superuser) got the event")
	}
	if _, ok := eventForUser(core.SceneEvent{Type: core.WatchLaterChangedEvent}, other); ok {
		t.Fatal("a broadcast watch_later event was sent")
	}
}
