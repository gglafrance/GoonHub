package handler

import (
	"net/http"
	"testing"

	"goonhub/internal/config"
	"goonhub/internal/core"
	"goonhub/internal/data"
	"goonhub/internal/mocks"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"go.uber.org/mock/gomock"
	"go.uber.org/zap"
	"gorm.io/gorm"
)

func newPlaylistTestRouter(t *testing.T, signedIn bool) (*gin.Engine, *mocks.MockPlaylistRepository) {
	t.Helper()
	ctrl := gomock.NewController(t)
	repo := mocks.NewMockPlaylistRepository(ctrl)
	allowPlaylistCollabReads(repo)
	h := NewPlaylistHandler(core.NewPlaylistService(repo, mocks.NewMockSceneRepository(ctrl), mocks.NewMockTagRepository(ctrl),
		nil, config.PlaylistsConfig{}, zap.NewNop()), 100)
	r := signedInRouter(signedIn)
	r.GET("/playlists", h.List)
	r.POST("/playlists", h.Create)
	r.POST("/playlists/smart/preview", h.PreviewSmart)
	p := r.Group("/playlists/:uuid")
	p.GET("", h.GetByUUID)
	p.PUT("", h.Update)
	p.DELETE("", h.Delete)
	p.POST("/scenes", h.AddScenes)
	p.DELETE("/scenes/:sceneId", h.RemoveScene)
	p.POST("/scenes/remove", h.RemoveScenes)
	p.PUT("/scenes/reorder", h.ReorderScenes)
	p.GET("/tags", h.GetTags)
	p.PUT("/tags", h.SetTags)
	p.POST("/like", h.ToggleLike)
	p.GET("/like", h.GetLikeStatus)
	p.GET("/progress", h.GetProgress)
	p.PUT("/progress", h.UpdateProgress)
	p.POST("/duplicate", h.Duplicate)
	p.GET("/shares", h.GetShares)
	p.PUT("/shares", h.SetShares)
	p.POST("/unpublish", h.Unpublish)
	p.PUT("/smart", h.UpdateSmart)
	return r, repo
}

// Every endpoint checks the user, then the playlist UUID, then the body, then the playlist.
func TestPlaylistEndpoints_InvalidRequests(t *testing.T) {
	anonymous, _ := newPlaylistTestRouter(t, false)
	r, repo := newPlaylistTestRouter(t, true)
	const badBody = `{"error":"Invalid request body"}`
	const noScenes = `{"error":"scene_ids is required"}`
	for _, ep := range []struct {
		method, sub string
		// badBody is the answer to an unreadable body ("" when the body is not read), body
		// a valid one
		badBody, body string
	}{
		{http.MethodGet, "", "", ""},
		{http.MethodPut, "", badBody, `{}`},
		{http.MethodDelete, "", "", ""},
		{http.MethodPost, "/scenes", noScenes, `{"scene_ids":[1]}`},
		{http.MethodDelete, "/scenes/3", "", ""},
		{http.MethodPost, "/scenes/remove", noScenes, `{"scene_ids":[1]}`},
		{http.MethodPut, "/scenes/reorder", noScenes, `{"scene_ids":[1]}`},
		{http.MethodGet, "/tags", "", ""},
		{http.MethodPut, "/tags", badBody, `{}`},
		{http.MethodPost, "/like", "", ""},
		{http.MethodGet, "/like", "", ""},
		{http.MethodGet, "/progress", "", ""},
		{http.MethodPut, "/progress", badBody, `{}`},
		{http.MethodPost, "/duplicate", "", ""},
		{http.MethodGet, "/shares", "", ""},
		{http.MethodPut, "/shares", `{"error":"user_ids is required"}`, `{"user_ids":[]}`},
		{http.MethodPost, "/unpublish", "", ""},
		{http.MethodPut, "/smart", badBody, `{}`},
	} {
		path := "/playlists/" + testUUIDA + ep.sub
		wantAnswer(t, anonymous, ep.method, path, "", 400, `{"error":"User not authenticated"}`)
		wantAnswer(t, anonymous, ep.method, "/playlists/nope"+ep.sub, "", 400, `{"error":"User not authenticated"}`)
		wantAnswer(t, r, ep.method, "/playlists/nope"+ep.sub, "[", 400, `{"error":"Invalid playlist UUID"}`)
		if ep.badBody != "" {
			wantAnswer(t, r, ep.method, path, "[", 400, ep.badBody)
		}
		// Refused by permission before the playlist is read
		if ep.sub == "/duplicate" {
			wantAnswer(t, r, ep.method, path, ep.body, 403, `{"error":"you are not allowed to create playlists","code":"FORBIDDEN"}`)
			continue
		}
		if ep.sub == "/smart" {
			wantAnswer(t, r, ep.method, path, ep.body, 403, `{"error":"you are not allowed to create smart playlists","code":"PLAYLIST_SMART_FORBIDDEN"}`)
			continue
		}
		repo.EXPECT().GetByUUID(testUUIDA).Return(nil, gorm.ErrRecordNotFound)
		wantAnswer(t, r, ep.method, path, ep.body, 404, `{"error":"playlist not found","code":"NOT_FOUND"}`)
	}
	wantAnswer(t, r, http.MethodDelete, "/playlists/"+testUUIDA+"/scenes/x", "", 400, `{"error":"Invalid scene ID"}`)
	for _, ep := range []struct{ method, path, badBody string }{
		{http.MethodPost, "/playlists", `{"error":"Name is required"}`},
		{http.MethodPost, "/playlists/smart/preview", badBody},
	} {
		wantAnswer(t, anonymous, ep.method, ep.path, "", 400, `{"error":"User not authenticated"}`)
		wantAnswer(t, r, ep.method, ep.path, "[", 400, ep.badBody)
	}
	wantAnswer(t, anonymous, http.MethodGet, "/playlists", "", 400, `{"error":"User not authenticated"}`)
}

// Reads and like of the user's own playlist (user 1, without any permission).
func TestPlaylistEndpoints_Own(t *testing.T) {
	r, repo := newPlaylistTestRouter(t, true)
	p := &data.Playlist{ID: 3, UUID: uuid.MustParse(testUUIDA), UserID: 1, Name: "Mix", Visibility: "private", Kind: data.PlaylistKindScenes}
	e, base := repo.EXPECT(), "/playlists/"+testUUIDA
	e.GetByUUID(testUUIDA).Return(p, nil).AnyTimes()

	tags := []data.Tag{{ID: 2, Name: "Kiss", Color: "#6B7280"}}
	e.GetPlaylistTags(uint(3)).Return(tags, nil)
	wantAnswer(t, r, http.MethodGet, base+"/tags", "", 200, `{"data":`+mustJSON(t, tags)+`}`)
	e.ToggleLike(uint(1), uint(3)).Return(true, nil)
	wantAnswer(t, r, http.MethodPost, base+"/like", "", 200, `{"liked":true}`)
	e.ToggleLike(uint(1), uint(3)).Return(false, errTestDB)
	wantAnswer(t, r, http.MethodPost, base+"/like", "", 500, `{"error":"failed to toggle like: db down","code":"INTERNAL_ERROR"}`)
	e.GetLikeStatus(uint(1), uint(3)).Return(true, nil)
	e.GetLikeCount(uint(3)).Return(int64(6), nil)
	wantAnswer(t, r, http.MethodGet, base+"/like", "", 200, `{"like_count":6,"liked":true}`)
	e.GetProgress(uint(1), uint(3)).Return(nil, nil)
	wantAnswer(t, r, http.MethodGet, base+"/progress", "", 200, mustJSON(t, core.PlaylistResume{}))
	e.Delete(uint(3)).Return(nil)
	wantAnswer(t, r, http.MethodDelete, base, "", 204, "")
	// Changes need playlists:edit
	for _, ep := range []struct{ method, sub, body string }{
		{http.MethodPut, "", `{"name":"x"}`}, {http.MethodPut, "/tags", `{"tag_ids":[2]}`}, {http.MethodPost, "/scenes", `{"scene_ids":[1]}`},
		{http.MethodDelete, "/scenes/3", ""}, {http.MethodPost, "/scenes/remove", `{"scene_ids":[1]}`}, {http.MethodPut, "/scenes/reorder", `{"scene_ids":[1]}`},
	} {
		wantAnswer(t, r, ep.method, base+ep.sub, ep.body, 403, `{"error":"you are not allowed to edit this playlist","code":"FORBIDDEN"}`)
	}
}

func TestMessageEndpoints_InvalidRequests(t *testing.T) {
	routes := func(signedIn bool) *gin.Engine {
		ctrl := gomock.NewController(t)
		h := NewMessageHandler(core.NewMessageService(mocks.NewMockMessageRepository(ctrl), mocks.NewMockSocialRepository(ctrl),
			nil, nil, nil, core.NewEventBus(zap.NewNop()), config.MessagesConfig{}, zap.NewNop()), 0)
		r := signedInRouter(signedIn)
		r.GET("/conversations", h.ListConversations)
		r.GET("/unread", h.Unread)
		r.GET("/with/:username", h.WithUser)
		r.GET("/settings", h.GetSettings)
		r.PUT("/settings", h.UpdateSettings)
		r.POST("/share", h.Share)
		r.POST("/direct/:userId/messages", h.SendDirect)
		c := r.Group("/conversations/:id")
		c.GET("", h.GetConversation)
		c.GET("/messages", h.History)
		c.POST("/messages", h.Send)
		c.POST("/read", h.MarkRead)
		c.POST("/typing", h.Typing)
		c.PUT("/mute", h.Mute)
		m := c.Group("/messages/:messageId")
		m.PATCH("", h.Edit)
		m.DELETE("", h.Delete)
		m.POST("/join-lobby", h.JoinLobby)
		m.POST("/reactions", h.AddReaction)
		m.DELETE("/reactions", h.RemoveReaction)
		return r
	}
	anonymous, r := routes(false), routes(true)
	const badConversation, badMessage = `{"error":"invalid conversation ID"}`, `{"error":"invalid message ID"}`
	const badBody = `{"error":"invalid request: unexpected EOF"}`
	for _, ep := range []struct {
		method, path, want string
	}{
		{http.MethodGet, "/conversations/0", badConversation},
		{http.MethodGet, "/conversations/x/messages", badConversation},
		{http.MethodPost, "/conversations/x/messages", badConversation},
		{http.MethodPost, "/conversations/x/read", badConversation},
		{http.MethodPost, "/conversations/x/typing", badConversation},
		{http.MethodPut, "/conversations/x/mute", badConversation},
		{http.MethodPatch, "/conversations/x/messages/y", badConversation},
		{http.MethodDelete, "/conversations/x/messages/y", badConversation},
		{http.MethodPost, "/conversations/x/messages/y/join-lobby", badConversation},
		{http.MethodPost, "/conversations/x/messages/y/reactions", badConversation},
		{http.MethodDelete, "/conversations/x/messages/y/reactions", badConversation},
		{http.MethodPatch, "/conversations/1/messages/0", badMessage},
		{http.MethodDelete, "/conversations/1/messages/y", badMessage},
		{http.MethodPost, "/conversations/1/messages/y/join-lobby", badMessage},
		{http.MethodPost, "/conversations/1/messages/y/reactions", badMessage},
		{http.MethodDelete, "/conversations/1/messages/y/reactions", badMessage},
		{http.MethodDelete, "/conversations/1/messages/2/reactions", `{"error":"emoji is required"}`},
		{http.MethodGet, "/conversations/1/messages?before=x", `{"error":"invalid before"}`},
		{http.MethodPost, "/direct/x/messages", `{"error":"invalid user ID"}`},
		{http.MethodPost, "/direct/2/messages", badBody},
		{http.MethodPost, "/conversations/1/messages", badBody},
		{http.MethodPost, "/conversations/1/read", badBody},
		{http.MethodPut, "/conversations/1/mute", badBody},
		{http.MethodPatch, "/conversations/1/messages/2", badBody},
		{http.MethodPost, "/conversations/1/messages/2/reactions", badBody},
		{http.MethodPost, "/share", badBody},
		{http.MethodPut, "/settings", badBody},
	} {
		wantAnswer(t, anonymous, ep.method, ep.path, "", 401, `{"error":"authentication required","code":"UNAUTHORIZED"}`)
		wantAnswer(t, r, ep.method, ep.path, "{", 400, ep.want)
	}
	for _, path := range []string{"/conversations", "/unread", "/with/bob", "/settings"} {
		wantAnswer(t, anonymous, http.MethodGet, path, "", 401, `{"error":"authentication required","code":"UNAUTHORIZED"}`)
	}
}
