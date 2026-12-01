package handler

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"goonhub/internal/core"
	"goonhub/internal/data"
	"goonhub/internal/mocks"
	"goonhub/internal/streaming"

	"github.com/gin-gonic/gin"
	"go.uber.org/mock/gomock"
	"go.uber.org/zap"
)

// newShareStreamRouter serves a 100-byte scene through a public share, with ranges capped
// at maxRange bytes.
func newShareStreamRouter(t *testing.T, maxRange int64) *gin.Engine {
	t.Helper()
	ctrl := gomock.NewController(t)
	shareRepo := mocks.NewMockShareLinkRepository(ctrl)
	sceneRepo := mocks.NewMockSceneRepository(ctrl)

	content := make([]byte, 100)
	for i := range content {
		content[i] = byte(i)
	}
	scene := &data.Scene{ID: 3, StoredPath: createTestFile(t, t.TempDir(), "a.mp4", content)}
	link := &data.ShareLink{ID: 1, Token: "tok", SceneID: scene.ID, ShareType: data.ShareTypePublic}
	shareRepo.EXPECT().GetByToken(link.Token).Return(link, nil).AnyTimes()
	sceneRepo.EXPECT().GetByID(scene.ID).Return(scene, nil).AnyTimes()

	cfg := streaming.DefaultConfig()
	cfg.MaxRangeSize = maxRange
	streamManager := streaming.NewManager(cfg, sceneRepo, zap.NewNop())
	t.Cleanup(streamManager.Stop)

	h := NewShareHandler(core.NewShareService(shareRepo, sceneRepo, zap.NewNop()), nil, streamManager, nil, "")
	r := gin.New()
	r.GET("/api/v1/shares/:token/stream", h.StreamShareLink)
	return r
}

func shareStreamGet(r *gin.Engine, url, rangeHeader string) *httptest.ResponseRecorder {
	w := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, url, nil)
	if rangeHeader != "" {
		req.Header.Set("Range", rangeHeader)
	}
	r.ServeHTTP(w, req)
	return w
}

// The share stream serves like the scene stream: playback ranges are capped, a download is not.
func TestStreamShareLink_Ranges(t *testing.T) {
	r := newShareStreamRouter(t, 10)

	w := shareStreamGet(r, "/api/v1/shares/tok/stream", "")
	if w.Code != http.StatusOK || w.Body.Len() != 100 || w.Header().Get("Content-Length") != "100" {
		t.Fatalf("whole file: status %d, %d bytes, Content-Length %q", w.Code, w.Body.Len(), w.Header().Get("Content-Length"))
	}
	if w.Header().Get("Accept-Ranges") != "bytes" || w.Header().Get("Content-Type") != "video/mp4" {
		t.Fatalf("headers %v", w.Header())
	}

	w = shareStreamGet(r, "/api/v1/shares/tok/stream", "bytes=20-")
	if w.Code != http.StatusPartialContent || w.Header().Get("Content-Range") != "bytes 20-29/100" || w.Body.Len() != 10 {
		t.Fatalf("capped range: status %d, Content-Range %q, %d bytes", w.Code, w.Header().Get("Content-Range"), w.Body.Len())
	}
	if w.Body.Bytes()[0] != 20 {
		t.Fatalf("range starts with byte %d, want 20", w.Body.Bytes()[0])
	}

	w = shareStreamGet(r, "/api/v1/shares/tok/stream?download=1", "bytes=20-")
	if w.Code != http.StatusPartialContent || w.Header().Get("Content-Range") != "bytes 20-99/100" || w.Body.Len() != 80 {
		t.Fatalf("download range: status %d, Content-Range %q, %d bytes", w.Code, w.Header().Get("Content-Range"), w.Body.Len())
	}
	if w.Header().Get("Content-Disposition") == "" {
		t.Fatal("download without Content-Disposition")
	}
}
