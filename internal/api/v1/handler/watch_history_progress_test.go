package handler

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"goonhub/internal/core"
	"goonhub/internal/data"
	"goonhub/internal/mocks"

	"github.com/gin-gonic/gin"
	"go.uber.org/mock/gomock"
	"go.uber.org/zap"
)

func doProgressRequest(t *testing.T, repo *mocks.MockWatchHistoryRepository, query string) *httptest.ResponseRecorder {
	t.Helper()
	gin.SetMode(gin.TestMode)
	svc := core.NewWatchHistoryService(repo, nil, nil, zap.NewNop())
	h := NewWatchHistoryHandler(svc, nil)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodGet, "/api/v1/history/progress"+query, nil)
	c.Set("user", &core.UserPayload{UserID: 1})
	h.GetProgress(c)
	return w
}

func TestGetProgress_ReturnsTheScenesWatchedPartway(t *testing.T) {
	repo := mocks.NewMockWatchHistoryRepository(gomock.NewController(t))
	repo.EXPECT().ListInProgress(uint(1), []uint{3, 5}).Return([]data.SceneWatchProgress{
		{SceneID: 5, LastPosition: 42, Duration: 100},
	}, nil)

	w := doProgressRequest(t, repo, "?ids=3,%205")
	if w.Code != http.StatusOK {
		t.Fatalf("status %d: %s", w.Code, w.Body.String())
	}
	var body struct {
		Progress map[string]core.WatchProgress `json:"progress"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &body); err != nil {
		t.Fatalf("invalid JSON: %v", err)
	}
	if len(body.Progress) != 1 || body.Progress["5"] != (core.WatchProgress{LastPosition: 42, Duration: 100}) {
		t.Fatalf("progress = %#v", body.Progress)
	}
}

func TestGetProgress_RejectsBadIDs(t *testing.T) {
	ids := make([]string, core.MaxProgressSceneIDs+1)
	for i := range ids {
		ids[i] = "1"
	}
	for _, query := range []string{"?ids=1,abc", "?ids=" + strings.Join(ids, ",")} {
		repo := mocks.NewMockWatchHistoryRepository(gomock.NewController(t))
		if w := doProgressRequest(t, repo, query); w.Code != http.StatusBadRequest {
			t.Fatalf("%.30s: status %d, want 400", query, w.Code)
		}
	}
}

func TestGetProgress_NoIDs(t *testing.T) {
	repo := mocks.NewMockWatchHistoryRepository(gomock.NewController(t))
	w := doProgressRequest(t, repo, "")
	if w.Code != http.StatusOK || !strings.Contains(w.Body.String(), `"progress":{}`) {
		t.Fatalf("status %d: %s", w.Code, w.Body.String())
	}
}
