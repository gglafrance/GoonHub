package handler

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"go.uber.org/mock/gomock"
	"go.uber.org/zap"
	"gorm.io/gorm"

	"goonhub/internal/api/middleware"
	"goonhub/internal/core"
	"goonhub/internal/data"
	"goonhub/internal/mocks"
)

func newMosaicTestRouter(t *testing.T, userID uint) (*gin.Engine, *mocks.MockMosaicRepository) {
	t.Helper()
	gin.SetMode(gin.TestMode)
	repo := mocks.NewMockMosaicRepository(gomock.NewController(t))
	h := NewMosaicHandler(core.NewMosaicService(repo, core.NewEventBus(zap.NewNop()), 20, zap.NewNop()))
	access := core.NewUserAccess(userID, "user", false, core.PermScenesView, core.PermMosaicUse, core.PermMosaicSave)
	r := gin.New()
	r.Use(func(c *gin.Context) {
		middleware.SetAccess(c, access)
		c.Next()
	})
	r.GET("/mosaics", h.List)
	r.POST("/mosaics", h.Create)
	r.GET("/mosaics/:uuid", h.Get)
	r.PUT("/mosaics/:uuid", h.Update)
	r.DELETE("/mosaics/:uuid", h.Delete)
	r.POST("/mosaics/:uuid/tiles", h.AddTiles)
	r.POST("/mosaics/:uuid/tiles/remove", h.RemoveTiles)
	r.POST("/mosaics/:uuid/duplicate", h.Duplicate)
	r.POST("/mosaics/:uuid/opened", h.Opened)
	return r, repo
}

func doMosaic(r *gin.Engine, method, path, body string) *httptest.ResponseRecorder {
	w := httptest.NewRecorder()
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	r.ServeHTTP(w, req)
	return w
}

func mosaicFixture(userID uint, tiles ...data.MosaicTile) *data.UserMosaic {
	return &data.UserMosaic{
		ID: 1, UUID: uuid.New(), UserID: userID, Name: "Mine", Tiles: tiles,
		MasterVolume: 100, FocusIndex: -1, Version: 2, LastUsedAt: time.Now(),
	}
}

func TestMosaicHandler_CreateAndList(t *testing.T) {
	r, repo := newMosaicTestRouter(t, 3)
	repo.EXPECT().LiveSceneDurations(gomock.Any()).Return(map[uint]int{12: 600}, nil).AnyTimes()
	repo.EXPECT().VisibleMarkerScenes(uint(3), gomock.Any()).Return(map[uint]uint{56: 40}, nil).AnyTimes()
	repo.EXPECT().Create(gomock.Any(), 20).DoAndReturn(func(m *data.UserMosaic, _ int) error {
		m.UUID = uuid.New()
		m.Version = 1
		return nil
	})
	w := doMosaic(r, http.MethodPost, "/mosaics", `{"name":"Evening","tiles":[{"kind":"scene","scene_id":12},{"kind":"marker","marker_id":56}]}`)
	if w.Code != http.StatusCreated {
		t.Fatalf("create = %d %s", w.Code, w.Body.String())
	}
	var created struct {
		Name  string `json:"name"`
		Tiles []struct {
			Kind           string `json:"kind"`
			Key            string `json:"key"`
			Muted          bool   `json:"muted"`
			PreviewSceneID uint   `json:"preview_scene_id"`
		} `json:"tiles"`
		Version int64 `json:"version"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &created); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if created.Name != "Evening" || len(created.Tiles) != 2 || created.Tiles[0].Key != "s12" ||
		created.Tiles[1].Key != "m56" || created.Tiles[1].PreviewSceneID != 40 || !created.Tiles[1].Muted || created.Version != 1 {
		t.Fatalf("created = %s", w.Body.String())
	}
	if !strings.Contains(w.Body.String(), `"layout":"smart"`) {
		t.Fatalf("default layout missing in %s", w.Body.String())
	}
	// No file information in a mosaic payload
	for _, field := range []string{"stored_path", "size", "video_codec", "user_id"} {
		if strings.Contains(w.Body.String(), `"`+field+`"`) {
			t.Fatalf("%s in %s", field, w.Body.String())
		}
	}

	repo.EXPECT().List(uint(3)).Return([]data.UserMosaic{*mosaicFixture(3)}, nil)
	w = doMosaic(r, http.MethodGet, "/mosaics", "")
	if w.Code != http.StatusOK || !strings.Contains(w.Body.String(), `"max_per_user":20`) || !strings.Contains(w.Body.String(), `"max_tiles":9`) {
		t.Fatalf("list = %d %s", w.Code, w.Body.String())
	}
}

func TestMosaicHandler_UpdateConflict(t *testing.T) {
	r, repo := newMosaicTestRouter(t, 3)
	m := mosaicFixture(3)
	repo.EXPECT().Get(uint(3), m.UUID).Return(m, nil)
	w := doMosaic(r, http.MethodPut, "/mosaics/"+m.UUID.String(), `{"expected_version":1,"name":"x"}`)
	if w.Code != http.StatusConflict || !strings.Contains(w.Body.String(), "MOSAIC_VERSION_CONFLICT") {
		t.Fatalf("stale update = %d %s", w.Code, w.Body.String())
	}
}

func TestMosaicHandler_AddFullAndNotFound(t *testing.T) {
	r, repo := newMosaicTestRouter(t, 3)
	var tiles []data.MosaicTile
	for i := 1; i <= core.MosaicMaxTiles; i++ {
		tiles = append(tiles, data.MosaicTile{Kind: data.MosaicTileScene, SceneID: uint(i), Volume: 100})
	}
	m := mosaicFixture(3, tiles...)
	repo.EXPECT().Get(uint(3), m.UUID).Return(m, nil)
	repo.EXPECT().LiveSceneDurations(gomock.Any()).Return(map[uint]int{99: 60}, nil)
	repo.EXPECT().Mutate(uint(3), m.UUID, gomock.Any()).DoAndReturn(func(_ uint, _ uuid.UUID, fn func(*data.UserMosaic) error) (*data.UserMosaic, error) {
		cp := *m
		if err := fn(&cp); err != nil {
			return nil, err
		}
		return &cp, nil
	})
	w := doMosaic(r, http.MethodPost, "/mosaics/"+m.UUID.String()+"/tiles", `{"tiles":[{"kind":"scene","scene_id":99}]}`)
	if w.Code != http.StatusBadRequest || !strings.Contains(w.Body.String(), "MOSAIC_FULL") {
		t.Fatalf("add to a full mosaic = %d %s", w.Code, w.Body.String())
	}

	other := uuid.New()
	repo.EXPECT().Get(uint(3), other).Return(nil, gorm.ErrRecordNotFound)
	if w := doMosaic(r, http.MethodGet, "/mosaics/"+other.String(), ""); w.Code != http.StatusNotFound {
		t.Fatalf("unknown mosaic = %d %s", w.Code, w.Body.String())
	}
	if w := doMosaic(r, http.MethodPost, "/mosaics/"+m.UUID.String()+"/tiles", `{"tiles":[]}`); w.Code != http.StatusBadRequest {
		t.Fatalf("empty add = %d %s", w.Code, w.Body.String())
	}
}

func TestMosaicHandler_DeleteAndOpened(t *testing.T) {
	r, repo := newMosaicTestRouter(t, 3)
	id := uuid.New()
	repo.EXPECT().Delete(uint(3), id).Return(true, nil)
	if w := doMosaic(r, http.MethodDelete, "/mosaics/"+id.String(), ""); w.Code != http.StatusNoContent {
		t.Fatalf("delete = %d %s", w.Code, w.Body.String())
	}
	repo.EXPECT().Touch(uint(3), id, gomock.Any()).Return(gorm.ErrRecordNotFound)
	if w := doMosaic(r, http.MethodPost, "/mosaics/"+id.String()+"/opened", ""); w.Code != http.StatusNotFound {
		t.Fatalf("opened unknown = %d %s", w.Code, w.Body.String())
	}
}

// mosaic:changed is personal: delivered to its user only, a broadcast is dropped.
func TestSSEMosaicEventIsTargeted(t *testing.T) {
	owner := core.NewUserAccess(3, "user", false, core.PermMosaicUse)
	other := core.NewUserAccess(4, "admin", true)
	event := core.SceneEvent{Type: core.MosaicChangedEvent, UserID: 3, Data: map[string]any{"uuid": "x"}}
	if got, ok := eventForUser(event, owner); !ok || got.Data == nil {
		t.Fatal("the owner did not get their event with its data")
	}
	if _, ok := eventForUser(event, other); ok {
		t.Fatal("another user (even a superuser) got the event")
	}
	if _, ok := eventForUser(core.SceneEvent{Type: core.MosaicChangedEvent}, other); ok {
		t.Fatal("a broadcast mosaic event was sent")
	}
}
