package core

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"goonhub/internal/apperrors"
	"goonhub/internal/config"
	"goonhub/internal/data"

	"go.uber.org/mock/gomock"
)

var bobOwner = ProfileViewer{UserID: 5, Access: NewUserAccess(5, "user", false, PermScenesView, PermProfilesEdit, PermProfilesLayout, PermProfilesCustomTabs)}

// bob as the owner looking at his own profile
func (e *profileTestEnv) expectBobSelf(settings []data.UserPrivacySetting) {
	e.social.EXPECT().GetUserByUsername(gomock.Any(), "bob").Return(&data.SocialUser{ID: 5, Username: "bob"}, nil).AnyTimes()
	e.social.EXPECT().GetUser(gomock.Any(), uint(5)).Return(&data.SocialUser{ID: 5, Username: "bob"}, nil).AnyTimes()
	e.social.EXPECT().Counts(gomock.Any(), uint(5)).Return(data.SocialCounts{Friends: 2, Followers: 3, Following: 4}, nil).AnyTimes()
	e.privacy.EXPECT().ListSettings(gomock.Any(), uint(5)).Return(settings, nil).AnyTimes()
}

func TestProfileViewAsAudiences(t *testing.T) {
	ctx := context.Background()
	// stats public, jizz left to friends (default), friends list private
	settings := []data.UserPrivacySetting{
		{UserID: 5, Item: PrivacyStats, Audience: "public"},
		{UserID: 5, Item: PrivacyFriendsList, Audience: "private"},
	}
	e := newProfileTestEnv(t, config.ProfilesConfig{})
	e.expectBobSelf(settings)
	e.repo.EXPECT().GetProfile(gomock.Any(), uint(5)).Return(&data.UserProfile{UserID: 5, Tabs: bobTabs()}, nil).AnyTimes()
	e.repo.EXPECT().Stats(gomock.Any(), uint(5), gomock.Any()).Return(&data.ProfileStats{Views: 1}, nil).AnyTimes()
	e.repo.EXPECT().TopTags(gomock.Any(), uint(5), gomock.Any(), gomock.Any()).Return(nil, nil).AnyTimes()
	e.repo.EXPECT().TopActors(gomock.Any(), uint(5), gomock.Any(), gomock.Any()).Return(nil, nil).AnyTimes()
	e.repo.EXPECT().TopStudios(gomock.Any(), uint(5), gomock.Any(), gomock.Any()).Return(nil, nil).AnyTimes()

	tabsOf := func(v *ProfileView) string {
		var ids []string
		for _, tab := range v.Tabs {
			ids = append(ids, tab.ID)
		}
		return strings.Join(ids, ",")
	}

	// As the public: no relationship, the O tab (friends only) and the list tabs are hidden,
	// the friends count too (private), the followers count is shown (public by default)
	view, err := e.svc.GetWith(ctx, bobOwner, "bob", ProfileGetOptions{ViewAs: ProfileViewAsPublic})
	if err != nil {
		t.Fatal(err)
	}
	if view.Social.Relationship.Self || view.ViewAs != ProfileViewAsPublic {
		t.Fatalf("relationship: %+v", view.Social.Relationship)
	}
	if got := tabsOf(view); got != "profile" {
		t.Fatalf("public tabs = %s", got)
	}
	if view.Social.Friends != nil || view.Social.FriendsVisible || view.Social.Followers == nil {
		t.Fatalf("counts: %+v", view.Social)
	}

	// As a friend: the O tab and the list tabs
	view, err = e.svc.GetWith(ctx, bobOwner, "bob", ProfileGetOptions{ViewAs: ProfileViewAsFriends})
	if err != nil {
		t.Fatal(err)
	}
	if got := tabsOf(view); got != "profile,o,likes,ratings,jizz" {
		t.Fatalf("friend tabs = %s", got)
	}

	// With the draft privacy: stats only for friends, the public gets nothing in the profile tab
	view, err = e.svc.GetWith(ctx, bobOwner, "bob", ProfileGetOptions{ViewAs: ProfileViewAsPublic, Draft: &ProfileDraft{Privacy: map[string]string{PrivacyStats: "friends"}}})
	if err != nil {
		t.Fatal(err)
	}
	if len(view.Blocks) != 0 {
		t.Fatalf("draft privacy not applied: %v", blockTypes(view))
	}
	// The profile item private in the draft: nothing but the summary
	view, err = e.svc.GetWith(ctx, bobOwner, "bob", ProfileGetOptions{ViewAs: ProfileViewAsFriends, Draft: &ProfileDraft{Privacy: map[string]string{PrivacyProfile: "private"}}})
	if err != nil || view.Social.ProfileVisible || len(view.Tabs) != 0 {
		t.Fatalf("private profile: %+v %v", view, err)
	}
	// An invalid draft audience is refused
	if _, err := e.svc.GetWith(ctx, bobOwner, "bob", ProfileGetOptions{ViewAs: ProfileViewAsPublic, Draft: &ProfileDraft{Privacy: map[string]string{PrivacyStats: "everyone"}}}); !apperrors.IsValidation(err) {
		t.Fatalf("bad audience: %v", err)
	}
}

func TestProfileViewAsDraftTabs(t *testing.T) {
	ctx := context.Background()
	e := newProfileTestEnv(t, config.ProfilesConfig{})
	e.expectBobSelf(nil)
	e.repo.EXPECT().GetProfile(gomock.Any(), uint(5)).Return(&data.UserProfile{UserID: 5, Tabs: bobTabs()}, nil).AnyTimes()
	// The draft profile tab only holds a friends block (friends_list: public by default)
	draft := validTabs()
	draft[0].Sections[0].Columns[0] = []data.ProfileBlockConfig{{ID: "fr", Type: "friends", Visible: true}}
	draft[0].Sections[0].Columns[1] = []data.ProfileBlockConfig{}
	e.social.EXPECT().ListFriends(gomock.Any(), uint(5), 1, 8).Return(nil, int64(0), nil)
	view, err := e.svc.GetWith(ctx, bobOwner, "bob", ProfileGetOptions{ViewAs: ProfileViewAsSelf, Draft: &ProfileDraft{Tabs: draft}})
	if err != nil {
		t.Fatal(err)
	}
	if got := strings.Join(blockTypes(view), ","); got != "friends" {
		t.Fatalf("draft blocks = %s", got)
	}
	// Invalid draft tabs are refused like a save
	bad := validTabs()
	bad[0].Sections[0].Template = "9"
	if _, err := e.svc.GetWith(ctx, bobOwner, "bob", ProfileGetOptions{Draft: &ProfileDraft{Tabs: bad}}); !apperrors.IsValidation(err) {
		t.Fatalf("bad draft: %v", err)
	}
}

func TestProfilePreviewIsOwnerOnly(t *testing.T) {
	e := newProfileTestEnv(t, config.ProfilesConfig{})
	e.expectBob(nil)
	_, err := e.svc.GetWith(context.Background(), viewerWithScenes, "bob", ProfileGetOptions{ViewAs: ProfileViewAsPublic})
	if !apperrors.IsForbidden(err) {
		t.Fatalf("someone else previewing: %v", err)
	}
	if _, err := ParseProfileViewAs("admins"); !apperrors.IsValidation(err) {
		t.Fatalf("unknown view_as: %v", err)
	}
}

func TestPreviewBlocks(t *testing.T) {
	ctx := context.Background()
	e := newProfileTestEnv(t, config.ProfilesConfig{MaxBlocksPerTab: 3})
	// a hidden friends block is fetched, with its draft options
	e.social.EXPECT().ListFriends(gomock.Any(), uint(5), 1, 3).Return(nil, int64(0), nil)
	// a custom list of another user (or deleted): empty, never run
	e.repo.EXPECT().ListsByIDs(gomock.Any(), uint(5), []uint{42}).Return(nil, nil)
	noScenes := ProfileViewer{UserID: 5, Access: NewUserAccess(5, "user", false, PermProfilesLayout)}
	out, err := e.svc.PreviewBlocks(ctx, noScenes, []data.ProfileBlockConfig{
		{ID: "fr", Type: "friends", Visible: false, Config: map[string]any{"count": 3.0}},
		{Type: "favorite_scenes"},
		{Type: customListBlockType, Config: map[string]any{"list_id": 42.0}},
	})
	if err != nil {
		t.Fatal(err)
	}
	if out[0].Data == nil || out[0].Config.Int("count") != 3 || out[0].ID != "fr" {
		t.Fatalf("friends: %+v", out[0])
	}
	// favorite_scenes needs scenes:view: not fetched
	if !out[1].Unavailable || out[1].Data != nil {
		t.Fatalf("favorite_scenes: %+v", out[1])
	}
	if !out[2].Unavailable {
		t.Fatalf("custom list without scenes:view: %+v", out[2])
	}

	for name, blocks := range map[string][]data.ProfileBlockConfig{
		"unknown type":   {{Type: "feed"}},
		"unknown option": {{Type: "stats", Config: map[string]any{"colour": "red"}}},
		"out of range":   {{Type: "recent_watches", Config: map[string]any{"count": 500.0}}},
		"bad id":         {{ID: "Bad Id", Type: "stats"}},
		"too many":       {{Type: "stats"}, {Type: "stats"}, {Type: "stats"}, {Type: "stats"}},
	} {
		if _, err := e.svc.PreviewBlocks(ctx, bobOwner, blocks); !apperrors.IsValidation(err) {
			t.Fatalf("%s: %v", name, err)
		}
	}
}

func TestSaveEditorPermissions(t *testing.T) {
	ctx := context.Background()
	e := newProfileTestEnv(t, config.ProfilesConfig{})
	name := "Bob"
	ids := []uint{1}
	none := ProfileViewer{UserID: 5, Access: NewUserAccess(5, "user", false, PermScenesView)}
	editOnly := ProfileViewer{UserID: 5, Access: NewUserAccess(5, "user", false, PermProfilesEdit)}
	for label, c := range map[string]struct {
		owner ProfileViewer
		in    ProfileEditorInput
	}{
		"identity without profiles:edit":   {none, ProfileEditorInput{DisplayName: &name}},
		"showcase without profiles:edit":   {none, ProfileEditorInput{FavoriteSceneIDs: &ids}},
		"showcase without scenes:view":     {editOnly, ProfileEditorInput{FavoriteSceneIDs: &ids}},
		"scene banner without scenes:view": {editOnly, ProfileEditorInput{BannerType: "scene", BannerSceneID: 1}},
		"tabs without the layout one":      {editOnly, ProfileEditorInput{Tabs: validTabs()}},
		"reset without the layout one":     {editOnly, ProfileEditorInput{ResetTabs: true}},
	} {
		if err := e.svc.SaveEditor(ctx, c.owner, c.in); !apperrors.IsForbidden(err) {
			t.Fatalf("%s: %v", label, err)
		}
	}

	// A new custom tab needs profiles:custom_tabs; an existing one may be kept
	layoutOnly := ProfileViewer{UserID: 5, Access: NewUserAccess(5, "user", false, PermProfilesLayout)}
	e.repo.EXPECT().GetProfile(gomock.Any(), uint(5)).Return(&data.UserProfile{UserID: 5}, nil)
	if err := e.svc.SaveEditor(ctx, layoutOnly, ProfileEditorInput{Tabs: validTabs()}); !apperrors.IsForbidden(err) {
		t.Fatalf("new custom tab: %v", err)
	}
	e.repo.EXPECT().GetProfile(gomock.Any(), uint(5)).Return(&data.UserProfile{UserID: 5, Tabs: validTabs()}, nil)
	e.repo.EXPECT().SaveEditor(gomock.Any(), uint(5), gomock.Any()).Return(nil)
	if err := e.svc.SaveEditor(ctx, layoutOnly, ProfileEditorInput{Tabs: validTabs()}); err != nil {
		t.Fatalf("existing custom tab: %v", err)
	}

	// Privacy and removals need nothing more than being the owner
	e.repo.EXPECT().SaveEditor(gomock.Any(), uint(5), gomock.Any()).Return(nil)
	if err := e.svc.SaveEditor(ctx, ProfileViewer{UserID: 5, Access: NewUserAccess(5, "user", false)}, ProfileEditorInput{
		Privacy: map[string]string{PrivacyStats: "friends"}, RemoveAvatar: true, BannerType: "none",
	}); err != nil {
		t.Fatalf("privacy and removals: %v", err)
	}
}

func TestSaveEditorValidatesEverythingFirst(t *testing.T) {
	ctx := context.Background()
	e := newProfileTestEnv(t, config.ProfilesConfig{BioMaxLength: 10})
	long := strings.Repeat("x", 11)
	e.repo.EXPECT().GetProfile(gomock.Any(), uint(5)).Return(&data.UserProfile{UserID: 5}, nil).AnyTimes()
	e.repo.EXPECT().LiveSceneIDs(gomock.Any(), []uint{7}).Return(map[uint]bool{}, nil).AnyTimes()
	e.repo.EXPECT().VisibleMarkers(gomock.Any(), uint(5), []uint{8}).Return(nil, nil).AnyTimes()
	bad := validTabs()
	bad[0].Sections[0].Columns = nil
	scenes, markers := []uint{7}, []uint{8}
	dup := []uint{1, 1}
	for label, in := range map[string]ProfileEditorInput{
		"bio too long":           {Bio: &long},
		"bad tabs":               {Tabs: bad},
		"bad audience":           {Privacy: map[string]string{PrivacyStats: "everyone"}},
		"unknown item":           {Privacy: map[string]string{"nope": "public"}},
		"trashed scene":          {FavoriteSceneIDs: &scenes},
		"duplicate scenes":       {FavoriteSceneIDs: &dup},
		"unseen marker":          {FavoriteMarkerIDs: &markers},
		"banner scene gone":      {BannerType: "scene", BannerSceneID: 7},
		"banner without id":      {BannerType: "scene"},
		"unknown banner":         {BannerType: "upload"},
		"bio too long with tabs": {Bio: &long, Tabs: validTabs()},
	} {
		// SaveEditor is never reached (the mock would fail on an unexpected call)
		if err := e.svc.SaveEditor(ctx, bobOwner, in); !apperrors.IsValidation(err) {
			t.Fatalf("%s: %v", label, err)
		}
	}
}

func TestSaveEditorWritesOnceAndCleansUp(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	e := newProfileTestEnv(t, config.ProfilesConfig{ImageDir: dir})
	for _, f := range []string{"avatars/5_sm.jpg", "banners/5_md.jpg"} {
		path := filepath.Join(dir, f)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte("x"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	var notified []string
	e.svc.privacy.OnChange(func(_ uint, items []string) { notified = items })

	name, bio := "  Bobby  ", "hello"
	scenes, markers := []uint{3, 2}, []uint{}
	e.repo.EXPECT().GetProfile(gomock.Any(), uint(5)).Return(&data.UserProfile{UserID: 5, DisplayName: "Bob", Bio: "old"}, nil).AnyTimes()
	e.repo.EXPECT().LiveSceneIDs(gomock.Any(), []uint{3, 2}).Return(map[uint]bool{2: true, 3: true}, nil)
	e.repo.EXPECT().VisibleMarkers(gomock.Any(), uint(5), []uint{}).Return(nil, nil)
	e.repo.EXPECT().LiveSceneIDs(gomock.Any(), []uint{9}).Return(map[uint]bool{9: true}, nil)
	var got data.ProfileEditorChanges
	e.repo.EXPECT().SaveEditor(gomock.Any(), uint(5), gomock.Any()).DoAndReturn(func(_ context.Context, _ uint, ch data.ProfileEditorChanges) error {
		got = ch
		return nil
	})
	err := e.svc.SaveEditor(ctx, bobOwner, ProfileEditorInput{
		DisplayName:       &name,
		Bio:               &bio,
		Tabs:              validTabs(),
		Privacy:           map[string]string{PrivacyStats: "friends", PrivacyJizz: PrivacyAudienceDefault},
		FavoriteSceneIDs:  &scenes,
		FavoriteMarkerIDs: &markers,
		BannerType:        "scene",
		BannerSceneID:     9,
		RemoveAvatar:      true,
	})
	if err != nil {
		t.Fatal(err)
	}
	if got.Identity == nil || got.Identity.DisplayName != "Bobby" || got.Identity.Bio != "hello" {
		t.Fatalf("identity: %+v", got.Identity)
	}
	if len(got.Tabs) != 5 || got.Tabs[1].Slug != "top-o" {
		t.Fatalf("tabs not normalized: %+v", got.Tabs)
	}
	if got.PrivacySet[PrivacyStats] != "friends" || len(got.PrivacyReset) != 1 || got.PrivacyReset[0] != PrivacyJizz {
		t.Fatalf("privacy: %+v %+v", got.PrivacySet, got.PrivacyReset)
	}
	if got.FavoriteSceneIDs == nil || len(*got.FavoriteSceneIDs) != 2 || got.FavoriteMarkerIDs == nil || len(*got.FavoriteMarkerIDs) != 0 {
		t.Fatalf("showcases: %+v", got)
	}
	if got.Banner == nil || got.Banner.Type != "scene" || *got.Banner.SceneID != 9 || !got.ClearAvatar {
		t.Fatalf("banner/avatar: %+v", got)
	}
	for _, f := range []string{"avatars/5_sm.jpg", "banners/5_md.jpg"} {
		if _, err := os.Stat(filepath.Join(dir, f)); !os.IsNotExist(err) {
			t.Fatalf("%s not removed: %v", f, err)
		}
	}
	if strings.Join(notified, ",") != "jizz,stats" {
		t.Fatalf("privacy listeners: %v", notified)
	}
}
