package handler

import (
	"context"
	"net/http"
	"testing"

	"goonhub/internal/core"
	"goonhub/internal/data"

	"go.uber.org/mock/gomock"
)

var editorAccess = core.NewUserAccess(1, "user", false, core.PermScenesView, core.PermProfilesEdit, core.PermProfilesLayout, core.PermProfilesCustomTabs)

// me (1): the signed-in user's own profile, the reads of the edit state
func (e *profileHandlerEnv) expectMyEditState() {
	e.social.EXPECT().GetUser(gomock.Any(), uint(1)).Return(&data.SocialUser{ID: 1, Username: "me"}, nil).AnyTimes()
	e.social.EXPECT().GetUserByUsername(gomock.Any(), "me").Return(&data.SocialUser{ID: 1, Username: "me"}, nil).AnyTimes()
	e.social.EXPECT().Counts(gomock.Any(), uint(1)).Return(data.SocialCounts{}, nil).AnyTimes()
	e.social.EXPECT().GetFriendRequestPolicy(gomock.Any(), uint(1)).Return("everyone", nil).AnyTimes()
	e.privacy.EXPECT().ListSettings(gomock.Any(), uint(1)).Return(nil, nil).AnyTimes()
	e.repo.EXPECT().GetProfile(gomock.Any(), uint(1)).Return(&data.UserProfile{UserID: 1, DisplayName: "Me"}, nil).AnyTimes()
	e.repo.EXPECT().FavoriteSceneIDs(gomock.Any(), uint(1)).Return(nil, nil).AnyTimes()
	e.repo.EXPECT().FavoriteMarkerIDs(gomock.Any(), uint(1)).Return(nil, nil).AnyTimes()
	e.repo.EXPECT().ScenesByIDs(gomock.Any(), gomock.Any()).Return([]data.Scene{}, nil).AnyTimes()
	e.repo.EXPECT().VisibleMarkers(gomock.Any(), uint(1), gomock.Any()).Return(nil, nil).AnyTimes()
	e.repo.EXPECT().Lists(gomock.Any(), uint(1)).Return(nil, nil).AnyTimes()
}

func TestProfileEditorSaveHandler(t *testing.T) {
	e := newProfileTestRouter(t, editorAccess)
	e.expectMyEditState()
	for name, body := range map[string]string{
		"not json":        `[`,
		"upload banner":   `{"banner":{"type":"upload"}}`,
		"bad tabs":        `{"tabs":[{"id":"x","kind":"feed"}]}`,
		"bad audience":    `{"privacy":{"stats":"everyone"}}`,
		"bio wrong type":  `{"bio":12}`,
		"scene banner id": `{"banner":{"type":"scene"}}`,
	} {
		if w, _ := doAliasRequest(t, e.r, http.MethodPut, "/profiles/me/editor", body); w.Code != http.StatusBadRequest {
			t.Fatalf("%s: %d %s", name, w.Code, w.Body.String())
		}
	}

	var saved data.ProfileEditorChanges
	e.repo.EXPECT().SaveEditor(gomock.Any(), uint(1), gomock.Any()).DoAndReturn(func(_ context.Context, _ uint, ch data.ProfileEditorChanges) error {
		saved = ch
		return nil
	})
	w, body := doAliasRequest(t, e.r, http.MethodPut, "/profiles/me/editor",
		`{"display_name":"New","privacy":{"stats":"friends"},"tabs":[{"id":"profile","kind":"profile","visible":true,"sections":[{"id":"s","template":"1","columns":[[{"id":"st","type":"stats","visible":false}]]}]}]}`)
	if w.Code != http.StatusOK {
		t.Fatalf("save: %d %s", w.Code, w.Body.String())
	}
	if saved.Identity == nil || saved.Identity.DisplayName != "New" || saved.Identity.Bio != "" || len(saved.Tabs) != 4 || saved.PrivacySet["stats"] != "friends" {
		t.Fatalf("changes: %+v", saved)
	}
	if body["display_name"] != "Me" || body["block_types"] == nil {
		t.Fatalf("the answer is the edit state: %v", body)
	}

	// Without profiles:edit the identity is refused, privacy alone still saves
	e = newProfileTestRouter(t, core.NewUserAccess(1, "user", false))
	e.expectMyEditState()
	if w, _ := doAliasRequest(t, e.r, http.MethodPut, "/profiles/me/editor", `{"bio":"x"}`); w.Code != http.StatusForbidden {
		t.Fatalf("bio without profiles:edit: %d", w.Code)
	}
	e.repo.EXPECT().SaveEditor(gomock.Any(), uint(1), gomock.Any()).Return(nil)
	if w, _ := doAliasRequest(t, e.r, http.MethodPut, "/profiles/me/editor", `{"privacy":{"stats":"default"},"remove_avatar":true}`); w.Code != http.StatusOK {
		t.Fatalf("privacy without profiles:edit: %d %s", w.Code, w.Body.String())
	}
}

func TestProfileViewAsHandlers(t *testing.T) {
	// Someone else asking for a preview: 403; an unknown audience: 400
	e := newProfileTestRouter(t, core.NewUserAccess(1, "user", false, core.PermScenesView))
	if w, _ := doAliasRequest(t, e.r, http.MethodGet, "/profiles/users/bob?view_as=admins", ""); w.Code != http.StatusBadRequest {
		t.Fatalf("unknown view_as: %d", w.Code)
	}
	e.social.EXPECT().GetUserByUsername(gomock.Any(), "bob").Return(&data.SocialUser{ID: 5, Username: "bob"}, nil)
	e.social.EXPECT().Relations(gomock.Any(), uint(1), []uint{5}).Return([]data.UserRelation{{UserID: 5, Friend: true}}, nil).AnyTimes()
	e.privacy.EXPECT().ListSettings(gomock.Any(), uint(5)).Return(nil, nil).AnyTimes()
	e.social.EXPECT().Counts(gomock.Any(), uint(5)).Return(data.SocialCounts{}, nil).AnyTimes()
	if w, _ := doAliasRequest(t, e.r, http.MethodGet, "/profiles/users/bob?view_as=public", ""); w.Code != http.StatusForbidden {
		t.Fatalf("view_as on someone else: %d", w.Code)
	}

	// The owner as the public: a draft stats block only for friends is not served
	e = newProfileTestRouter(t, editorAccess)
	e.expectMyEditState()
	w, body := doAliasRequest(t, e.r, http.MethodPost, "/profiles/me/preview",
		`{"view_as":"public","privacy":{"stats":"friends"},"tabs":[{"id":"profile","kind":"profile","visible":true,"sections":[{"id":"s","template":"1","columns":[[{"id":"st","type":"stats","visible":true}]]}]}]}`)
	if w.Code != http.StatusOK {
		t.Fatalf("preview: %d %s", w.Code, w.Body.String())
	}
	if body["view_as"] != "public" || len(body["blocks"].([]any)) != 0 {
		t.Fatalf("preview as the public: %v", body)
	}
	rel := body["relationship"].(map[string]any)
	if rel["self"] == true {
		t.Fatalf("relationship: %v", rel)
	}
	if w, _ := doAliasRequest(t, e.r, http.MethodPost, "/profiles/me/preview", `{"view_as":"nobody"}`); w.Code != http.StatusBadRequest {
		t.Fatalf("bad view_as: %d", w.Code)
	}
}

func TestProfileBlockPreviewHandler(t *testing.T) {
	e := newProfileTestRouter(t, core.NewUserAccess(1, "user", false))
	if w, _ := doAliasRequest(t, e.r, http.MethodPost, "/profiles/me/blocks/preview", `{"blocks":[]}`); w.Code != http.StatusForbidden {
		t.Fatalf("without profiles:customize_layout: %d", w.Code)
	}
	e = newProfileTestRouter(t, core.NewUserAccess(1, "user", false, core.PermProfilesLayout))
	for name, body := range map[string]string{
		"no blocks":    `{}`,
		"unknown type": `{"blocks":[{"type":"feed"}]}`,
		"bad option":   `{"blocks":[{"type":"friends","config":{"count":"many"}}]}`,
	} {
		if w, _ := doAliasRequest(t, e.r, http.MethodPost, "/profiles/me/blocks/preview", body); w.Code != http.StatusBadRequest {
			t.Fatalf("%s: %d", name, w.Code)
		}
	}
	e.social.EXPECT().ListFriends(gomock.Any(), uint(1), 1, 8).Return([]data.SocialUser{{ID: 2, Username: "al"}}, int64(1), nil)
	w, body := doAliasRequest(t, e.r, http.MethodPost, "/profiles/me/blocks/preview",
		`{"blocks":[{"id":"fr","type":"friends","visible":false},{"type":"stats"}]}`)
	if w.Code != http.StatusOK {
		t.Fatalf("preview: %d %s", w.Code, w.Body.String())
	}
	blocks := body["blocks"].([]any)
	friends, stats := blocks[0].(map[string]any), blocks[1].(map[string]any)
	if friends["id"] != "fr" || friends["widget"] == nil || friends["config"].(map[string]any)["count"] != float64(8) {
		t.Fatalf("friends: %v", friends)
	}
	// stats needs scenes:view
	if stats["unavailable"] != true || stats["widget"] != nil {
		t.Fatalf("stats: %v", stats)
	}
}
