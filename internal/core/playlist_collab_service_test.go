package core

import (
	"context"
	"errors"
	"sync"
	"testing"

	"github.com/google/uuid"
	"go.uber.org/mock/gomock"
	"go.uber.org/zap"

	"goonhub/internal/apperrors"
	"goonhub/internal/config"
	"goonhub/internal/data"
	"goonhub/internal/mocks"
)

// Fakes of the collaboration dependencies.
type fakeInvitePrivacy struct{ allowed map[uint]bool }

func (f *fakeInvitePrivacy) VisibleTo(_ context.Context, _ uint, ids []uint, key string) (map[uint]bool, error) {
	out := map[uint]bool{}
	for _, id := range ids {
		out[id] = key == PrivacyPlaylistInvites && f.allowed[id]
	}
	return out, nil
}

type fakeUserPerms struct{ denied map[uint]bool }

func (f *fakeUserPerms) UserHasPermission(userID uint, permission string) bool {
	return permission == PermPlaylistsCollaborate && !f.denied[userID]
}

type recordedEvent struct {
	userID uint
	event  SceneEvent
}

type fakePlaylistEvents struct {
	mu     sync.Mutex
	events []recordedEvent
}

func (f *fakePlaylistEvents) PublishToUser(userID uint, event SceneEvent) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.events = append(f.events, recordedEvent{userID, event})
}

func (f *fakePlaylistEvents) sentTo(eventType string) []uint {
	f.mu.Lock()
	defer f.mu.Unlock()
	var ids []uint
	for _, e := range f.events {
		if e.event.Type == eventType {
			ids = append(ids, e.userID)
		}
	}
	return ids
}

type collabFixture struct {
	svc     *PlaylistService
	repo    *mocks.MockPlaylistRepository
	social  *mocks.MockSocialRepository
	privacy *fakeInvitePrivacy
	perms   *fakeUserPerms
	events  *fakePlaylistEvents
}

func newCollabFixture(t *testing.T) *collabFixture {
	ctrl := gomock.NewController(t)
	repo := mocks.NewMockPlaylistRepository(ctrl)
	social := mocks.NewMockSocialRepository(ctrl)
	svc := NewPlaylistService(repo, mocks.NewMockSceneRepository(ctrl), mocks.NewMockTagRepository(ctrl), social,
		config.PlaylistsConfig{MaxMarkers: 10, MarkerDefaultDuration: 30, MaxCollaborators: 5}, zap.NewNop())
	f := &collabFixture{svc: svc, repo: repo, social: social,
		privacy: &fakeInvitePrivacy{allowed: map[uint]bool{}}, perms: &fakeUserPerms{denied: map[uint]bool{}},
		events: &fakePlaylistEvents{}}
	svc.SetCollaboration(f.privacy, f.perms, f.events)
	return f
}

// collabUser has every playlist permission a regular user has, collaboration included.
func collabUser(userID uint, extra ...string) *UserAccess {
	perms := append([]string{PermScenesView, PermPlaylistsCreate, PermPlaylistsEdit, PermPlaylistsDelete,
		PermPlaylistsPublic, PermPlaylistsShare, PermPlaylistsCollaborate, PermPlaylistsInviteCollab}, extra...)
	return NewUserAccess(userID, "user", false, perms...)
}

func collabPlaylist(kind string) *data.Playlist {
	return &data.Playlist{ID: 7, UUID: uuid.New(), UserID: 1, Name: "Road trip", Visibility: "private", Kind: kind,
		User: data.User{ID: 1, Username: "owner"}}
}

// memberRow is the collaborator row of user 2 for a role of the matrix ("" and "owner": none).
func memberRow(role string) *data.PlaylistCollaborator {
	switch role {
	case "manager", "editor":
		return &data.PlaylistCollaborator{PlaylistID: 7, UserID: 2, Role: role, Status: data.PlaylistCollaboratorAccepted}
	case "pending":
		return &data.PlaylistCollaborator{PlaylistID: 7, UserID: 2, Role: data.PlaylistRoleEditor, Status: data.PlaylistCollaboratorPending}
	}
	return nil
}

// TestCollaboration_RoleMatrix checks what the owner, a manager, an editor, a stranger and a
// pending invitee may do on a playlist.
func TestCollaboration_RoleMatrix(t *testing.T) {
	type op struct {
		name string
		run  func(f *collabFixture, viewer *UserAccess, uuid string) error
	}
	newName := "Renamed"
	public := "friends"
	ops := []op{
		{"add items", func(f *collabFixture, v *UserAccess, u string) error { return f.svc.AddScenes(v, u, []uint{9}) }},
		{"reorder", func(f *collabFixture, v *UserAccess, u string) error {
			return f.svc.ReorderScenes(v, u, []uint{9, 8}, nil)
		}},
		{"rename", func(f *collabFixture, v *UserAccess, u string) error {
			_, err := f.svc.Update(v, u, UpdatePlaylistInput{Name: &newName})
			return err
		}},
		{"tags", func(f *collabFixture, v *UserAccess, u string) error {
			_, err := f.svc.SetTags(v, u, []uint{1})
			return err
		}},
		{"visibility", func(f *collabFixture, v *UserAccess, u string) error {
			_, err := f.svc.Update(v, u, UpdatePlaylistInput{Visibility: &public})
			return err
		}},
		{"delete", func(f *collabFixture, v *UserAccess, u string) error { return f.svc.Delete(v.UserID, u) }},
		{"invite editor", func(f *collabFixture, v *UserAccess, u string) error {
			_, err := f.svc.Invite(context.Background(), v, u, 3, "editor")
			return err
		}},
		{"invite manager", func(f *collabFixture, v *UserAccess, u string) error {
			_, err := f.svc.Invite(context.Background(), v, u, 3, "manager")
			return err
		}},
		{"change role", func(f *collabFixture, v *UserAccess, u string) error {
			_, err := f.svc.SetCollaboratorRole(v, u, 4, "manager")
			return err
		}},
		{"remove editor", func(f *collabFixture, v *UserAccess, u string) error { return f.svc.RemoveCollaborator(v, u, 4) }},
		{"remove manager", func(f *collabFixture, v *UserAccess, u string) error { return f.svc.RemoveCollaborator(v, u, 5) }},
	}
	// allowed[role] lists the operations the role may do
	allowed := map[string]map[string]bool{
		"owner": {"add items": true, "reorder": true, "rename": true, "tags": true, "visibility": true, "delete": true,
			"invite editor": true, "invite manager": true, "change role": true, "remove editor": true, "remove manager": true},
		"manager": {"add items": true, "reorder": true, "rename": true, "tags": true, "invite editor": true, "remove editor": true},
		"editor":  {"add items": true, "reorder": true},
		"":        {},
		"pending": {},
	}
	for role, can := range allowed {
		for _, o := range ops {
			t.Run(role+"/"+o.name, func(t *testing.T) {
				f := newCollabFixture(t)
				p := collabPlaylist(data.PlaylistKindScenes)
				viewer := collabUser(2)
				if role == "owner" {
					viewer = collabUser(1)
				}
				f.repo.EXPECT().GetByUUID(p.UUID.String()).Return(p, nil).AnyTimes()
				f.repo.EXPECT().GetCollaborator(uint(7), gomock.Any()).DoAndReturn(func(_ uint, userID uint) (*data.PlaylistCollaborator, error) {
					switch userID {
					case 2:
						return memberRow(role), nil
					case 4:
						return &data.PlaylistCollaborator{PlaylistID: 7, UserID: 4, Role: "editor", Status: "accepted"}, nil
					case 5:
						return &data.PlaylistCollaborator{PlaylistID: 7, UserID: 5, Role: "manager", Status: "accepted"}, nil
					}
					return nil, nil
				}).AnyTimes()
				// What the allowed operations do
				f.repo.EXPECT().MemberIDs(uint(7)).Return([]uint{1, 2}, nil).AnyTimes()
				f.repo.EXPECT().AddScenes(uint(7), []uint{9}, viewer.UserID).Return(nil).AnyTimes()
				f.repo.EXPECT().ReorderScenes(uint(7), []uint{9, 8}, nil).Return(nil).AnyTimes()
				f.repo.EXPECT().Update(gomock.Any()).Return(nil).AnyTimes()
				f.repo.EXPECT().SetPlaylistTags(uint(7), []uint{1}).Return(nil).AnyTimes()
				f.repo.EXPECT().GetPlaylistTags(uint(7)).Return(nil, nil).AnyTimes()
				f.repo.EXPECT().Delete(uint(7)).Return(nil).AnyTimes()
				f.repo.EXPECT().PlaylistUsers(gomock.Any()).Return(map[uint]data.PlaylistUser{
					1: {ID: 1, Username: "owner"}, 2: {ID: 2, Username: "two"}, 3: {ID: 3, Username: "three"},
				}, nil).AnyTimes()
				f.repo.EXPECT().CountCollaborators(uint(7)).Return(int64(2), nil).AnyTimes()
				f.repo.EXPECT().CreateCollaborator(gomock.Any()).Return(nil).AnyTimes()
				f.repo.EXPECT().CountInvitations(gomock.Any()).Return(int64(1), nil).AnyTimes()
				f.repo.EXPECT().SetCollaboratorRole(uint(7), uint(4), "manager").Return(true, nil).AnyTimes()
				f.repo.EXPECT().ListCollaborators([]uint{7}).Return(map[uint][]data.PlaylistCollaboratorRow{7: {
					{PlaylistID: 7, UserID: 4, Username: "four", Role: "manager", Status: "accepted"},
				}}, nil).AnyTimes()
				f.repo.EXPECT().DeleteCollaborator(uint(7), gomock.Any()).Return(true, nil).AnyTimes()
				f.social.EXPECT().FriendIDs(gomock.Any(), gomock.Any()).Return([]uint{3}, nil).AnyTimes()
				f.privacy.allowed[3] = true

				err := o.run(f, viewer, p.UUID.String())
				if can[o.name] && err != nil {
					t.Fatalf("%s should be allowed, got %v", o.name, err)
				}
				if !can[o.name] {
					if err == nil {
						t.Fatalf("%s should be refused", o.name)
					}
					if !apperrors.IsForbidden(err) && !apperrors.IsNotFound(err) {
						t.Fatalf("%s: expected a forbidden error, got %v", o.name, err)
					}
				}
			})
		}
	}
}

func TestCollaboration_EditorNeedsCollaboratePermission(t *testing.T) {
	f := newCollabFixture(t)
	p := collabPlaylist(data.PlaylistKindScenes)
	f.repo.EXPECT().GetByUUID(p.UUID.String()).Return(p, nil)
	f.repo.EXPECT().GetCollaborator(uint(7), uint(2)).Return(memberRow("editor"), nil)
	// An editor whose role lost playlists:collaborate
	viewer := NewUserAccess(2, "user", false, PermScenesView, PermPlaylistsEdit)
	if err := f.svc.AddScenes(viewer, p.UUID.String(), []uint{9}); !apperrors.IsForbidden(err) {
		t.Fatalf("expected forbidden, got %v", err)
	}
}

func TestCollaboration_OwnerNeedsEditPermission(t *testing.T) {
	f := newCollabFixture(t)
	p := collabPlaylist(data.PlaylistKindScenes)
	f.repo.EXPECT().GetByUUID(p.UUID.String()).Return(p, nil)
	viewer := NewUserAccess(1, "user", false, PermScenesView, PermPlaylistsCollaborate)
	if err := f.svc.AddScenes(viewer, p.UUID.String(), []uint{9}); !apperrors.IsForbidden(err) {
		t.Fatalf("expected forbidden, got %v", err)
	}
}

func TestCollaboration_SmartPlaylistRefused(t *testing.T) {
	f := newCollabFixture(t)
	p := collabPlaylist(data.PlaylistKindSmart)
	f.repo.EXPECT().GetByUUID(p.UUID.String()).Return(p, nil)
	_, err := f.svc.Invite(context.Background(), collabUser(1), p.UUID.String(), 3, "editor")
	if !errors.Is(err, apperrors.ErrPlaylistSmartNotCollaborative) {
		t.Fatalf("expected smart refusal, got %v", err)
	}
}

func TestCollaboration_VersionConflict(t *testing.T) {
	f := newCollabFixture(t)
	p := collabPlaylist(data.PlaylistKindMarkers)
	f.repo.EXPECT().GetByUUID(p.UUID.String()).Return(p, nil).Times(2)
	version := int64(3)
	f.repo.EXPECT().ReorderMarkers(uint(7), []uint{2, 1}, &version).Return(data.ErrPlaylistVersionConflict)
	err := f.svc.ReorderMarkers(collabUser(1), p.UUID.String(), []uint{2, 1}, &version)
	if !errors.Is(err, apperrors.ErrPlaylistVersionConflict) || !apperrors.IsConflict(err) {
		t.Fatalf("expected a version conflict, got %v", err)
	}
	f.repo.EXPECT().RemoveMarkers(uint(7), []uint{1}, &version).Return(int64(0), data.ErrPlaylistVersionConflict)
	err = f.svc.RemoveMarkers(collabUser(1), p.UUID.String(), []uint{1}, &version)
	if !errors.Is(err, apperrors.ErrPlaylistVersionConflict) {
		t.Fatalf("expected a version conflict on removal, got %v", err)
	}
	if got := f.events.sentTo(EventPlaylistChanged); len(got) != 0 {
		t.Fatalf("a refused change must not be announced, got %v", got)
	}
}

// TestCollaboration_InvitationPrivacy checks who may be invited: friends only without
// playlists:collaborate_any_user, never against the invitee's privacy setting, never a user
// who cannot collaborate.
func TestCollaboration_InvitationPrivacy(t *testing.T) {
	tests := []struct {
		name      string
		anyUser   bool
		friend    bool
		privacy   bool
		canCollab bool
		want      error
	}{
		{"friend allowed", false, true, true, true, nil},
		{"friend with invitations off", false, true, false, true, apperrors.ErrPlaylistInviteNotAllowed},
		{"stranger without the permission", false, false, true, true, apperrors.ErrPlaylistInviteFriendsOnly},
		{"stranger with the permission", true, false, true, true, nil},
		{"stranger with the permission but privacy", true, false, false, true, apperrors.ErrPlaylistInviteNotAllowed},
		{"invitee cannot collaborate", false, true, true, false, apperrors.ErrPlaylistInviteCannotCollaborate},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := newCollabFixture(t)
			p := collabPlaylist(data.PlaylistKindScenes)
			f.repo.EXPECT().GetByUUID(p.UUID.String()).Return(p, nil)
			f.repo.EXPECT().PlaylistUsers(gomock.Any()).Return(map[uint]data.PlaylistUser{
				1: {ID: 1, Username: "owner"}, 3: {ID: 3, Username: "three"},
			}, nil).AnyTimes()
			f.repo.EXPECT().GetCollaborator(uint(7), uint(3)).Return(nil, nil)
			f.repo.EXPECT().CountCollaborators(uint(7)).Return(int64(0), nil)
			friends := []uint{}
			if tt.friend {
				friends = []uint{3}
			}
			f.social.EXPECT().FriendIDs(gomock.Any(), uint(1)).Return(friends, nil).AnyTimes()
			f.privacy.allowed[3] = tt.privacy
			f.perms.denied[3] = !tt.canCollab
			var extra []string
			if tt.anyUser {
				extra = append(extra, PermPlaylistsCollaborateAnyUser)
			}
			if tt.want == nil {
				f.repo.EXPECT().CreateCollaborator(gomock.Any()).DoAndReturn(func(c *data.PlaylistCollaborator) error {
					if c.Status != data.PlaylistCollaboratorPending || c.Role != data.PlaylistRoleEditor || c.InvitedBy == nil || *c.InvitedBy != 1 {
						t.Fatalf("unexpected invitation %+v", c)
					}
					return nil
				})
				f.repo.EXPECT().CountInvitations(uint(3)).Return(int64(1), nil)
				f.repo.EXPECT().MemberIDs(uint(7)).Return([]uint{1}, nil)
			}
			info, err := f.svc.Invite(context.Background(), collabUser(1, extra...), p.UUID.String(), 3, "")
			if tt.want != nil {
				if !errors.Is(err, tt.want) {
					t.Fatalf("expected %v, got %v", tt.want, err)
				}
				return
			}
			if err != nil {
				t.Fatalf("Invite: %v", err)
			}
			if info.Status != "pending" || info.Username != "three" {
				t.Fatalf("unexpected collaborator %+v", info)
			}
			if got := f.events.sentTo(EventPlaylistInvited); len(got) != 1 || got[0] != 3 {
				t.Fatalf("the invitee must be told, got %v", got)
			}
			if got := f.events.sentTo(EventPlaylistInvitationsChanged); len(got) != 1 || got[0] != 3 {
				t.Fatalf("the invitee's count must be sent, got %v", got)
			}
		})
	}
}

func TestCollaboration_InviteChecks(t *testing.T) {
	f := newCollabFixture(t)
	p := collabPlaylist(data.PlaylistKindScenes)
	f.repo.EXPECT().GetByUUID(p.UUID.String()).Return(p, nil).AnyTimes()
	ctx := context.Background()
	if _, err := f.svc.Invite(ctx, collabUser(1), p.UUID.String(), 1, ""); !apperrors.IsValidation(err) {
		t.Fatalf("inviting oneself: expected a validation error, got %v", err)
	}
	if _, err := f.svc.Invite(ctx, collabUser(1), p.UUID.String(), 3, "admin"); !apperrors.IsValidation(err) {
		t.Fatalf("unknown role: expected a validation error, got %v", err)
	}
	f.repo.EXPECT().PlaylistUsers([]uint{3}).Return(map[uint]data.PlaylistUser{3: {ID: 3, Username: "three"}}, nil).AnyTimes()
	f.repo.EXPECT().GetCollaborator(uint(7), uint(3)).Return(&data.PlaylistCollaborator{UserID: 3, Status: "pending"}, nil)
	if _, err := f.svc.Invite(ctx, collabUser(1), p.UUID.String(), 3, ""); !errors.Is(err, apperrors.ErrPlaylistCollaboratorExists) {
		t.Fatalf("already invited: expected a conflict, got %v", err)
	}
	f.repo.EXPECT().GetCollaborator(uint(7), uint(3)).Return(nil, nil)
	f.repo.EXPECT().CountCollaborators(uint(7)).Return(int64(5), nil)
	if _, err := f.svc.Invite(ctx, collabUser(1), p.UUID.String(), 3, ""); !errors.Is(err, apperrors.ErrPlaylistCollaboratorsFull) {
		t.Fatalf("full: expected the limit error, got %v", err)
	}
	// Without playlists:invite_collaborators
	viewer := NewUserAccess(1, "user", false, PermPlaylistsEdit)
	if _, err := f.svc.Invite(ctx, viewer, p.UUID.String(), 3, ""); !apperrors.IsForbidden(err) {
		t.Fatalf("no permission: expected forbidden, got %v", err)
	}
}

func TestCollaboration_PendingInviteeSeesThePlaylist(t *testing.T) {
	f := newCollabFixture(t)
	p := collabPlaylist(data.PlaylistKindScenes)
	f.repo.EXPECT().GetByUUID(p.UUID.String()).Return(p, nil)
	f.repo.EXPECT().GetCollaborator(uint(7), uint(2)).Return(memberRow("pending"), nil)
	f.repo.EXPECT().GetSceneStatsMultiple([]uint{7}).Return(nil, nil)
	f.repo.EXPECT().GetThumbnailScenesMultiple([]uint{7}, 4).Return(nil, nil)
	f.repo.EXPECT().GetPlaylistTagsMultiple([]uint{7}).Return(nil, nil)
	f.repo.EXPECT().GetLikeInfoMultiple(uint(2), []uint{7}).Return(nil, nil)
	inviter := uint(1)
	rows := map[uint][]data.PlaylistCollaboratorRow{7: {
		{PlaylistID: 7, UserID: 3, Username: "three", Role: "manager", Status: "accepted"},
		{PlaylistID: 7, UserID: 2, Username: "two", Role: "editor", Status: "pending", InvitedBy: &inviter},
	}}
	f.repo.EXPECT().ListCollaborators([]uint{7}).Return(rows, nil).Times(2)
	added := uint(3)
	f.repo.EXPECT().GetPlaylistScenes(uint(7)).Return([]data.PlaylistScene{
		{Position: 0, SceneID: 11, Scene: data.Scene{ID: 11}},
		{Position: 1, SceneID: 12, Scene: data.Scene{ID: 12}, AddedBy: &added},
	}, nil)
	f.repo.EXPECT().PlaylistUsers(gomock.Any()).Return(map[uint]data.PlaylistUser{
		1: {ID: 1, Username: "owner"}, 3: {ID: 3, Username: "three"},
	}, nil)
	f.repo.EXPECT().GetProgress(uint(2), uint(7)).Return(nil, nil)

	detail, err := f.svc.GetByUUID(collabUser(2), p.UUID.String())
	if err != nil {
		t.Fatalf("GetByUUID: %v", err)
	}
	if detail.Invitation == nil || detail.Invitation.Role != "editor" {
		t.Fatalf("expected the pending invitation, got %+v", detail.Invitation)
	}
	if detail.MyRole != "" || detail.Access.CanEditItems || detail.AllCollaborators != nil {
		t.Fatalf("a pending invitee is not a member yet: %+v", detail.Access)
	}
	if len(detail.Collaborators) != 1 || detail.Collaborators[0].Username != "three" {
		t.Fatalf("only the accepted collaborators are listed, got %+v", detail.Collaborators)
	}
	if detail.Scenes[0].AddedBy == nil || detail.Scenes[0].AddedBy.Username != "owner" ||
		detail.Scenes[1].AddedBy == nil || detail.Scenes[1].AddedBy.Username != "three" {
		t.Fatalf("added_by: an item without adder is the owner's, got %+v / %+v", detail.Scenes[0].AddedBy, detail.Scenes[1].AddedBy)
	}
}

func TestCollaboration_ChangesAreAnnouncedToMembers(t *testing.T) {
	f := newCollabFixture(t)
	p := collabPlaylist(data.PlaylistKindScenes)
	f.repo.EXPECT().GetByUUID(p.UUID.String()).Return(p, nil)
	f.repo.EXPECT().GetCollaborator(uint(7), uint(2)).Return(memberRow("editor"), nil)
	f.repo.EXPECT().AddScenes(uint(7), []uint{9}, uint(2)).Return(nil)
	f.repo.EXPECT().MemberIDs(uint(7)).Return([]uint{1, 2, 3}, nil)
	if err := f.svc.AddScenes(collabUser(2), p.UUID.String(), []uint{9}); err != nil {
		t.Fatalf("AddScenes: %v", err)
	}
	got := f.events.sentTo(EventPlaylistChanged)
	if len(got) != 3 {
		t.Fatalf("every member must be told, got %v", got)
	}
}

func TestCollaboration_LeaveAndDecline(t *testing.T) {
	f := newCollabFixture(t)
	p := collabPlaylist(data.PlaylistKindScenes)
	f.repo.EXPECT().GetByUUID(p.UUID.String()).Return(p, nil).AnyTimes()
	// Declining needs a pending invitation, leaving an accepted one
	f.repo.EXPECT().GetCollaborator(uint(7), uint(2)).Return(memberRow("editor"), nil)
	if err := f.svc.DeclineInvitation(collabUser(2), p.UUID.String()); !errors.Is(err, apperrors.ErrPlaylistCollaboratorNotFound) {
		t.Fatalf("decline while accepted: expected not found, got %v", err)
	}
	f.repo.EXPECT().GetCollaborator(uint(7), uint(2)).Return(memberRow("pending"), nil)
	f.repo.EXPECT().DeleteCollaborator(uint(7), uint(2)).Return(true, nil)
	f.repo.EXPECT().CountInvitations(uint(2)).Return(int64(0), nil)
	f.repo.EXPECT().MemberIDs(uint(7)).Return([]uint{1}, nil)
	if err := f.svc.DeclineInvitation(collabUser(2), p.UUID.String()); err != nil {
		t.Fatalf("decline: %v", err)
	}
	// The owner cannot leave their own playlist
	if err := f.svc.Leave(collabUser(1), p.UUID.String()); !errors.Is(err, apperrors.ErrPlaylistCollaboratorNotFound) {
		t.Fatalf("owner leave: expected not found, got %v", err)
	}
}

func TestCollaboration_AcceptNeedsPermission(t *testing.T) {
	f := newCollabFixture(t)
	viewer := NewUserAccess(2, "user", false, PermScenesView)
	if _, err := f.svc.AcceptInvitation(viewer, uuid.NewString()); !apperrors.IsForbidden(err) {
		t.Fatalf("expected forbidden, got %v", err)
	}
}

func TestCollaboration_ListScopes(t *testing.T) {
	f := newCollabFixture(t)
	f.repo.EXPECT().List(gomock.Any()).DoAndReturn(func(params data.PlaylistListParams) ([]data.Playlist, int64, error) {
		if params.Owner != data.PlaylistScopeEditable || !params.CanEditOwn || !params.CanCollaborate {
			t.Fatalf("unexpected params %+v", params)
		}
		return nil, 0, nil
	})
	if _, _, err := f.svc.List(collabUser(2), data.PlaylistListParams{Owner: data.PlaylistScopeEditable}); err != nil {
		t.Fatalf("List: %v", err)
	}
	f.repo.EXPECT().List(gomock.Any()).DoAndReturn(func(params data.PlaylistListParams) ([]data.Playlist, int64, error) {
		if params.Owner != data.PlaylistScopeCollab || params.CanCollaborate {
			t.Fatalf("unexpected params %+v", params)
		}
		return nil, 0, nil
	})
	if _, _, err := f.svc.List(NewUserAccess(2, "user", false), data.PlaylistListParams{Owner: data.PlaylistScopeCollab}); err != nil {
		t.Fatalf("List collab: %v", err)
	}
}

func TestCardRole(t *testing.T) {
	p := &data.Playlist{ID: 7, UserID: 1}
	rows := []data.PlaylistCollaboratorRow{
		{UserID: 2, Role: "manager", Status: "accepted"},
		{UserID: 3, Role: "editor", Status: "pending"},
	}
	for viewer, want := range map[uint]string{1: "owner", 2: "manager", 3: "", 4: ""} {
		if got := cardRole(viewer, p, rows); got != want {
			t.Fatalf("cardRole(%d) = %q, want %q", viewer, got, want)
		}
	}
}
