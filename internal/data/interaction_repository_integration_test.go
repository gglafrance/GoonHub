package data

import (
	"errors"
	"reflect"
	"slices"
	"testing"
	"time"

	"github.com/lib/pq"
	"gorm.io/gorm"
)

// Integration tests of the interactions (ratings, likes, O) on the disposable import test
// database (GOONHUB_TEST_IMPORT_POSTGRES_DSN).

type interactionFixture struct {
	db     *gorm.DB
	repo   *InteractionRepositoryImpl
	user   uint
	other  uint
	scenes []uint
}

func newInteractionFixture(t *testing.T, scenes int) *interactionFixture {
	t.Helper()
	db := importTestDB(t)
	base := newImportFixture(t, db)
	f := &interactionFixture{db: db, repo: NewInteractionRepository(db), user: base.user.ID}
	other := User{Username: base.user.Username + "-other", Password: "x", Role: "user"}
	if err := db.Create(&other).Error; err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Delete(&other) })
	f.other = other.ID
	for i := range scenes {
		s := &Scene{Title: "s", StoredPath: "/import-test/" + base.user.Username[len("import-test-"):] + "/" + string(rune('a'+i)) + ".mp4", Tags: pq.StringArray{}, Actors: pq.StringArray{}}
		if err := db.Create(s).Error; err != nil {
			t.Fatal(err)
		}
		f.scenes = append(f.scenes, s.ID)
	}
	return f
}

func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func sorted(ids []uint, err error) []uint {
	if err != nil {
		panic(err)
	}
	out := append([]uint{}, ids...)
	slices.Sort(out)
	return out
}

func TestInteractionsOfAScene(t *testing.T) {
	f := newInteractionFixture(t, 1)
	scene := f.scenes[0]
	all := func(user uint) SceneInteractions {
		t.Helper()
		got, err := f.repo.GetAllInteractions(user, scene)
		must(t, err)
		return *got
	}
	if got := all(f.user); got != (SceneInteractions{}) {
		t.Fatalf("before = %+v", got)
	}
	if _, err := f.repo.GetRating(f.user, scene); !errors.Is(err, gorm.ErrRecordNotFound) {
		t.Fatalf("rating of a scene never rated: %v", err)
	}

	must(t, f.repo.UpsertRating(f.user, scene, 3))
	must(t, f.repo.UpsertRating(f.user, scene, 4.5))
	must(t, f.repo.SetLike(f.user, scene))
	must(t, f.repo.SetLike(f.user, scene))
	for want := 1; want <= 2; want++ {
		if n, err := f.repo.IncrementJizzed(f.user, scene); err != nil || n != want {
			t.Fatalf("O number %d = %d, %v", want, n, err)
		}
	}
	if got := all(f.user); got != (SceneInteractions{Rating: 4.5, Liked: true, JizzedCount: 2}) {
		t.Fatalf("interactions = %+v", got)
	}
	if got := all(f.other); got != (SceneInteractions{}) {
		t.Fatalf("interactions of the other user = %+v", got)
	}
	if events, err := f.repo.GetJizzEvents(f.user, scene); err != nil || len(events) != 2 || events[0].JizzedAt.Before(events[1].JizzedAt) {
		t.Fatalf("events = %+v, %v", events, err)
	}
	if liked, err := f.repo.IsLiked(f.user, scene); err != nil || !liked {
		t.Fatalf("liked = %v, %v", liked, err)
	}

	must(t, f.repo.DeleteLike(f.user, scene))
	must(t, f.repo.DeleteRating(f.user, scene))
	must(t, f.repo.SetJizzedCount(f.user, scene, 0))
	if got := all(f.user); got != (SceneInteractions{}) {
		t.Fatalf("after = %+v", got)
	}
}

func TestInteractionFiltersAndMaps(t *testing.T) {
	f := newInteractionFixture(t, 4)
	low, high, none, foreign := f.scenes[0], f.scenes[1], f.scenes[2], f.scenes[3]
	must(t, f.repo.UpsertRating(f.user, low, 2))
	must(t, f.repo.UpsertRating(f.user, high, 4))
	must(t, f.repo.SetLike(f.user, high))
	must(t, f.repo.SetJizzedCount(f.user, low, 1))
	must(t, f.repo.SetJizzedCount(f.user, high, 5))
	must(t, f.repo.UpsertRating(f.other, foreign, 5))
	must(t, f.repo.SetLike(f.other, foreign))
	must(t, f.repo.SetJizzedCount(f.other, foreign, 9))

	for _, tc := range []struct {
		min, max float64
		want     []uint
	}{{0, 0, []uint{low, high}}, {2, 0, []uint{low, high}}, {2.5, 0, []uint{high}}, {0, 2, []uint{low}}, {4.5, 5, []uint{}}} {
		if got := sorted(f.repo.GetRatedSceneIDs(f.user, tc.min, tc.max)); !slices.Equal(got, tc.want) {
			t.Errorf("rated %v to %v = %v, want %v", tc.min, tc.max, got, tc.want)
		}
	}
	for _, tc := range []struct {
		min, max int
		want     []uint
	}{{0, 0, []uint{low, high}}, {1, 0, []uint{low, high}}, {2, 0, []uint{high}}, {0, 1, []uint{low}}, {2, 4, []uint{}}} {
		if got := sorted(f.repo.GetJizzedSceneIDs(f.user, tc.min, tc.max)); !slices.Equal(got, tc.want) {
			t.Errorf("O %d to %d = %v, want %v", tc.min, tc.max, got, tc.want)
		}
	}
	if got := sorted(f.repo.GetLikedSceneIDs(f.user)); !slices.Equal(got, []uint{high}) {
		t.Errorf("liked = %v", got)
	}

	likes, err := f.repo.GetLikesBySceneIDs(f.user, f.scenes)
	must(t, err)
	ratings, err := f.repo.GetRatingsBySceneIDs(f.user, f.scenes)
	must(t, err)
	counts, err := f.repo.GetJizzCountsBySceneIDs(f.user, f.scenes)
	must(t, err)
	if !reflect.DeepEqual(likes, map[uint]bool{high: true}) || !reflect.DeepEqual(ratings, map[uint]float64{low: 2, high: 4}) || !reflect.DeepEqual(counts, map[uint]int{low: 1, high: 5}) {
		t.Errorf("likes %v, ratings %v, counts %v (scene %d has none)", likes, ratings, counts, none)
	}
	if likes, err = f.repo.GetLikesBySceneIDs(f.user, nil); err != nil || likes == nil || len(likes) != 0 {
		t.Errorf("likes of no scene = %v, %v", likes, err)
	}
}

// The scenes with markers are those of the user and of the users who share their markers.
func TestGetMarkedSceneIDs(t *testing.T) {
	f := newInteractionFixture(t, 2)
	mine, theirs := f.scenes[0], f.scenes[1]
	for scene, user := range map[uint]uint{mine: f.user, theirs: f.other} {
		must(t, f.db.Create(&UserSceneMarker{UserID: user, SceneID: scene, Timestamp: 1}).Error)
	}
	marked := func() []uint {
		out := []uint{}
		for _, id := range sorted(f.repo.GetMarkedSceneIDs(f.user)) {
			if slices.Contains(f.scenes, id) {
				out = append(out, id)
			}
		}
		return out
	}
	if got := marked(); !slices.Equal(got, []uint{mine}) {
		t.Fatalf("marked = %v, want %d", got, mine)
	}
	must(t, f.db.Exec("UPDATE users SET share_markers = TRUE WHERE id = ?", f.other).Error)
	if got := marked(); !slices.Equal(got, []uint{mine, theirs}) {
		t.Fatalf("marked once shared = %v", got)
	}
}

// Resolving duplicates moves the interactions to the scene kept; what the user already said about
// it is not replaced.
func TestReassignInteractionsToScene(t *testing.T) {
	f := newInteractionFixture(t, 2)
	from, to := f.scenes[0], f.scenes[1]
	at := time.Now().UTC().Truncate(time.Microsecond)
	must(t, f.repo.UpsertRating(f.user, from, 1))
	must(t, f.repo.SetLike(f.user, from))
	_, err := f.repo.IncrementJizzedBulk(f.user, []uint{from}, at)
	must(t, err)
	must(t, f.repo.UpsertRating(f.other, from, 2))
	must(t, f.repo.UpsertRating(f.other, to, 5))
	for _, scene := range []uint{from, to} {
		_, err := f.repo.IncrementJizzedBulk(f.other, []uint{scene}, at)
		must(t, err)
	}

	must(t, f.repo.ReassignInteractionsToScene(from, to))
	for user, want := range map[uint]SceneInteractions{f.user: {Rating: 1, Liked: true, JizzedCount: 1}, f.other: {Rating: 5, JizzedCount: 1}} {
		got, err := f.repo.GetAllInteractions(user, to)
		must(t, err)
		if *got != want {
			t.Errorf("user %d on the scene kept = %+v, want %+v", user, *got, want)
		}
		if got, _ := f.repo.GetAllInteractions(user, from); *got != (SceneInteractions{}) {
			t.Errorf("user %d still has %+v on the other scene", user, *got)
		}
		// The O of the same instant on both scenes is one event
		events, err := f.repo.GetJizzEvents(user, to)
		must(t, err)
		if len(events) != 1 || !events[0].JizzedAt.Equal(at) {
			t.Errorf("events of the user %d = %+v", user, events)
		}
		if events, _ := f.repo.GetJizzEvents(user, from); len(events) != 0 {
			t.Errorf("events left on the other scene: %+v", events)
		}
	}
}
