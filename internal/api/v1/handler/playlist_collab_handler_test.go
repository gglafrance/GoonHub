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

// allowPlaylistCollabReads lets the playlist handler tests that are not about collaboration
// ignore the collaborator reads.
func allowPlaylistCollabReads(repo *mocks.MockPlaylistRepository) {
	repo.EXPECT().GetCollaborator(gomock.Any(), gomock.Any()).Return(nil, nil).AnyTimes()
	repo.EXPECT().ListCollaborators(gomock.Any()).Return(map[uint][]data.PlaylistCollaboratorRow{}, nil).AnyTimes()
	repo.EXPECT().PlaylistUsers(gomock.Any()).Return(map[uint]data.PlaylistUser{}, nil).AnyTimes()
}

// newCollabHandlerForTest serves the collaboration routes as user 2 with the given permissions.
func newCollabHandlerForTest(t *testing.T, perms ...string) (*gin.Engine, *mocks.MockPlaylistRepository) {
	t.Helper()
	gin.SetMode(gin.TestMode)
	ctrl := gomock.NewController(t)
	repo := mocks.NewMockPlaylistRepository(ctrl)
	svc := core.NewPlaylistService(repo, mocks.NewMockSceneRepository(ctrl), mocks.NewMockTagRepository(ctrl),
		nil, config.PlaylistsConfig{MaxMarkers: 100, MarkerDefaultDuration: 20}, zap.NewNop())
	h := NewPlaylistHandler(svc, 100)
	r := gin.New()
	r.Use(func(c *gin.Context) {
		c.Set("user", &core.UserPayload{UserID: 2, Username: "u2", Role: "user"})
		middleware.SetAccess(c, core.NewUserAccess(2, "user", false, perms...))
		c.Next()
	})
	r.GET("/playlists/invitations", h.ListInvitations)
	r.PUT("/playlists/:uuid/scenes/reorder", h.ReorderScenes)
	r.POST("/playlists/:uuid/collaborators", h.InviteCollaborator)
	r.PATCH("/playlists/:uuid/collaborators/:userId", h.SetCollaboratorRole)
	r.DELETE("/playlists/:uuid/collaborators/:userId", h.RemoveCollaborator)
	r.POST("/playlists/:uuid/invitation/accept", h.AcceptInvitation)
	r.POST("/playlists/:uuid/invitation/decline", h.DeclineInvitation)
	r.POST("/playlists/:uuid/leave", h.LeavePlaylist)
	return r, repo
}

func collabScenePlaylist(ownerID uint) *data.Playlist {
	return &data.Playlist{ID: 7, UUID: uuid.New(), UserID: ownerID, Name: "Shared", Visibility: "private",
		Kind: data.PlaylistKindScenes, User: data.User{ID: ownerID, Username: "owner"}}
}

func TestPlaylistCollabHandler_BadRequests(t *testing.T) {
	r, _ := newCollabHandlerForTest(t, core.PermPlaylistsInviteCollab, core.PermPlaylistsCollaborate)
	id := uuid.NewString()
	tests := []struct{ method, path, body string }{
		{http.MethodPost, "/playlists/not-a-uuid/collaborators", `{"user_id":3}`},
		{http.MethodPost, "/playlists/" + id + "/collaborators", `{}`},
		{http.MethodPatch, "/playlists/" + id + "/collaborators/abc", `{"role":"editor"}`},
		{http.MethodPatch, "/playlists/" + id + "/collaborators/3", `{}`},
		{http.MethodDelete, "/playlists/" + id + "/collaborators/0", ``},
		{http.MethodPost, "/playlists/nope/leave", ``},
	}
	for _, tt := range tests {
		if w := doPlaylistRequest(r, tt.method, tt.path, tt.body); w.Code != http.StatusBadRequest {
			t.Fatalf("%s %s %s: expected 400, got %d: %s", tt.method, tt.path, tt.body, w.Code, w.Body.String())
		}
	}
}

func TestPlaylistCollabHandler_ReorderVersionConflict(t *testing.T) {
	r, repo := newCollabHandlerForTest(t, core.PermPlaylistsCollaborate)
	p := collabScenePlaylist(1)
	repo.EXPECT().GetByUUID(p.UUID.String()).Return(p, nil)
	repo.EXPECT().GetCollaborator(uint(7), uint(2)).Return(&data.PlaylistCollaborator{PlaylistID: 7, UserID: 2,
		Role: data.PlaylistRoleEditor, Status: data.PlaylistCollaboratorAccepted}, nil)
	version := int64(4)
	repo.EXPECT().ReorderScenes(uint(7), []uint{2, 1}, &version).Return(data.ErrPlaylistVersionConflict)

	w := doPlaylistRequest(r, http.MethodPut, "/playlists/"+p.UUID.String()+"/scenes/reorder", `{"scene_ids":[2,1],"expected_version":4}`)
	if w.Code != http.StatusConflict {
		t.Fatalf("expected 409, got %d: %s", w.Code, w.Body.String())
	}
	var body struct {
		Code string `json:"code"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &body); err != nil || body.Code != "PLAYLIST_VERSION_CONFLICT" {
		t.Fatalf("expected PLAYLIST_VERSION_CONFLICT, got %s", w.Body.String())
	}
}

func TestPlaylistCollabHandler_AcceptAndLeave(t *testing.T) {
	r, repo := newCollabHandlerForTest(t, core.PermPlaylistsCollaborate)
	p := collabScenePlaylist(1)
	repo.EXPECT().GetByUUID(p.UUID.String()).Return(p, nil).Times(2)
	repo.EXPECT().AcceptCollaborator(uint(7), uint(2)).Return(true, nil)
	repo.EXPECT().ListCollaborators([]uint{7}).Return(map[uint][]data.PlaylistCollaboratorRow{7: {
		{PlaylistID: 7, UserID: 2, Username: "u2", Role: "editor", Status: "accepted"},
	}}, nil)
	w := doPlaylistRequest(r, http.MethodPost, "/playlists/"+p.UUID.String()+"/invitation/accept", ``)
	if w.Code != http.StatusOK {
		t.Fatalf("accept: expected 200, got %d: %s", w.Code, w.Body.String())
	}

	repo.EXPECT().GetCollaborator(uint(7), uint(2)).Return(&data.PlaylistCollaborator{PlaylistID: 7, UserID: 2,
		Role: data.PlaylistRoleEditor, Status: data.PlaylistCollaboratorAccepted}, nil)
	repo.EXPECT().DeleteCollaborator(uint(7), uint(2)).Return(true, nil)
	w = doPlaylistRequest(r, http.MethodPost, "/playlists/"+p.UUID.String()+"/leave", ``)
	if w.Code != http.StatusNoContent {
		t.Fatalf("leave: expected 204, got %d: %s", w.Code, w.Body.String())
	}
}

func TestPlaylistCollabHandler_DeclineWithoutInvitation(t *testing.T) {
	r, repo := newCollabHandlerForTest(t)
	p := collabScenePlaylist(1)
	repo.EXPECT().GetByUUID(p.UUID.String()).Return(p, nil)
	repo.EXPECT().GetCollaborator(uint(7), uint(2)).Return(nil, nil)
	w := doPlaylistRequest(r, http.MethodPost, "/playlists/"+p.UUID.String()+"/invitation/decline", ``)
	if w.Code != http.StatusNotFound {
		t.Fatalf("expected 404, got %d: %s", w.Code, w.Body.String())
	}
}

func TestPlaylistCollabHandler_ListInvitations(t *testing.T) {
	r, repo := newCollabHandlerForTest(t, core.PermPlaylistsCollaborate)
	inviter := uint(1)
	repo.EXPECT().ListInvitations(uint(2)).Return([]data.PlaylistInvitationRow{{
		PlaylistID: 7, PlaylistUUID: "u-1", PlaylistName: "Shared", PlaylistKind: "scenes", OwnerID: 1,
		OwnerUsername: "owner", InvitedBy: &inviter, InviterUsername: "owner", Role: "manager",
	}}, nil)
	w := doPlaylistRequest(r, http.MethodGet, "/playlists/invitations", ``)
	if w.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", w.Code, w.Body.String())
	}
	var body struct {
		Data []core.PlaylistInvitationInfo `json:"data"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if len(body.Data) != 1 || body.Data[0].Role != "manager" || body.Data[0].Inviter == nil || body.Data[0].Inviter.Username != "owner" {
		t.Fatalf("unexpected invitations %+v", body.Data)
	}
}

func TestPlaylistCollabHandler_EditorCannotChangeRoles(t *testing.T) {
	r, repo := newCollabHandlerForTest(t, core.PermPlaylistsCollaborate, core.PermPlaylistsInviteCollab)
	p := collabScenePlaylist(1)
	repo.EXPECT().GetByUUID(p.UUID.String()).Return(p, nil)
	repo.EXPECT().GetCollaborator(uint(7), uint(2)).Return(&data.PlaylistCollaborator{PlaylistID: 7, UserID: 2,
		Role: data.PlaylistRoleEditor, Status: data.PlaylistCollaboratorAccepted}, nil)
	w := doPlaylistRequest(r, http.MethodPatch, "/playlists/"+p.UUID.String()+"/collaborators/3", `{"role":"manager"}`)
	if w.Code != http.StatusForbidden {
		t.Fatalf("expected 403, got %d: %s", w.Code, w.Body.String())
	}
}
