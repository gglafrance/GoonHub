package handler

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"go.uber.org/mock/gomock"
	"go.uber.org/zap"

	"goonhub/internal/api/middleware"
	"goonhub/internal/core"
	"goonhub/internal/data"
	"goonhub/internal/mocks"
)

func newTracklistTest(t *testing.T) (*gin.Engine, *mocks.MockSegmentRepository, *mocks.MockFingerprintAnalysisRepository) {
	t.Helper()
	gin.SetMode(gin.TestMode)
	ctrl := gomock.NewController(t)
	repo, analysis := mocks.NewMockSegmentRepository(ctrl), mocks.NewMockFingerprintAnalysisRepository(ctrl)
	h := NewTracklistHandler(core.NewSegmentService(repo, analysis, nil, nil, nil, zap.NewNop()))
	r := gin.New()
	r.Use(func(c *gin.Context) {
		middleware.SetAccess(c, core.NewUserAccess(4, "user", false))
		c.Next()
	})
	r.GET("/scenes/:id/tracklist", h.Get)
	r.PUT("/settings", h.UpdateSettings)
	r.GET("/hidden", h.ListHidden)
	r.POST("/hidden", h.Hide)
	r.POST("/run", h.StartRun)
	r.POST("/run/pause", h.PauseRun)
	r.POST("/scenes/:id/analyze", h.AnalyzeScene)
	return r, repo, analysis
}

func doTracklist(r *gin.Engine, method, path, body string) *httptest.ResponseRecorder {
	w := httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(method, path, strings.NewReader(body)))
	return w
}

func TestTracklistHandlerGet(t *testing.T) {
	r, repo, analysis := newTracklistTest(t)
	repo.EXPECT().GetSettings().Return(data.DefaultSegmentSettings(), nil).AnyTimes()
	analysis.EXPECT().SceneStatus(data.AnalysisKindSegments, uint(5)).Return(data.AnalysisDone, nil)
	own := data.SegmentScene{ID: 5, Title: "Best of", Duration: 200}
	repo.EXPECT().GetScenes([]uint{5}).Return([]data.SegmentScene{own}, nil)
	segments := []data.SceneSegment{
		{ID: 1, SceneAID: 5, AStart: 0, AEnd: 80, SceneBID: 6, BStart: 300, BEnd: 380, MatchType: "audio", Confidence: 0.9},
		{ID: 2, SceneAID: 5, AStart: 80, AEnd: 180, SceneBID: 7, BStart: 20, BEnd: 120, MatchType: "both", Confidence: 0.9},
	}
	repo.EXPECT().ListTouching([]uint{5}, gomock.Any()).Return(segments, nil)
	repo.EXPECT().ListTouching([]uint{6, 7}, gomock.Any()).Return(segments, nil)
	repo.EXPECT().GetScenes([]uint{6, 7, 5}).Return([]data.SegmentScene{own, {ID: 6, Duration: 1000}, {ID: 7, Duration: 900}}, nil)

	w := doTracklist(r, http.MethodGet, "/scenes/5/tracklist", "")
	var got core.Tracklist
	if err := json.Unmarshal(w.Body.Bytes(), &got); err != nil || w.Code != http.StatusOK {
		t.Fatalf("%d %s", w.Code, w.Body)
	}
	if len(got.Entries) != 2 || got.Entries[0].Scene.ID != 6 || got.Entries[0].SceneStart != 300 || got.Parts != 3 || got.Analysis != data.AnalysisDone {
		t.Errorf("tracklist = %s", w.Body)
	}
	if w := doTracklist(r, http.MethodGet, "/scenes/abc/tracklist", ""); w.Code != http.StatusBadRequest {
		t.Errorf("bad scene: %d", w.Code)
	}
	repo.EXPECT().GetScenes([]uint{404}).Return(nil, nil)
	if w := doTracklist(r, http.MethodGet, "/scenes/404/tracklist", ""); w.Code != http.StatusNotFound {
		t.Errorf("unknown scene: %d", w.Code)
	}
}

func TestTracklistHandlerSettingsKeepTheOthers(t *testing.T) {
	r, repo, _ := newTracklistTest(t)
	cfg := data.DefaultSegmentSettings()
	cfg.PauseMs = 1234
	repo.EXPECT().GetSettings().Return(cfg, nil).AnyTimes()
	want := cfg
	want.MinAudioSeconds = 9
	repo.EXPECT().SaveSettings(want).Return(nil)
	if w := doTracklist(r, http.MethodPut, "/settings", `{"min_audio_seconds": 9}`); w.Code != http.StatusOK {
		t.Fatalf("%d %s", w.Code, w.Body)
	}
	if w := doTracklist(r, http.MethodPut, "/settings", `{"min_audio_seconds": 1}`); w.Code != http.StatusBadRequest {
		t.Errorf("out of range: %d", w.Code)
	}
}

func TestTracklistHandlerHide(t *testing.T) {
	r, repo, _ := newTracklistTest(t)
	repo.EXPECT().HideSegments([]uint{1, 2}, true, uint(4)).Return(int64(2), nil)
	if w := doTracklist(r, http.MethodPost, "/hidden", `{"segment_ids": [1, 2]}`); w.Code != http.StatusOK || !strings.Contains(w.Body.String(), `"changed":2`) {
		t.Fatalf("%d %s", w.Code, w.Body)
	}
	if w := doTracklist(r, http.MethodPost, "/hidden", `{}`); w.Code != http.StatusBadRequest {
		t.Errorf("nothing to hide: %d", w.Code)
	}
	repo.EXPECT().ListHidden(1, 100).Return(nil, int64(0), errors.New("boom"))
	if w := doTracklist(r, http.MethodGet, "/hidden?page=-3&limit=5000", ""); w.Code != http.StatusInternalServerError {
		t.Errorf("failure: %d", w.Code)
	}
}

// Without an index (ClickHouse disabled) nothing can be analyzed: a clear refusal.
func TestTracklistHandlerRunWithoutIndex(t *testing.T) {
	r, _, _ := newTracklistTest(t)
	for path, body := range map[string]string{"/run": `{"scope": "missing"}`, "/scenes/5/analyze": ""} {
		if w := doTracklist(r, http.MethodPost, path, body); w.Code != http.StatusConflict || !strings.Contains(w.Body.String(), "ClickHouse") {
			t.Errorf("%s: %d %s", path, w.Code, w.Body)
		}
	}
	if w := doTracklist(r, http.MethodPost, "/run", `{"scope": "nothing"}`); w.Code != http.StatusBadRequest {
		t.Errorf("unknown scope: %d", w.Code)
	}
	if w := doTracklist(r, http.MethodPost, "/run/pause", ""); w.Code != http.StatusConflict {
		t.Errorf("pause without a run: %d", w.Code)
	}
}
