package data

import (
	"context"
	"reflect"
	"testing"

	"github.com/google/uuid"
	"github.com/lib/pq"
)

// Integration test of the profile editor save (one transaction over the profile row, the
// showcases and the privacy settings) against PostgreSQL (GOONHUB_TEST_IMPORT_POSTGRES_DSN).
func TestProfileEditorSaveIntegration(t *testing.T) {
	db := importTestDB(t)
	ctx := context.Background()
	suffix := uuid.NewString()[:8]
	owner := User{Username: "peditor-" + suffix, Password: "x", Role: "user"}
	if err := db.Create(&owner).Error; err != nil {
		t.Fatalf("create user: %v", err)
	}
	var scenes []*Scene
	for _, name := range []string{"a", "b"} {
		s := &Scene{Title: name + "-" + suffix, StoredPath: "/peditor-test/" + suffix + "/" + name + ".mp4", Duration: 60,
			Tags: pq.StringArray{}, Actors: pq.StringArray{}}
		if err := db.Create(s).Error; err != nil {
			t.Fatalf("create scene: %v", err)
		}
		scenes = append(scenes, s)
	}
	t.Cleanup(func() {
		db.Exec("DELETE FROM scenes WHERE stored_path LIKE ?", "/peditor-test/"+suffix+"/%")
		db.Where("username = ?", owner.Username).Delete(&User{})
	})
	repo := NewProfileRepository(db)
	privacy := NewPrivacyRepository(db)

	// Nothing to save: no row is created
	if err := repo.SaveEditor(ctx, owner.ID, ProfileEditorChanges{}); err != nil {
		t.Fatal(err)
	}
	var rows int64
	db.Model(&UserProfile{}).Where("user_id = ?", owner.ID).Count(&rows)
	if rows != 0 {
		t.Fatalf("empty save created %d rows", rows)
	}

	if err := privacy.SaveSettings(ctx, owner.ID, map[string]string{"jizz": "public"}, nil); err != nil {
		t.Fatal(err)
	}
	tabs := ProfileTabs{{ID: "profile", Kind: "profile", Visible: true, Sections: []ProfileSection{
		{ID: "s", Template: "1", Columns: [][]ProfileBlockConfig{{{ID: "st", Type: "stats", Visible: true, Config: map[string]any{}}}}},
	}}}
	sceneIDs := []uint{scenes[1].ID, scenes[0].ID}
	bannerScene := scenes[0].ID
	err := repo.SaveEditor(ctx, owner.ID, ProfileEditorChanges{
		Identity:         &ProfileIdentity{DisplayName: "Ed", Bio: "bio"},
		Tabs:             tabs,
		FavoriteSceneIDs: &sceneIDs,
		Banner:           &ProfileBannerChange{Type: ProfileBannerScene, SceneID: &bannerScene},
		PrivacySet:       map[string]string{"stats": "friends"},
		PrivacyReset:     []string{"jizz"},
	})
	if err != nil {
		t.Fatalf("save: %v", err)
	}
	p, err := repo.GetProfile(ctx, owner.ID)
	if err != nil {
		t.Fatal(err)
	}
	if p.DisplayName != "Ed" || p.Bio != "bio" || p.BannerType != ProfileBannerScene || p.BannerSceneID == nil || *p.BannerSceneID != bannerScene {
		t.Fatalf("profile: %+v", p)
	}
	if len(p.Tabs) != 1 || p.Tabs[0].Sections[0].Columns[0][0].ID != "st" {
		t.Fatalf("tabs: %+v", p.Tabs)
	}
	if got, _ := repo.FavoriteSceneIDs(ctx, owner.ID); !reflect.DeepEqual(got, sceneIDs) {
		t.Fatalf("showcase: %v", got)
	}
	settings, err := privacy.ListSettings(ctx, owner.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(settings) != 1 || settings[0].Item != "stats" || settings[0].Audience != "friends" {
		t.Fatalf("privacy: %+v", settings)
	}

	// A failing statement rolls everything back: a showcase scene that does not exist
	missing := []uint{scenes[0].ID, 999999999}
	err = repo.SaveEditor(ctx, owner.ID, ProfileEditorChanges{
		Identity:         &ProfileIdentity{DisplayName: "Rolled back", Bio: ""},
		FavoriteSceneIDs: &missing,
		PrivacySet:       map[string]string{"stats": "public"},
	})
	if err == nil {
		t.Fatal("a missing scene must fail the save")
	}
	if p, _ := repo.GetProfile(ctx, owner.ID); p.DisplayName != "Ed" {
		t.Fatalf("identity not rolled back: %q", p.DisplayName)
	}
	if got, _ := repo.FavoriteSceneIDs(ctx, owner.ID); !reflect.DeepEqual(got, sceneIDs) {
		t.Fatalf("showcase not rolled back: %v", got)
	}
	if settings, _ := privacy.ListSettings(ctx, owner.ID); settings[0].Audience != "friends" {
		t.Fatalf("privacy not rolled back: %+v", settings)
	}

	// Reset the tabs (and the older layout), remove the avatar and the banner
	if err := repo.SetAvatarVersion(ctx, owner.ID, 42); err != nil {
		t.Fatal(err)
	}
	if err := repo.SaveEditor(ctx, owner.ID, ProfileEditorChanges{ResetTabs: true, ClearAvatar: true, Banner: &ProfileBannerChange{Type: ProfileBannerNone}}); err != nil {
		t.Fatal(err)
	}
	p, _ = repo.GetProfile(ctx, owner.ID)
	if p.Tabs != nil || p.Layout != nil || p.AvatarVersion != 0 || p.BannerType != ProfileBannerNone || p.BannerSceneID != nil {
		t.Fatalf("reset: %+v", p)
	}
}
