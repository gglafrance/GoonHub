package postgres

import (
	"strings"
	"testing"

	"goonhub/internal/data"

	"gorm.io/driver/postgres"
	"gorm.io/gorm"
)

func dryRunDB(t *testing.T) *gorm.DB {
	t.Helper()
	db, err := gorm.Open(postgres.New(postgres.Config{DSN: "host=127.0.0.1 user=x dbname=x sslmode=disable"}), &gorm.Config{DryRun: true, DisableAutomaticPing: true})
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	if err := registerSceneColumns(db); err != nil {
		t.Fatalf("register: %v", err)
	}
	return db
}

func TestSceneQueriesListColumns(t *testing.T) {
	db := dryRunDB(t)
	cases := map[string]func(tx *gorm.DB) *gorm.DB{
		"find slice":    func(tx *gorm.DB) *gorm.DB { var s []data.Scene; return tx.Where("id IN ?", []uint{1, 2}).Find(&s) },
		"find pointers": func(tx *gorm.DB) *gorm.DB { var s []*data.Scene; return tx.Find(&s) },
		"first":         func(tx *gorm.DB) *gorm.DB { var s data.Scene; return tx.First(&s, 3) },
		"unscoped":      func(tx *gorm.DB) *gorm.DB { var s []data.Scene; return tx.Unscoped().Find(&s) },
	}
	for name, run := range cases {
		sql := run(db).Statement.SQL.String()
		if strings.Contains(sql, "*") || !strings.Contains(sql, `"scenes"."title"`) {
			t.Fatalf("%s: expected an explicit column list, got %s", name, sql)
		}
		if strings.Contains(sql, "audio_fingerprint") || strings.Contains(sql, "visual_fingerprint") {
			t.Fatalf("%s: fingerprint data selected: %s", name, sql)
		}
	}
}

func TestSceneQueriesKeepExplicitSelects(t *testing.T) {
	db := dryRunDB(t)
	var ids []uint
	sql := db.Model(&data.Scene{}).Select("id").Find(&ids).Statement.SQL.String()
	if !strings.HasPrefix(sql, `SELECT "id" FROM`) {
		t.Fatalf("explicit select changed: %s", sql)
	}
	var count int64
	sql = db.Model(&data.Scene{}).Count(&count).Statement.SQL.String()
	if !strings.Contains(sql, "count(*)") {
		t.Fatalf("count changed: %s", sql)
	}
	type row struct {
		ID    uint
		Extra string
	}
	var rows []row
	sql = db.Table("scenes").Joins("JOIN x ON x.scene_id = scenes.id").Find(&rows).Statement.SQL.String()
	plain, err := gorm.Open(postgres.New(postgres.Config{DSN: "host=127.0.0.1 user=x dbname=x sslmode=disable"}), &gorm.Config{DryRun: true, DisableAutomaticPing: true})
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	var rows2 []row
	want := plain.Table("scenes").Joins("JOIN x ON x.scene_id = scenes.id").Find(&rows2).Statement.SQL.String()
	if sql != want {
		t.Fatalf("non-scene destination changed: %s, want %s", sql, want)
	}
}
