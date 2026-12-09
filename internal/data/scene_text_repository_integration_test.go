package data

import (
	"reflect"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/lib/pq"

	"goonhub/internal/searchquery"
)

// Integration test of the exact text search (SceneTextRepository): literal substrings with
// symbols, escaping of % _ \, case, fields, exclusions, OR, live scenes only, relevance order.
// Runs on the disposable import test database (GOONHUB_TEST_IMPORT_POSTGRES_DSN); other tests
// share it, so results are restricted to the scenes created here.
func TestSceneTextRepositoryExact(t *testing.T) {
	db := importTestDB(t)
	repo := NewSceneTextRepository(db)
	suffix := uuid.NewString()[:8]
	root := "/exact-text-test/" + suffix

	var mine []uint
	base := time.Now().Add(-time.Hour)
	n := 0
	newScene := func(title, file, desc, studio string) *Scene {
		t.Helper()
		n++
		s := &Scene{
			Title: title, OriginalFilename: file, StoredPath: root + "/" + file, Description: desc, Studio: studio,
			Tags: pq.StringArray{}, Actors: pq.StringArray{},
		}
		s.CreatedAt = base.Add(time.Duration(n) * time.Minute) // later scenes are newer
		if err := db.Create(s).Error; err != nil {
			t.Fatalf("create scene: %v", err)
		}
		mine = append(mine, s.ID)
		return s
	}
	t.Cleanup(func() {
		db.Exec("DELETE FROM scene_actors WHERE scene_id IN ?", mine)
		db.Exec("DELETE FROM scene_tags WHERE scene_id IN ?", mine)
		db.Unscoped().Where("stored_path LIKE ?", root+"/%").Delete(&Scene{})
	})

	menTitle := newScene("[MEN] Big Party", "a.mp4", "", "")
	mentor := newScene("The mentor returns", "b.mp4", "", "")
	percent := newScene("100% Real", "c.mp4", "", "")
	hundred := newScene("100 Real", "d.mp4", "", "")
	underscore := newScene("a_b clip", "e.mp4", "", "")
	axb := newScene("axb clip", "f.mp4", "", "")
	backslash := newScene(`C:\clips`, "g.mp4", "", "")
	menFile := newScene("Holiday", "holiday.[MEN].1080p.mkv", "", "")
	menDesc := newScene("Evening", "h.mp4", "Scene from [men] studio", "")
	menStudio := newScene("Morning", "i.mp4", "", "[MEN] Studios")
	episode := newScene("Show S01E02 pilot -HD", "show.s01e02.x264-HD.mp4", "", "")
	trailer := newScene("[MEN] trailer cut", "j.mp4", "", "")
	newerMenTitle := newScene("Another [MEN] title", "k.mp4", "", "")
	trashed := newScene("[MEN] trashed", "l.mp4", "", "")
	deleted := newScene("[MEN] deleted", "m.mp4", "", "")
	alt := newScene("Renamed", "n.mp4", "", "")
	withActor := newScene("Duo", "o.mp4", "", "")
	withTag := newScene("Solo", "p.mp4", "", "")

	now := time.Now()
	if err := db.Model(&Scene{}).Where("id = ?", trashed.ID).Update("trashed_at", now).Error; err != nil {
		t.Fatalf("trash: %v", err)
	}
	if err := db.Delete(deleted).Error; err != nil {
		t.Fatalf("delete: %v", err)
	}
	if err := db.Exec("INSERT INTO scene_alternative_titles (scene_id, title) VALUES (?, ?)", alt.ID, "old [MEN] name.mp4").Error; err != nil {
		t.Fatalf("alt title: %v", err)
	}
	actor := &Actor{Name: "Zed " + suffix, Aliases: pq.StringArray{"[MEN] Alias " + suffix}}
	if err := db.Create(actor).Error; err != nil {
		t.Fatalf("actor: %v", err)
	}
	t.Cleanup(func() { db.Unscoped().Delete(actor) })
	if err := db.Create(&SceneActor{SceneID: withActor.ID, ActorID: actor.ID}).Error; err != nil {
		t.Fatalf("scene actor: %v", err)
	}
	tag := &Tag{Name: "[MEN]-" + suffix}
	if err := db.Create(tag).Error; err != nil {
		t.Fatalf("tag: %v", err)
	}
	t.Cleanup(func() { db.Delete(tag) })
	if err := db.Create(&SceneTag{SceneID: withTag.ID, TagID: tag.ID}).Error; err != nil {
		t.Fatalf("scene tag: %v", err)
	}

	isMine := map[uint]bool{}
	for _, id := range mine {
		isMine[id] = true
	}
	onlyMine := func(ids []uint) []uint {
		out := []uint{}
		for _, id := range ids {
			if isMine[id] {
				out = append(out, id)
			}
		}
		return out
	}
	all := searchquery.AllFields
	run := func(raw string, scope []searchquery.Field, ranked bool) []uint {
		t.Helper()
		q := searchquery.Parse(raw, searchquery.ModeExact)
		ids, err := repo.ExactSceneIDs(ExactTextQuery{Clauses: q.Clauses, Scope: scope, Ranked: ranked})
		if err != nil {
			t.Fatalf("ExactSceneIDs(%q): %v", raw, err)
		}
		return onlyMine(ids)
	}
	sorted := func(ids ...uint) []uint {
		out := append([]uint{}, ids...)
		for i := range out {
			for j := i + 1; j < len(out); j++ {
				if out[j] < out[i] {
					out[i], out[j] = out[j], out[i]
				}
			}
		}
		return out
	}
	title := []searchquery.Field{searchquery.FieldTitle}
	file := []searchquery.Field{searchquery.FieldFile}
	content := []searchquery.Field{searchquery.FieldTitle, searchquery.FieldDescription, searchquery.FieldActors, searchquery.FieldTags, searchquery.FieldStudio}

	cases := []struct {
		name  string
		raw   string
		scope []searchquery.Field
		want  []uint
	}{
		{"brackets are literal, case-insensitive, live scenes only", "[men]", all,
			sorted(menTitle.ID, menFile.ID, menDesc.ID, menStudio.ID, trailer.ID, newerMenTitle.ID, alt.ID, withActor.ID, withTag.ID)},
		{"men without brackets also matches mentor", "men", title,
			sorted(menTitle.ID, mentor.ID, trailer.ID, newerMenTitle.ID)},
		{"percent is literal", "100%", all, []uint{percent.ID}},
		{"plain 100 matches both", "100", title, sorted(percent.ID, hundred.ID)},
		{"underscore is literal", "a_b", all, []uint{underscore.ID}},
		{"backslash is literal", `C:\clips`, all, []uint{backslash.ID}},
		{"title scope", "[MEN]", title, sorted(menTitle.ID, trailer.ID, newerMenTitle.ID)},
		{"file scope: file name, path, alternative titles", "[MEN]", file, sorted(menFile.ID, alt.ID)},
		{"content scope has no file field", "[MEN]", content,
			sorted(menTitle.ID, menDesc.ID, menStudio.ID, trailer.ID, newerMenTitle.ID, withActor.ID, withTag.ID)},
		{"symbols and digits", "s01e02", all, []uint{episode.ID}},
		{"quoted leading dash", `"-HD"`, all, []uint{episode.ID}},
		{"plain words are one literal", "big party", all, []uint{menTitle.ID}},
		{"plain words in another order do not match", "party big", all, []uint{}},
		{"two literals", `party "[men]"`, all, []uint{menTitle.ID}},
		{"exclusion", "[MEN] -trailer", title, sorted(menTitle.ID, newerMenTitle.ID)},
		{"field prefix and exclusion", `title:"[MEN]" -trailer`, all, sorted(menTitle.ID, newerMenTitle.ID)},
		{"field prefix overrides the scope", "file:1080p", title, []uint{menFile.ID}},
		{"actor alias", "actor:alias " + suffix, title, []uint{}}, // two clauses: alias in actors, suffix in title
		{"actor alias phrase", `actor:"alias ` + suffix + `"`, title, []uint{withActor.ID}},
		{"tag", "tag:" + suffix, title, []uint{withTag.ID}},
		{"studio", "studio:studios", title, []uint{menStudio.ID}},
		{"description", "desc:[men]", title, []uint{menDesc.ID}},
		{"or", "100% OR axb", all, sorted(percent.ID, axb.ID)},
		{"or across fields", "tag:" + suffix + " OR studio:studios", all, sorted(withTag.ID, menStudio.ID)},
		{"nothing", "no such text " + suffix, all, []uint{}},
	}
	for _, tc := range cases {
		got := sorted(run(tc.raw, tc.scope, false)...)
		if !reflect.DeepEqual(got, tc.want) {
			t.Errorf("%s: %q = %v, want %v", tc.name, tc.raw, got, tc.want)
		}
	}

	// Relevance: title matches first (newest first), then file name / path / alternative
	// titles, then the other fields (newest first)
	got := run("[MEN]", all, true)
	want := []uint{newerMenTitle.ID, trailer.ID, menTitle.ID, alt.ID, menFile.ID, withTag.ID, withActor.ID, menStudio.ID, menDesc.ID}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("ranked = %v, want %v", got, want)
	}
	// Without the file field in scope, file matches are "other"
	got = run("[MEN]", content, true)
	want = []uint{newerMenTitle.ID, trailer.ID, menTitle.ID, withTag.ID, withActor.ID, menStudio.ID, menDesc.ID}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("ranked without file = %v, want %v", got, want)
	}

	// Exclusions only: the scenes to remove
	q := searchquery.Parse("-trailer -100%", searchquery.ModeExact)
	excluded, err := repo.ExactExcludedSceneIDs(ExactTextQuery{Clauses: q.Clauses, Scope: all})
	if err != nil {
		t.Fatalf("ExactExcludedSceneIDs: %v", err)
	}
	if got := sorted(onlyMine(excluded)...); !reflect.DeepEqual(got, sorted(trailer.ID, percent.ID)) {
		t.Fatalf("excluded = %v", got)
	}
	if _, err := repo.ExactSceneIDs(ExactTextQuery{Clauses: q.Clauses, Scope: all}); err == nil {
		t.Fatal("a query of exclusions only must be refused by ExactSceneIDs")
	}
}
