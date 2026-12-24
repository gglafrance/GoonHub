package handler

import (
	"net/http"
	"testing"
	"time"

	"goonhub/internal/core"
	"goonhub/internal/data"
	"goonhub/internal/mocks"

	"github.com/gin-gonic/gin"
	"go.uber.org/mock/gomock"
	"go.uber.org/zap"
	"gorm.io/gorm"
)

func TestTagEndpoints(t *testing.T) {
	ctrl := gomock.NewController(t)
	tagRepo, sceneRepo := mocks.NewMockTagRepository(ctrl), mocks.NewMockSceneRepository(ctrl)
	h := NewTagHandler(core.NewTagService(tagRepo, sceneRepo, zap.NewNop()))
	r := signedInRouter(true)
	r.GET("/tags", h.ListTags)
	r.POST("/tags", h.CreateTag)
	r.DELETE("/tags/:id", h.DeleteTag)
	r.GET("/tags/duplicates", h.ListDuplicateTags)
	r.GET("/scenes/:id/tags", h.GetSceneTags)
	r.PUT("/scenes/:id/tags", h.SetSceneTags)

	e, scene := tagRepo.EXPECT(), sceneRepo.EXPECT()
	kiss := data.Tag{ID: 2, Name: "Kiss", Color: "#6B7280"}

	counted := []data.TagWithCount{{Tag: kiss, SceneCount: 4}}
	e.ListWithCounts().Return(counted, nil)
	wantAnswer(t, r, http.MethodGet, "/tags", "", 200, `{"data":`+mustJSON(t, counted)+`}`)
	e.ListWithCounts().Return(nil, errTestDB)
	wantAnswer(t, r, http.MethodGet, "/tags", "", 500, `{"error":"Failed to list tags"}`)
	e.ListWithCounts().Return(nil, errTestDB)
	wantAnswer(t, r, http.MethodGet, "/tags/duplicates", "", 500, `{"error":"failed to list tags: db down","code":"INTERNAL_ERROR"}`)

	wantAnswer(t, r, http.MethodPost, "/tags", `{"color":"#fff"}`, 400, `{"error":"Name is required"}`)
	wantAnswer(t, r, http.MethodPost, "/tags", `{"name":"x","color":"red"}`, 400, `{"error":"invalid color format, must be a hex color like #6B7280"}`)
	e.Create(gomock.Any()).Return(errTestDB)
	wantAnswer(t, r, http.MethodPost, "/tags", `{"name":"x"}`, 409, `{"error":"Tag already exists"}`)
	e.Create(&data.Tag{Name: "Kiss", Color: "#6B7280"}).DoAndReturn(func(tag *data.Tag) error { tag.ID = 2; return nil })
	wantAnswer(t, r, http.MethodPost, "/tags", `{"name":"Kiss"}`, 201, mustJSON(t, kiss))

	wantAnswer(t, r, http.MethodDelete, "/tags/x", "", 400, `{"error":"Invalid tag ID"}`)
	e.GetByID(uint(2)).Return(nil, gorm.ErrRecordNotFound)
	wantAnswer(t, r, http.MethodDelete, "/tags/2", "", 404, `{"error":"Tag not found"}`)
	e.GetByID(uint(2)).Return(nil, errTestDB)
	wantAnswer(t, r, http.MethodDelete, "/tags/2", "", 500, `{"error":"Failed to delete tag"}`)
	e.GetByID(uint(2)).Return(&kiss, nil)
	e.Delete(uint(2)).Return(nil)
	wantAnswer(t, r, http.MethodDelete, "/tags/2", "", 204, "")

	for method, verb := range map[string]string{http.MethodGet: "get", http.MethodPut: "set"} {
		wantAnswer(t, r, method, "/scenes/x/tags", `{}`, 400, `{"error":"Invalid scene ID"}`)
		scene.GetByID(uint(8)).Return(nil, gorm.ErrRecordNotFound)
		wantAnswer(t, r, method, "/scenes/8/tags", `{}`, 404, `{"error":"Scene not found"}`)
		scene.GetByID(uint(8)).Return(nil, errTestDB)
		wantAnswer(t, r, method, "/scenes/8/tags", `{}`, 500, `{"error":"Failed to `+verb+` scene tags"}`)
	}
	wantAnswer(t, r, http.MethodPut, "/scenes/8/tags", `[`, 400, `{"error":"Invalid request body"}`)
	scene.GetByID(uint(8)).Return(&data.Scene{ID: 8}, nil).Times(2)
	e.GetSceneTags(uint(8)).Return([]data.Tag{kiss}, nil).Times(2)
	wantAnswer(t, r, http.MethodGet, "/scenes/8/tags", "", 200, `{"data":`+mustJSON(t, []data.Tag{kiss})+`}`)
	e.SetSceneTags(uint(8), []uint{2}).Return(nil)
	wantAnswer(t, r, http.MethodPut, "/scenes/8/tags", `{"tag_ids":[2]}`, 200, `{"data":`+mustJSON(t, []data.Tag{kiss})+`}`)
}

func newWatchHistoryTestRouter(t *testing.T, signedIn bool) (*gin.Engine, *mocks.MockWatchHistoryRepository, *mocks.MockSceneRepository, *mocks.MockReplayHeatmapRepository) {
	t.Helper()
	ctrl := gomock.NewController(t)
	repo, scenes := mocks.NewMockWatchHistoryRepository(ctrl), mocks.NewMockSceneRepository(ctrl)
	heat := mocks.NewMockReplayHeatmapRepository(ctrl)
	h := NewWatchHistoryHandler(core.NewWatchHistoryService(repo, scenes, nil, zap.NewNop()),
		core.NewReplayHeatmapService(heat, scenes, mocks.NewMockUserSettingsRepository(ctrl), zap.NewNop()))
	r := signedInRouter(signedIn)
	r.POST("/scenes/:id/watch", h.RecordWatch)
	r.GET("/scenes/:id/resume", h.GetResumePosition)
	r.GET("/scenes/:id/history", h.GetSceneHistory)
	r.POST("/scenes/:id/heatmap", h.RecordReplayHeatmap)
	r.GET("/scenes/:id/heatmap", h.GetReplayHeatmap)
	r.GET("/history", h.GetUserHistory)
	r.GET("/history/progress", h.GetProgress)
	r.GET("/history/by-date", h.GetUserHistoryByDateRange)
	r.GET("/history/activity", h.GetDailyActivity)
	return r, repo, scenes, heat
}

func TestWatchHistoryEndpoints_InvalidRequests(t *testing.T) {
	anonymous, _, _, _ := newWatchHistoryTestRouter(t, false)
	r, repo, _, _ := newWatchHistoryTestRouter(t, true)
	for _, ep := range []struct{ method, path string }{
		{http.MethodPost, "/scenes/x/watch"}, {http.MethodGet, "/scenes/x/resume"}, {http.MethodGet, "/scenes/x/history"},
		{http.MethodPost, "/scenes/x/heatmap"}, {http.MethodGet, "/scenes/x/heatmap"},
	} {
		wantAnswer(t, anonymous, ep.method, ep.path, "", 401, `{"error":"Unauthorized"}`)
		wantAnswer(t, r, ep.method, ep.path, "", 400, `{"error":"Invalid scene ID"}`)
	}
	for _, path := range []string{"/history", "/history/progress", "/history/by-date", "/history/activity"} {
		wantAnswer(t, anonymous, http.MethodGet, path, "", 401, `{"error":"Unauthorized"}`)
	}
	wantAnswer(t, r, http.MethodPost, "/scenes/7/watch", `{`, 400, `{"error":"Invalid request body"}`)
	wantAnswer(t, r, http.MethodPost, "/scenes/7/heatmap", `{`, 400, `{"error":"Invalid request body"}`)
	wantAnswer(t, r, http.MethodGet, "/history/by-date?since=x&until=2024-01-02", "", 400, `{"error":"Invalid 'since' date format, expected YYYY-MM-DD"}`)
	wantAnswer(t, r, http.MethodGet, "/history/by-date?since=2024-01-02&until=x", "", 400, `{"error":"Invalid 'until' date format, expected YYYY-MM-DD"}`)
	repo.EXPECT().ListInProgress(uint(1), []uint{3}).Return(nil, errTestDB)
	wantAnswer(t, r, http.MethodGet, "/history/progress?ids=3", "", 500, `{"error":"db down","code":"INTERNAL_ERROR"}`)
}

func TestWatchHistoryEndpoints(t *testing.T) {
	r, repo, scenes, heat := newWatchHistoryTestRouter(t, true)
	e, u, s := repo.EXPECT(), uint(1), uint(7)
	watch := data.UserSceneWatch{ID: 3, UserID: u, SceneID: s, WatchedAt: time.Date(2024, 1, 2, 3, 4, 5, 0, time.UTC), LastPosition: 42}

	scenes.EXPECT().GetByID(s).Return(&data.Scene{ID: s}, nil).Times(2)
	e.RecordWatch(u, s, 60, 42, true).Return(nil)
	e.TryIncrementViewCount(u, s).Return(false, nil)
	wantAnswer(t, r, http.MethodPost, "/scenes/7/watch", `{"duration":60,"position":42,"completed":true}`, 200, `{"success":true}`)
	e.RecordWatch(u, s, 60, 42, false).Return(errTestDB)
	wantAnswer(t, r, http.MethodPost, "/scenes/7/watch", `{"duration":60,"position":42}`, 500, `{"error":"Failed to record watch"}`)

	e.GetLastWatch(u, s).Return(&watch, nil)
	wantAnswer(t, r, http.MethodGet, "/scenes/7/resume", "", 200, `{"position":42}`)
	e.GetLastWatch(u, s).Return(nil, gorm.ErrRecordNotFound)
	wantAnswer(t, r, http.MethodGet, "/scenes/7/resume", "", 200, `{"position":0}`)
	e.GetLastWatch(u, s).Return(nil, errTestDB)
	wantAnswer(t, r, http.MethodGet, "/scenes/7/resume", "", 500, `{"error":"Failed to get resume position"}`)

	// The limits: a missing or invalid one takes the default, a large one the maximum
	for query, limit := range map[string]int{"": 10, "?limit=3": 3, "?limit=0": 10, "?limit=-2": 10, "?limit=x": 10, "?limit=101": 100} {
		e.ListSceneWatches(u, s, limit).Return([]data.UserSceneWatch{watch}, nil)
		wantAnswer(t, r, http.MethodGet, "/scenes/7/history"+query, "", 200, `{"watches":`+mustJSON(t, []data.UserSceneWatch{watch})+`}`)
	}
	e.ListSceneWatches(u, s, 10).Return(nil, errTestDB)
	wantAnswer(t, r, http.MethodGet, "/scenes/7/history", "", 500, `{"error":"Failed to get scene history"}`)

	entries := `{"entries":[{"watch":` + mustJSON(t, watch) + `}]`
	scenes.EXPECT().GetByIDs([]uint{s}).Return(nil, nil).AnyTimes()
	for _, c := range []struct {
		query, answer string
		page, limit   int
	}{
		{"", `,"limit":20,"page":1,"total":9}`, 1, 20},
		{"?page=2&limit=5", `,"limit":5,"page":2,"total":9}`, 2, 5},
		{"?page=0&limit=0", `,"limit":20,"page":1,"total":9}`, 1, 20},
		{"?page=x&limit=500", `,"limit":100,"page":1,"total":9}`, 1, 100},
	} {
		e.ListUserHistory(u, c.page, c.limit).Return([]data.UserSceneWatch{watch}, int64(9), nil)
		wantAnswer(t, r, http.MethodGet, "/history"+c.query, "", 200, entries+c.answer)
	}
	e.ListUserHistory(u, 1, 20).Return(nil, int64(0), errTestDB)
	wantAnswer(t, r, http.MethodGet, "/history", "", 500, `{"error":"Failed to get history"}`)

	from, to := time.Date(2024, 1, 2, 0, 0, 0, 0, time.UTC), time.Date(2024, 1, 3, 23, 59, 59, 999999999, time.UTC)
	for query, limit := range map[string]int{"": 2000, "&limit=7": 7, "&limit=9999": 5000, "&limit=-1": 2000} {
		e.ListUserHistoryByTimeRange(u, from, to, limit).Return([]data.UserSceneWatch{watch}, nil)
		wantAnswer(t, r, http.MethodGet, "/history/by-date?since=2024-01-02&until=2024-01-03"+query, "", 200, entries+"}")
	}
	e.ListUserHistoryByTimeRange(u, from, to, 2000).Return(nil, errTestDB)
	wantAnswer(t, r, http.MethodGet, "/history/by-date?since=2024-01-02&until=2024-01-03", "", 500, `{"error":"Failed to get history"}`)

	// range: days back, 0 for all time, 30 by default (also for an invalid or negative value)
	allTime := time.Date(2000, 1, 1, 0, 0, 0, 0, time.UTC)
	daysBack := func(days int) gomock.Matcher {
		return gomock.Cond(func(x any) bool {
			since, ok := x.(time.Time)
			d := time.Now().UTC().AddDate(0, 0, -days).Sub(since)
			return ok && d >= 0 && d < time.Minute
		})
	}
	for query, since := range map[string]any{"": daysBack(30), "?range=7": daysBack(7), "?range=0": allTime, "?range=-3": daysBack(30), "?range=x": daysBack(30)} {
		e.ListUserHistoryByDateRange(u, since, 2000).Return([]data.UserSceneWatch{watch}, nil)
		wantAnswer(t, r, http.MethodGet, "/history/by-date"+query, "", 200, entries+"}")
		e.GetDailyActivityCounts(u, since).Return([]data.DailyActivityCount{}, nil)
		wantAnswer(t, r, http.MethodGet, "/history/activity"+query, "", 200, `{"counts":[]}`)
	}
	e.ListUserHistoryByDateRange(u, gomock.Any(), 2000).Return(nil, errTestDB)
	wantAnswer(t, r, http.MethodGet, "/history/by-date", "", 500, `{"error":"Failed to get history"}`)
	e.GetDailyActivityCounts(u, gomock.Any()).Return(nil, errTestDB)
	wantAnswer(t, r, http.MethodGet, "/history/activity", "", 500, `{"error":"Failed to get activity data"}`)

	heat.EXPECT().GetBuckets(u, s).Return(nil, errTestDB)
	wantAnswer(t, r, http.MethodGet, "/scenes/7/heatmap", "", 500, `{"error":"failed to get replay heatmap: db down","code":"INTERNAL_ERROR"}`)
}
