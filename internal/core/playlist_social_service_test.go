package core

import (
	"errors"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/google/uuid"
	"go.uber.org/mock/gomock"
	"go.uber.org/zap"

	"goonhub/internal/apperrors"
	"goonhub/internal/config"
	"goonhub/internal/data"
	"goonhub/internal/mocks"
)

// newSocialPlaylistService is a PlaylistService with a social repository (explicit shares).
func newSocialPlaylistService(t *testing.T) (*PlaylistService, *mocks.MockPlaylistRepository, *mocks.MockSocialRepository) {
	ctrl := gomock.NewController(t)
	repo := mocks.NewMockPlaylistRepository(ctrl)
	social := mocks.NewMockSocialRepository(ctrl)
	svc := NewPlaylistService(repo, mocks.NewMockSceneRepository(ctrl), mocks.NewMockTagRepository(ctrl), social,
		config.PlaylistsConfig{MaxMarkers: 2, MarkerDefaultDuration: 30}, zap.NewNop())
	allowCollabReads(repo)
	return svc, repo, social
}

func scenePlaylist(id, ownerID uint, visibility string) *data.Playlist {
	return &data.Playlist{
		ID:         id,
		UUID:       uuid.New(),
		UserID:     ownerID,
		Name:       "Evening",
		Visibility: visibility,
		Kind:       data.PlaylistKindScenes,
		User:       data.User{ID: ownerID, Username: "owner"},
	}
}

func TestPlaylistVisibilitiesMatchPrivacyAudiences(t *testing.T) {
	// The playlist visibilities are the privacy audiences (same values, same meaning)
	for _, a := range Audiences {
		if !data.ValidPlaylistVisibility(string(a.Value)) {
			t.Fatalf("audience %q is not a playlist visibility", a.Value)
		}
	}
	if data.ValidPlaylistVisibility("unlisted") || data.ValidPlaylistVisibility("") {
		t.Fatal("unknown visibilities must be refused")
	}
}

func TestCheckVisibilityAllowed(t *testing.T) {
	user := testViewer(1)
	publisher := testPublisher(1)
	bare := NewUserAccess(1, "user", false, PermPlaylistsCreate)
	tests := []struct {
		name    string
		viewer  *UserAccess
		current string
		next    string
		want    error
	}{
		{"private always", bare, "public", "private", nil},
		{"empty is private", bare, "", "", nil},
		{"unchanged public kept without publish", user, "public", "public", nil},
		{"public needs publish", user, "private", "public", apperrors.ErrPlaylistPublishForbidden},
		{"publisher publishes", publisher, "private", "public", nil},
		{"friends with share", user, "private", "friends", nil},
		{"followers with share", user, "public", "followers", nil},
		{"mutuals without share", bare, "private", "mutuals", apperrors.ErrPlaylistShareForbidden},
		{"friends without share", bare, "", "friends", apperrors.ErrPlaylistShareForbidden},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if err := checkVisibilityAllowed(tt.viewer, tt.current, tt.next); !errors.Is(err, tt.want) {
				t.Fatalf("err = %v, want %v", err, tt.want)
			}
		})
	}
}

func TestCreatePlaylist_PublicNeedsPublish(t *testing.T) {
	svc, _, _, _ := newTestPlaylistService(t)
	_, err := svc.Create(testViewer(1), CreatePlaylistInput{Name: "x", Visibility: "public"})
	if !errors.Is(err, apperrors.ErrPlaylistPublishForbidden) || !apperrors.IsForbidden(err) {
		t.Fatalf("err = %v, want publish forbidden", err)
	}
}

func TestCreatePlaylist_DefaultsToPrivate(t *testing.T) {
	svc, repo, _, _ := newTestPlaylistService(t)
	repo.EXPECT().Create(gomock.Any()).DoAndReturn(func(p *data.Playlist) error {
		if p.Visibility != data.PlaylistVisibilityPrivate {
			t.Fatalf("visibility = %q, want private", p.Visibility)
		}
		p.ID = 4
		return nil
	})
	repo.EXPECT().GetByID(uint(4)).Return(scenePlaylist(4, 1, "private"), nil)
	if _, err := svc.Create(testViewer(1), CreatePlaylistInput{Name: "x"}); err != nil {
		t.Fatalf("Create: %v", err)
	}
}

func TestUpdatePlaylist_Audiences(t *testing.T) {
	t.Run("friends with share", func(t *testing.T) {
		svc, repo, _, _ := newTestPlaylistService(t)
		p := scenePlaylist(1, 1, "private")
		repo.EXPECT().GetByUUID(p.UUID.String()).Return(p, nil)
		repo.EXPECT().Update(gomock.Any()).Return(nil)
		v := "friends"
		got, err := svc.Update(testViewer(1), p.UUID.String(), UpdatePlaylistInput{Visibility: &v})
		if err != nil || got.Visibility != "friends" {
			t.Fatalf("Update = %+v, %v", got, err)
		}
	})
	t.Run("public without publish", func(t *testing.T) {
		svc, repo, _, _ := newTestPlaylistService(t)
		p := scenePlaylist(1, 1, "followers")
		repo.EXPECT().GetByUUID(p.UUID.String()).Return(p, nil)
		v := "public"
		if _, err := svc.Update(testViewer(1), p.UUID.String(), UpdatePlaylistInput{Visibility: &v}); !errors.Is(err, apperrors.ErrPlaylistPublishForbidden) {
			t.Fatalf("err = %v, want publish forbidden", err)
		}
	})
	t.Run("rename a playlist published before keeps it public", func(t *testing.T) {
		svc, repo, _, _ := newTestPlaylistService(t)
		p := scenePlaylist(1, 1, "public")
		repo.EXPECT().GetByUUID(p.UUID.String()).Return(p, nil)
		repo.EXPECT().Update(gomock.Any()).Return(nil)
		name, v := "Renamed", "public"
		got, err := svc.Update(testViewer(1), p.UUID.String(), UpdatePlaylistInput{Name: &name, Visibility: &v})
		if err != nil || got.Visibility != "public" || got.Name != "Renamed" {
			t.Fatalf("Update = %+v, %v", got, err)
		}
	})
}

func TestGetByUUID_AudienceMember(t *testing.T) {
	svc, repo, _, _ := newTestPlaylistService(t)
	p := scenePlaylist(1, 1, "friends")
	repo.EXPECT().GetByUUID(p.UUID.String()).Return(p, nil)
	repo.EXPECT().VisibleTo(uint(2), []uint{1}).Return(map[uint]bool{1: true}, nil)
	repo.EXPECT().GetSceneStatsMultiple([]uint{1}).Return(nil, nil)
	repo.EXPECT().GetThumbnailScenesMultiple([]uint{1}, 4).Return(nil, nil)
	repo.EXPECT().GetPlaylistTagsMultiple([]uint{1}).Return(nil, nil)
	repo.EXPECT().GetLikeInfoMultiple(uint(2), []uint{1}).Return(nil, nil)
	repo.EXPECT().GetPlaylistScenes(uint(1)).Return(nil, nil)
	repo.EXPECT().GetProgress(uint(2), uint(1)).Return(nil, nil)

	detail, err := svc.GetByUUID(testViewer(2), p.UUID.String())
	if err != nil {
		t.Fatalf("GetByUUID: %v", err)
	}
	if detail.SharedWith != nil {
		t.Fatalf("the explicit shares are for the owner only, got %+v", detail.SharedWith)
	}
	if detail.Visibility != "friends" {
		t.Fatalf("visibility = %q", detail.Visibility)
	}
}

func TestGetByUUID_NeedsViewPublicForOthers(t *testing.T) {
	svc, repo, _, _ := newTestPlaylistService(t)
	p := scenePlaylist(1, 1, "public")
	repo.EXPECT().GetByUUID(p.UUID.String()).Return(p, nil)
	viewer := NewUserAccess(2, "user", false, PermScenesView)
	if _, err := svc.GetByUUID(viewer, p.UUID.String()); !errors.Is(err, apperrors.ErrPlaylistForbidden) {
		t.Fatalf("err = %v, want forbidden", err)
	}
}

func TestToggleLike_HiddenPlaylist(t *testing.T) {
	svc, repo, _, _ := newTestPlaylistService(t)
	p := scenePlaylist(1, 1, "followers")
	repo.EXPECT().GetByUUID(p.UUID.String()).Return(p, nil)
	repo.EXPECT().VisibleTo(uint(2), []uint{1}).Return(map[uint]bool{}, nil)
	if _, err := svc.ToggleLike(testViewer(2), p.UUID.String()); !errors.Is(err, apperrors.ErrPlaylistForbidden) {
		t.Fatalf("err = %v, want forbidden", err)
	}
}

func TestGetLikeStatus_HiddenPlaylist(t *testing.T) {
	svc, repo, _, _ := newTestPlaylistService(t)
	p := scenePlaylist(1, 1, "private")
	repo.EXPECT().GetByUUID(p.UUID.String()).Return(p, nil)
	repo.EXPECT().VisibleTo(uint(2), []uint{1}).Return(map[uint]bool{}, nil)
	if _, _, err := svc.GetLikeStatus(testViewer(2), p.UUID.String()); !errors.Is(err, apperrors.ErrPlaylistForbidden) {
		t.Fatalf("err = %v, want forbidden", err)
	}
}

func TestListPlaylists_Scopes(t *testing.T) {
	t.Run("viewer permissions are passed", func(t *testing.T) {
		svc, repo, _, _ := newTestPlaylistService(t)
		repo.EXPECT().List(gomock.Any()).DoAndReturn(func(p data.PlaylistListParams) ([]data.Playlist, int64, error) {
			if p.UserID != 3 || !p.CanViewOthers || p.Owner != data.PlaylistScopeLiked {
				t.Fatalf("params = %+v", p)
			}
			return nil, 0, nil
		})
		if _, _, err := svc.List(testViewer(3), data.PlaylistListParams{Owner: "liked"}); err != nil {
			t.Fatalf("List: %v", err)
		}
	})
	t.Run("without view_public only own playlists", func(t *testing.T) {
		svc, repo, _, _ := newTestPlaylistService(t)
		repo.EXPECT().List(gomock.Any()).DoAndReturn(func(p data.PlaylistListParams) ([]data.Playlist, int64, error) {
			if p.CanViewOthers || p.Owner != data.PlaylistScopeAll {
				t.Fatalf("params = %+v", p)
			}
			return nil, 0, nil
		})
		if _, _, err := svc.List(NewUserAccess(3, "user", false), data.PlaylistListParams{}); err != nil {
			t.Fatalf("List: %v", err)
		}
	})
	t.Run("unknown scope", func(t *testing.T) {
		svc, _, _, _ := newTestPlaylistService(t)
		if _, _, err := svc.List(testViewer(3), data.PlaylistListParams{Owner: "everyone"}); !apperrors.IsValidation(err) {
			t.Fatalf("err = %v, want validation", err)
		}
	})
	t.Run("unknown visibility", func(t *testing.T) {
		svc, _, _, _ := newTestPlaylistService(t)
		if _, _, err := svc.List(testViewer(3), data.PlaylistListParams{Visibility: "unlisted"}); !apperrors.IsValidation(err) {
			t.Fatalf("err = %v, want validation", err)
		}
	})
	t.Run("user scope without a user", func(t *testing.T) {
		svc, _, _, _ := newTestPlaylistService(t)
		items, total, err := svc.List(testViewer(3), data.PlaylistListParams{Owner: "user"})
		if err != nil || total != 0 || len(items) != 0 {
			t.Fatalf("List = %v %d %v", items, total, err)
		}
	})
}

func TestSetShares(t *testing.T) {
	t.Run("friends only", func(t *testing.T) {
		svc, repo, social := newSocialPlaylistService(t)
		p := scenePlaylist(1, 1, "private")
		repo.EXPECT().GetByUUID(p.UUID.String()).Return(p, nil)
		social.EXPECT().FriendIDs(gomock.Any(), uint(1)).Return([]uint{5, 6}, nil)
		if _, err := svc.SetShares(testViewer(1), p.UUID.String(), []uint{5, 7}); !errors.Is(err, apperrors.ErrPlaylistShareNotFriend) {
			t.Fatalf("err = %v, want not a friend", err)
		}
	})
	t.Run("saves the friends", func(t *testing.T) {
		svc, repo, social := newSocialPlaylistService(t)
		p := scenePlaylist(1, 1, "private")
		repo.EXPECT().GetByUUID(p.UUID.String()).Return(p, nil).Times(2)
		social.EXPECT().FriendIDs(gomock.Any(), uint(1)).Return([]uint{5, 6}, nil)
		repo.EXPECT().SetUserShares(uint(1), []uint{5, 6}).Return(nil)
		repo.EXPECT().ListUserShares(uint(1)).Return([]data.PlaylistShareUser{{ID: 5, Username: "a"}, {ID: 6, Username: "b"}}, nil)
		got, err := svc.SetShares(testViewer(1), p.UUID.String(), []uint{6, 5, 6})
		if err != nil || len(got) != 2 {
			t.Fatalf("SetShares = %+v, %v", got, err)
		}
	})
	t.Run("clearing needs no permission", func(t *testing.T) {
		svc, repo, _ := newSocialPlaylistService(t)
		p := scenePlaylist(1, 1, "private")
		repo.EXPECT().GetByUUID(p.UUID.String()).Return(p, nil).Times(2)
		repo.EXPECT().SetUserShares(uint(1), []uint{}).Return(nil)
		repo.EXPECT().ListUserShares(uint(1)).Return(nil, nil)
		got, err := svc.SetShares(NewUserAccess(1, "user", false), p.UUID.String(), nil)
		if err != nil || got == nil || len(got) != 0 {
			t.Fatalf("SetShares = %+v, %v", got, err)
		}
	})
	t.Run("sharing needs playlists:share", func(t *testing.T) {
		svc, repo, _ := newSocialPlaylistService(t)
		p := scenePlaylist(1, 1, "private")
		repo.EXPECT().GetByUUID(p.UUID.String()).Return(p, nil)
		if _, err := svc.SetShares(NewUserAccess(1, "user", false), p.UUID.String(), []uint{5}); !errors.Is(err, apperrors.ErrPlaylistShareForbidden) {
			t.Fatalf("err = %v, want share forbidden", err)
		}
	})
	t.Run("owner only", func(t *testing.T) {
		svc, repo, _ := newSocialPlaylistService(t)
		p := scenePlaylist(1, 1, "public")
		repo.EXPECT().GetByUUID(p.UUID.String()).Return(p, nil).Times(2)
		if _, err := svc.SetShares(testViewer(2), p.UUID.String(), []uint{5}); !errors.Is(err, apperrors.ErrPlaylistForbidden) {
			t.Fatalf("err = %v, want forbidden", err)
		}
		if _, err := svc.GetShares(testViewer(2), p.UUID.String()); !errors.Is(err, apperrors.ErrPlaylistForbidden) {
			t.Fatalf("err = %v, want forbidden", err)
		}
	})
}

func TestDuplicate_ScenePlaylist(t *testing.T) {
	svc, repo, _ := newSocialPlaylistService(t)
	desc := "for the evening"
	p := scenePlaylist(1, 1, "public")
	p.Description = &desc
	repo.EXPECT().GetByUUID(p.UUID.String()).Return(p, nil)
	repo.EXPECT().Duplicate(uint(1), gomock.Any(), nil).DoAndReturn(func(src uint, dst *data.Playlist, markers []uint) error {
		if dst.UserID != 2 || dst.Name != "Evening (copy)" || dst.Visibility != "private" || dst.Kind != "scenes" || dst.Description != &desc {
			t.Fatalf("copy = %+v", dst)
		}
		dst.ID = 9
		return nil
	})
	got, err := svc.Duplicate(testViewer(2), p.UUID.String())
	if err != nil || got.Playlist.ID != 9 || got.Skipped != 0 {
		t.Fatalf("Duplicate = %+v, %v", got, err)
	}
}

func TestDuplicate_MarkerPlaylistKeepsVisibleMarkers(t *testing.T) {
	svc, repo, _ := newSocialPlaylistService(t)
	p := markerPlaylist(1, 1, "public")
	repo.EXPECT().GetByUUID(p.UUID.String()).Return(p, nil)
	repo.EXPECT().GetPlaylistMarkers(uint(1)).Return([]data.PlaylistMarkerRow{{MarkerID: 3}, {MarkerID: 4}, {MarkerID: 5}, {MarkerID: 6}}, nil)
	// 6 is not visible to the duplicator; the limit (2) drops 5
	repo.EXPECT().FilterVisibleMarkerIDs(uint(2), []uint{3, 4, 5, 6}).Return([]uint{3, 4, 5}, nil)
	repo.EXPECT().Duplicate(uint(1), gomock.Any(), []uint{3, 4}).Return(nil)
	got, err := svc.Duplicate(testViewer(2), p.UUID.String())
	if err != nil || got.Skipped != 2 || got.Playlist.Kind != data.PlaylistKindMarkers {
		t.Fatalf("Duplicate = %+v, %v", got, err)
	}
}

func TestDuplicate_Refused(t *testing.T) {
	t.Run("hidden playlist", func(t *testing.T) {
		svc, repo, _ := newSocialPlaylistService(t)
		p := scenePlaylist(1, 1, "mutuals")
		repo.EXPECT().GetByUUID(p.UUID.String()).Return(p, nil)
		repo.EXPECT().VisibleTo(uint(2), []uint{1}).Return(map[uint]bool{}, nil)
		if _, err := svc.Duplicate(testViewer(2), p.UUID.String()); !errors.Is(err, apperrors.ErrPlaylistForbidden) {
			t.Fatalf("err = %v, want forbidden", err)
		}
	})
	t.Run("without playlists:create", func(t *testing.T) {
		svc, _, _ := newSocialPlaylistService(t)
		viewer := NewUserAccess(2, "user", false, PermPlaylistsPublic, PermPlaylistsDuplicate)
		if _, err := svc.Duplicate(viewer, uuid.NewString()); !apperrors.IsForbidden(err) {
			t.Fatalf("err = %v, want forbidden", err)
		}
	})
}

func TestDuplicateName(t *testing.T) {
	if got := duplicateName("Mix"); got != "Mix (copy)" {
		t.Fatalf("got %q", got)
	}
	long := strings.Repeat("é", 200) // 400 bytes
	got := duplicateName(long)
	if len(got) > 255 || !strings.HasSuffix(got, " (copy)") || !utf8.ValidString(got) {
		t.Fatalf("got %d bytes %q", len(got), got)
	}
}

func TestUnpublish(t *testing.T) {
	t.Run("public becomes private", func(t *testing.T) {
		svc, repo, _ := newSocialPlaylistService(t)
		p := scenePlaylist(1, 1, "public")
		repo.EXPECT().GetByUUID(p.UUID.String()).Return(p, nil)
		repo.EXPECT().Update(gomock.Any()).DoAndReturn(func(pl *data.Playlist) error {
			if pl.Visibility != "private" {
				t.Fatalf("visibility = %q", pl.Visibility)
			}
			return nil
		})
		got, err := svc.Unpublish(testPublisher(3), p.UUID.String())
		if err != nil || got.Visibility != "private" {
			t.Fatalf("Unpublish = %+v, %v", got, err)
		}
	})
	t.Run("other audiences are left alone", func(t *testing.T) {
		svc, repo, _ := newSocialPlaylistService(t)
		p := scenePlaylist(1, 1, "friends")
		repo.EXPECT().GetByUUID(p.UUID.String()).Return(p, nil)
		got, err := svc.Unpublish(testPublisher(3), p.UUID.String())
		if err != nil || got.Visibility != "friends" {
			t.Fatalf("Unpublish = %+v, %v", got, err)
		}
	})
}
