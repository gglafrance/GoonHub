package data

import (
	"errors"
	"testing"

	"github.com/lib/pq"
)

// Integration test of the collaborative playlists (migration 134): collaborators and
// invitations, the visibility of private playlists to their collaborators, the collab and
// editable scopes, added_by and the items version, on the disposable import test database
// (GOONHUB_TEST_IMPORT_POSTGRES_DSN).
func TestPlaylistCollaborators(t *testing.T) {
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
	editor := newUser("editor")
	invitee := newUser("invitee")
	stranger := newUser("stranger")

	private := &Playlist{UserID: owner.ID, Name: "collab-private", Visibility: "private"}
	smart := &Playlist{UserID: owner.ID, Name: "collab-smart", Visibility: "private", Kind: PlaylistKindSmart,
		SmartFilters: &Filters{}}
	for _, p := range []*Playlist{private, smart} {
		if err := repo.Create(p); err != nil {
			t.Fatalf("create playlist: %v", err)
		}
	}
	t.Cleanup(func() { db.Where("user_id = ?", owner.ID).Delete(&Playlist{}) })

	// Invitations
	ownerID := owner.ID
	if err := repo.CreateCollaborator(&PlaylistCollaborator{PlaylistID: private.ID, UserID: editor.ID, Role: PlaylistRoleEditor,
		Status: PlaylistCollaboratorPending, InvitedBy: &ownerID}); err != nil {
		t.Fatalf("CreateCollaborator: %v", err)
	}
	if err := repo.CreateCollaborator(&PlaylistCollaborator{PlaylistID: private.ID, UserID: invitee.ID, Role: PlaylistRoleManager,
		Status: PlaylistCollaboratorPending, InvitedBy: &ownerID}); err != nil {
		t.Fatalf("CreateCollaborator: %v", err)
	}
	err := repo.CreateCollaborator(&PlaylistCollaborator{PlaylistID: private.ID, UserID: editor.ID, Role: PlaylistRoleEditor,
		Status: PlaylistCollaboratorPending})
	if !errors.Is(err, ErrPlaylistCollaboratorExists) {
		t.Fatalf("a second invitation must be refused, got %v", err)
	}
	if err := db.Exec(`INSERT INTO playlist_collaborators (playlist_id, user_id, role, status) VALUES (?, ?, 'owner', 'pending')`,
		private.ID, stranger.ID).Error; err == nil {
		t.Fatal("an unknown role must be refused")
	}
	if err := db.Exec(`INSERT INTO playlist_collaborators (playlist_id, user_id, status) VALUES (?, ?, 'accepted')`,
		private.ID, stranger.ID).Error; err == nil {
		t.Fatal("an accepted row needs accepted_at")
	}

	invitations, err := repo.ListInvitations(editor.ID)
	if err != nil || len(invitations) != 1 || invitations[0].PlaylistName != "collab-private" ||
		invitations[0].InviterUsername != owner.Username || invitations[0].OwnerUsername != owner.Username {
		t.Fatalf("ListInvitations = %+v, %v", invitations, err)
	}
	if n, err := repo.CountInvitations(editor.ID); err != nil || n != 1 {
		t.Fatalf("CountInvitations = %d, %v", n, err)
	}

	// Pending: not a member yet, the private playlist is not listed
	visible, args := PlaylistVisibleSQL("playlists", editor.ID, true)
	var count int64
	if err := db.Model(&Playlist{}).Where("id = ?", private.ID).Where(visible, args...).Count(&count).Error; err != nil || count != 0 {
		t.Fatalf("a pending invitee does not list the playlist: %d, %v", count, err)
	}

	ok, err := repo.AcceptCollaborator(private.ID, editor.ID)
	if err != nil || !ok {
		t.Fatalf("AcceptCollaborator = %v, %v", ok, err)
	}
	if ok, _ := repo.AcceptCollaborator(private.ID, editor.ID); ok {
		t.Fatal("accepting twice must do nothing")
	}
	c, err := repo.GetCollaborator(private.ID, editor.ID)
	if err != nil || c == nil || c.Status != PlaylistCollaboratorAccepted || c.AcceptedAt == nil {
		t.Fatalf("GetCollaborator = %+v, %v", c, err)
	}
	if c, err := repo.GetCollaborator(private.ID, stranger.ID); err != nil || c != nil {
		t.Fatalf("GetCollaborator of a stranger = %+v, %v", c, err)
	}

	// The collaborator sees the private playlist (even without playlists:view_public)
	for _, canViewOthers := range []bool{true, false} {
		visible, args := PlaylistVisibleSQL("playlists", editor.ID, canViewOthers)
		if err := db.Model(&Playlist{}).Where("id = ?", private.ID).Where(visible, args...).Count(&count).Error; err != nil || count != 1 {
			t.Fatalf("the collaborator sees the playlist (view others %v): %d, %v", canViewOthers, count, err)
		}
	}
	visible, args = PlaylistVisibleSQL("playlists", stranger.ID, true)
	if err := db.Model(&Playlist{}).Where("id = ?", private.ID).Where(visible, args...).Count(&count).Error; err != nil || count != 0 {
		t.Fatalf("a stranger does not see the playlist: %d, %v", count, err)
	}

	scope := func(viewer uint, owner string, editOwn, collab bool) []uint {
		t.Helper()
		list, _, err := repo.List(PlaylistListParams{UserID: viewer, Owner: owner, CanViewOthers: true,
			CanEditOwn: editOwn, CanCollaborate: collab, Limit: 50})
		if err != nil {
			t.Fatalf("List %s: %v", owner, err)
		}
		ids := make([]uint, 0, len(list))
		for _, p := range list {
			ids = append(ids, p.ID)
		}
		return ids
	}
	if got := scope(editor.ID, PlaylistScopeCollab, false, false); len(got) != 1 || got[0] != private.ID {
		t.Fatalf("collab scope = %v", got)
	}
	if got := scope(editor.ID, PlaylistScopeShared, false, false); len(got) != 0 {
		t.Fatalf("a private collaborative playlist is not in the shared scope: %v", got)
	}
	if got := scope(editor.ID, PlaylistScopeEditable, true, true); len(got) != 1 || got[0] != private.ID {
		t.Fatalf("editable scope of the editor = %v", got)
	}
	if got := scope(editor.ID, PlaylistScopeEditable, true, false); len(got) != 0 {
		t.Fatalf("editable scope without playlists:collaborate = %v", got)
	}
	if got := scope(owner.ID, PlaylistScopeEditable, true, true); len(got) != 1 || got[0] != private.ID {
		t.Fatalf("editable scope of the owner (no smart playlist) = %v", got)
	}

	rows, err := repo.ListCollaborators([]uint{private.ID, smart.ID})
	if err != nil || len(rows[private.ID]) != 2 || rows[private.ID][0].UserID != editor.ID || rows[private.ID][1].Status != "pending" {
		t.Fatalf("ListCollaborators = %+v, %v", rows, err)
	}
	members, err := repo.MemberIDs(private.ID)
	if err != nil || len(members) != 2 {
		t.Fatalf("MemberIDs = %v, %v", members, err)
	}
	if ok, err := repo.SetCollaboratorRole(private.ID, editor.ID, PlaylistRoleManager); err != nil || !ok {
		t.Fatalf("SetCollaboratorRole = %v, %v", ok, err)
	}
	if n, err := repo.CountCollaborators(private.ID); err != nil || n != 2 {
		t.Fatalf("CountCollaborators = %d, %v", n, err)
	}

	// Items: added_by and the version
	base := "/import-test/" + f.user.Username[len("import-test-"):] + "/"
	var scenes []*Scene
	for _, name := range []string{"c1", "c2", "c3"} {
		s := &Scene{Title: name, StoredPath: base + name + ".mp4", Duration: 10, Tags: pq.StringArray{}, Actors: pq.StringArray{}}
		if err := db.Create(s).Error; err != nil {
			t.Fatalf("create scene: %v", err)
		}
		scenes = append(scenes, s)
	}
	version := func() int64 {
		t.Helper()
		p, err := repo.GetByID(private.ID)
		if err != nil {
			t.Fatalf("GetByID: %v", err)
		}
		return p.ItemsVersion
	}
	if v := version(); v != 0 {
		t.Fatalf("a new playlist is at version 0, got %d", v)
	}
	if err := repo.AddScenes(private.ID, []uint{scenes[0].ID}, owner.ID); err != nil {
		t.Fatalf("AddScenes: %v", err)
	}
	if err := repo.AddScenes(private.ID, []uint{scenes[1].ID, scenes[2].ID}, editor.ID); err != nil {
		t.Fatalf("AddScenes: %v", err)
	}
	if v := version(); v != 2 {
		t.Fatalf("two adds: version 2, got %d", v)
	}
	items, err := repo.GetPlaylistScenes(private.ID)
	if err != nil || len(items) != 3 || items[0].AddedBy == nil || *items[0].AddedBy != owner.ID ||
		items[2].AddedBy == nil || *items[2].AddedBy != editor.ID {
		t.Fatalf("added_by = %+v, %v", items, err)
	}

	stale := int64(1)
	if err := repo.ReorderScenes(private.ID, []uint{scenes[2].ID, scenes[1].ID, scenes[0].ID}, &stale); !errors.Is(err, ErrPlaylistVersionConflict) {
		t.Fatalf("a reorder on an old version must be refused, got %v", err)
	}
	current := int64(2)
	if err := repo.ReorderScenes(private.ID, []uint{scenes[2].ID, scenes[1].ID, scenes[0].ID}, &current); err != nil {
		t.Fatalf("ReorderScenes: %v", err)
	}
	if err := repo.RemoveScenes(private.ID, []uint{scenes[0].ID}, &current); !errors.Is(err, ErrPlaylistVersionConflict) {
		t.Fatalf("a removal on an old version must be refused, got %v", err)
	}
	if v := version(); v != 3 {
		t.Fatalf("a refused change keeps the version: want 3, got %d", v)
	}
	// Saving the playlist (name) never writes the version back
	p, _ := repo.GetByID(private.ID)
	p.ItemsVersion = 0
	p.Name = "collab-renamed"
	if err := repo.Update(p); err != nil {
		t.Fatalf("Update: %v", err)
	}
	if v := version(); v != 3 {
		t.Fatalf("Update must not write the version: want 3, got %d", v)
	}
	if err := repo.RemoveScene(private.ID, scenes[0].ID); err != nil {
		t.Fatalf("RemoveScene: %v", err)
	}
	if err := repo.RemoveScenes(private.ID, []uint{scenes[0].ID}, nil); err == nil {
		t.Fatal("removing a scene that is not in the playlist must fail")
	}
	if v := version(); v != 4 {
		t.Fatalf("a failed removal keeps the version: want 4, got %d", v)
	}

	// A deleted collaborator leaves the playlist; their items stay (added_by NULL)
	if err := db.Delete(&editor).Error; err != nil {
		t.Fatalf("delete user: %v", err)
	}
	items, _ = repo.GetPlaylistScenes(private.ID)
	for _, it := range items {
		if it.AddedBy != nil && *it.AddedBy == editor.ID {
			t.Fatalf("added_by of a deleted user must be cleared: %+v", it)
		}
	}
	if c, _ := repo.GetCollaborator(private.ID, editor.ID); c != nil {
		t.Fatal("the collaborator row goes with the account")
	}

	users, err := repo.PlaylistUsers([]uint{owner.ID, invitee.ID, 999999999})
	if err != nil || len(users) != 2 || users[owner.ID].Username != owner.Username {
		t.Fatalf("PlaylistUsers = %+v, %v", users, err)
	}
	if ok, err := repo.DeleteCollaborator(private.ID, invitee.ID); err != nil || !ok {
		t.Fatalf("DeleteCollaborator = %v, %v", ok, err)
	}
	if ok, _ := repo.DeleteCollaborator(private.ID, invitee.ID); ok {
		t.Fatal("deleting twice must do nothing")
	}
}

// TestPlaylistMarkersVersion checks the items version of the marker playlists.
func TestPlaylistMarkersVersion(t *testing.T) {
	db := importTestDB(t)
	f := newImportFixture(t, db)
	repo := NewPlaylistRepository(db)
	base := "/import-test/" + f.user.Username[len("import-test-"):] + "/"
	s := &Scene{Title: "mv", StoredPath: base + "mv.mp4", Duration: 100, Tags: pq.StringArray{}, Actors: pq.StringArray{}}
	if err := db.Create(s).Error; err != nil {
		t.Fatalf("create scene: %v", err)
	}
	var markers []uint
	for i := 0; i < 2; i++ {
		m := &UserSceneMarker{UserID: f.user.ID, SceneID: s.ID, Timestamp: 10 * i, Color: "#FFFFFF"}
		if err := db.Create(m).Error; err != nil {
			t.Fatalf("create marker: %v", err)
		}
		markers = append(markers, m.ID)
	}
	t.Cleanup(func() { db.Where("user_id = ?", f.user.ID).Delete(&UserSceneMarker{}) })
	p := &Playlist{UserID: f.user.ID, Name: "mv", Visibility: "private", Kind: PlaylistKindMarkers}
	if err := repo.Create(p); err != nil {
		t.Fatalf("create playlist: %v", err)
	}
	t.Cleanup(func() { db.Delete(p) })

	if added, err := repo.AddMarkers(p.ID, markers, 0, f.user.ID); err != nil || added != 2 {
		t.Fatalf("AddMarkers = %d, %v", added, err)
	}
	// Nothing new: the version stays
	if _, err := repo.AddMarkers(p.ID, markers, 0, f.user.ID); err != nil {
		t.Fatalf("AddMarkers again: %v", err)
	}
	rows, err := repo.GetPlaylistMarkers(p.ID)
	if err != nil || len(rows) != 2 || rows[0].AddedBy == nil || *rows[0].AddedBy != f.user.ID {
		t.Fatalf("GetPlaylistMarkers = %+v, %v", rows, err)
	}
	stale := int64(0)
	if err := repo.ReorderMarkers(p.ID, []uint{markers[1], markers[0]}, &stale); !errors.Is(err, ErrPlaylistVersionConflict) {
		t.Fatalf("expected a conflict, got %v", err)
	}
	current := int64(1)
	if err := repo.ReorderMarkers(p.ID, []uint{markers[1], markers[0]}, &current); err != nil {
		t.Fatalf("ReorderMarkers: %v", err)
	}
	if removed, err := repo.RemoveMarkers(p.ID, []uint{markers[0]}, &current); !errors.Is(err, ErrPlaylistVersionConflict) || removed != 0 {
		t.Fatalf("expected a conflict, got %d, %v", removed, err)
	}
	if removed, err := repo.RemoveMarkers(p.ID, []uint{999999999}, nil); err != nil || removed != 0 {
		t.Fatalf("removing an unknown marker = %d, %v", removed, err)
	}
	got, _ := repo.GetByID(p.ID)
	if got.ItemsVersion != 2 {
		t.Fatalf("version = %d, want 2", got.ItemsVersion)
	}
}
