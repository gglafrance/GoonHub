package handler

import (
	"encoding/json"
	"net/http"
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

// newPlaylistSocialHandlerForTest serves the sharing routes as user 2, a regular user (they see
// other users' playlists, share, like and duplicate, but do not publish).
func newPlaylistSocialHandlerForTest(t *testing.T) (*gin.Engine, *mocks.MockPlaylistRepository) {
	t.Helper()
	gin.SetMode(gin.TestMode)
	ctrl := gomock.NewController(t)
	repo := mocks.NewMockPlaylistRepository(ctrl)
	svc := core.NewPlaylistService(repo, mocks.NewMockSceneRepository(ctrl), mocks.NewMockTagRepository(ctrl),
		mocks.NewMockSocialRepository(ctrl), config.PlaylistsConfig{MaxMarkers: 100, MarkerDefaultDuration: 20}, zap.NewNop())
	allowPlaylistCollabReads(repo)
	h := NewPlaylistHandler(svc, 100)
	r := gin.New()
	r.Use(func(c *gin.Context) {
		c.Set("user", &core.UserPayload{UserID: 2, Username: "u2", Role: "user"})
		middleware.SetAccess(c, core.NewUserAccess(2, "user", false, core.PermScenesView, core.PermPlaylistsCreate,
			core.PermPlaylistsEdit, core.PermPlaylistsPublic, core.PermPlaylistsShare, core.PermPlaylistsDuplicate))
		c.Next()
	})
	r.GET("/playlists", h.List)
	r.POST("/playlists", h.Create)
	r.POST("/playlists/:uuid/duplicate", h.Duplicate)
	r.GET("/playlists/:uuid/shares", h.GetShares)
	r.PUT("/playlists/:uuid/shares", h.SetShares)
	r.POST("/playlists/:uuid/unpublish", h.Unpublish)
	return r, repo
}

func TestPlaylistSocialHandler_Duplicate(t *testing.T) {
	r, repo := newPlaylistSocialHandlerForTest(t)
	src := &data.Playlist{ID: 7, UUID: uuid.New(), UserID: 1, Name: "Mix", Visibility: "public", Kind: data.PlaylistKindScenes}
	repo.EXPECT().GetByUUID(src.UUID.String()).Return(src, nil)
	repo.EXPECT().Duplicate(uint(7), gomock.Any(), nil).DoAndReturn(func(_ uint, dst *data.Playlist, _ []uint) error {
		dst.UUID = uuid.New()
		return nil
	})
	w := doPlaylistRequest(r, http.MethodPost, "/playlists/"+src.UUID.String()+"/duplicate", ``)
	if w.Code != http.StatusCreated {
		t.Fatalf("duplicate: %d %s", w.Code, w.Body.String())
	}
	var body struct {
		Name string `json:"name"`
		Kind string `json:"kind"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &body); err != nil || body.Name != "Mix (copy)" || body.Kind != "scenes" {
		t.Fatalf("body = %s (%v)", w.Body.String(), err)
	}
}

func TestPlaylistSocialHandler_CreatePublicNeedsPublish(t *testing.T) {
	r, _ := newPlaylistSocialHandlerForTest(t)
	w := doPlaylistRequest(r, http.MethodPost, "/playlists", `{"name":"x","visibility":"public"}`)
	if w.Code != http.StatusForbidden {
		t.Fatalf("create public: %d %s", w.Code, w.Body.String())
	}
}

func TestPlaylistSocialHandler_ListBadScope(t *testing.T) {
	r, _ := newPlaylistSocialHandlerForTest(t)
	if w := doPlaylistRequest(r, http.MethodGet, "/playlists?owner=nobody", ``); w.Code != http.StatusBadRequest {
		t.Fatalf("bad scope: %d %s", w.Code, w.Body.String())
	}
}

func TestPlaylistSocialHandler_ListUserScope(t *testing.T) {
	r, repo := newPlaylistSocialHandlerForTest(t)
	repo.EXPECT().List(gomock.Any()).DoAndReturn(func(p data.PlaylistListParams) ([]data.Playlist, int64, error) {
		if p.Owner != data.PlaylistScopeUser || p.OwnerID != 5 || p.UserID != 2 || !p.CanViewOthers {
			t.Fatalf("params = %+v", p)
		}
		return nil, 0, nil
	})
	if w := doPlaylistRequest(r, http.MethodGet, "/playlists?owner=user&user_id=5", ``); w.Code != http.StatusOK {
		t.Fatalf("user scope: %d %s", w.Code, w.Body.String())
	}
}

func TestPlaylistSocialHandler_Shares(t *testing.T) {
	r, repo := newPlaylistSocialHandlerForTest(t)
	own := &data.Playlist{ID: 4, UUID: uuid.New(), UserID: 2, Name: "Mine", Visibility: "private"}
	repo.EXPECT().GetByUUID(own.UUID.String()).Return(own, nil)
	repo.EXPECT().ListUserShares(uint(4)).Return([]data.PlaylistShareUser{{ID: 9, Username: "zed"}}, nil)
	w := doPlaylistRequest(r, http.MethodGet, "/playlists/"+own.UUID.String()+"/shares", ``)
	if w.Code != http.StatusOK {
		t.Fatalf("shares: %d %s", w.Code, w.Body.String())
	}
	var body struct {
		Data []struct {
			ID       uint   `json:"id"`
			Username string `json:"username"`
		} `json:"data"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &body); err != nil || len(body.Data) != 1 || body.Data[0].Username != "zed" {
		t.Fatalf("body = %s (%v)", w.Body.String(), err)
	}
	if w := doPlaylistRequest(r, http.MethodPut, "/playlists/"+own.UUID.String()+"/shares", `{}`); w.Code != http.StatusBadRequest {
		t.Fatalf("missing user_ids: %d", w.Code)
	}
}

func TestPlaylistSocialHandler_Unpublish(t *testing.T) {
	r, repo := newPlaylistSocialHandlerForTest(t)
	p := &data.Playlist{ID: 4, UUID: uuid.New(), UserID: 1, Name: "Theirs", Visibility: "public"}
	repo.EXPECT().GetByUUID(p.UUID.String()).Return(p, nil)
	repo.EXPECT().Update(gomock.Any()).Return(nil)
	w := doPlaylistRequest(r, http.MethodPost, "/playlists/"+p.UUID.String()+"/unpublish", ``)
	if w.Code != http.StatusOK {
		t.Fatalf("unpublish: %d %s", w.Code, w.Body.String())
	}
	if w := doPlaylistRequest(r, http.MethodPost, "/playlists/bad/unpublish", ``); w.Code != http.StatusBadRequest {
		t.Fatalf("bad uuid: %d", w.Code)
	}
}
