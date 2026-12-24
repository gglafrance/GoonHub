package core

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"reflect"
	"slices"
	"strings"
	"sync"
	"testing"

	"goonhub/internal/data"
	"goonhub/internal/infrastructure/meilisearch"
	"goonhub/internal/mocks"

	"go.uber.org/mock/gomock"
	"go.uber.org/zap"
)

// recordingMeili is a Meilisearch that finds the scenes 21 and 22 of 40, and keeps the searches.
type recordingMeili struct {
	mu       sync.Mutex
	searches []recordedSearch
}

type recordedSearch struct {
	Q      string   `json:"q"`
	Filter []string `json:"filter"`
	Sort   []string `json:"sort"`
	Limit  int      `json:"limit"`
}

func (m *recordingMeili) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	switch {
	case strings.HasSuffix(r.URL.Path, "/search"):
		var s recordedSearch
		_ = json.NewDecoder(r.Body).Decode(&s)
		m.mu.Lock()
		m.searches = append(m.searches, s)
		m.mu.Unlock()
		_, _ = w.Write([]byte(`{"hits":[{"id":21},{"id":22}],"estimatedTotalHits":40}`))
	case strings.HasPrefix(r.URL.Path, "/tasks/"):
		_, _ = w.Write([]byte(`{"uid":1,"status":"succeeded"}`))
	case r.Method == http.MethodGet:
		_, _ = w.Write([]byte(`{}`))
	default:
		w.WriteHeader(http.StatusAccepted)
		_, _ = w.Write([]byte(`{"taskUid":1,"status":"enqueued"}`))
	}
}

// last takes the only search made since the last call.
func (m *recordingMeili) last(t *testing.T) recordedSearch {
	t.Helper()
	m.mu.Lock()
	defer m.mu.Unlock()
	if len(m.searches) != 1 {
		t.Fatalf("%d searches, want 1: %+v", len(m.searches), m.searches)
	}
	s := m.searches[0]
	m.searches = nil
	return s
}

type homepageLab struct {
	svc      *HomepageService
	meili    *recordingMeili
	config   data.HomepageConfig
	likes    *mocks.MockInteractionRepository
	actors   *mocks.MockActorRepository
	studios  *mocks.MockStudioRepository
	tags     *mocks.MockTagRepository
	searches *mocks.MockSavedSearchRepository
}

func newHomepageLab(t *testing.T, perms ...string) *homepageLab {
	t.Helper()
	ctrl := gomock.NewController(t)
	l := &homepageLab{
		meili: &recordingMeili{}, likes: mocks.NewMockInteractionRepository(ctrl), actors: mocks.NewMockActorRepository(ctrl),
		studios: mocks.NewMockStudioRepository(ctrl), tags: mocks.NewMockTagRepository(ctrl), searches: mocks.NewMockSavedSearchRepository(ctrl),
	}
	srv := httptest.NewServer(l.meili)
	t.Cleanup(srv.Close)
	client, err := meilisearch.NewClient(srv.URL, "", "scenes", 1000, zap.NewNop())
	if err != nil {
		t.Fatal(err)
	}
	settings := mocks.NewMockUserSettingsRepository(ctrl)
	settings.EXPECT().GetByUserID(uint(1)).DoAndReturn(func(uint) (*data.UserSettings, error) {
		return &data.UserSettings{UserID: 1, HomepageConfig: l.config}, nil
	}).AnyTimes()
	scenes := mocks.NewMockSceneRepository(ctrl)
	scenes.EXPECT().GetByIDs([]uint{21, 22}).Return([]data.Scene{{ID: 21}, {ID: 22}}, nil).AnyTimes()
	l.likes.EXPECT().GetRatingsBySceneIDs(uint(1), []uint{21, 22}).Return(map[uint]float64{22: 4}, nil).AnyTimes()

	l.svc = NewHomepageService(
		NewSettingsService(settings, mocks.NewMockUserRepository(ctrl), zap.NewNop()),
		NewSearchService(client, scenes, l.likes, l.tags, l.actors, nil, zap.NewNop()),
		NewSavedSearchService(l.searches, zap.NewNop()),
		nil, nil, l.likes, scenes, l.tags, l.actors, l.studios, zap.NewNop(),
	)
	granted := fakePermissionChecker{}
	for _, p := range perms {
		granted[p] = true
	}
	l.svc.SetWidgetDeps(HomepageWidgetDeps{Permissions: granted})
	return l
}

// Each kind of section searches the right scenes, and gives them with the ratings of the user.
func TestHomepageSections_Search(t *testing.T) {
	l := newHomepageLab(t)
	l.actors.EXPECT().GetByUUID("a-1").Return(&data.Actor{Name: `Al "X"`}, nil).AnyTimes()
	l.studios.EXPECT().GetByUUID("s-1").Return(&data.Studio{Name: "Lab"}, nil).AnyTimes()
	l.likes.EXPECT().GetLikedSceneIDs(uint(1)).Return([]uint{5, 9}, nil).AnyTimes()

	for _, tc := range []struct {
		name    string
		section data.HomepageSection
		filter  []string
		sort    []string
	}{
		{"latest", data.HomepageSection{Type: "latest"}, nil, []string{"created_at:desc"}},
		{"own sort", data.HomepageSection{Type: "latest", Sort: "duration_asc"}, nil, []string{"duration:asc"}},
		{"most viewed", data.HomepageSection{Type: "most_viewed"}, nil, []string{"view_count:desc"}},
		{"size sort without the permission", data.HomepageSection{Type: "most_viewed", Sort: "size_desc"}, nil, []string{"view_count:desc"}},
		{"actor", data.HomepageSection{Type: "actor", Config: map[string]any{"actor_uuid": "a-1"}}, []string{`(actors = "Al \"X\"")`}, []string{"created_at:desc"}},
		{"studio", data.HomepageSection{Type: "studio", Config: map[string]any{"studio_uuid": "s-1"}}, []string{`studio = "Lab"`}, []string{"created_at:desc"}},
		{"tag", data.HomepageSection{Type: "tag", Config: map[string]any{"tag_id": float64(3)}}, []string{"tag_ids = 3"}, []string{"created_at:desc"}},
		{"tag stored as a text", data.HomepageSection{Type: "tag", Config: map[string]any{"tag_id": "3"}}, []string{"tag_ids = 3"}, []string{"created_at:desc"}},
		{"liked", data.HomepageSection{Type: "liked"}, []string{"id IN [5, 9]"}, []string{"created_at:desc"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			section := tc.section
			section.ID, section.Enabled, section.Limit = "one", true, 12
			l.config = data.HomepageConfig{Sections: []data.HomepageSection{section}}
			got, err := l.svc.GetSectionData(1, "one")
			if err != nil {
				t.Fatal(err)
			}
			if len(got.Scenes) != 2 || got.Scenes[0].ID != 21 || got.Total != 40 || !reflect.DeepEqual(got.Ratings, map[uint]float64{22: 4}) {
				t.Errorf("section = %+v", got)
			}
			s := l.meili.last(t)
			if !slices.Equal(s.Filter, tc.filter) || !slices.Equal(s.Sort, tc.sort) || s.Limit != 12 {
				t.Errorf("search = %+v, want the filter %q and the sort %q", s, tc.filter, tc.sort)
			}
		})
	}
}

func TestHomepageSections_SavedSearch(t *testing.T) {
	two, five, yes := 2, 5, true
	saved := data.SavedSearch{UserID: 1, Filters: data.Filters{
		Query: "hello", Studio: "Lab", SelectedTags: []string{"x", "y"}, SelectedActors: []string{"Al"}, MinDuration: &two, MaxDuration: &five,
		MinSize: &two, HasTags: &yes, Liked: &yes, Sort: "size_desc", MatchType: "words",
	}}
	section := data.HomepageSection{ID: "one", Enabled: true, Limit: 12, Type: "saved_search", Config: map[string]any{"saved_search_uuid": "u-1"}}
	search := func(t *testing.T, sort string, perms ...string) recordedSearch {
		t.Helper()
		l := newHomepageLab(t, perms...)
		l.searches.EXPECT().GetByUUID("u-1").DoAndReturn(func(any) (*data.SavedSearch, error) {
			s := saved
			return &s, nil
		}).AnyTimes()
		l.tags.EXPECT().GetIDsByNames([]string{"x", "y"}).Return([]uint{3, 4}, nil)
		l.likes.EXPECT().GetLikedSceneIDs(uint(1)).Return([]uint{5, 9}, nil)
		section.Sort = sort
		l.config = data.HomepageConfig{Sections: []data.HomepageSection{section}}
		got, err := l.svc.GetSectionData(1, "one")
		if err != nil || len(got.Scenes) != 2 {
			t.Fatalf("section = %+v, %v", got, err)
		}
		return l.meili.last(t)
	}
	filters := []string{"tag_ids = 3", "tag_ids = 4", `(actors = "Al")`, `studio = "Lab"`, "duration >= 2.000000", "duration <= 5.000000", "tag_ids IS NOT EMPTY"}
	liked := "id IN [5, 9]"

	// Without files:view_size: no size criterion, no size sort
	s := search(t, "")
	if s.Q != `"hello"` || !slices.Equal(s.Filter, append(slices.Clone(filters), liked)) || !slices.Equal(s.Sort, []string{"created_at:desc"}) {
		t.Errorf("search without the sizes = %+v", s)
	}
	s = search(t, "", PermFilesViewSize)
	if !slices.Equal(s.Filter, append(slices.Clone(filters), "size >= 2097152", liked)) || !slices.Equal(s.Sort, []string{"size:desc"}) {
		t.Errorf("search with the sizes = %+v", s)
	}
	// The sort of the section comes first
	if s = search(t, "title_asc", PermFilesViewSize); !slices.Equal(s.Sort, []string{"title:asc"}) {
		t.Errorf("sort = %v", s.Sort)
	}
}

// Every criterion of the saved search counts: a tag that no longer exists matches nothing
// (without it, the section would show the whole library).
func TestHomepageSections_SavedSearchLeavesNoCriterionOut(t *testing.T) {
	l := newHomepageLab(t)
	filters := data.Filters{Resolution: "1080p", MinDate: "2020-01-02", MaxDate: "2020-03-04"}
	l.searches.EXPECT().GetByUUID("u-1").DoAndReturn(func(any) (*data.SavedSearch, error) {
		return &data.SavedSearch{UserID: 1, Filters: filters}, nil
	}).AnyTimes()
	l.tags.EXPECT().GetIDsByNames([]string{"x", "gone"}).Return([]uint{3}, nil)
	l.config = data.HomepageConfig{Sections: []data.HomepageSection{
		{ID: "one", Enabled: true, Limit: 12, Type: "saved_search", Config: map[string]any{"saved_search_uuid": "u-1"}},
	}}
	if _, err := l.svc.GetSectionData(1, "one"); err != nil {
		t.Fatal(err)
	}
	// The same search as the smart playlists and the profile lists
	params, ok, err := sceneSearchParamsFromFilters(filters, 1, NewUserAccess(1, "", false), nil, 1, 12)
	if err != nil || !ok || params.MinHeight == 0 || params.MinDate == nil || params.MaxDate == nil {
		t.Fatalf("params = %+v, %v, %v", params, ok, err)
	}
	if got := l.meili.last(t); len(got.Filter) != 4 {
		t.Errorf("filters = %q, want the heights and the dates", got.Filter)
	}

	filters = data.Filters{SelectedTags: []string{"x", "gone"}}
	got, err := l.svc.GetSectionData(1, "one")
	if err != nil || got.Total != 0 || got.Scenes == nil || len(got.Scenes) != 0 || len(l.meili.searches) != 0 {
		t.Fatalf("section with an unknown tag = %+v, %v, %d searches", got, err, len(l.meili.searches))
	}
}

// The saved search of somebody else is not shown, and a section that fails leaves the others.
func TestHomepageSections_OneFails(t *testing.T) {
	l := newHomepageLab(t)
	l.searches.EXPECT().GetByUUID("theirs").Return(&data.SavedSearch{UserID: 2}, nil).AnyTimes()
	l.config = data.HomepageConfig{Sections: []data.HomepageSection{
		{ID: "last", Type: "latest", Enabled: true, Limit: 12, Order: 3},
		{ID: "theirs", Type: "saved_search", Enabled: true, Limit: 12, Order: 1, Config: map[string]any{"saved_search_uuid": "theirs"}},
		{ID: "off", Type: "latest", Limit: 12, Order: 2},
	}}
	if _, err := l.svc.GetSectionData(1, "theirs"); err == nil {
		t.Fatal("the saved search of another user was run")
	}
	page, err := l.svc.GetHomepageData(1, "unknown tab")
	if err != nil {
		t.Fatal(err)
	}
	if len(page.Sections) != 2 || page.Sections[0].Section.ID != "theirs" || page.Sections[0].Scenes == nil || len(page.Sections[0].Scenes) != 0 ||
		page.Sections[1].Section.ID != "last" || len(page.Sections[1].Scenes) != 2 {
		t.Fatalf("sections = %+v", page.Sections)
	}
	if page.ActiveTabID != page.Config.DefaultTabID {
		t.Fatalf("active tab = %q, want the default one %q", page.ActiveTabID, page.Config.DefaultTabID)
	}
}
