package handler

import (
	"bytes"
	"fmt"
	"image"
	"image/png"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"go.uber.org/zap"

	"goonhub/internal/config"
	"goonhub/internal/core"
	"goonhub/internal/data"
)

// recordingIndexer keeps what was sent to the search index.
type recordingIndexer struct {
	updated []uint
	deleted []uint
}

func (r *recordingIndexer) IndexScene(s *data.Scene) error { return r.UpdateSceneIndex(s) }
func (r *recordingIndexer) UpdateSceneIndex(s *data.Scene) error {
	r.updated = append(r.updated, s.ID)
	return nil
}
func (r *recordingIndexer) DeleteSceneIndex(id uint) error { return r.BulkDeleteSceneIndex([]uint{id}) }
func (r *recordingIndexer) BulkUpdateSceneIndex(scenes []data.Scene) error {
	for i := range scenes {
		_ = r.UpdateSceneIndex(&scenes[i])
	}
	return nil
}
func (r *recordingIndexer) BulkDeleteSceneIndex(ids []uint) error {
	r.deleted = append(r.deleted, ids...)
	return nil
}

// libraryAPI serves the scenes and the explorer over their real services, on scenes whose files
// are in a temporary storage path.
type libraryAPI struct {
	*apiFixture
	*apiRouter
	index   *recordingIndexer
	storage data.StoragePath
	meta    string
}

func newLibraryAPI(t *testing.T) *libraryAPI {
	t.Helper()
	f := newAPIFixture(t)
	log := zap.NewNop()
	l := &libraryAPI{apiFixture: f, index: &recordingIndexer{}, meta: t.TempDir()}
	l.storage = data.StoragePath{Name: f.prefix, Path: t.TempDir()}
	f.create(t, &l.storage)
	t.Cleanup(func() {
		f.db.Unscoped().Where("storage_path_id = ?", l.storage.ID).Delete(&data.Scene{})
		f.db.Delete(&l.storage)
		for _, table := range []string{"tags", "actors", "studios"} {
			f.db.Exec("DELETE FROM "+table+" WHERE name LIKE ?", f.prefix+"%")
		}
	})

	scenes, tags, actors := data.NewSceneRepository(f.db), data.NewTagRepository(f.db), data.NewActorRepository(f.db)
	jobs, paths := data.NewJobHistoryRepository(f.db), data.NewStoragePathRepository(f.db)
	guard := core.NewMediaFileGuard(paths, log)
	processing := core.NewSceneProcessingService(scenes, nil, config.ProcessingConfig{MetadataDir: l.meta, MaxFrameDimension: 64, MaxFrameDimensionLarge: 128,
		FrameQuality: 80, FrameQualityLg: 80}, log, nil, nil, nil, nil, nil, nil)
	service := core.NewSceneService(scenes, l.storage.Path, l.meta, processing, nil, log, jobs, nil, nil, nil, guard)
	service.SetIndexer(l.index)
	tagService := core.NewTagService(tags, scenes, log)
	tagService.SetIndexer(l.index)
	explorer := core.NewExplorerService(data.NewExplorerRepository(f.db), paths, scenes, tags, actors, jobs, nil, log, l.meta, nil, guard)
	explorer.SetIndexer(l.index)
	markers := core.NewMarkerService(data.NewMarkerRepository(f.db), data.NewMarkerLabelRepository(f.db), scenes, tags, &config.Config{}, log)
	related := core.NewRelatedScenesService(scenes, tags, actors, data.NewStudioRepository(f.db), data.NewActorInteractionRepository(f.db),
		data.NewStudioInteractionRepository(f.db), data.NewWatchHistoryRepository(f.db), log)

	interactions := data.NewInteractionRepository(f.db)
	sh := NewSceneHandler(service, processing, tagService, nil, related, markers, nil, nil, interactions, tags, actors, 100)
	eh := NewExplorerHandler(explorer, tags, actors, interactions)
	l.apiRouter = newAPIRouter(func(g *gin.RouterGroup) {
		g.GET("/scenes", sh.ListScenes)
		g.POST("/scenes", sh.UploadScene)
		g.GET("/scenes/filters", sh.GetFilterOptions)
		g.GET("/scenes/:id", sh.GetScene)
		g.DELETE("/scenes/:id", sh.DeleteScene)
		g.PUT("/scenes/:id/details", sh.UpdateSceneDetails)
		g.PUT("/scenes/:id/metadata", sh.ApplySceneMetadata)
		g.GET("/scenes/:id/related", sh.GetRelatedScenes)
		g.PUT("/scenes/:id/thumbnail", sh.ExtractThumbnail)
		g.POST("/scenes/:id/thumbnail/upload", sh.UploadThumbnail)
		g.GET("/explorer/storage-paths", eh.GetStoragePaths)
		g.GET("/explorer/folders/:storagePathID/*path", eh.GetFolderContents)
		g.POST("/explorer/folder/scene-ids", eh.GetFolderSceneIDs)
		g.POST("/explorer/bulk/tags", eh.BulkUpdateTags)
		g.POST("/explorer/bulk/actors", eh.BulkUpdateActors)
		g.POST("/explorer/bulk/studio", eh.BulkUpdateStudio)
		g.DELETE("/explorer/bulk/scenes", eh.BulkDeleteScenes)
		g.POST("/explorer/scenes/match-info", eh.GetScenesMatchInfo)
		g.POST("/explorer/search", eh.SearchInFolder)
	})
	return l
}

// file creates a scene with its media file in the storage path, at this relative path.
func (l *libraryAPI) file(t *testing.T, relative string, change ...func(*data.Scene)) *data.Scene {
	t.Helper()
	path := filepath.Join(l.storage.Path, filepath.FromSlash(relative))
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("media"), 0o644); err != nil {
		t.Fatal(err)
	}
	return l.scene(t, filepath.Base(relative), append([]func(*data.Scene){func(s *data.Scene) {
		s.StoredPath, s.StoragePathID, s.OriginalFilename = path, &l.storage.ID, filepath.Base(relative)
	}}, change...)...)
}

func (l *libraryAPI) tag(t *testing.T, name string) *data.Tag {
	t.Helper()
	tag := &data.Tag{Name: l.prefix + name}
	l.create(t, tag)
	return tag
}

func (l *libraryAPI) tagNames(t *testing.T, sceneID uint) []string {
	t.Helper()
	var names []string
	if err := l.db.Raw(`SELECT t.name FROM scene_tags st JOIN tags t ON t.id = st.tag_id WHERE st.scene_id = ? ORDER BY t.name`, sceneID).Scan(&names).Error; err != nil {
		t.Fatal(err)
	}
	for i := range names {
		names[i] = strings.TrimPrefix(names[i], l.prefix)
	}
	return names
}

func exists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}

func TestSceneAPI_Details(t *testing.T) {
	l := newLibraryAPI(t)
	viewer := l.viewer(t, "editor", core.PermScenesView, core.PermScenesEdit)
	released := time.Date(2020, 1, 2, 0, 0, 0, 0, time.UTC)
	scene := l.file(t, "one.mp4", func(s *data.Scene) { s.ReleaseDate, s.SourceURL = &released, "https://example.com/old" })
	url := fmt.Sprintf("/scenes/%d", scene.ID)

	got := l.ok(t, viewer, 200, "GET", url, nil)
	got.want(t, map[string]any{"title": "one.mp4"})
	for _, key := range []string{"stored_path", "size", "file_hash"} {
		if _, shown := got.json[key]; shown {
			t.Errorf("%s is shown without the permission", key)
		}
	}
	// Without a date nor a source, both stay; an empty one clears it
	l.ok(t, viewer, 200, "PUT", url+"/details", gin.H{"title": "New", "description": "Words"}).want(t, map[string]any{
		"title": "New", "description": "Words", "release_date": "2020-01-02T00:00:00Z", "source_url": "https://example.com/old",
	})
	l.ok(t, viewer, 200, "PUT", url+"/details", gin.H{"title": "New", "release_date": "2021-03-04", "source_url": "https://example.org/a"}).want(t, map[string]any{
		"description": "", "release_date": "2021-03-04T00:00:00Z", "source_url": "https://example.org/a",
	})
	cleared := l.ok(t, viewer, 200, "PUT", url+"/details", gin.H{"title": "New", "release_date": "", "source_url": ""})
	if cleared.get("release_date") != nil || cleared.str("source_url") != "" {
		t.Fatalf("cleared = %s", cleared.raw)
	}
	if !slices.Contains(l.index.updated, scene.ID) {
		t.Fatal("the search index was not updated")
	}

	missing := "/scenes/999999999"
	l.checkRefused(t, []refused{
		{"id", viewer, "GET", "/scenes/one", nil, 400, "Invalid scene ID"},
		{"unknown scene", viewer, "GET", missing, nil, 404, "Scene not found"},
		{"date", viewer, "PUT", url + "/details", gin.H{"title": "x", "release_date": "04/03/2021"}, 400, "Invalid release_date format, expected YYYY-MM-DD"},
		{"body", viewer, "PUT", url + "/details", `{`, 400, "Invalid request body"},
		{"details of an unknown scene", viewer, "PUT", missing + "/details", gin.H{"title": "x"}, 404, "Scene not found"},
		{"frame of an unknown scene, at 0", viewer, "PUT", missing + "/thumbnail", gin.H{"timecode": 0}, 404, "Scene not found"},
		{"no timecode", viewer, "PUT", url + "/thumbnail", gin.H{}, 400, "Invalid request: timecode is required and must be >= 0"},
		{"negative timecode", viewer, "PUT", url + "/thumbnail", gin.H{"timecode": -1}, 400, "Invalid request: timecode is required and must be >= 0"},
		{"metadata of an unknown scene", viewer, "PUT", missing + "/metadata", gin.H{}, 404, "Scene not found"},
		{"date of the metadata", viewer, "PUT", url + "/metadata", gin.H{"release_date": "2021"}, 400, "Invalid release_date format, expected YYYY-MM-DD"},
		{"related to an unknown scene", viewer, "GET", missing + "/related", nil, 404, "Scene not found"},
		{"size filter without the permission", viewer, "GET", "/scenes?min_size=5", nil, 403, "FORBIDDEN"},
		{"size sort without the permission", viewer, "GET", "/scenes?sort=size_desc", nil, 403, "FORBIDDEN"},
	})
	// A source that is no web address is refused before anything is written
	if a := l.call(viewer, "PUT", url+"/details", gin.H{"title": "Refused", "source_url": "javascript:alert(1)"}); a.code != 400 {
		t.Fatalf("source = %d %s", a.code, a.raw)
	}
	l.ok(t, viewer, 200, "GET", url, nil).want(t, map[string]any{"title": "New"})
}

func TestSceneAPI_Metadata(t *testing.T) {
	l := newLibraryAPI(t)
	viewer := l.viewer(t, "editor", core.PermScenesView)
	scene := l.file(t, "one.mp4", func(s *data.Scene) { s.Description, s.Studio = "Kept", "Kept studio" })
	mine, known := l.tag(t, "mine"), l.tag(t, "known")
	l.create(t, &data.SceneTag{SceneID: scene.ID, TagID: mine.ID})
	url := fmt.Sprintf("/scenes/%d/metadata", scene.ID)

	got := l.ok(t, viewer, 200, "PUT", url, gin.H{"title": "Found", "release_date": "2022-05-06", "porndb_scene_id": "abc",
		"tag_names": []string{known.Name, l.prefix + "new"}})
	got.want(t, map[string]any{"title": "Found", "description": "Kept", "studio": "Kept studio", "release_date": "2022-05-06T00:00:00Z", "porndb_scene_id": "abc"})
	if names := l.tagNames(t, scene.ID); !slices.Equal(names, []string{"known", "mine", "new"}) {
		t.Fatalf("tags = %v: the known one and the new one are added to those of the scene", names)
	}
	// Again: nothing twice
	l.ok(t, viewer, 200, "PUT", url, gin.H{"tag_names": []string{l.prefix + "new"}})
	if names := l.tagNames(t, scene.ID); len(names) != 3 {
		t.Fatalf("tags = %v", names)
	}
}

func TestSceneAPI_TrashKeepsTheFile(t *testing.T) {
	l := newLibraryAPI(t)
	admin := l.viewer(t, "admin", core.PermScenesTrash, core.PermScenesDelete)
	trashed, deleted, protected := l.file(t, "trashed.mp4"), l.file(t, "deleted.mp4"), l.file(t, "locked/protected.mp4")
	pending := &data.JobHistory{JobID: l.prefix + "-job", SceneID: trashed.ID, Phase: "sprites", Status: data.JobStatusPending}
	l.create(t, pending)
	t.Cleanup(func() { l.db.Delete(pending) })

	answer := l.ok(t, admin, 200, "DELETE", fmt.Sprintf("/scenes/%d", trashed.ID), nil)
	expires, err := time.Parse(time.RFC3339Nano, answer.str("expires_at"))
	if in := time.Until(expires); err != nil || in < 6*24*time.Hour || in > 8*24*time.Hour {
		t.Fatalf("expires_at = %s (%v), want a week", answer.raw, err)
	}
	if !exists(trashed.StoredPath) {
		t.Fatal("the file of a scene moved to the trash was deleted")
	}
	l.db.First(pending, pending.ID)
	if pending.Status != data.JobStatusCancelled || !slices.Equal(l.index.deleted, []uint{trashed.ID}) {
		t.Fatalf("job %s, removed from the index %v", pending.Status, l.index.deleted)
	}
	if a := l.call(admin, "GET", fmt.Sprintf("/scenes/%d", trashed.ID), nil); a.code != 404 {
		t.Fatalf("trashed scene = %d", a.code)
	}

	// Moving scenes to the trash does not allow deleting files
	permanent := gin.H{"permanent": true}
	l.ok(t, l.viewer(t, "moderator", core.PermScenesTrash), 403, "DELETE", fmt.Sprintf("/scenes/%d", deleted.ID), permanent)
	if a := l.call(admin, "GET", fmt.Sprintf("/scenes/%d", deleted.ID), nil); a.code != 200 || !exists(deleted.StoredPath) {
		t.Fatalf("scene after a refused deletion = %d", a.code)
	}
	l.ok(t, admin, 204, "DELETE", fmt.Sprintf("/scenes/%d", deleted.ID), permanent)
	if exists(deleted.StoredPath) {
		t.Fatal("the file of a scene deleted for good is still there")
	}

	// Under a read-only storage path only the scene goes
	locked := data.StoragePath{Name: l.prefix + "-locked", Path: filepath.Dir(protected.StoredPath), ReadOnly: true}
	l.create(t, &locked)
	t.Cleanup(func() { l.db.Delete(&locked) })
	l.ok(t, l.viewer(t, "cleaner", core.PermScenesTrash, core.PermTrashManage), 204, "DELETE", fmt.Sprintf("/scenes/%d", protected.ID), permanent)
	var left int64
	l.db.Unscoped().Model(&data.Scene{}).Where("id IN ?", []uint{deleted.ID, protected.ID}).Count(&left)
	if left != 0 || !exists(protected.StoredPath) {
		t.Fatalf("%d rows left, protected file there: %v", left, exists(protected.StoredPath))
	}
	for _, body := range []any{nil, permanent} {
		if a := l.call(admin, "DELETE", "/scenes/999999999", body); a.code != 404 {
			t.Fatalf("unknown scene = %d %s", a.code, a.raw)
		}
	}
}

func (l *libraryAPI) upload(viewer *core.UserAccess, path, field, filename string, content []byte) apiAnswer {
	var body bytes.Buffer
	form := multipart.NewWriter(&body)
	part, _ := form.CreateFormFile(field, filename)
	_, _ = part.Write(content)
	_ = form.Close()
	l.access = viewer
	req := httptest.NewRequest(http.MethodPost, path, &body)
	req.Header.Set("Content-Type", form.FormDataContentType())
	rec := httptest.NewRecorder()
	l.engine.ServeHTTP(rec, req)
	return parseAnswer(rec)
}

func TestSceneAPI_UploadThumbnail(t *testing.T) {
	if _, err := exec.LookPath("ffmpeg"); err != nil {
		t.Skip("ffmpeg is needed to resize the thumbnails")
	}
	l := newLibraryAPI(t)
	viewer := l.viewer(t, "editor", core.PermScenesEdit)
	scene := l.file(t, "one.mp4", func(s *data.Scene) { s.Width, s.Height = 1920, 1080 })
	var picture bytes.Buffer
	if err := png.Encode(&picture, image.NewRGBA(image.Rect(0, 0, 320, 180))); err != nil {
		t.Fatal(err)
	}
	url := fmt.Sprintf("/scenes/%d/thumbnail/upload", scene.ID)

	got := l.upload(viewer, url, "thumbnail", "cover.PNG", picture.Bytes())
	if got.code != 200 || got.id("thumbnail_width") != 64 || got.id("thumbnail_height") != 36 {
		t.Fatalf("upload = %d %s", got.code, got.raw)
	}
	for _, size := range []string{"sm", "lg"} {
		if path := filepath.Join(l.meta, "thumbnails", fmt.Sprintf("%d_thumb_%s.webp", scene.ID, size)); !exists(path) {
			t.Errorf("no %s thumbnail", size)
		}
	}
	for name, tc := range map[string]struct {
		field, file string
		error       string
	}{
		"not a picture": {"thumbnail", "cover.svg", "invalid image"},
		"wrong field":   {"file", "cover.png", "Thumbnail file is required"},
	} {
		if a := l.upload(viewer, url, tc.field, tc.file, picture.Bytes()); a.code != 400 || !strings.Contains(strings.ToLower(a.raw), strings.ToLower(tc.error)) {
			t.Errorf("%s = %d %s", name, a.code, a.raw)
		}
	}
	if a := l.upload(viewer, "/scenes", "scene", "notes.txt", []byte("x")); a.code != 400 {
		t.Errorf("upload of a text file as a scene = %d %s", a.code, a.raw)
	}
	entries, _ := os.ReadDir(l.storage.Path)
	if len(entries) != 1 {
		t.Errorf("the refused scene was written: %v", entries)
	}
}

func TestExplorerAPI(t *testing.T) {
	l := newLibraryAPI(t)
	plain := l.viewer(t, "plain", core.PermExplorerAccess)
	files := l.viewer(t, "files", core.PermExplorerAccess, core.PermFilesViewPaths, core.PermFilesViewSize)
	root := l.file(t, "root.mp4")
	a, b := l.file(t, "50%_off/a.mp4"), l.file(t, "50%_off/b.mp4")
	deep, lookalike := l.file(t, "50%_off/deep/c.mp4"), l.file(t, "50x-off/d.mp4")
	trashed := l.file(t, "50%_off/gone.mp4")
	if err := l.db.Model(trashed).Update("trashed_at", time.Now()).Error; err != nil {
		t.Fatal(err)
	}
	folder := fmt.Sprintf("/explorer/folders/%d/", l.storage.ID)

	paths := l.ok(t, plain, 200, "GET", "/explorer/storage-paths", nil)
	list, _ := paths.get("storage_paths").([]any)
	i := slices.IndexFunc(list, func(p any) bool { return p.(map[string]any)["id"] == float64(l.storage.ID) })
	if i < 0 || paths.id("storage_paths", i, "scene_count") != 5 {
		t.Fatalf("storage paths = %s", paths.raw)
	}

	top := l.ok(t, files, 200, "GET", folder, nil)
	top.want(t, map[string]any{"total_scenes": 1.0, "current_path": "", "page": 1.0, "limit": 24.0})
	want := []any{
		map[string]any{"name": "50%_off", "path": "50%_off", "scene_count": 3.0, "total_duration": 180.0, "total_size": 3000.0},
		map[string]any{"name": "50x-off", "path": "50x-off", "scene_count": 1.0, "total_duration": 60.0, "total_size": 1000.0},
	}
	if got := top.get("subfolders"); !reflect.DeepEqual(got, want) || top.id("scenes", 0, "id") != root.ID || top.str("scenes", 0, "stored_path") != root.StoredPath {
		t.Fatalf("root = %s", top.raw)
	}
	// The wildcards of LIKE in a folder name are only characters
	inside := l.ok(t, plain, 200, "GET", folder+"50%25_off?limit=1&page=2", nil)
	inside.want(t, map[string]any{"total_scenes": 2.0, "current_path": "50%_off", "page": 2.0})
	if !slices.Equal(inside.ids("id", "scenes"), []uint{b.ID}) || inside.str("subfolders", 0, "path") != "50%_off/deep" {
		t.Fatalf("folder = %s", inside.raw)
	}
	if strings.Contains(inside.raw, "stored_path") || strings.Contains(inside.raw, "size") {
		t.Fatalf("paths and sizes are shown without the permissions: %s", inside.raw)
	}

	ids := func(recursive bool) []uint {
		got := l.ok(t, plain, 200, "POST", "/explorer/folder/scene-ids", gin.H{"storage_path_id": l.storage.ID, "folder_path": "50%_off", "recursive": recursive})
		var out []uint
		for _, v := range got.get("scene_ids").([]any) {
			out = append(out, uint(v.(float64)))
		}
		if got.id("count") != uint(len(out)) {
			t.Fatalf("count = %s", got.raw)
		}
		return out
	}
	if got := ids(false); !sameIDs(got, []uint{a.ID, b.ID}) {
		t.Fatalf("scenes of the folder = %v", got)
	}
	if got := ids(true); !sameIDs(got, []uint{a.ID, b.ID, deep.ID}) {
		t.Fatalf("scenes under the folder = %v (%d has a similar path)", got, lookalike.ID)
	}

	info := l.ok(t, plain, 200, "POST", "/explorer/scenes/match-info", gin.H{"scene_ids": []uint{a.ID}})
	if strings.Contains(info.raw, "a.mp4\",\"original") || strings.Contains(info.raw, l.storage.Path) || !strings.Contains(info.raw, `"title":"a.mp4"`) {
		t.Fatalf("match info = %s", info.raw)
	}
}

func TestExplorerAPI_Bulk(t *testing.T) {
	l := newLibraryAPI(t)
	editor := l.viewer(t, "editor", core.PermExplorerAccess, core.PermScenesEdit, core.PermScenesDelete)
	a, b := l.file(t, "a.mp4"), l.file(t, "b.mp4")
	x, y := l.tag(t, "x"), l.tag(t, "y")
	both := []uint{a.ID, b.ID}
	tags := func(mode string, scenes []uint, tagIDs ...uint) {
		t.Helper()
		l.ok(t, editor, 200, "POST", "/explorer/bulk/tags", gin.H{"scene_ids": scenes, "tag_ids": tagIDs, "mode": mode}).want(t, map[string]any{
			"updated": float64(len(scenes)), "requested": float64(len(scenes)),
		})
	}
	expect := func(step string, wantA, wantB []string) {
		t.Helper()
		if gotA, gotB := l.tagNames(t, a.ID), l.tagNames(t, b.ID); !slices.Equal(gotA, wantA) || !slices.Equal(gotB, wantB) {
			t.Fatalf("%s: tags %v and %v, want %v and %v", step, gotA, gotB, wantA, wantB)
		}
	}
	tags("add", both, x.ID)
	tags("add", both, x.ID, y.ID)
	expect("add", []string{"x", "y"}, []string{"x", "y"})
	tags("remove", both[:1], x.ID)
	expect("remove", []string{"y"}, []string{"x", "y"})
	tags("replace", both, x.ID)
	expect("replace", []string{"x"}, []string{"x"})
	tags("replace", both[1:])
	expect("replace by nothing", []string{"x"}, nil)

	actor := &data.Actor{Name: l.prefix + " actor"}
	l.create(t, actor)
	l.ok(t, editor, 200, "POST", "/explorer/bulk/actors", gin.H{"scene_ids": both, "actor_ids": []uint{actor.ID}, "mode": "add"})
	l.ok(t, editor, 200, "POST", "/explorer/bulk/studio", gin.H{"scene_ids": both[:1], "studio": "Studio Z"})
	var rows []struct {
		ID     uint
		Studio string
		Actors int
	}
	l.db.Raw(`SELECT s.id, s.studio, (SELECT count(*) FROM scene_actors sa WHERE sa.scene_id = s.id) AS actors FROM scenes s WHERE s.id IN ? ORDER BY s.id`, both).Scan(&rows)
	if len(rows) != 2 || rows[0].Studio != "Studio Z" || rows[1].Studio != "" || rows[0].Actors != 1 || rows[1].Actors != 1 {
		t.Fatalf("scenes = %+v", rows)
	}

	unknown := []uint{a.ID, 999999999}
	l.checkRefused(t, []refused{
		{"storage path", editor, "GET", "/explorer/folders/main/", nil, 400, "Invalid storage path ID"},
		{"unknown storage path", editor, "GET", "/explorer/folders/999999999/", nil, 404, "NOT_FOUND"},
		{"unknown storage path of the ids", editor, "POST", "/explorer/folder/scene-ids", gin.H{"storage_path_id": 999999999}, 404, "NOT_FOUND"},
		{"unknown scene", editor, "POST", "/explorer/bulk/tags", gin.H{"scene_ids": unknown, "tag_ids": []uint{x.ID}, "mode": "add"}, 400, "VALIDATION_ERROR"},
		{"unknown tag", editor, "POST", "/explorer/bulk/tags", gin.H{"scene_ids": both, "tag_ids": []uint{999999999}, "mode": "add"}, 400, "VALIDATION_ERROR"},
		{"unknown actor", editor, "POST", "/explorer/bulk/actors", gin.H{"scene_ids": both, "actor_ids": []uint{999999999}, "mode": "replace"}, 400, "VALIDATION_ERROR"},
		{"studio of an unknown scene", editor, "POST", "/explorer/bulk/studio", gin.H{"scene_ids": unknown, "studio": "S"}, 400, "VALIDATION_ERROR"},
		{"sort by a hidden size", editor, "POST", "/explorer/search", gin.H{"storage_path_id": l.storage.ID, "sort": "size_asc"}, 403, "FORBIDDEN"},
	})
	for name, body := range map[string]any{
		"no scene": gin.H{"scene_ids": []uint{}, "mode": "add"}, "no mode": gin.H{"scene_ids": both}, "unknown mode": gin.H{"scene_ids": both, "mode": "toggle"}, "broken": `{`,
	} {
		if got := l.call(editor, "POST", "/explorer/bulk/tags", body); got.code != 400 {
			t.Errorf("%s = %d %s", name, got.code, got.raw)
		}
	}
	expect("after the refusals", []string{"x"}, nil)

	// To the trash first, then for good
	l.index.deleted = nil
	l.ok(t, editor, 200, "DELETE", "/explorer/bulk/scenes", gin.H{"scene_ids": []uint{a.ID, 999999999}}).want(t, map[string]any{"deleted": 1.0, "requested": 2.0})
	l.ok(t, editor, 200, "DELETE", "/explorer/bulk/scenes", gin.H{"scene_ids": []uint{b.ID}, "permanent": true}).want(t, map[string]any{"deleted": 1.0})
	if !exists(a.StoredPath) || exists(b.StoredPath) || !slices.Equal(l.index.deleted, both) {
		t.Fatalf("file of the trashed scene %v, of the deleted one %v, index %v", exists(a.StoredPath), exists(b.StoredPath), l.index.deleted)
	}
}

func TestSceneAPI_RelatedAndFilters(t *testing.T) {
	l := newLibraryAPI(t)
	viewer := l.viewer(t, "viewer", core.PermScenesView)
	common := l.tag(t, "common")
	scene, near, far := l.file(t, "scene.mp4"), l.file(t, "near.mp4", func(s *data.Scene) { s.Studio = l.prefix + " studio" }), l.file(t, "far.mp4")
	for _, id := range []uint{scene.ID, near.ID} {
		l.create(t, &data.SceneTag{SceneID: id, TagID: common.ID})
	}
	l.create(t, &data.UserSceneLike{UserID: viewer.UserID, SceneID: near.ID})
	l.create(t, &data.UserSceneMarker{UserID: viewer.UserID, SceneID: near.ID, Timestamp: 3, Label: l.prefix + " label"})

	related := l.ok(t, viewer, 200, "GET", fmt.Sprintf("/scenes/%d/related?limit=50&card_fields=tags,liked", scene.ID), nil)
	ids := related.ids("id", "data")
	if len(ids) == 0 || ids[0] != near.ID || slices.Contains(ids, scene.ID) {
		t.Fatalf("related = %s (far %d)", related.raw, far.ID)
	}
	if related.str("data", 0, "tags", 0) != common.Name || related.str("data", 0, "markers", 0, "label") != l.prefix+" label" {
		t.Fatalf("card = %s", related.raw)
	}

	filters := l.ok(t, viewer, 200, "GET", "/scenes/filters", nil)
	if !slices.Contains(filters.get("studios").([]any), any(l.prefix+" studio")) {
		t.Fatalf("studios = %s", filters.raw)
	}
	if !reflect.DeepEqual(filters.get("marker_labels"), []any{map[string]any{"label": l.prefix + " label", "count": 1.0}}) {
		t.Fatalf("labels = %v", filters.get("marker_labels"))
	}
}
