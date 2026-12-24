package data

import (
	"errors"
	"fmt"
	"reflect"
	"testing"

	"github.com/lib/pq"
	"gorm.io/gorm"
)

// The ratings and likes of actors and studios behave the same: one scenario for both.
func TestEntityInteractionRepositories(t *testing.T) {
	db := importTestDB(t)
	f := newImportFixture(t, db)
	type repository interface {
		UpsertRating(userID, id uint, rating float64) error
		DeleteRating(userID, id uint) error
		SetLike(userID, id uint) error
		DeleteLike(userID, id uint) error
		IsLiked(userID, id uint) (bool, error)
	}
	actors, studios := NewActorInteractionRepository(db), NewStudioInteractionRepository(db)
	for _, c := range []struct {
		kind   string
		id     uint
		repo   repository
		rating func(id uint) (rating float64, rowID uint, err error)
		all    func(id uint) (float64, bool, error)
		liked  func() ([]uint, error)
	}{
		{"actor", f.actor.ID, actors, func(id uint) (float64, uint, error) {
			r, err := actors.GetRating(f.user.ID, id)
			if err != nil {
				return 0, 0, err
			}
			return r.Rating, r.ID, nil
		}, func(id uint) (float64, bool, error) {
			i, err := actors.GetAllInteractions(f.user.ID, id)
			if err != nil {
				return 0, false, err
			}
			return i.Rating, i.Liked, nil
		}, func() ([]uint, error) { return actors.GetLikedActorIDs(f.user.ID) }},
		{"studio", f.studio.ID, studios, func(id uint) (float64, uint, error) {
			r, err := studios.GetRating(f.user.ID, id)
			if err != nil {
				return 0, 0, err
			}
			return r.Rating, r.ID, nil
		}, func(id uint) (float64, bool, error) {
			i, err := studios.GetAllInteractions(f.user.ID, id)
			if err != nil {
				return 0, false, err
			}
			return i.Rating, i.Liked, nil
		}, func() ([]uint, error) { return studios.GetLikedStudioIDs(f.user.ID) }},
	} {
		t.Run(c.kind, func(t *testing.T) {
			must := func(err error) {
				t.Helper()
				if err != nil {
					t.Fatal(err)
				}
			}
			wantState := func(rating float64, liked bool) {
				t.Helper()
				r, l, err := c.all(c.id)
				if r != rating || l != liked || err != nil {
					t.Errorf("interactions: %v %v %v, want %v %v", r, l, err, rating, liked)
				}
				if l, err := c.repo.IsLiked(f.user.ID, c.id); l != liked || err != nil {
					t.Errorf("liked: %v %v, want %v", l, err, liked)
				}
				ids, err := c.liked()
				if want := map[bool]int{true: 1}[liked]; len(ids) != want || err != nil {
					t.Errorf("liked IDs: %v %v", ids, err)
				}
			}

			wantState(0, false)
			if _, _, err := c.rating(c.id); !errors.Is(err, gorm.ErrRecordNotFound) {
				t.Fatalf("without rating: %v", err)
			}
			must(c.repo.UpsertRating(f.user.ID, c.id, 3.5))
			_, row, err := c.rating(c.id)
			must(err)
			// The second rating updates the row, a second like changes nothing
			must(c.repo.UpsertRating(f.user.ID, c.id, 4))
			if r, again, err := c.rating(c.id); r != 4 || again != row || err != nil {
				t.Fatalf("updated rating: %v row %d (was %d) %v", r, again, row, err)
			}
			must(c.repo.SetLike(f.user.ID, c.id))
			must(c.repo.SetLike(f.user.ID, c.id))
			wantState(4, true)
			must(c.repo.DeleteRating(f.user.ID, c.id))
			wantState(0, true)
			must(c.repo.DeleteLike(f.user.ID, c.id))
			must(c.repo.DeleteLike(f.user.ID, c.id))
			wantState(0, false)
		})
	}
}

// The scene links of tags and actors behave the same: one scenario for both.
func TestSceneLinkRepositories(t *testing.T) {
	db := importTestDB(t)
	f := newImportFixture(t, db)
	second := Actor{Name: "Second " + f.actor.Name}
	if err := db.Create(&second).Error; err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := db.Unscoped().Delete(&second).Error; err != nil {
			t.Errorf("cleanup: %v", err)
		}
	})
	scenes := make([]Scene, 3)
	for i, name := range []string{"a", "b", "c"} {
		scenes[i] = Scene{Title: "links", Tags: pq.StringArray{}, Actors: pq.StringArray{}, StoredPath: "/import-test/" + f.user.Username[len("import-test-"):] + "/" + name + ".mp4"}
		if err := db.Create(&scenes[i]).Error; err != nil {
			t.Fatal(err)
		}
	}
	s1, s2, s3 := scenes[0].ID, scenes[1].ID, scenes[2].ID
	tags, actors := NewTagRepository(db), NewActorRepository(db)

	for _, c := range []struct {
		kind, table, column  string
		a, b                 uint
		set                  func(sceneID uint, ids []uint) error
		add, remove, replace func(sceneIDs, ids []uint) error
	}{
		{"tag", "scene_tags", "tag_id", f.tags[0].ID, f.tags[1].ID,
			tags.SetSceneTags, tags.BulkAddTagsToScenes, tags.BulkRemoveTagsFromScenes, tags.BulkReplaceTagsForScenes},
		{"actor", "scene_actors", "actor_id", f.actor.ID, second.ID,
			actors.SetSceneActors, actors.BulkAddActorsToScenes, actors.BulkRemoveActorsFromScenes, actors.BulkReplaceActorsForScenes},
	} {
		t.Run(c.kind, func(t *testing.T) {
			step := func(name string, err error, want map[uint][]uint) {
				t.Helper()
				if err != nil {
					t.Fatalf("%s: %v", name, err)
				}
				for _, scene := range []uint{s1, s2, s3} {
					var got []uint
					if err := db.Table(c.table).Where("scene_id = ?", scene).Order("id").Pluck(c.column, &got).Error; err != nil {
						t.Fatal(err)
					}
					if len(got) != len(want[scene]) || len(got) > 0 && !reflect.DeepEqual(got, want[scene]) {
						t.Errorf("%s: scene %d has %v, want %v", name, scene, got, want[scene])
					}
				}
			}
			a, b := c.a, c.b
			step("set", c.set(s1, []uint{b, a}), map[uint][]uint{s1: {b, a}})
			step("set again", c.set(s1, []uint{a}), map[uint][]uint{s1: {a}})
			step("add keeps the existing links", c.add([]uint{s1, s2}, []uint{a, b}), map[uint][]uint{s1: {a, b}, s2: {a, b}})
			step("add nothing", c.add([]uint{s1, s2}, nil), map[uint][]uint{s1: {a, b}, s2: {a, b}})
			step("add to nothing", c.add(nil, []uint{a}), map[uint][]uint{s1: {a, b}, s2: {a, b}})
			step("remove", c.remove([]uint{s1, s3}, []uint{a}), map[uint][]uint{s1: {b}, s2: {a, b}})
			step("remove nothing", c.remove([]uint{s1}, nil), map[uint][]uint{s1: {b}, s2: {a, b}})
			step("replace", c.replace([]uint{s1, s3}, []uint{b, a}), map[uint][]uint{s1: {b, a}, s2: {a, b}, s3: {b, a}})
			step("replace for no scene", c.replace(nil, []uint{a}), map[uint][]uint{s1: {b, a}, s2: {a, b}, s3: {b, a}})
			step("replace by nothing", c.replace([]uint{s1}, nil), map[uint][]uint{s2: {a, b}, s3: {b, a}})
			step("set nothing", c.set(s3, nil), map[uint][]uint{s2: {a, b}})
			// A failed write leaves the links as they were
			if err := c.replace([]uint{s2}, []uint{a, 1 << 30}); err == nil {
				t.Error("an unknown ID must be refused")
			}
			if err := c.set(s2, []uint{1 << 30}); err == nil {
				t.Error("an unknown ID must be refused")
			}
			step("after the failures", nil, map[uint][]uint{s2: {a, b}})
		})
	}
}

// PostgreSQL takes at most 65535 parameters per statement and a link needs two: a big
// selection with several tags needs more than one insert.
func TestSceneLinkRepositories_BigSelection(t *testing.T) {
	db := importTestDB(t)
	f := newImportFixture(t, db)
	suffix := f.user.Username[len("import-test-"):]
	scenes, tags := make([]Scene, 300), make([]Tag, 120)
	sceneIDs, tagIDs := make([]uint, len(scenes)), make([]uint, len(tags))
	for i := range scenes {
		scenes[i] = Scene{Title: "links", Tags: pq.StringArray{}, Actors: pq.StringArray{}, StoredPath: fmt.Sprintf("/import-test/%s/%d.mp4", suffix, i)}
	}
	for i := range tags {
		tags[i] = Tag{Name: fmt.Sprintf("big-%s-%d", suffix, i)}
	}
	if err := db.CreateInBatches(&scenes, 100).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Create(&tags).Error; err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := db.Delete(&tags).Error; err != nil {
			t.Errorf("cleanup: %v", err)
		}
	})
	for i := range scenes {
		sceneIDs[i] = scenes[i].ID
	}
	for i := range tags {
		tagIDs[i] = tags[i].ID
	}

	repo := NewTagRepository(db)
	for _, c := range []struct {
		name  string
		write func(sceneIDs, tagIDs []uint) error
	}{{"add", repo.BulkAddTagsToScenes}, {"add again", repo.BulkAddTagsToScenes}, {"replace", repo.BulkReplaceTagsForScenes}} {
		name := c.name
		if err := c.write(sceneIDs, tagIDs); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		var links int64
		if err := db.Model(&SceneTag{}).Where("scene_id IN ?", sceneIDs).Count(&links).Error; err != nil || links != 36000 {
			t.Fatalf("%s: %d links %v, want 36000", name, links, err)
		}
	}
	// All or nothing, whatever the batch that fails
	if err := repo.BulkReplaceTagsForScenes(sceneIDs, append(append([]uint{}, tagIDs[:119]...), 1<<30)); err == nil {
		t.Fatal("an unknown tag must be refused")
	}
	if err := repo.BulkAddTagsToScenes(sceneIDs[:1], []uint{f.tags[0].ID, 1 << 30}); err == nil {
		t.Fatal("an unknown tag must be refused")
	}
	var links int64
	if err := db.Model(&SceneTag{}).Where("scene_id IN ?", sceneIDs).Count(&links).Error; err != nil || links != 36000 {
		t.Fatalf("after a failure: %d links %v, want 36000", links, err)
	}
}
