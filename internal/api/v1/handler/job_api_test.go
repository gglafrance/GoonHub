package handler

import (
	"fmt"
	"net/http"
	"slices"
	"testing"
	"time"

	"goonhub/internal/config"
	"goonhub/internal/core"
	"goonhub/internal/data"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"go.uber.org/zap"
)

type jobAPI struct {
	*apiFixture
	*apiRouter
	admin *core.UserAccess
}

func newJobAPI(t *testing.T) *jobAPI {
	f := newAPIFixture(t)
	dir := t.TempDir()
	cfg := config.ProcessingConfig{
		ThumbnailDir: dir, SpriteDir: dir, VttDir: dir, MarkerThumbnailDir: dir, ScenePreviewDir: dir,
		MetadataWorkers: 1, ThumbnailWorkers: 1, SpritesWorkers: 1,
	}
	log := zap.NewNop()
	history := core.NewJobHistoryService(data.NewJobHistoryRepository(f.db), cfg, log)
	processing := core.NewSceneProcessingService(data.NewSceneRepository(f.db), nil, cfg, log, core.NewEventBus(log), history, nil, nil, nil, nil)
	history.SetProcessingService(processing)
	h := NewJobHandler(history, processing, nil, nil)
	api := &jobAPI{apiFixture: f, admin: f.viewer(t, "admin"), apiRouter: newAPIRouter(func(g *gin.RouterGroup) {
		g.GET("/jobs", h.ListJobs)
		g.GET("/jobs/failed", h.ListRecentFailed)
		g.POST("/jobs/bulk", h.TriggerBulkPhase)
		g.POST("/jobs/retry-all", h.RetryAllFailed)
		g.POST("/jobs/retry-batch", h.RetryBatch)
		g.DELETE("/jobs/failed", h.ClearFailed)
		g.POST("/jobs/:id/retry", h.RetryJob)
		g.POST("/jobs/:id/cancel", h.CancelJob)
		g.POST("/scenes/:id/process/:phase", h.TriggerPhase)
	})}
	// The jobs are of the whole server: none is left by another test
	if err := f.db.Exec("DELETE FROM job_history").Error; err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { f.db.Exec("DELETE FROM job_history") })
	return api
}

func (a *jobAPI) job(t *testing.T, scene uint, phase, status string, age time.Duration) string {
	t.Helper()
	at := time.Now().Add(-age)
	j := &data.JobHistory{JobID: uuid.NewString(), SceneID: scene, SceneTitle: "title", Phase: phase, Status: status,
		StartedAt: at, IsRetryable: true}
	if status == data.JobStatusCompleted || status == data.JobStatusFailed {
		j.CompletedAt = &at
	}
	a.create(t, j)
	return j.JobID
}

// waiting lists the pending jobs as "scene phase priority force".
func (a *jobAPI) waiting(t *testing.T) []string {
	t.Helper()
	var jobs []data.JobHistory
	if err := a.db.Where("status = ?", data.JobStatusPending).Order("scene_id, phase").Find(&jobs).Error; err != nil {
		t.Fatal(err)
	}
	out := []string{}
	for _, j := range jobs {
		out = append(out, fmt.Sprintf("%s %s %d %s", j.SceneTitle, j.Phase, j.Priority, j.ForceTarget))
	}
	return out
}

func (a *jobAPI) wantWaiting(t *testing.T, want ...string) {
	t.Helper()
	if got := a.waiting(t); !slices.Equal(got, want) {
		t.Fatalf("pending jobs = %q, want %q", got, want)
	}
}

func TestJobAPI_TriggerAPhase(t *testing.T) {
	a := newJobAPI(t)
	ready := a.scene(t, "ready")
	unread := a.scene(t, "unread", func(s *data.Scene) { s.Duration = 0 })
	process := func(id uint, phase string) string { return fmt.Sprintf("/scenes/%d/process/%s", id, phase) }

	a.ok(t, a.admin, http.StatusOK, "POST", process(ready.ID, "sprites"), nil)
	a.ok(t, a.admin, http.StatusOK, "POST", process(ready.ID, "sprites"), nil) // one job at a time
	a.ok(t, a.admin, http.StatusOK, "POST", process(ready.ID, "animated_thumbnails")+"?force_target=markers", nil)
	a.ok(t, a.admin, http.StatusOK, "POST", process(unread.ID, "metadata"), nil)
	a.checkRefused(t, []refused{
		{"scene", a.admin, "POST", "/scenes/x/process/sprites", nil, 400, "Invalid scene ID"},
		{"metadata first", a.admin, "POST", process(unread.ID, "sprites"), nil, 400, "metadata must be extracted before sprites generation"},
		{"fingerprints are off", a.admin, "POST", process(ready.ID, "fingerprint"), nil, 400, "fingerprint processing requires duplication detection to be enabled"},
		{"no force for the phase", a.admin, "POST", process(ready.ID, "metadata") + "?force_target=markers", nil, 400,
			"force_target is only supported for the animated_thumbnails and integrity phases"},
	})
	if got := a.call(a.admin, "POST", process(ready.ID, "scan"), nil); got.code != 400 {
		t.Fatalf("unknown phase = %d %s", got.code, got.raw)
	}
	a.wantWaiting(t, "ready animated_thumbnails 1 markers", "ready sprites 1 ", "unread metadata 1 ")
}

func TestJobAPI_TriggerInBulk(t *testing.T) {
	a := newJobAPI(t)
	done := a.scene(t, "done", func(s *data.Scene) { s.ThumbnailPath = "x" })
	todo := a.scene(t, "todo")
	unread := a.scene(t, "unread", func(s *data.Scene) { s.Duration = 0 })
	ids := []uint{done.ID, todo.ID, unread.ID}

	a.ok(t, a.admin, 200, "POST", "/jobs/bulk", gin.H{"phase": "thumbnail", "mode": "all", "scene_ids": ids}).
		want(t, map[string]any{"submitted": 2.0, "skipped": 1.0, "skipped_failing": 0.0, "errors": 0.0})
	a.wantWaiting(t, "done thumbnail 0 ", "todo thumbnail 0 ")

	tooMany := make([]uint, 1001)
	a.checkRefused(t, []refused{
		{"body", a.admin, "POST", "/jobs/bulk", "[", 400, "Invalid request body"},
		{"scan, which is not run per scene", a.admin, "POST", "/jobs/bulk", gin.H{"phase": "scan", "mode": "all"}, 400,
			"phase must be one of: metadata, thumbnail, sprites, animated_thumbnails, fingerprint, integrity"},
		{"too many scenes", a.admin, "POST", "/jobs/bulk", gin.H{"phase": "thumbnail", "mode": "all", "scene_ids": tooMany}, 400, "scene_ids must not exceed 1000 items"},
		{"fingerprints are off", a.admin, "POST", "/jobs/bulk", gin.H{"phase": "fingerprint", "mode": "all"}, 400,
			"fingerprint processing requires duplication detection to be enabled"},
	})
	for _, body := range []gin.H{{"phase": "nope", "mode": "all"}, {"phase": "thumbnail", "mode": "some"}, {"phase": "thumbnail", "mode": "all", "force_target": "markers"}} {
		if got := a.call(a.admin, "POST", "/jobs/bulk", body); got.code != 400 {
			t.Errorf("%v = %d %s", body, got.code, got.raw)
		}
	}
}

func TestJobAPI_ListAndCancel(t *testing.T) {
	a := newJobAPI(t)
	s := a.scene(t, "one")
	pending := a.job(t, s.ID, "sprites", data.JobStatusPending, 0)
	completed := a.job(t, s.ID, "metadata", data.JobStatusCompleted, time.Minute)
	failed := a.job(t, s.ID, "metadata", data.JobStatusFailed, 2*time.Minute)
	a.job(t, s.ID, "metadata", data.JobStatusFailed, 2*time.Hour)
	a.job(t, s.ID, "metadata", data.JobStatusRunning, time.Minute) // in no pool: not shown as active

	list := a.ok(t, a.admin, 200, "GET", "/jobs?page=0&limit=1000", nil)
	list.want(t, map[string]any{"total": 4.0, "page": 1.0, "limit": 100.0, "active_count": 0.0,
		"queue_status.sprites_pending": 1.0, "queue_status.metadata_pending": 0.0, "queue_status.sprites_queued": 0.0})
	for i, id := range []string{pending, completed, failed} {
		if list.str("data", i, "job_id") != id {
			t.Fatalf("job %d = %s, want %s", i, list.str("data", i, "job_id"), id)
		}
	}
	page := a.ok(t, a.admin, 200, "GET", "/jobs?status=failed&limit=1", nil)
	if page.str("data", 0, "job_id") != failed || page.get("total") != 2.0 {
		t.Fatalf("failed jobs = %s", page.raw)
	}
	recent := a.ok(t, a.admin, 200, "GET", "/jobs/failed", nil)
	if recent.str("data", 0, "job_id") != failed || recent.get("data", 1) != nil {
		t.Fatalf("failures of the last hour = %s", recent.raw)
	}

	a.ok(t, a.admin, 200, "POST", "/jobs/"+pending+"/cancel", nil)
	a.wantWaiting(t)
	if got := a.call(a.admin, "POST", "/jobs/"+pending+"/cancel", nil); got.code != 404 {
		t.Fatalf("cancelled twice = %d %s", got.code, got.raw)
	}
}

func TestJobAPI_Retry(t *testing.T) {
	a := newJobAPI(t)
	one, two, unread := a.scene(t, "one"), a.scene(t, "two"), a.scene(t, "unread", func(s *data.Scene) { s.Duration = 0 })
	failed := a.job(t, one.ID, "sprites", data.JobStatusFailed, time.Minute)
	completed := a.job(t, one.ID, "metadata", data.JobStatusCompleted, time.Minute)
	impossible := a.job(t, unread.ID, "sprites", data.JobStatusFailed, time.Minute)

	a.ok(t, a.admin, 200, "POST", "/jobs/"+failed+"/retry", nil).want(t, map[string]any{"job_id": failed})
	a.wantWaiting(t, "one sprites 1 ")
	var row data.JobHistory
	if err := a.db.First(&row, "job_id = ?", failed).Error; err != nil || row.IsRetryable || row.Status != data.JobStatusFailed {
		t.Fatalf("retried job = %+v, %v: the automatic retry must not run it again", row, err)
	}
	a.checkRefused(t, []refused{
		{"unknown", a.admin, "POST", "/jobs/none/retry", nil, 404, "NOT_FOUND"},
		{"not failed", a.admin, "POST", "/jobs/" + completed + "/retry", nil, 400, "VALIDATION_ERROR"},
		{"batch body", a.admin, "POST", "/jobs/retry-batch", "[", 400, "Invalid request body"},
		{"empty batch", a.admin, "POST", "/jobs/retry-batch", gin.H{"job_ids": []string{}}, 400, "job_ids must not be empty"},
		{"large batch", a.admin, "POST", "/jobs/retry-batch", gin.H{"job_ids": make([]string, 101)}, 400, "job_ids must not exceed 100 items"},
	})

	other := a.job(t, two.ID, "sprites", data.JobStatusFailed, time.Minute)
	a.ok(t, a.admin, 200, "POST", "/jobs/retry-batch", gin.H{"job_ids": []string{other, completed, impossible}}).
		want(t, map[string]any{"retried": 1.0, "errors": 2.0})
	a.wantWaiting(t, "one sprites 1 ", "two sprites 1 ")

	// All of them: the two scenes that already wait are not queued twice
	a.ok(t, a.admin, 200, "POST", "/jobs/retry-all", nil).want(t, map[string]any{"retried": 2.0})
	a.wantWaiting(t, "one sprites 1 ", "two sprites 1 ")
	a.ok(t, a.admin, 200, "DELETE", "/jobs/failed", nil).want(t, map[string]any{"deleted": 3.0})
	if left := a.ok(t, a.admin, 200, "GET", "/jobs?status=failed", nil); left.get("total") != 0.0 {
		t.Fatalf("failed jobs left: %s", left.raw)
	}
}
