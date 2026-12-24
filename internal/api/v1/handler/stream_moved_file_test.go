package handler

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"goonhub/internal/data"
	"goonhub/internal/mocks"
	"goonhub/internal/streaming"

	"github.com/gin-gonic/gin"
	"go.uber.org/mock/gomock"
	"go.uber.org/zap"
)

// A scan that finds a moved file stores its new path: the stream follows at once, although the
// old path is still cached.
func TestStreamSceneFollowsMovedFile(t *testing.T) {
	gin.SetMode(gin.TestMode)
	dir := t.TempDir()
	scene := &data.Scene{ID: 7, StoredPath: filepath.Join(dir, "old.mp4")}
	if err := os.WriteFile(scene.StoredPath, []byte("video"), 0o600); err != nil {
		t.Fatal(err)
	}
	repo := mocks.NewMockSceneRepository(gomock.NewController(t))
	repo.EXPECT().GetByID(uint(7)).DoAndReturn(func(uint) (*data.Scene, error) {
		s := *scene
		return &s, nil
	}).AnyTimes()
	manager := streaming.NewManager(streaming.DefaultConfig(), repo, zap.NewNop())
	t.Cleanup(manager.Stop)
	h := &SceneHandler{StreamManager: manager}
	router := gin.New()
	router.GET("/scenes/:id/stream", h.StreamScene)
	stream := func() *httptest.ResponseRecorder {
		w := httptest.NewRecorder()
		router.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/scenes/7/stream", nil))
		return w
	}

	if w := stream(); w.Code != http.StatusOK || w.Body.String() != "video" {
		t.Fatalf("before the move: %d %q", w.Code, w.Body.String())
	}
	moved := filepath.Join(dir, "new.mp4")
	if err := os.Rename(scene.StoredPath, moved); err != nil {
		t.Fatal(err)
	}
	scene.StoredPath = moved
	if w := stream(); w.Code != http.StatusOK || w.Body.String() != "video" {
		t.Fatalf("after the move: %d %q", w.Code, w.Body.String())
	}
	if err := os.Remove(moved); err != nil {
		t.Fatal(err)
	}
	if w := stream(); w.Code != http.StatusNotFound || w.Body.String() != `{"error":"Scene file not found"}` {
		t.Fatalf("deleted file: %d %q", w.Code, w.Body.String())
	}
}
