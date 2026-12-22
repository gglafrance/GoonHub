package handler

import (
	"bytes"
	"encoding/json"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"go.uber.org/mock/gomock"

	"goonhub/internal/api/middleware"
	"goonhub/internal/core"
	"goonhub/internal/data"
	"goonhub/internal/mocks"
	"goonhub/internal/pmv"
	"goonhub/pkg/ffmpeg"
)

func newPMVTestRouter(t *testing.T) (*gin.Engine, *mocks.MockPMVRepository, string) {
	t.Helper()
	gin.SetMode(gin.TestMode)
	dir := t.TempDir()
	repo := mocks.NewMockPMVRepository(gomock.NewController(t))
	h := NewPMVHandler(core.NewPMVService(repo, nil, core.PMVOptions{MusicDir: dir, Limits: core.PMVLimits{MaxStreams: 10, MaxConversions: 4}}, nil))
	access := core.NewUserAccess(3, "user", false, core.PermScenesView, core.PermPMVUse)
	r := gin.New()
	r.Use(func(c *gin.Context) { middleware.SetAccess(c, access) })
	r.GET("/config", h.Config)
	r.PUT("/settings", h.UpdateSettings)
	on := r.Group("", h.RequireEnabled)
	on.POST("/tracks", h.UploadTrack)
	on.GET("/tracks/:uuid/audio", h.TrackAudio)
	on.GET("/projects", h.Projects)
	on.POST("/projects", h.CreateProject)
	on.PUT("/projects/:uuid", h.UpdateProject)
	return r, repo, dir
}

func pmvSettings(enabled bool) *data.PMVSettings {
	return &data.PMVSettings{ID: 1, Enabled: enabled, MaxTrackMB: 1, MaxTrackMinutes: 10, MaxProjectsPerUser: 5, MaxStorageMBPerUser: 100, MaxCutsPerProject: 500}
}

func doPMV(r *gin.Engine, method, path, body string, headers ...string) *httptest.ResponseRecorder {
	w := httptest.NewRecorder()
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	for i := 0; i+1 < len(headers); i += 2 {
		req.Header.Set(headers[i], headers[i+1])
	}
	r.ServeHTTP(w, req)
	return w
}

func TestPMVHandler_ConfigAndSwitch(t *testing.T) {
	r, repo, _ := newPMVTestRouter(t)
	repo.EXPECT().GetSettings().DoAndReturn(func() (*data.PMVSettings, error) { return pmvSettings(false), nil }).AnyTimes()
	repo.EXPECT().TrackStorage(uint(3)).Return(int64(77), nil)
	repo.EXPECT().CountProjects(uint(3)).Return(int64(2), nil)
	w := doPMV(r, http.MethodGet, "/config", "")
	var cfg map[string]any
	if err := json.Unmarshal(w.Body.Bytes(), &cfg); err != nil || w.Code != 200 {
		t.Fatalf("config = %d %s", w.Code, w.Body)
	}
	for k, want := range map[string]any{"enabled": false, "max_track_mb": 1.0, "max_streams": 10.0, "max_conversions": 4.0, "storage_bytes": 77.0, "projects": 2.0, "transcoding": true} {
		if cfg[k] != want {
			t.Errorf("%s = %v, want %v", k, cfg[k], want)
		}
	}
	if w := doPMV(r, http.MethodGet, "/projects", ""); w.Code != http.StatusForbidden || !strings.Contains(w.Body.String(), "PMV_DISABLED") {
		t.Errorf("turned off: %d %s", w.Code, w.Body)
	}
	// The settings not given keep their value
	repo.EXPECT().UpdateSettings(gomock.Any()).DoAndReturn(func(s *data.PMVSettings) error {
		if !s.Enabled || s.MaxTrackMB != 1 || s.MaxCutsPerProject != 500 {
			t.Errorf("saved %+v", s)
		}
		return nil
	})
	if w := doPMV(r, http.MethodPut, "/settings", `{"enabled":true}`); w.Code != 200 {
		t.Errorf("settings: %d %s", w.Code, w.Body)
	}
}

func TestPMVHandler_Audio(t *testing.T) {
	r, repo, dir := newPMVTestRouter(t)
	repo.EXPECT().GetSettings().Return(pmvSettings(true), nil).AnyTimes()
	name := strings.Repeat("ab", 16) + ".m4a"
	if err := os.WriteFile(filepath.Join(dir, name), []byte("0123456789"), 0o600); err != nil {
		t.Fatal(err)
	}
	id := uuid.New()
	repo.EXPECT().GetTrack(uint(3), id).Return(&data.PMVTrack{UUID: id, Filename: name, CreatedAt: time.Now()}, nil)
	w := doPMV(r, http.MethodGet, "/tracks/"+id.String()+"/audio", "", "Range", "bytes=2-4")
	if w.Code != http.StatusPartialContent || w.Body.String() != "234" || w.Header().Get("Content-Type") != "audio/mp4" || w.Header().Get("X-Content-Type-Options") != "nosniff" {
		t.Errorf("range = %d %q %v", w.Code, w.Body, w.Header())
	}
	if w := doPMV(r, http.MethodGet, "/tracks/nope/audio", ""); w.Code != http.StatusNotFound {
		t.Errorf("unknown = %d", w.Code)
	}
}

func TestPMVHandler_Upload(t *testing.T) {
	r, repo, dir := newPMVTestRouter(t)
	repo.EXPECT().GetSettings().Return(pmvSettings(true), nil).AnyTimes()
	repo.EXPECT().TrackStorage(uint(3)).Return(int64(0), nil).AnyTimes()
	send := func(field string, size int) *httptest.ResponseRecorder {
		var body bytes.Buffer
		mw := multipart.NewWriter(&body)
		part, _ := mw.CreateFormFile(field, "song.mp3")
		_, _ = part.Write(make([]byte, size))
		_ = mw.Close()
		return doPMV(r, http.MethodPost, "/tracks", body.String(), "Content-Type", mw.FormDataContentType())
	}
	if w := send("other", 10); w.Code != http.StatusBadRequest {
		t.Errorf("no file: %d %s", w.Code, w.Body)
	}
	if w := doPMV(r, http.MethodPost, "/tracks", "{}"); w.Code != http.StatusBadRequest {
		t.Errorf("not multipart: %d %s", w.Code, w.Body)
	}
	for _, size := range []int{1<<20 + 100, 3 << 20} {
		if w := send("file", size); w.Code != http.StatusRequestEntityTooLarge && w.Code != http.StatusBadRequest {
			t.Errorf("%d bytes: %d %s", size, w.Code, w.Body)
		}
	}
	if ffmpeg.CheckInstallation() == nil {
		if w := send("file", 1000); w.Code != http.StatusBadRequest || !strings.Contains(w.Body.String(), "PMV_NOT_AUDIO") {
			t.Errorf("zeros: %d %s", w.Code, w.Body)
		}
	}
	if entries, _ := os.ReadDir(dir); len(entries) != 0 {
		t.Errorf("%d files left", len(entries))
	}
}

func TestPMVHandler_Projects(t *testing.T) {
	r, repo, _ := newPMVTestRouter(t)
	repo.EXPECT().GetSettings().Return(pmvSettings(true), nil).AnyTimes()
	repo.EXPECT().ListProjects(data.PMVProjectScope{ViewerID: 3, Limit: 10, Offset: 10}).Return([]data.PMVProjectSummary{{Name: "One", UserID: 3, OwnerName: "me"}}, int64(11), nil)
	w := doPMV(r, http.MethodGet, "/projects?page=2&limit=10", "")
	if w.Code != 200 || !strings.Contains(w.Body.String(), `"covers":[]`) || !strings.Contains(w.Body.String(), `"total":11`) {
		t.Errorf("list = %d %s", w.Code, w.Body)
	}
	// Without pmv:view_shared nothing is listed
	if w := doPMV(r, http.MethodGet, "/projects?scope=shared", ""); w.Code != 200 || !strings.Contains(w.Body.String(), `"total":0`) {
		t.Errorf("shared = %d %s", w.Code, w.Body)
	}

	id := uuid.New()
	repo.EXPECT().MutateProject(uint(3), id, gomock.Any()).DoAndReturn(func(_ uint, _ uuid.UUID, fn func(*data.PMVProject) error) (*data.PMVProject, error) {
		p := &data.PMVProject{Version: 2}
		if err := fn(p); err != nil {
			return nil, err
		}
		// A partial settings object is completed with the defaults
		if p.Settings.V.Pace.Drop != 1 || p.Settings.V.Pace.Calm != pmv.DefaultSettings().Pace.Calm || p.Settings.V.Mix.Music != 100 {
			t.Errorf("settings = %+v", p.Settings.V)
		}
		p.Version++
		return p, nil
	}).Times(2)
	if w := doPMV(r, http.MethodPut, "/projects/"+id.String(), `{"expected_version":2,"settings":{"pace":{"drop":1}}}`); w.Code != 200 || !strings.Contains(w.Body.String(), `"version":3`) {
		t.Errorf("update = %d %s", w.Code, w.Body)
	}
	if w := doPMV(r, http.MethodPut, "/projects/"+id.String(), `{"expected_version":1}`); w.Code != http.StatusConflict {
		t.Errorf("conflict = %d %s", w.Code, w.Body)
	}
	if w := doPMV(r, http.MethodPost, "/projects", `{"track_uuid":"nope"}`); w.Code != http.StatusNotFound {
		t.Errorf("unknown music = %d %s", w.Code, w.Body)
	}
	if w := doPMV(r, http.MethodPost, "/projects", `[`); w.Code != http.StatusBadRequest {
		t.Errorf("bad body = %d %s", w.Code, w.Body)
	}
}
