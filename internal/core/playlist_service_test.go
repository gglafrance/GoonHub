package core

import (
	"goonhub/internal/apperrors"
	"goonhub/internal/config"
	"goonhub/internal/data"
	"goonhub/internal/mocks"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"go.uber.org/mock/gomock"
	"go.uber.org/zap"
	"gorm.io/gorm"
)

func newTestPlaylistService(t *testing.T) (*PlaylistService, *mocks.MockPlaylistRepository, *mocks.MockSceneRepository, *mocks.MockTagRepository) {
	ctrl := gomock.NewController(t)
	playlistRepo := mocks.NewMockPlaylistRepository(ctrl)
	sceneRepo := mocks.NewMockSceneRepository(ctrl)
	tagRepo := mocks.NewMockTagRepository(ctrl)

	svc := NewPlaylistService(playlistRepo, sceneRepo, tagRepo, nil, config.PlaylistsConfig{MaxMarkers: 3, MarkerDefaultDuration: 30}, zap.NewNop())
	allowCollabReads(playlistRepo)
	return svc, playlistRepo, sceneRepo, tagRepo
}

// allowCollabReads lets the tests that are not about collaboration ignore the collaborator
// reads (no collaborator, no added_by user).
func allowCollabReads(repo *mocks.MockPlaylistRepository) {
	repo.EXPECT().GetCollaborator(gomock.Any(), gomock.Any()).Return(nil, nil).AnyTimes()
	repo.EXPECT().ListCollaborators(gomock.Any()).Return(map[uint][]data.PlaylistCollaboratorRow{}, nil).AnyTimes()
	repo.EXPECT().PlaylistUsers(gomock.Any()).Return(map[uint]data.PlaylistUser{}, nil).AnyTimes()
}

// testViewer is a regular user: they create, share, duplicate and like playlists and see the
// other users' playlists they are in the audience of, but do not publish to the instance.
func testViewer(userID uint) *UserAccess {
	return NewUserAccess(userID, "user", false, PermScenesView, PermPlaylistsCreate, PermPlaylistsEdit,
		PermPlaylistsDelete, PermPlaylistsPublic, PermPlaylistsLike, PermPlaylistsShare, PermPlaylistsDuplicate)
}

// testPublisher is testViewer with playlists:publish.
func testPublisher(userID uint) *UserAccess {
	return NewUserAccess(userID, "moderator", false, PermScenesView, PermPlaylistsCreate, PermPlaylistsEdit,
		PermPlaylistsDelete, PermPlaylistsPublic, PermPlaylistsLike, PermPlaylistsShare, PermPlaylistsDuplicate,
		PermPlaylistsPublish)
}

func TestCreatePlaylist_Success(t *testing.T) {
	svc, playlistRepo, _, _ := newTestPlaylistService(t)

	playlistRepo.EXPECT().Create(gomock.Any()).DoAndReturn(func(p *data.Playlist) error {
		if p.Name != "My Playlist" {
			t.Fatalf("expected name 'My Playlist', got %q", p.Name)
		}
		if p.Visibility != "public" {
			t.Fatalf("expected visibility 'public', got %q", p.Visibility)
		}
		p.ID = 1
		p.UUID = uuid.New()
		return nil
	})

	playlistRepo.EXPECT().GetByID(uint(1)).Return(&data.Playlist{
		ID:         1,
		UUID:       uuid.New(),
		UserID:     1,
		Name:       "My Playlist",
		Visibility: "public",
		User:       data.User{ID: 1, Username: "admin"},
	}, nil)

	desc := "A test playlist"
	result, err := svc.Create(testPublisher(1), CreatePlaylistInput{
		Name:        "My Playlist",
		Description: &desc,
		Visibility:  "public",
	})
	if err != nil {
		t.Fatalf("expected no error, got: %v", err)
	}
	if result.Name != "My Playlist" {
		t.Fatalf("expected name 'My Playlist', got %q", result.Name)
	}
}

func TestCreatePlaylist_EmptyName(t *testing.T) {
	svc, _, _, _ := newTestPlaylistService(t)

	_, err := svc.Create(testViewer(1), CreatePlaylistInput{Name: ""})
	if err == nil {
		t.Fatal("expected error for empty name")
	}
	if !apperrors.IsValidation(err) {
		t.Fatalf("expected validation error, got: %v", err)
	}
}

func TestCreatePlaylist_NameTooLong(t *testing.T) {
	svc, _, _, _ := newTestPlaylistService(t)

	longName := strings.Repeat("a", 256)
	_, err := svc.Create(testViewer(1), CreatePlaylistInput{Name: longName})
	if err == nil {
		t.Fatal("expected error for long name")
	}
	if !apperrors.IsValidation(err) {
		t.Fatalf("expected validation error, got: %v", err)
	}
}

func TestCreatePlaylist_InvalidVisibility(t *testing.T) {
	svc, _, _, _ := newTestPlaylistService(t)

	_, err := svc.Create(testViewer(1), CreatePlaylistInput{Name: "Test", Visibility: "invalid"})
	if err == nil {
		t.Fatal("expected error for invalid visibility")
	}
	if !apperrors.IsValidation(err) {
		t.Fatalf("expected validation error, got: %v", err)
	}
}

func TestGetByUUID_OwnerAccess(t *testing.T) {
	svc, playlistRepo, _, _ := newTestPlaylistService(t)

	testUUID := uuid.New()
	playlist := &data.Playlist{
		ID:         1,
		UUID:       testUUID,
		UserID:     1,
		Name:       "My Playlist",
		Visibility: "private",
		User:       data.User{ID: 1, Username: "admin"},
	}

	playlistRepo.EXPECT().GetByUUID(testUUID.String()).Return(playlist, nil)
	playlistRepo.EXPECT().GetSceneStatsMultiple([]uint{1}).Return(map[uint]data.PlaylistSceneStats{1: {SceneCount: 5, TotalDuration: 3600}}, nil)
	playlistRepo.EXPECT().GetThumbnailScenesMultiple([]uint{1}, 4).Return(nil, nil)
	playlistRepo.EXPECT().GetPlaylistTagsMultiple([]uint{1}).Return(nil, nil)
	playlistRepo.EXPECT().GetLikeInfoMultiple(uint(1), []uint{1}).Return(nil, nil)
	playlistRepo.EXPECT().GetPlaylistScenes(uint(1)).Return([]data.PlaylistScene{}, nil)
	playlistRepo.EXPECT().GetProgress(uint(1), uint(1)).Return(nil, nil)
	playlistRepo.EXPECT().ListUserShares(uint(1)).Return([]data.PlaylistShareUser{{ID: 5, Username: "eve"}}, nil)

	detail, err := svc.GetByUUID(testViewer(1), testUUID.String())
	if err != nil {
		t.Fatalf("expected no error, got: %v", err)
	}
	if detail.Name != "My Playlist" {
		t.Fatalf("expected name 'My Playlist', got %q", detail.Name)
	}
	if len(detail.SharedWith) != 1 || detail.SharedWith[0].Username != "eve" {
		t.Fatalf("the owner gets the explicit shares, got %+v", detail.SharedWith)
	}
}

func TestGetByUUID_PublicAccessByNonOwner(t *testing.T) {
	svc, playlistRepo, _, _ := newTestPlaylistService(t)

	testUUID := uuid.New()
	playlist := &data.Playlist{
		ID:         1,
		UUID:       testUUID,
		UserID:     1,
		Name:       "Public Playlist",
		Visibility: "public",
		User:       data.User{ID: 1, Username: "admin"},
	}

	playlistRepo.EXPECT().GetByUUID(testUUID.String()).Return(playlist, nil)
	playlistRepo.EXPECT().GetSceneStatsMultiple([]uint{1}).Return(map[uint]data.PlaylistSceneStats{1: {SceneCount: 3, TotalDuration: 1800}}, nil)
	playlistRepo.EXPECT().GetThumbnailScenesMultiple([]uint{1}, 4).Return(nil, nil)
	playlistRepo.EXPECT().GetPlaylistTagsMultiple([]uint{1}).Return(nil, nil)
	playlistRepo.EXPECT().GetLikeInfoMultiple(uint(2), []uint{1}).Return(map[uint]data.PlaylistLikeInfo{1: {LikeCount: 1}}, nil)
	playlistRepo.EXPECT().GetPlaylistScenes(uint(1)).Return([]data.PlaylistScene{}, nil)
	playlistRepo.EXPECT().GetProgress(uint(2), uint(1)).Return(nil, nil)

	// User 2 accessing user 1's public playlist
	detail, err := svc.GetByUUID(testViewer(2), testUUID.String())
	if err != nil {
		t.Fatalf("expected no error, got: %v", err)
	}
	if detail.Name != "Public Playlist" {
		t.Fatalf("expected name 'Public Playlist', got %q", detail.Name)
	}
}

func TestGetByUUID_PrivateDenied(t *testing.T) {
	svc, playlistRepo, _, _ := newTestPlaylistService(t)

	testUUID := uuid.New()
	playlist := &data.Playlist{
		ID:         1,
		UUID:       testUUID,
		UserID:     1,
		Name:       "Private Playlist",
		Visibility: "private",
		User:       data.User{ID: 1, Username: "admin"},
	}

	playlistRepo.EXPECT().GetByUUID(testUUID.String()).Return(playlist, nil)
	playlistRepo.EXPECT().VisibleTo(uint(2), []uint{1}).Return(map[uint]bool{}, nil)

	// User 2 trying to access user 1's private playlist
	_, err := svc.GetByUUID(testViewer(2), testUUID.String())
	if err == nil {
		t.Fatal("expected error for private playlist access by non-owner")
	}
	if !apperrors.IsForbidden(err) {
		t.Fatalf("expected forbidden error, got: %v", err)
	}
}

func TestGetByUUID_NotFound(t *testing.T) {
	svc, playlistRepo, _, _ := newTestPlaylistService(t)

	testUUID := uuid.New()
	playlistRepo.EXPECT().GetByUUID(testUUID.String()).Return(nil, gorm.ErrRecordNotFound)

	_, err := svc.GetByUUID(testViewer(1), testUUID.String())
	if err == nil {
		t.Fatal("expected error for not found")
	}
	if !apperrors.IsNotFound(err) {
		t.Fatalf("expected not found error, got: %v", err)
	}
}

func TestUpdatePlaylist_OwnerOnly(t *testing.T) {
	svc, playlistRepo, _, _ := newTestPlaylistService(t)

	testUUID := uuid.New()
	playlist := &data.Playlist{
		ID:         1,
		UUID:       testUUID,
		UserID:     1,
		Name:       "Original",
		Visibility: "private",
	}

	playlistRepo.EXPECT().GetByUUID(testUUID.String()).Return(playlist, nil)

	newName := "Updated"
	playlistRepo.EXPECT().Update(gomock.Any()).Return(nil)

	result, err := svc.Update(testViewer(1), testUUID.String(), UpdatePlaylistInput{Name: &newName})
	if err != nil {
		t.Fatalf("expected no error, got: %v", err)
	}
	if result.Name != "Updated" {
		t.Fatalf("expected name 'Updated', got %q", result.Name)
	}
}

func TestUpdatePlaylist_NonOwnerForbidden(t *testing.T) {
	svc, playlistRepo, _, _ := newTestPlaylistService(t)

	testUUID := uuid.New()
	playlist := &data.Playlist{
		ID:         1,
		UUID:       testUUID,
		UserID:     1,
		Name:       "Original",
		Visibility: "private",
	}

	playlistRepo.EXPECT().GetByUUID(testUUID.String()).Return(playlist, nil)

	newName := "Hacked"
	_, err := svc.Update(testViewer(2), testUUID.String(), UpdatePlaylistInput{Name: &newName})
	if err == nil {
		t.Fatal("expected error for non-owner update")
	}
	if !apperrors.IsForbidden(err) {
		t.Fatalf("expected forbidden error, got: %v", err)
	}
}

func TestDeletePlaylist_OwnerOnly(t *testing.T) {
	svc, playlistRepo, _, _ := newTestPlaylistService(t)

	testUUID := uuid.New()
	playlist := &data.Playlist{
		ID:     1,
		UUID:   testUUID,
		UserID: 1,
	}

	playlistRepo.EXPECT().GetByUUID(testUUID.String()).Return(playlist, nil)
	playlistRepo.EXPECT().Delete(uint(1)).Return(nil)

	err := svc.Delete(1, testUUID.String())
	if err != nil {
		t.Fatalf("expected no error, got: %v", err)
	}
}

func TestDeletePlaylist_NonOwnerForbidden(t *testing.T) {
	svc, playlistRepo, _, _ := newTestPlaylistService(t)

	testUUID := uuid.New()
	playlist := &data.Playlist{
		ID:     1,
		UUID:   testUUID,
		UserID: 1,
	}

	playlistRepo.EXPECT().GetByUUID(testUUID.String()).Return(playlist, nil)

	err := svc.Delete(2, testUUID.String())
	if err == nil {
		t.Fatal("expected error for non-owner delete")
	}
	if !apperrors.IsForbidden(err) {
		t.Fatalf("expected forbidden error, got: %v", err)
	}
}

func TestAddScenes_DuplicateConflict(t *testing.T) {
	svc, playlistRepo, _, _ := newTestPlaylistService(t)

	testUUID := uuid.New()
	playlist := &data.Playlist{
		ID:     1,
		UUID:   testUUID,
		UserID: 1,
	}

	playlistRepo.EXPECT().GetByUUID(testUUID.String()).Return(playlist, nil)
	playlistRepo.EXPECT().AddScenes(uint(1), []uint{42}, gomock.Any()).Return(data.ErrDuplicateSceneSentinel())

	err := svc.AddScenes(testViewer(1), testUUID.String(), []uint{42})
	if err == nil {
		t.Fatal("expected error for duplicate scene")
	}
	if !apperrors.IsConflict(err) {
		t.Fatalf("expected conflict error, got: %v", err)
	}
}

func TestRemoveScene_Success(t *testing.T) {
	svc, playlistRepo, _, _ := newTestPlaylistService(t)

	testUUID := uuid.New()
	playlist := &data.Playlist{
		ID:     1,
		UUID:   testUUID,
		UserID: 1,
	}

	playlistRepo.EXPECT().GetByUUID(testUUID.String()).Return(playlist, nil)
	playlistRepo.EXPECT().RemoveScene(uint(1), uint(42)).Return(nil)

	err := svc.RemoveScene(testViewer(1), testUUID.String(), 42)
	if err != nil {
		t.Fatalf("expected no error, got: %v", err)
	}
}

func TestRemoveScenes_Success(t *testing.T) {
	svc, playlistRepo, _, _ := newTestPlaylistService(t)

	testUUID := uuid.New()
	playlist := &data.Playlist{
		ID:     1,
		UUID:   testUUID,
		UserID: 1,
	}

	playlistRepo.EXPECT().GetByUUID(testUUID.String()).Return(playlist, nil)
	playlistRepo.EXPECT().RemoveScenes(uint(1), []uint{10, 20, 30}, gomock.Any()).Return(nil)

	err := svc.RemoveScenes(testViewer(1), testUUID.String(), []uint{10, 20, 30}, nil)
	if err != nil {
		t.Fatalf("expected no error, got: %v", err)
	}
}

func TestRemoveScenes_NonOwnerForbidden(t *testing.T) {
	svc, playlistRepo, _, _ := newTestPlaylistService(t)

	testUUID := uuid.New()
	playlist := &data.Playlist{
		ID:     1,
		UUID:   testUUID,
		UserID: 1,
	}

	playlistRepo.EXPECT().GetByUUID(testUUID.String()).Return(playlist, nil)

	err := svc.RemoveScenes(testViewer(2), testUUID.String(), []uint{10}, nil)
	if err == nil {
		t.Fatal("expected error for non-owner bulk remove")
	}
	if !apperrors.IsForbidden(err) {
		t.Fatalf("expected forbidden error, got: %v", err)
	}
}

func TestRemoveScenes_EmptyIDs(t *testing.T) {
	svc, playlistRepo, _, _ := newTestPlaylistService(t)

	testUUID := uuid.New()
	playlist := &data.Playlist{
		ID:     1,
		UUID:   testUUID,
		UserID: 1,
	}

	playlistRepo.EXPECT().GetByUUID(testUUID.String()).Return(playlist, nil)

	err := svc.RemoveScenes(testViewer(1), testUUID.String(), []uint{}, nil)
	if err == nil {
		t.Fatal("expected error for empty scene IDs")
	}
	if !apperrors.IsValidation(err) {
		t.Fatalf("expected validation error, got: %v", err)
	}
}

func TestReorderScenes_Success(t *testing.T) {
	svc, playlistRepo, _, _ := newTestPlaylistService(t)

	testUUID := uuid.New()
	playlist := &data.Playlist{
		ID:     1,
		UUID:   testUUID,
		UserID: 1,
	}

	playlistRepo.EXPECT().GetByUUID(testUUID.String()).Return(playlist, nil)
	playlistRepo.EXPECT().ReorderScenes(uint(1), []uint{3, 1, 2}, gomock.Any()).Return(nil)

	err := svc.ReorderScenes(testViewer(1), testUUID.String(), []uint{3, 1, 2}, nil)
	if err != nil {
		t.Fatalf("expected no error, got: %v", err)
	}
}

func TestToggleLike_Success(t *testing.T) {
	svc, playlistRepo, _, _ := newTestPlaylistService(t)

	testUUID := uuid.New()
	playlist := &data.Playlist{
		ID:         1,
		UUID:       testUUID,
		UserID:     1,
		Visibility: "public",
	}

	// First toggle: like
	playlistRepo.EXPECT().GetByUUID(testUUID.String()).Return(playlist, nil)
	playlistRepo.EXPECT().ToggleLike(uint(2), uint(1)).Return(true, nil)

	liked, err := svc.ToggleLike(testViewer(2), testUUID.String())
	if err != nil {
		t.Fatalf("expected no error, got: %v", err)
	}
	if !liked {
		t.Fatal("expected liked to be true")
	}
}

func TestProgress_UpsertAndGet(t *testing.T) {
	svc, playlistRepo, _, _ := newTestPlaylistService(t)

	testUUID := uuid.New()
	playlist := &data.Playlist{
		ID:     1,
		UUID:   testUUID,
		UserID: 1,
	}

	// Update progress
	playlistRepo.EXPECT().GetByUUID(testUUID.String()).Return(playlist, nil)
	playlistRepo.EXPECT().UpsertProgress(uint(1), uint(1), uint(42), (*uint)(nil), 125.5).Return(nil)

	err := svc.UpdateProgress(testViewer(1), testUUID.String(), 42, nil, 125.5)
	if err != nil {
		t.Fatalf("expected no error, got: %v", err)
	}

	// Get progress
	sceneID := uint(42)
	playlistRepo.EXPECT().GetByUUID(testUUID.String()).Return(playlist, nil)
	playlistRepo.EXPECT().GetProgress(uint(1), uint(1)).Return(&data.PlaylistProgress{
		UserID:        1,
		PlaylistID:    1,
		LastSceneID:   &sceneID,
		LastPositionS: 125.5,
	}, nil)

	resume, err := svc.GetProgress(testViewer(1), testUUID.String())
	if err != nil {
		t.Fatalf("expected no error, got: %v", err)
	}
	if resume.PositionS != 125.5 {
		t.Fatalf("expected position 125.5, got %f", resume.PositionS)
	}
}

func TestListPlaylists_BatchesCardData(t *testing.T) {
	svc, repo, _, _ := newTestPlaylistService(t)
	updated := time.Date(2026, 11, 25, 10, 0, 0, 0, time.UTC)
	playlists := []data.Playlist{
		{ID: 3, UUID: uuid.New(), UserID: 2, Name: "c", Visibility: "public", User: data.User{ID: 2, Username: "bob"}},
		{ID: 1, UUID: uuid.New(), UserID: 1, Name: "a", Kind: data.PlaylistKindMarkers},
		{ID: 2, UUID: uuid.New(), UserID: 1, Name: "b"},
	}
	repo.EXPECT().List(gomock.Any()).Return(playlists, int64(7), nil)
	// One query per kind of data for the whole page, scene and marker playlists apart
	repo.EXPECT().GetSceneStatsMultiple([]uint{3, 2}).Return(map[uint]data.PlaylistSceneStats{3: {SceneCount: 4, TotalDuration: 90}}, nil)
	repo.EXPECT().GetThumbnailScenesMultiple([]uint{3, 2}, 4).Return(map[uint][]data.PlaylistThumbnailRef{
		3: {{ID: 8, ThumbnailPath: "8.webp"}, {ID: 9, ThumbnailPath: "9.webp"}},
	}, nil)
	repo.EXPECT().GetMarkerStatsMultiple([]uint{1}, 30).Return(map[uint]data.PlaylistMarkerStats{1: {MarkerCount: 2, SceneCount: 1, TotalDuration: 60}}, nil)
	repo.EXPECT().GetThumbnailMarkersMultiple([]uint{1}, 4).Return(map[uint][]data.MarkerThumbnailRef{1: {{ID: 5, UpdatedAt: updated}}}, nil)
	repo.EXPECT().GetPlaylistTagsMultiple([]uint{3, 1, 2}).Return(map[uint][]data.Tag{3: {{ID: 6, Name: "x", Color: "#FFFFFF"}}}, nil)
	repo.EXPECT().GetLikeInfoMultiple(uint(1), []uint{3, 1, 2}).Return(map[uint]data.PlaylistLikeInfo{3: {LikeCount: 2, IsLiked: true}}, nil)

	items, total, err := svc.List(testViewer(1), data.PlaylistListParams{})
	if err != nil || total != 7 || len(items) != 3 {
		t.Fatalf("List: %d items, total %d, %v", len(items), total, err)
	}
	c, a, b := items[0], items[1], items[2]
	if c.Name != "c" || c.SceneCount != 4 || c.TotalDuration != 90 || len(c.ThumbnailScenes) != 2 || c.ThumbnailScenes[1].ThumbnailPath != "9.webp" ||
		len(c.ThumbnailMarkers) != 0 || len(c.Tags) != 1 || c.Tags[0].Name != "x" || !c.IsLiked || c.LikeCount != 2 || c.Owner.Username != "bob" {
		t.Fatalf("scene playlist item = %+v", c)
	}
	if a.Kind != data.PlaylistKindMarkers || a.MarkerCount != 2 || a.SceneCount != 1 || a.TotalDuration != 60 ||
		len(a.ThumbnailMarkers) != 1 || a.ThumbnailMarkers[0].Version != updated.UnixMilli() || len(a.ThumbnailScenes) != 0 {
		t.Fatalf("marker playlist item = %+v", a)
	}
	// Nothing found for b: zero values and empty lists (never null in JSON)
	if b.SceneCount != 0 || b.ThumbnailScenes == nil || b.ThumbnailMarkers == nil || b.Tags == nil || b.IsLiked || b.LikeCount != 0 {
		t.Fatalf("empty playlist item = %+v", b)
	}
}

func TestListPlaylists_EnrichFailureKeepsCards(t *testing.T) {
	svc, repo, _, _ := newTestPlaylistService(t)
	playlists := []data.Playlist{{ID: 1, UUID: uuid.New(), Name: "a", Visibility: "private", Description: strPtr("d")}}
	repo.EXPECT().List(gomock.Any()).Return(playlists, int64(1), nil)
	repo.EXPECT().GetSceneStatsMultiple([]uint{1}).Return(nil, gorm.ErrInvalidDB)

	items, _, err := svc.List(testViewer(1), data.PlaylistListParams{})
	if err != nil || len(items) != 1 || items[0].Name != "a" || items[0].Kind != data.PlaylistKindScenes || items[0].Description != nil {
		t.Fatalf("items = %+v, %v", items, err)
	}
}
