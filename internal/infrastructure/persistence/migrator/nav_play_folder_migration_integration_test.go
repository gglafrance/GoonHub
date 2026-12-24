package migrator

import (
	"database/sql"
	"encoding/json"
	"errors"
	"os"
	"reflect"
	"testing"

	"github.com/golang-migrate/migrate/v4"
	"github.com/golang-migrate/migrate/v4/source/iofs"
	_ "github.com/lib/pq"
)

// navPlayFolderMigration puts the entertainment pages of the stored header layouts in the Play
// folder (docs/NAVIGATION.md).
const navPlayFolderMigration = 156

// It needs a disposable database of its own: GOONHUB_TEST_MIGRATION_POSTGRES_DSN.
func TestMigrationNavPlayFolder(t *testing.T) {
	dsn := os.Getenv("GOONHUB_TEST_MIGRATION_POSTGRES_DSN")
	if dsn == "" {
		t.Skip("GOONHUB_TEST_MIGRATION_POSTGRES_DSN not set")
	}
	source, err := iofs.New(migrations, "migrations")
	if err != nil {
		t.Fatalf("migration source: %v", err)
	}
	prev, err := source.Prev(navPlayFolderMigration)
	if err != nil {
		t.Fatalf("previous migration: %v", err)
	}
	m, err := migrate.NewWithSourceInstance("iofs", source, dsn)
	if err != nil {
		t.Fatalf("migrate: %v", err)
	}
	defer m.Close()
	db, err := sql.Open("postgres", dsn)
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	t.Cleanup(func() { _ = db.Close() })
	step := func(v uint) {
		if err := m.Migrate(v); err != nil && !errors.Is(err, migrate.ErrNoChange) {
			t.Fatalf("migrate to %d: %v", v, err)
		}
	}
	step(prev)

	const play = `{"id":"play","name":"Play","icon":"heroicons:puzzle-piece","items":`
	tests := []struct{ name, before, after string }{
		{
			"no folder: every page moves, listed or not",
			`{"version":1,"bars":{"top":{"left":["logo"],"center":["tv"],"right":[]},"nav":{"left":["search","duels","history"],"center":[],"right":["triage"]}},"folders":[],"hidden":[]}`,
			`{"version":1,"bars":{"top":{"left":["logo"],"center":[],"right":[]},"nav":{"left":["search","history","folder:play"],"center":[],"right":["triage"]}},"folders":[` + play + `["swipe_match","pmv","library_map","duels","tier_lists","tv"]}],"hidden":[]}`,
		},
		{
			"hidden pages and the folders of the user are kept",
			`{"version":1,"bars":{"top":{"left":[],"center":[],"right":[]},"nav":{"left":["pmv","folder:fun"],"center":[],"right":[]}},"folders":[{"id":"fun","name":"Fun","icon":"x","items":["duels"]}],"hidden":["tv"]}`,
			`{"version":1,"bars":{"top":{"left":[],"center":[],"right":[]},"nav":{"left":["folder:fun","folder:play"],"center":[],"right":[]}},"folders":[{"id":"fun","name":"Fun","icon":"x","items":["duels"]},` + play + `["swipe_match","pmv","library_map","tier_lists"]}],"hidden":["tv"]}`,
		},
		{
			"a Play folder already there is completed where it is",
			`{"version":1,"bars":{"top":{"left":[],"center":[],"right":[]},"nav":{"left":["folder:play","tv"],"center":[],"right":[]}},"folders":[` + play + `["swipe_match","pmv","library_map","duels","tier_lists"]}],"hidden":[]}`,
			`{"version":1,"bars":{"top":{"left":[],"center":[],"right":[]},"nav":{"left":["folder:play"],"center":[],"right":[]}},"folders":[` + play + `["swipe_match","pmv","library_map","duels","tier_lists","tv"]}],"hidden":[]}`,
		},
		{"a layout without bars is left alone", `{"version":1}`, `{"version":1}`},
	}
	ids := make([]int64, len(tests))
	for i, tt := range tests {
		if err := db.QueryRow(`INSERT INTO users (username, password, role) VALUES ('nav-play-' || $1::text, 'x', 'user') RETURNING id`, i).Scan(&ids[i]); err != nil {
			t.Fatalf("insert user: %v", err)
		}
		id := ids[i]
		t.Cleanup(func() { _, _ = db.Exec(`DELETE FROM users WHERE id = $1`, id) })
		if _, err := db.Exec(`INSERT INTO user_nav_layouts (user_id, layout) VALUES ($1, $2)`, id, tt.before); err != nil {
			t.Fatalf("insert layout: %v", err)
		}
	}

	step(navPlayFolderMigration)
	check := func() {
		for i, tt := range tests {
			var raw string
			if err := db.QueryRow(`SELECT layout FROM user_nav_layouts WHERE user_id = $1`, ids[i]).Scan(&raw); err != nil {
				t.Fatalf("%s: %v", tt.name, err)
			}
			var got, want any
			_ = json.Unmarshal([]byte(raw), &got)
			if err := json.Unmarshal([]byte(tt.after), &want); err != nil {
				t.Fatalf("%s: bad expectation: %v", tt.name, err)
			}
			if !reflect.DeepEqual(got, want) {
				t.Errorf("%s: layout = %s, want %s", tt.name, raw, tt.after)
			}
		}
	}
	check()

	// down keeps the folder, up again changes nothing
	step(prev)
	step(navPlayFolderMigration)
	check()
}
