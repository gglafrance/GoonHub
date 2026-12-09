package data

import (
	"testing"
	"time"

	"github.com/lib/pq"
)

// Integration test of the playlist audiences (PlaylistOthersVisibleSQL), the list scopes, the
// explicit shares and Duplicate, on the disposable import test database
// (GOONHUB_TEST_IMPORT_POSTGRES_DSN).
func TestPlaylistAudiencesAndScopes(t *testing.T) {
	db := importTestDB(t)
	f := newImportFixture(t, db)
	repo := NewPlaylistRepository(db)
	owner := f.user

	newUser := func(name string) User {
		u := User{Username: owner.Username + "-" + name, Password: "x", Role: "user"}
		if err := db.Create(&u).Error; err != nil {
			t.Fatalf("create user: %v", err)
		}
		t.Cleanup(func() { db.Delete(&u) })
		return u
	}
	friend := newUser("friend")
	mutual := newUser("mutual")
	follower := newUser("follower")
	stranger := newUser("stranger")
	named := newUser("named")
	exFriend := newUser("exfriend")

	befriend := func(a, b uint) {
		lo, hi := a, b
		if lo > hi {
			lo, hi = hi, lo
		}
		if err := db.Exec("INSERT INTO user_friendships (user_low_id, user_high_id) VALUES (?, ?)", lo, hi).Error; err != nil {
			t.Fatalf("friendship: %v", err)
		}
	}
	follow := func(from, to uint) {
		if err := db.Exec("INSERT INTO user_follows (follower_id, followed_id) VALUES (?, ?)", from, to).Error; err != nil {
			t.Fatalf("follow: %v", err)
		}
	}
	befriend(owner.ID, friend.ID)
	befriend(owner.ID, named.ID)
	follow(mutual.ID, owner.ID)
	follow(owner.ID, mutual.ID)
	follow(follower.ID, owner.ID)
	// The owner follows the stranger: following them back is what makes a mutual
	follow(owner.ID, stranger.ID)

	pl := map[string]*Playlist{}
	for _, v := range []string{"private", "friends", "mutuals", "followers", "public"} {
		p := &Playlist{UserID: owner.ID, Name: "aud-" + v, Visibility: v}
		if err := repo.Create(p); err != nil {
			t.Fatalf("create playlist: %v", err)
		}
		pl[v] = p
	}
	t.Cleanup(func() { db.Where("user_id = ?", owner.ID).Delete(&Playlist{}) })
	if err := db.Create(&Playlist{UserID: owner.ID, Name: "bad", Visibility: "unlisted"}).Error; err == nil {
		t.Fatal("an unknown visibility must be refused")
	}

	// Explicit shares: a friend, and a former friend (the share no longer counts)
	if err := repo.SetUserShares(pl["private"].ID, []uint{named.ID, exFriend.ID}); err != nil {
		t.Fatalf("SetUserShares: %v", err)
	}
	if err := repo.SetUserShares(pl["private"].ID, []uint{exFriend.ID, named.ID}); err != nil {
		t.Fatalf("SetUserShares (replace): %v", err)
	}
	shares, err := repo.ListUserShares(pl["private"].ID)
	if err != nil || len(shares) != 2 {
		t.Fatalf("ListUserShares = %+v, %v", shares, err)
	}

	ids := []uint{pl["private"].ID, pl["friends"].ID, pl["mutuals"].ID, pl["followers"].ID, pl["public"].ID}
	want := map[uint][]string{
		friend.ID:   {"friends", "mutuals", "followers", "public"},
		mutual.ID:   {"mutuals", "followers", "public"},
		follower.ID: {"followers", "public"},
		stranger.ID: {"public"},
		named.ID:    {"private", "friends", "mutuals", "followers", "public"},
		exFriend.ID: {"public"},
	}
	for viewer, visible := range want {
		got, err := repo.VisibleTo(viewer, ids)
		if err != nil {
			t.Fatalf("VisibleTo: %v", err)
		}
		expected := map[uint]bool{}
		for _, v := range visible {
			expected[pl[v].ID] = true
		}
		for v, p := range pl {
			if got[p.ID] != expected[p.ID] {
				t.Fatalf("viewer %d, playlist %s: visible = %v, want %v", viewer, v, got[p.ID], expected[p.ID])
			}
		}
	}

	list := func(params PlaylistListParams) []string {
		t.Helper()
		params.Limit = 50
		params.Sort = "name_asc"
		rows, total, err := repo.List(params)
		if err != nil {
			t.Fatalf("List %+v: %v", params, err)
		}
		if int(total) != len(rows) {
			t.Fatalf("total %d for %d rows", total, len(rows))
		}
		names := make([]string, len(rows))
		for i, r := range rows {
			names[i] = r.Name
		}
		return names
	}
	same := func(got []string, want ...string) {
		t.Helper()
		if len(got) != len(want) {
			t.Fatalf("got %v, want %v", got, want)
		}
		for i := range got {
			if got[i] != want[i] {
				t.Fatalf("got %v, want %v", got, want)
			}
		}
	}

	same(list(PlaylistListParams{UserID: owner.ID, Owner: PlaylistScopeMine, CanViewOthers: true}),
		"aud-followers", "aud-friends", "aud-mutuals", "aud-private", "aud-public")
	// Follower: the followers playlist, and the public one of someone they follow
	same(list(PlaylistListParams{UserID: follower.ID, Owner: PlaylistScopeShared, CanViewOthers: true}),
		"aud-followers", "aud-public")
	// A stranger is in no audience: nothing shared, the public one in Public and All
	same(list(PlaylistListParams{UserID: stranger.ID, Owner: PlaylistScopeShared, CanViewOthers: true}))
	same(list(PlaylistListParams{UserID: stranger.ID, Owner: PlaylistScopePublic, CanViewOthers: true}), "aud-public")
	same(list(PlaylistListParams{UserID: stranger.ID, Owner: PlaylistScopeAll, CanViewOthers: true}), "aud-public")
	// Without playlists:view_public, only one's own playlists
	same(list(PlaylistListParams{UserID: stranger.ID, Owner: PlaylistScopeAll}))
	same(list(PlaylistListParams{UserID: follower.ID, Owner: PlaylistScopeShared}))
	// A user's playlists as a mutual sees them, filtered by visibility
	same(list(PlaylistListParams{UserID: mutual.ID, Owner: PlaylistScopeUser, OwnerID: owner.ID, CanViewOthers: true}),
		"aud-followers", "aud-mutuals", "aud-public")
	same(list(PlaylistListParams{UserID: mutual.ID, Owner: PlaylistScopeUser, OwnerID: owner.ID, CanViewOthers: true, Visibility: "mutuals"}),
		"aud-mutuals")
	// The named friend sees the private one shared with them
	same(list(PlaylistListParams{UserID: named.ID, Owner: PlaylistScopeShared, CanViewOthers: true}),
		"aud-followers", "aud-friends", "aud-mutuals", "aud-private", "aud-public")

	// Liked: only the liked playlists the viewer still sees
	for _, p := range []*Playlist{pl["followers"], pl["private"]} {
		if err := db.Create(&PlaylistLike{UserID: follower.ID, PlaylistID: p.ID, CreatedAt: time.Now()}).Error; err != nil {
			t.Fatalf("like: %v", err)
		}
	}
	same(list(PlaylistListParams{UserID: follower.ID, Owner: PlaylistScopeLiked, CanViewOthers: true}), "aud-followers")
	// Most liked first
	rows, _, err := repo.List(PlaylistListParams{UserID: owner.ID, Owner: PlaylistScopeMine, Sort: "like_count_desc", Limit: 10})
	if err != nil || len(rows) != 5 || rows[0].ID != pl["private"].ID && rows[0].ID != pl["followers"].ID {
		t.Fatalf("most liked = %+v, %v", rows, err)
	}

	// Duplicate: a scene playlist keeps its live scenes in order and its tags
	base := "/import-test/" + owner.Username[len("import-test-"):] + "/"
	newScene := func(name string) *Scene {
		s := &Scene{Title: name, StoredPath: base + name + ".mp4", Tags: pq.StringArray{}, Actors: pq.StringArray{}}
		if err := db.Create(s).Error; err != nil {
			t.Fatalf("create scene: %v", err)
		}
		return s
	}
	a, b, trashed := newScene("dup-a"), newScene("dup-b"), newScene("dup-trashed")
	if err := db.Model(trashed).Update("trashed_at", time.Now()).Error; err != nil {
		t.Fatalf("trash: %v", err)
	}
	if err := repo.AddScenes(pl["public"].ID, []uint{b.ID, trashed.ID, a.ID}, 0); err != nil {
		t.Fatalf("AddScenes: %v", err)
	}
	if err := repo.SetPlaylistTags(pl["public"].ID, []uint{f.tags[0].ID}); err != nil {
		t.Fatalf("SetPlaylistTags: %v", err)
	}
	cp := &Playlist{UserID: follower.ID, Name: "aud-public (copy)", Visibility: PlaylistVisibilityPrivate, Kind: PlaylistKindScenes}
	if err := repo.Duplicate(pl["public"].ID, cp, nil); err != nil {
		t.Fatalf("Duplicate: %v", err)
	}
	scenes, err := repo.GetPlaylistScenes(cp.ID)
	if err != nil || len(scenes) != 2 || scenes[0].SceneID != b.ID || scenes[1].SceneID != a.ID || scenes[0].Position != 0 || scenes[1].Position != 1 {
		t.Fatalf("copied scenes = %+v, %v", scenes, err)
	}
	tags, err := repo.GetPlaylistTags(cp.ID)
	if err != nil || len(tags) != 1 || tags[0].ID != f.tags[0].ID {
		t.Fatalf("copied tags = %+v, %v", tags, err)
	}

	// Duplicate: a marker playlist gets the given markers in that order
	m1 := &UserSceneMarker{UserID: owner.ID, SceneID: a.ID, Timestamp: 5, Label: "x", Color: "#FFFFFF"}
	m2 := &UserSceneMarker{UserID: owner.ID, SceneID: b.ID, Timestamp: 9, Label: "y", Color: "#FFFFFF"}
	for _, m := range []*UserSceneMarker{m1, m2} {
		if err := db.Create(m).Error; err != nil {
			t.Fatalf("create marker: %v", err)
		}
	}
	t.Cleanup(func() { db.Where("user_id = ?", owner.ID).Delete(&UserSceneMarker{}) })
	mp := &Playlist{UserID: follower.ID, Name: "markers (copy)", Visibility: PlaylistVisibilityPrivate, Kind: PlaylistKindMarkers}
	if err := repo.Duplicate(pl["friends"].ID, mp, []uint{m2.ID, m1.ID}); err != nil {
		t.Fatalf("Duplicate markers: %v", err)
	}
	markers, err := repo.GetPlaylistMarkers(mp.ID)
	if err != nil || len(markers) != 2 || markers[0].MarkerID != m2.ID || markers[1].MarkerID != m1.ID {
		t.Fatalf("copied markers = %+v, %v", markers, err)
	}
	t.Cleanup(func() { db.Where("user_id = ?", follower.ID).Delete(&Playlist{}) })
}
