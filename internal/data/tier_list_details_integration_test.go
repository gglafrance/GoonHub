package data

import (
	"reflect"
	"testing"
)

func TestTierListItemDetails(t *testing.T) {
	f := newDuelFixture(t)
	repo := NewTierListRepository(f.db)
	ids := f.scenes(4)
	actor, studio := f.base.actor, f.base.studio
	marker := &UserSceneMarker{UserID: f.userID, SceneID: ids[0], Timestamp: 5, Label: "m"}
	f.must(f.db.Create(marker).Error)
	exec := func(sql string, args ...any) {
		t.Helper()
		f.must(f.db.Exec(sql, args...).Error)
	}
	exec(`UPDATE scenes SET studio_id = ?, view_count = 7 WHERE id = ANY(?)`, studio.ID, uintsToInt64Array(ids[:3]))
	exec(`INSERT INTO scene_actors (scene_id, actor_id) SELECT unnest(?::bigint[]), ?`, uintsToInt64Array(ids[:3]), actor.ID)
	exec(`UPDATE scenes SET trashed_at = NOW() WHERE id = ?`, ids[2])
	exec(`INSERT INTO user_scene_ratings (user_id, scene_id, rating) VALUES (?, ?, 4.5)`, f.userID, ids[0])
	exec(`INSERT INTO user_scene_likes (user_id, scene_id) VALUES (?, ?)`, f.userID, ids[0])
	exec(`INSERT INTO user_actor_ratings (user_id, actor_id, rating) VALUES (?, ?, 3)`, f.userID, actor.ID)
	exec(`INSERT INTO user_studio_likes (user_id, studio_id) VALUES (?, ?)`, f.userID, studio.ID)

	get := func(userID uint, itemType string, id uint) TierItemDetails {
		t.Helper()
		m, err := repo.ItemDetails(userID, itemType, []uint{id})
		f.must(err)
		if len(m) != 1 {
			t.Fatalf("%s details = %+v", itemType, m)
		}
		return m[id]
	}
	named := []string{actor.Name}
	d := get(f.userID, RankedScene, ids[0])
	if d.Stars != 4.5 || !d.Liked || d.Views != 7 || d.Studio != studio.Name || !reflect.DeepEqual([]string(d.Actors), named) {
		t.Errorf("scene = %+v", d)
	}
	if d := get(f.userID, RankedScene, ids[3]); d.Stars != 0 || d.Liked || d.Studio != "" || len(d.Actors) != 0 {
		t.Errorf("bare scene = %+v", d)
	}
	// A marker has what its scene has
	if d := get(f.userID, RankedMarker, marker.ID); d.Stars != 4.5 || !d.Liked || d.Studio != studio.Name || !reflect.DeepEqual([]string(d.Actors), named) {
		t.Errorf("marker = %+v", d)
	}
	// The trashed scene does not count
	if d := get(f.userID, RankedActor, actor.ID); d.SceneCount != 2 || d.Stars != 3 || d.Liked {
		t.Errorf("actor = %+v", d)
	}
	if d := get(f.userID, RankedStudio, studio.ID); d.SceneCount != 2 || d.Stars != 0 || !d.Liked {
		t.Errorf("studio = %+v", d)
	}
	// Somebody else gets neither the stars nor the likes
	other := f.userID + 1_000_000
	for itemType, id := range map[string]uint{RankedScene: ids[0], RankedMarker: marker.ID, RankedActor: actor.ID, RankedStudio: studio.ID} {
		if d := get(other, itemType, id); d.Stars != 0 || d.Liked {
			t.Errorf("%s for somebody else = %+v", itemType, d)
		}
	}
	if m, err := repo.ItemDetails(f.userID, RankedScene, nil); err != nil || len(m) != 0 {
		t.Errorf("no item = %v, %v", m, err)
	}
	if _, err := repo.ItemDetails(f.userID, "x", ids); err == nil {
		t.Error("an unknown type was read")
	}
}
