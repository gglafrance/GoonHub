package handler

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"go.uber.org/mock/gomock"
	"go.uber.org/zap"

	"goonhub/internal/api/middleware"
	"goonhub/internal/config"
	"goonhub/internal/core"
	"goonhub/internal/data"
	"goonhub/internal/mocks"
)

type stubSmartSearcher struct{ params data.SceneSearchParams }

func (s *stubSmartSearcher) SearchIDs(p data.SceneSearchParams) (*core.SearchIDsResult, error) {
	s.params = p
	return &core.SearchIDsResult{IDs: []uint{4}, Total: 9}, nil
}

func (s *stubSmartSearcher) GetMaxTotalHits() int64 { return 100000 }

func newSmartHandlerForTest(t *testing.T) (*gin.Engine, *mocks.MockPlaylistRepository, *stubSmartSearcher) {
	t.Helper()
	gin.SetMode(gin.TestMode)
	ctrl := gomock.NewController(t)
	repo := mocks.NewMockPlaylistRepository(ctrl)
	scenes := mocks.NewMockSceneRepository(ctrl)
	scenes.EXPECT().GetByIDs([]uint{4}).Return([]data.Scene{{ID: 4, Title: "Four", Size: 999, StoredPath: "/secret/4.mp4"}}, nil).AnyTimes()
	svc := core.NewPlaylistService(repo, scenes, mocks.NewMockTagRepository(ctrl), nil,
		config.PlaylistsConfig{MaxMarkers: 10, MarkerDefaultDuration: 20, SmartMaxItems: 100}, zap.NewNop())
	searcher := &stubSmartSearcher{}
	svc.SetSmartSearcher(searcher)
	allowPlaylistCollabReads(repo)
	h := NewPlaylistHandler(svc, 100)
	r := gin.New()
	r.Use(func(c *gin.Context) {
		c.Set("user", &core.UserPayload{UserID: 2, Username: "u2", Role: "user"})
		middleware.SetAccess(c, core.NewUserAccess(2, "user", false, core.PermScenesView, core.PermPlaylistsCreate,
			core.PermPlaylistsEdit, core.PermPlaylistsSmart))
		c.Next()
	})
	r.POST("/playlists/smart/preview", h.PreviewSmart)
	r.PUT("/playlists/:uuid/smart", h.UpdateSmart)
	return r, repo, searcher
}

func TestSmartHandler_Preview(t *testing.T) {
	r, _, searcher := newSmartHandlerForTest(t)
	w := doPlaylistRequest(r, http.MethodPost, "/playlists/smart/preview", `{"filters":{"liked":true,"sort":"random"},"limit":5,"seed":77,"count":3}`)
	if w.Code != http.StatusOK {
		t.Fatalf("preview: %d %s", w.Code, w.Body.String())
	}
	var body struct {
		Count        int64            `json:"count"`
		TotalMatches int64            `json:"total_matches"`
		Scenes       []map[string]any `json:"scenes"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &body); err != nil || body.Count != 5 || body.TotalMatches != 9 || len(body.Scenes) != 1 {
		t.Fatalf("body = %s (%v)", w.Body.String(), err)
	}
	// No file information without the files:* permissions
	if strings.Contains(w.Body.String(), "secret") || body.Scenes[0]["size"] != nil {
		t.Fatalf("file information leaked: %s", w.Body.String())
	}
	if searcher.params.UserID != 2 || searcher.params.Seed != 77 || searcher.params.Liked == nil || !*searcher.params.Liked {
		t.Fatalf("params = %+v", searcher.params)
	}
	if w := doPlaylistRequest(r, http.MethodPost, "/playlists/smart/preview", `{"filters":{"min_size":10}}`); w.Code != http.StatusForbidden {
		t.Fatalf("size rules without files:view_size: %d", w.Code)
	}
}

func TestSmartHandler_Update(t *testing.T) {
	r, repo, _ := newSmartHandlerForTest(t)
	rules := data.Filters{}
	p := &data.Playlist{ID: 3, UUID: uuid.New(), UserID: 2, Name: "S", Visibility: "private", Kind: data.PlaylistKindSmart, SmartFilters: &rules}
	repo.EXPECT().GetByUUID(p.UUID.String()).Return(p, nil)
	repo.EXPECT().Update(gomock.Any()).Return(nil)
	w := doPlaylistRequest(r, http.MethodPut, "/playlists/"+p.UUID.String()+"/smart", `{"filters":{"query":"x"},"limit":10,"reshuffle":true}`)
	if w.Code != http.StatusOK || p.SmartFilters.Query != "x" || p.SmartLimit == nil || *p.SmartLimit != 10 || p.SmartSeed == 0 {
		t.Fatalf("update: %d %s %+v", w.Code, w.Body.String(), p)
	}
	if w := doPlaylistRequest(r, http.MethodPut, "/playlists/"+p.UUID.String()+"/smart", `not json`); w.Code != http.StatusBadRequest {
		t.Fatalf("bad body: %d", w.Code)
	}
}
