package core

import (
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"
	"go.uber.org/mock/gomock"
	"go.uber.org/zap"

	"goonhub/internal/apperrors"
	"goonhub/internal/config"
	"goonhub/internal/data"
	"goonhub/internal/mocks"
)

// fakeSmartSearcher records the searches and answers with the IDs of fixed scenes (the scene
// repository of newSmartPlaylistService serves them), cut at maxHits like Meilisearch.
type fakeSmartSearcher struct {
	calls   []data.SceneSearchParams
	scenes  []data.Scene
	total   int64
	err     error
	maxHits int64
}

func (f *fakeSmartSearcher) SearchIDs(p data.SceneSearchParams) (*SearchIDsResult, error) {
	f.calls = append(f.calls, p)
	if f.err != nil {
		return nil, f.err
	}
	n := len(f.scenes)
	if p.Limit > 0 && n > p.Limit {
		n = p.Limit
	}
	if f.maxHits > 0 && int64(n) > f.maxHits {
		n = int(f.maxHits)
	}
	ids := make([]uint, n)
	for i := range ids {
		ids[i] = f.scenes[i].ID
	}
	return &SearchIDsResult{IDs: ids, Total: f.total}, nil
}

func (f *fakeSmartSearcher) GetMaxTotalHits() int64 { return f.maxHits }

// sceneBatches serves GetByIDs from the searcher's scenes and records the size of each read.
type sceneBatches struct {
	searcher *fakeSmartSearcher
	sizes    []int
}

func (b *sceneBatches) get(ids []uint) ([]data.Scene, error) {
	b.sizes = append(b.sizes, len(ids))
	byID := make(map[uint]data.Scene, len(b.searcher.scenes))
	for _, sc := range b.searcher.scenes {
		byID[sc.ID] = sc
	}
	out := make([]data.Scene, 0, len(ids))
	for _, id := range ids {
		if sc, ok := byID[id]; ok && sc.TrashedAt == nil {
			out = append(out, sc)
		}
	}
	return out, nil
}

func newSmartPlaylistService(t *testing.T) (*PlaylistService, *mocks.MockPlaylistRepository, *mocks.MockTagRepository, *fakeSmartSearcher) {
	svc, repo, tags, searcher, _ := newSmartPlaylistServiceWithCap(t, 50)
	return svc, repo, tags, searcher
}

// newSmartPlaylistServiceWithCap is newSmartPlaylistService with playlists.smart_max_items =
// configCap, and the record of the scene reads.
func newSmartPlaylistServiceWithCap(t *testing.T, configCap int) (*PlaylistService, *mocks.MockPlaylistRepository, *mocks.MockTagRepository, *fakeSmartSearcher, *sceneBatches) {
	ctrl := gomock.NewController(t)
	repo := mocks.NewMockPlaylistRepository(ctrl)
	tags := mocks.NewMockTagRepository(ctrl)
	sceneRepo := mocks.NewMockSceneRepository(ctrl)
	searcher := &fakeSmartSearcher{}
	batches := &sceneBatches{searcher: searcher}
	sceneRepo.EXPECT().GetByIDs(gomock.Any()).DoAndReturn(batches.get).AnyTimes()
	svc := NewPlaylistService(repo, sceneRepo, tags, nil,
		config.PlaylistsConfig{MaxMarkers: 10, MarkerDefaultDuration: 30, SmartMaxItems: configCap}, zap.NewNop())
	svc.SetSmartSearcher(searcher)
	allowCollabReads(repo)
	return svc, repo, tags, searcher, batches
}

// smartViewer is a regular user who may create smart playlists.
func smartViewer(userID uint, extra ...string) *UserAccess {
	perms := append([]string{PermScenesView, PermPlaylistsCreate, PermPlaylistsEdit, PermPlaylistsPublic,
		PermPlaylistsLike, PermPlaylistsShare, PermPlaylistsDuplicate, PermPlaylistsSmart}, extra...)
	return NewUserAccess(userID, "user", false, perms...)
}

func smartPlaylist(id, ownerID uint, visibility string, f data.Filters, limit *int) *data.Playlist {
	return &data.Playlist{
		ID: id, UUID: uuid.New(), UserID: ownerID, Name: "Smart", Visibility: visibility,
		Kind: data.PlaylistKindSmart, SmartFilters: &f, SmartLimit: limit, SmartSeed: 42,
		User: data.User{ID: ownerID, Username: "owner"}, UpdatedAt: time.Unix(1000, 0),
	}
}

func TestCreateSmartPlaylist(t *testing.T) {
	svc, repo, _, _ := newSmartPlaylistService(t)
	unwatched := false
	repo.EXPECT().Create(gomock.Any()).DoAndReturn(func(p *data.Playlist) error {
		if p.Kind != data.PlaylistKindSmart || p.SmartFilters == nil || p.SmartFilters.Watched == nil || *p.SmartFilters.Watched {
			t.Fatalf("playlist = %+v", p)
		}
		if p.SmartLimit == nil || *p.SmartLimit != 20 || p.SmartSeed == 0 || p.SmartFilters.Query != "kiss" {
			t.Fatalf("limit %v seed %d filters %+v", p.SmartLimit, p.SmartSeed, p.SmartFilters)
		}
		p.ID = 3
		return nil
	})
	repo.EXPECT().GetByID(uint(3)).Return(&data.Playlist{ID: 3, Kind: "smart"}, nil)
	_, err := svc.Create(smartViewer(1), CreatePlaylistInput{
		Name: "Unwatched", Kind: "smart",
		Smart: &SmartRulesInput{Filters: data.Filters{Query: "  kiss ", Watched: &unwatched, Sort: "random"}, Limit: intPtr(20)},
	})
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
}

func TestCreateSmartPlaylist_Refused(t *testing.T) {
	svc, _, _, _ := newSmartPlaylistService(t)
	rules := &SmartRulesInput{Filters: data.Filters{}}
	tests := []struct {
		name   string
		viewer *UserAccess
		input  CreatePlaylistInput
		check  func(error) bool
	}{
		{"needs smart_create", testViewer(1), CreatePlaylistInput{Name: "x", Kind: "smart", Smart: rules},
			func(err error) bool { return errors.Is(err, apperrors.ErrPlaylistSmartForbidden) }},
		{"needs rules", smartViewer(1), CreatePlaylistInput{Name: "x", Kind: "smart"}, apperrors.IsValidation},
		{"no items", smartViewer(1), CreatePlaylistInput{Name: "x", Kind: "smart", Smart: rules, SceneIDs: []uint{1}},
			func(err error) bool { return errors.Is(err, apperrors.ErrPlaylistKindMismatch) }},
		{"rules on a scene playlist", smartViewer(1), CreatePlaylistInput{Name: "x", Smart: rules},
			func(err error) bool { return errors.Is(err, apperrors.ErrPlaylistKindMismatch) }},
		{"unknown sort", smartViewer(1), CreatePlaylistInput{Name: "x", Kind: "smart", Smart: &SmartRulesInput{Filters: data.Filters{Sort: "nope"}}}, apperrors.IsValidation},
		{"limit over the maximum", smartViewer(1), CreatePlaylistInput{Name: "x", Kind: "smart", Smart: &SmartRulesInput{Limit: intPtr(51)}}, apperrors.IsValidation},
		{"size rules need files:view_size", smartViewer(1), CreatePlaylistInput{Name: "x", Kind: "smart", Smart: &SmartRulesInput{Filters: data.Filters{MinSize: intPtr(100)}}}, apperrors.IsForbidden},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if _, err := svc.Create(tt.viewer, tt.input); !tt.check(err) {
				t.Fatalf("err = %v", err)
			}
		})
	}
}

func TestGetSmartPlaylist_ResolvedForTheViewer(t *testing.T) {
	svc, repo, _, searcher := newSmartPlaylistService(t)
	unwatched := false
	p := smartPlaylist(5, 1, "public", data.Filters{Watched: &unwatched, Query: "kiss", Sort: "random"}, intPtr(2))
	searcher.scenes = []data.Scene{{ID: 10, Duration: 60}, {ID: 11, Duration: 90}, {ID: 12, Duration: 30}}
	searcher.total = 7
	repo.EXPECT().GetByUUID(p.UUID.String()).Return(p, nil)
	repo.EXPECT().GetPlaylistTagsMultiple([]uint{5}).Return(nil, nil)
	repo.EXPECT().GetLikeInfoMultiple(uint(9), []uint{5}).Return(nil, nil)
	repo.EXPECT().GetProgress(uint(9), uint(5)).Return(nil, nil)

	detail, err := svc.GetByUUID(smartViewer(9), p.UUID.String())
	if err != nil {
		t.Fatalf("GetByUUID: %v", err)
	}
	if len(detail.Scenes) != 2 || detail.Scenes[0].Scene.ID != 10 || detail.Scenes[1].Position != 1 {
		t.Fatalf("scenes = %+v", detail.Scenes)
	}
	if detail.SceneCount != 2 || detail.TotalDuration != 150 || detail.Kind != "smart" {
		t.Fatalf("detail = %+v", detail.PlaylistListItem)
	}
	if detail.Smart == nil || detail.Smart.TotalMatches != 7 || detail.Smart.MaxItems != 50 || detail.Smart.Unavailable != "" {
		t.Fatalf("smart = %+v", detail.Smart)
	}
	// Card (limit 4) then detail (limit 2): both for the viewer, with the playlist's seed, and
	// without path matching (no files:view_paths)
	if len(searcher.calls) != 2 {
		t.Fatalf("searches = %d", len(searcher.calls))
	}
	call := searcher.calls[1]
	if call.UserID != 9 || call.Seed != 42 || call.Limit != 2 || call.Sort != "random" || !call.HideFilePaths || call.Watched == nil || *call.Watched {
		t.Fatalf("search params = %+v", call)
	}
}

func TestGetSmartPlaylist_SizeRulesWithoutPermission(t *testing.T) {
	svc, repo, _, searcher := newSmartPlaylistService(t)
	p := smartPlaylist(5, 1, "public", data.Filters{MinSize: intPtr(2000), Sort: "size_desc"}, nil)
	repo.EXPECT().GetByUUID(p.UUID.String()).Return(p, nil)
	repo.EXPECT().GetPlaylistTagsMultiple([]uint{5}).Return(nil, nil)
	repo.EXPECT().GetLikeInfoMultiple(uint(9), []uint{5}).Return(nil, nil)
	repo.EXPECT().GetProgress(uint(9), uint(5)).Return(nil, nil)

	detail, err := svc.GetByUUID(smartViewer(9), p.UUID.String())
	if err != nil {
		t.Fatalf("GetByUUID: %v", err)
	}
	if len(searcher.calls) != 0 || len(detail.Scenes) != 0 {
		t.Fatalf("the rules must not run: %d searches, %d scenes", len(searcher.calls), len(detail.Scenes))
	}
	if detail.Smart.Unavailable != SmartUnavailableSize || detail.Smart.Filters.MinSize != nil || detail.Smart.Filters.Sort != "" {
		t.Fatalf("smart = %+v (size rules hidden)", detail.Smart)
	}

	// With files:view_size they run
	svc2, repo2, _, searcher2 := newSmartPlaylistService(t)
	repo2.EXPECT().GetByUUID(p.UUID.String()).Return(p, nil)
	repo2.EXPECT().GetPlaylistTagsMultiple([]uint{5}).Return(nil, nil)
	repo2.EXPECT().GetLikeInfoMultiple(uint(9), []uint{5}).Return(nil, nil)
	repo2.EXPECT().GetProgress(uint(9), uint(5)).Return(nil, nil)
	if _, err := svc2.GetByUUID(smartViewer(9, PermFilesViewSize), p.UUID.String()); err != nil {
		t.Fatalf("GetByUUID: %v", err)
	}
	if len(searcher2.calls) != 2 || searcher2.calls[1].MinSizeMB != 2000 || searcher2.calls[1].Sort != "size_desc" {
		t.Fatalf("searches = %+v", searcher2.calls)
	}
}

func TestGetSmartPlaylist_UnknownTagMatchesNothing(t *testing.T) {
	svc, repo, tags, searcher := newSmartPlaylistService(t)
	p := smartPlaylist(5, 9, "private", data.Filters{SelectedTags: []string{"gone"}}, nil)
	repo.EXPECT().GetByUUID(p.UUID.String()).Return(p, nil)
	repo.EXPECT().GetPlaylistTagsMultiple([]uint{5}).Return(nil, nil)
	repo.EXPECT().GetLikeInfoMultiple(uint(9), []uint{5}).Return(nil, nil)
	repo.EXPECT().GetProgress(uint(9), uint(5)).Return(nil, nil)
	repo.EXPECT().ListUserShares(uint(5)).Return(nil, nil)
	tags.EXPECT().GetIDsByNames([]string{"gone"}).Return(nil, nil).Times(2)

	detail, err := svc.GetByUUID(smartViewer(9), p.UUID.String())
	if err != nil || len(detail.Scenes) != 0 || len(searcher.calls) != 0 {
		t.Fatalf("detail = %+v, %v, %d searches", detail, err, len(searcher.calls))
	}
}

func TestListPlaylists_SmartCards(t *testing.T) {
	svc, repo, _, searcher := newSmartPlaylistService(t)
	searcher.scenes = []data.Scene{{ID: 1, ThumbnailPath: "a.webp"}, {ID: 2}, {ID: 3, ThumbnailPath: "c.webp"}}
	searcher.total = 120
	smart := *smartPlaylist(5, 3, "private", data.Filters{}, intPtr(30))
	repo.EXPECT().List(gomock.Any()).Return([]data.Playlist{smart}, int64(1), nil)
	repo.EXPECT().GetPlaylistTagsMultiple([]uint{5}).Return(nil, nil)
	repo.EXPECT().GetLikeInfoMultiple(uint(3), []uint{5}).Return(nil, nil)

	items, _, err := svc.List(smartViewer(3), data.PlaylistListParams{Owner: "me"})
	if err != nil || len(items) != 1 {
		t.Fatalf("List = %+v, %v", items, err)
	}
	if items[0].SceneCount != 30 || len(items[0].ThumbnailScenes) != 2 || items[0].Kind != "smart" {
		t.Fatalf("card = %+v", items[0])
	}
	if searcher.calls[0].Limit != smartCardThumbnails {
		t.Fatalf("card search limit = %d", searcher.calls[0].Limit)
	}
}

func TestUpdateSmart(t *testing.T) {
	t.Run("owner replaces the rules and reshuffles", func(t *testing.T) {
		svc, repo, _, _ := newSmartPlaylistService(t)
		p := smartPlaylist(5, 1, "private", data.Filters{}, nil)
		repo.EXPECT().GetByUUID(p.UUID.String()).Return(p, nil)
		repo.EXPECT().Update(gomock.Any()).Return(nil)
		got, err := svc.UpdateSmart(smartViewer(1), p.UUID.String(), SmartRulesInput{Filters: data.Filters{Liked: boolPtr(true)}, Limit: intPtr(10)}, true)
		if err != nil || got.SmartFilters.Liked == nil || *got.SmartLimit != 10 || got.SmartSeed == 42 {
			t.Fatalf("UpdateSmart = %+v, %v", got, err)
		}
	})
	t.Run("not the owner", func(t *testing.T) {
		svc, repo, _, _ := newSmartPlaylistService(t)
		p := smartPlaylist(5, 1, "public", data.Filters{}, nil)
		repo.EXPECT().GetByUUID(p.UUID.String()).Return(p, nil)
		if _, err := svc.UpdateSmart(smartViewer(2), p.UUID.String(), SmartRulesInput{}, false); !errors.Is(err, apperrors.ErrPlaylistForbidden) {
			t.Fatalf("err = %v", err)
		}
	})
	t.Run("a scene playlist has no rules", func(t *testing.T) {
		svc, repo, _, _ := newSmartPlaylistService(t)
		p := scenePlaylist(5, 1, "private")
		repo.EXPECT().GetByUUID(p.UUID.String()).Return(p, nil)
		if _, err := svc.UpdateSmart(smartViewer(1), p.UUID.String(), SmartRulesInput{}, false); !errors.Is(err, apperrors.ErrPlaylistKindMismatch) {
			t.Fatalf("err = %v", err)
		}
	})
	t.Run("without smart_create", func(t *testing.T) {
		svc, _, _, _ := newSmartPlaylistService(t)
		if _, err := svc.UpdateSmart(testViewer(1), uuid.NewString(), SmartRulesInput{}, false); !errors.Is(err, apperrors.ErrPlaylistSmartForbidden) {
			t.Fatalf("err = %v", err)
		}
	})
}

func TestAddScenesToSmartPlaylist(t *testing.T) {
	svc, repo, _, _ := newSmartPlaylistService(t)
	p := smartPlaylist(5, 1, "private", data.Filters{}, nil)
	repo.EXPECT().GetByUUID(p.UUID.String()).Return(p, nil)
	if err := svc.AddScenes(testViewer(1), p.UUID.String(), []uint{3}); !errors.Is(err, apperrors.ErrPlaylistKindMismatch) {
		t.Fatalf("err = %v", err)
	}
}

func TestPreviewSmart(t *testing.T) {
	svc, _, _, searcher := newSmartPlaylistService(t)
	searcher.scenes = []data.Scene{{ID: 1}, {ID: 2}, {ID: 3}}
	searcher.total = 80
	got, err := svc.PreviewSmart(smartViewer(4), SmartRulesInput{Filters: data.Filters{Rated: boolPtr(false)}, Limit: intPtr(25)}, 0, 2)
	if err != nil || got.Count != 25 || got.TotalMatches != 80 || len(got.Scenes) != 2 {
		t.Fatalf("preview = %+v, %v", got, err)
	}
	if searcher.calls[0].UserID != 4 || searcher.calls[0].Rated == nil || *searcher.calls[0].Rated {
		t.Fatalf("params = %+v", searcher.calls[0])
	}
	if _, err := svc.PreviewSmart(smartViewer(4), SmartRulesInput{Filters: data.Filters{MatchType: "weird"}}, 0, 0); !apperrors.IsValidation(err) {
		t.Fatalf("err = %v", err)
	}
	if _, err := svc.PreviewSmart(testViewer(4), SmartRulesInput{}, 0, 0); !errors.Is(err, apperrors.ErrPlaylistSmartForbidden) {
		t.Fatalf("err = %v", err)
	}
}

func TestDuplicateSmartPlaylist(t *testing.T) {
	t.Run("copies the rules", func(t *testing.T) {
		svc, repo, _, _ := newSmartPlaylistService(t)
		p := smartPlaylist(5, 1, "public", data.Filters{Query: "x"}, intPtr(12))
		repo.EXPECT().GetByUUID(p.UUID.String()).Return(p, nil)
		repo.EXPECT().Duplicate(uint(5), gomock.Any(), nil).DoAndReturn(func(_ uint, dst *data.Playlist, _ []uint) error {
			if dst.Kind != "smart" || dst.SmartFilters == nil || dst.SmartFilters.Query != "x" || *dst.SmartLimit != 12 || dst.SmartSeed != 42 || dst.UserID != 2 {
				t.Fatalf("copy = %+v", dst)
			}
			if dst.SmartFilters == p.SmartFilters || dst.SmartLimit == p.SmartLimit {
				t.Fatal("the copy must not share the source's rules")
			}
			return nil
		})
		if _, err := svc.Duplicate(smartViewer(2), p.UUID.String()); err != nil {
			t.Fatalf("Duplicate: %v", err)
		}
	})
	t.Run("needs smart_create", func(t *testing.T) {
		svc, repo, _, _ := newSmartPlaylistService(t)
		p := smartPlaylist(5, 1, "public", data.Filters{}, nil)
		repo.EXPECT().GetByUUID(p.UUID.String()).Return(p, nil)
		if _, err := svc.Duplicate(testViewer(2), p.UUID.String()); !errors.Is(err, apperrors.ErrPlaylistSmartForbidden) {
			t.Fatalf("err = %v", err)
		}
	})
}

func TestSmartPlaylistPublicNeedsPublish(t *testing.T) {
	svc, _, _, _ := newSmartPlaylistService(t)
	_, err := svc.Create(smartViewer(1), CreatePlaylistInput{Name: "x", Kind: "smart", Visibility: "public", Smart: &SmartRulesInput{}})
	if !errors.Is(err, apperrors.ErrPlaylistPublishForbidden) {
		t.Fatalf("err = %v", err)
	}
}
