package data

import (
	"testing"

	"github.com/google/uuid"
)

// Integration test of the appearance storage against PostgreSQL (GOONHUB_TEST_IMPORT_POSTGRES_DSN,
// a disposable database, see importTestDB): the instance default row (created by migration 120,
// replaced, its author cleared when the user goes away) and the per-user theme and accent
// columns of user_settings.
func TestInstanceAppearanceRepositoryIntegration(t *testing.T) {
	db := importTestDB(t)
	repo := NewInstanceAppearanceRepository(db)
	t.Cleanup(func() {
		if err := repo.Save("deep-space", "#ff4d4d", nil); err != nil {
			t.Errorf("restore the default: %v", err)
		}
	})

	row, err := repo.Get()
	if err != nil || row == nil || row.ID != 1 || row.Theme == "" || row.AccentColor == "" {
		t.Fatalf("row of the migration: %+v, err %v", row, err)
	}

	u := User{Username: "appearance-" + uuid.NewString()[:8], Password: "x", Role: "user"}
	if err := db.Create(&u).Error; err != nil {
		t.Fatalf("create user: %v", err)
	}
	if err := repo.Save("oled", "#5b7cff", &u.ID); err != nil {
		t.Fatalf("save: %v", err)
	}
	row, err = repo.Get()
	if err != nil || row.Theme != "oled" || row.AccentColor != "#5b7cff" || row.UpdatedBy == nil || *row.UpdatedBy != u.ID || row.UpdatedAt == nil {
		t.Fatalf("after save: %+v, err %v", row, err)
	}
	var count int64
	if err := db.Table("instance_appearance").Count(&count).Error; err != nil || count != 1 {
		t.Fatalf("rows = %d, err %v", count, err)
	}

	// The database refuses a malformed color (upper case included: the app normalizes)
	if err := repo.Save("oled", "#5B7CFF", nil); err == nil {
		t.Fatal("expected the check constraint to refuse an upper case color")
	}
	if err := db.Exec(`INSERT INTO instance_appearance (id) VALUES (2)`).Error; err == nil {
		t.Fatal("expected a second row to be refused")
	}

	// The user's settings carry their own theme and accent; deleting the author keeps the row
	settingsRepo := NewUserSettingsRepository(db)
	settings := &UserSettings{
		UserID: u.ID, Theme: "ember", AccentColor: "#ffb020",
		HomepageConfig: DefaultHomepageConfig(), ParsingRules: DefaultParsingRulesSettings(),
		SortPreferences: DefaultSortPreferences(), SceneCardConfig: DefaultSceneCardConfig(),
		SceneListView: DefaultSceneListView(),
	}
	if err := settingsRepo.Upsert(settings); err != nil {
		t.Fatalf("upsert settings: %v", err)
	}
	got, err := settingsRepo.GetByUserID(u.ID)
	if err != nil || got.Theme != "ember" || got.AccentColor != "#ffb020" {
		t.Fatalf("settings: %+v, err %v", got, err)
	}
	if err := db.Exec(`UPDATE user_settings SET accent_color = 'red' WHERE user_id = ?`, u.ID).Error; err == nil {
		t.Fatal("expected the check constraint to refuse a malformed accent")
	}

	if err := db.Delete(&u).Error; err != nil {
		t.Fatalf("delete user: %v", err)
	}
	row, err = repo.Get()
	if err != nil || row.UpdatedBy != nil || row.Theme != "oled" {
		t.Fatalf("after the author is deleted: %+v, err %v", row, err)
	}
}
