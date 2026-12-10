package handler

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"goonhub/internal/core"
	"goonhub/internal/data"
	"goonhub/internal/mocks"

	"github.com/gin-gonic/gin"
	"go.uber.org/mock/gomock"
	"go.uber.org/zap"
)

func newJizzTestRouter(t *testing.T) (*gin.Engine, *mocks.MockInteractionRepository) {
	t.Helper()
	gin.SetMode(gin.TestMode)
	ctrl := gomock.NewController(t)
	repo := mocks.NewMockInteractionRepository(ctrl)
	h := NewInteractionHandler(core.NewInteractionService(repo, zap.NewNop()))
	r := gin.New()
	r.Use(func(c *gin.Context) {
		c.Set("user", &core.UserPayload{UserID: 1, Role: "user"})
	})
	r.GET("/scenes/:id/jizzed", h.GetJizzed)
	r.POST("/scenes/:id/jizzed", h.ToggleJizzed)
	return r, repo
}

func TestJizzedEndpoints_IncludeHistory(t *testing.T) {
	r, repo := newJizzTestRouter(t)
	recent := time.Date(2024, 5, 2, 21, 0, 0, 0, time.UTC)
	older := time.Date(2024, 4, 1, 20, 0, 0, 0, time.UTC)
	events := []data.UserSceneJizzEvent{{JizzedAt: recent}, {JizzedAt: older}}

	repo.EXPECT().GetJizzedCount(uint(1), uint(7)).Return(2, nil)
	repo.EXPECT().GetJizzEvents(uint(1), uint(7)).Return(events, nil)

	w := httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/scenes/7/jizzed", nil))
	if w.Code != http.StatusOK {
		t.Fatalf("status %d: %s", w.Code, w.Body.String())
	}
	var body struct {
		Count        int    `json:"count"`
		HistoryTotal int    `json:"history_total"`
		LastJizzedAt string `json:"last_jizzed_at"`
		History      []struct {
			JizzedAt string `json:"jizzed_at"`
		} `json:"history"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	if body.Count != 2 || body.HistoryTotal != 2 || len(body.History) != 2 {
		t.Fatalf("unexpected body: %+v", body)
	}
	if body.LastJizzedAt != "2024-05-02T21:00:00Z" || body.History[0].JizzedAt != body.LastJizzedAt {
		t.Fatalf("last o not the most recent: %+v", body)
	}

	// Increment returns the same shape
	repo.EXPECT().IncrementJizzed(uint(1), uint(7)).Return(3, nil)
	repo.EXPECT().GetJizzEvents(uint(1), uint(7)).Return(events, nil)
	w = httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodPost, "/scenes/7/jizzed", nil))
	if w.Code != http.StatusOK {
		t.Fatalf("status %d: %s", w.Code, w.Body.String())
	}
	if err := json.Unmarshal(w.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	if body.Count != 3 || len(body.History) != 2 {
		t.Fatalf("unexpected increment body: %+v", body)
	}
}

func TestJizzedEndpoint_NoHistory(t *testing.T) {
	r, repo := newJizzTestRouter(t)
	repo.EXPECT().GetJizzedCount(uint(1), uint(7)).Return(0, nil)
	repo.EXPECT().GetJizzEvents(uint(1), uint(7)).Return(nil, nil)

	w := httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/scenes/7/jizzed", nil))
	var body map[string]any
	if err := json.Unmarshal(w.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	if body["last_jizzed_at"] != nil {
		t.Fatalf("last_jizzed_at must be null without history: %v", body)
	}
	if history, ok := body["history"].([]any); !ok || len(history) != 0 {
		t.Fatalf("history must be an empty list: %v", body)
	}
}

func TestJizzBulkEndpoints(t *testing.T) {
	r, repo := newJizzTestRouter(t)
	h := NewInteractionHandler(core.NewInteractionService(repo, zap.NewNop()))
	r.POST("/scenes/jizzed/bulk", h.JizzBulk)
	r.POST("/scenes/jizzed/bulk/undo", h.UndoJizzBulk)

	var sentAt time.Time
	repo.EXPECT().IncrementJizzedBulk(uint(1), []uint{3, 4, 5}, gomock.Any()).
		DoAndReturn(func(_ uint, _ []uint, at time.Time) (map[uint]int, error) {
			sentAt = at
			return map[uint]int{3: 1, 4: 2}, nil
		})
	w := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/scenes/jizzed/bulk", strings.NewReader(`{"scene_ids":[3,4,5,3]}`))
	req.Header.Set("Content-Type", "application/json")
	r.ServeHTTP(w, req)
	if w.Code != http.StatusOK {
		t.Fatalf("bulk status %d: %s", w.Code, w.Body.String())
	}
	var body struct {
		JizzedAt string `json:"jizzed_at"`
		Counts   []struct {
			SceneID uint `json:"scene_id"`
			Count   int  `json:"count"`
		} `json:"counts"`
		Applied []uint `json:"applied"`
		Skipped []uint `json:"skipped"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	if len(body.Counts) != 2 || body.Counts[1].Count != 2 || len(body.Skipped) != 1 || body.Skipped[0] != 5 {
		t.Fatalf("bulk body = %s", w.Body.String())
	}
	parsed, err := time.Parse(time.RFC3339Nano, body.JizzedAt)
	if err != nil || !parsed.Equal(sentAt) {
		t.Fatalf("jizzed_at %q does not name the O (%v)", body.JizzedAt, sentAt)
	}

	// The undo names the O by the time sent back
	repo.EXPECT().UndoJizzedBulk(uint(1), []uint{3, 4}, sentAt).Return(map[uint]int{3: 0, 4: 1}, nil)
	w = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodPost, "/scenes/jizzed/bulk/undo",
		strings.NewReader(`{"scene_ids":[3,4],"jizzed_at":"`+body.JizzedAt+`"}`))
	req.Header.Set("Content-Type", "application/json")
	r.ServeHTTP(w, req)
	if w.Code != http.StatusOK || !strings.Contains(w.Body.String(), `"applied":[3,4]`) {
		t.Fatalf("undo = %d %s", w.Code, w.Body.String())
	}

	// Too many scenes
	w = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodPost, "/scenes/jizzed/bulk", strings.NewReader(`{"scene_ids":[1,2,3,4,5,6,7,8,9,10]}`))
	req.Header.Set("Content-Type", "application/json")
	r.ServeHTTP(w, req)
	if w.Code != http.StatusBadRequest {
		t.Fatalf("over the cap = %d %s", w.Code, w.Body.String())
	}
}
