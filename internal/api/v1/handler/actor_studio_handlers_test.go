package handler

import (
	"bytes"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"goonhub/internal/core"
	"goonhub/internal/data"
	"goonhub/internal/mocks"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"go.uber.org/mock/gomock"
	"go.uber.org/zap"
	"gorm.io/gorm"
)

const (
	testUUIDA = "11111111-1111-1111-1111-111111111111"
	testUUIDB = "22222222-2222-2222-2222-222222222222"
)

type entityTestDeps struct {
	actors  *mocks.MockActorRepository
	studios *mocks.MockStudioRepository
	scenes  *mocks.MockSceneRepository
	dir     string
}

func newEntityTestRouter(t *testing.T) (*gin.Engine, entityTestDeps) {
	t.Helper()
	ctrl := gomock.NewController(t)
	d := entityTestDeps{
		actors:  mocks.NewMockActorRepository(ctrl),
		studios: mocks.NewMockStudioRepository(ctrl),
		scenes:  mocks.NewMockSceneRepository(ctrl),
		dir:     filepath.Join(t.TempDir(), "images"),
	}
	ah := NewActorHandler(core.NewActorService(d.actors, d.scenes, zap.NewNop()), d.dir, 100)
	sh := NewStudioHandler(core.NewStudioService(d.studios, d.scenes, zap.NewNop()), d.dir, 100)
	r := signedInRouter(true)
	r.GET("/actors", ah.ListActors)
	r.GET("/actors/resolve", ah.ResolveActor)
	r.GET("/actors/:uuid", ah.GetActorByUUID)
	r.GET("/actors/:uuid/scenes", ah.GetActorScenes)
	r.GET("/actors/:uuid/merge-preview", ah.MergeActorPreview)
	r.POST("/actors/:uuid/merge", ah.MergeActor)
	r.POST("/admin/actors", ah.CreateActor)
	r.PUT("/admin/actors/:id", ah.UpdateActor)
	r.DELETE("/admin/actors/:id", ah.DeleteActor)
	r.POST("/admin/actors/:id/image", ah.UploadActorImage)
	r.GET("/scenes/:id/actors", ah.GetSceneActors)
	r.PUT("/scenes/:id/actors", ah.SetSceneActors)
	r.GET("/studios", sh.ListStudios)
	r.GET("/studios/resolve", sh.ResolveStudio)
	r.GET("/studios/:uuid", sh.GetStudioByUUID)
	r.GET("/studios/:uuid/scenes", sh.GetStudioScenes)
	r.GET("/studios/:uuid/merge-preview", sh.MergeStudioPreview)
	r.POST("/studios/:uuid/merge", sh.MergeStudio)
	r.POST("/admin/studios", sh.CreateStudio)
	r.PUT("/admin/studios/:id", sh.UpdateStudio)
	r.DELETE("/admin/studios/:id", sh.DeleteStudio)
	r.POST("/admin/studios/:id/logo", sh.UploadStudioLogo)
	r.GET("/scenes/:id/studio", sh.GetSceneStudio)
	r.PUT("/scenes/:id/studio", sh.SetSceneStudio)
	return r, d
}

// Requests refused before any read, and failed lookups: same answers for both entities.
func TestActorAndStudioEndpoints_InvalidAndMissing(t *testing.T) {
	r, d := newEntityTestRouter(t)
	for _, e := range []struct {
		name, title, path, sceneSub, upload string
		byID                                func(error)
		byUUID                              func(string, error)
	}{
		{"actor", "Actor", "actors", "actors", "/image",
			func(err error) { d.actors.EXPECT().GetByID(uint(5)).Return(nil, err) },
			func(u string, err error) { d.actors.EXPECT().GetByUUID(u).Return(nil, err) }},
		{"studio", "Studio", "studios", "studio", "/logo",
			func(err error) { d.studios.EXPECT().GetByID(uint(5)).Return(nil, err) },
			func(u string, err error) { d.studios.EXPECT().GetByUUID(u).Return(nil, err) }},
	} {
		t.Run(e.name, func(t *testing.T) {
			badUUID := `{"error":"Invalid ` + e.name + ` UUID"}`
			badSource := `{"error":"Invalid source ` + e.name + ` UUID"}`
			badID := `{"error":"Invalid ` + e.name + ` ID"}`
			notFound := `{"error":"` + e.title + ` not found"}`
			one, admin := "/"+e.path+"/"+testUUIDA, "/admin/"+e.path

			for _, sub := range []string{"", "/scenes", "/merge-preview?source_uuid=" + testUUIDB} {
				wantAnswer(t, r, http.MethodGet, "/"+e.path+"/nope"+sub, "", 400, badUUID)
				e.byUUID(testUUIDA, gorm.ErrRecordNotFound)
				wantAnswer(t, r, http.MethodGet, one+sub, "", 404, notFound)
			}
			for _, sub := range []string{"", "/scenes"} {
				e.byUUID(testUUIDA, errTestDB)
				wantAnswer(t, r, http.MethodGet, one+sub, "", 500, `{"error":"Failed to get `+e.name+`"}`)
			}

			wantAnswer(t, r, http.MethodGet, one+"/merge-preview", "", 400, badSource)
			e.byUUID(testUUIDA, errTestDB)
			wantAnswer(t, r, http.MethodGet, one+"/merge-preview?source_uuid="+testUUIDB, "", 500,
				`{"error":"failed to find `+e.name+`: db down","code":"INTERNAL_ERROR"}`)
			wantAnswer(t, r, http.MethodPost, "/"+e.path+"/nope/merge", `{}`, 400, `{"error":"source_uuid is required"}`)
			wantAnswer(t, r, http.MethodPost, "/"+e.path+"/nope/merge", `{"source_uuid":"x"}`, 400, badUUID)
			wantAnswer(t, r, http.MethodPost, one+"/merge", `{"source_uuid":"x"}`, 400, badSource)

			wantAnswer(t, r, http.MethodPost, admin, `{}`, 400, `{"error":"Name is required"}`)
			wantAnswer(t, r, http.MethodPost, admin, `{"name":"`+strings.Repeat("a", 256)+`"}`, 400,
				`{"error":"`+e.name+` name must be 255 characters or less"}`)

			for _, id := range []string{"abc", "4294967296"} {
				wantAnswer(t, r, http.MethodPut, admin+"/"+id, `{}`, 400, badID)
				wantAnswer(t, r, http.MethodDelete, admin+"/"+id, "", 400, badID)
				wantAnswer(t, r, http.MethodPost, admin+"/"+id+e.upload, "", 400, badID)
			}
			wantAnswer(t, r, http.MethodPut, admin+"/5", `{`, 400, `{"error":"Invalid request body"}`)
			e.byID(gorm.ErrRecordNotFound)
			wantAnswer(t, r, http.MethodPut, admin+"/5", `{}`, 404, notFound)
			e.byID(errTestDB)
			wantAnswer(t, r, http.MethodPut, admin+"/5", `{}`, 500, `{"error":"Failed to update `+e.name+`"}`)
			e.byID(gorm.ErrRecordNotFound)
			wantAnswer(t, r, http.MethodDelete, admin+"/5", "", 404, notFound)
			e.byID(errTestDB)
			wantAnswer(t, r, http.MethodDelete, admin+"/5", "", 500, `{"error":"Failed to delete `+e.name+`"}`)

			for method, verb := range map[string]string{http.MethodGet: "get", http.MethodPut: "set"} {
				wantAnswer(t, r, method, "/scenes/x/"+e.sceneSub, `{}`, 400, `{"error":"Invalid scene ID"}`)
				d.scenes.EXPECT().GetByID(uint(5)).Return(nil, errTestDB)
				wantAnswer(t, r, method, "/scenes/5/"+e.sceneSub, `{}`, 500, `{"error":"Failed to `+verb+` scene `+e.sceneSub+`"}`)
			}
			wantAnswer(t, r, http.MethodPut, "/scenes/5/"+e.sceneSub, `{`, 400, `{"error":"Invalid request body"}`)
		})
	}

	d.actors.EXPECT().List(1, 20, "", nil).Return(nil, int64(0), errTestDB)
	wantAnswer(t, r, http.MethodGet, "/actors", "", 500, `{"error":"Failed to list actors"}`)
	d.studios.EXPECT().List(1, 20, "").Return(nil, int64(0), errTestDB)
	wantAnswer(t, r, http.MethodGet, "/studios", "", 500, `{"error":"Failed to list studios"}`)

	// Setting the studio of a scene gives the message of the service, as the unknown thing may
	// be the scene or the studio
	for _, c := range []struct{ method, path, want string }{
		{http.MethodGet, "/scenes/5/actors", `{"error":"Scene not found"}`},
		{http.MethodPut, "/scenes/5/actors", `{"error":"Scene not found"}`},
		{http.MethodGet, "/scenes/5/studio", `{"error":"Scene not found"}`},
		{http.MethodPut, "/scenes/5/studio", `{"error":"scene not found"}`},
	} {
		d.scenes.EXPECT().GetByID(uint(5)).Return(nil, gorm.ErrRecordNotFound)
		wantAnswer(t, r, c.method, c.path, `{}`, 404, c.want)
	}
	d.scenes.EXPECT().GetByID(uint(5)).Return(&data.Scene{ID: 5}, nil)
	d.studios.EXPECT().GetByID(uint(9)).Return(nil, gorm.ErrRecordNotFound)
	wantAnswer(t, r, http.MethodPut, "/scenes/5/studio", `{"studio_id":9}`, 404, `{"error":"studio not found"}`)
}

func TestActorEndpoints(t *testing.T) {
	r, d := newEntityTestRouter(t)
	a := data.Actor{ID: 5, UUID: uuid.MustParse(testUUIDA), Name: "Jane"}
	b := data.Actor{ID: 6, UUID: uuid.MustParse(testUUIDB), Name: "Janie"}
	e := d.actors.EXPECT()
	byUUID := func(x data.Actor, scenes int64) {
		e.GetByUUID(x.UUID.String()).Return(&x, nil)
		e.GetSceneCount(x.ID).Return(scenes, nil)
	}
	stored := func() { x := a; e.GetByID(uint(5)).Return(&x, nil) }

	e.Search("ja", 2, 100, "name_desc", []string{"female", "male"}).Return([]data.ActorWithCount{{Actor: a, SceneCount: 3}}, int64(101), nil)
	wantAnswer(t, r, http.MethodGet, "/actors?q=ja&page=2&limit=500&sort=name_desc&gender=female,male", "", 200,
		`{"data":[{"id":5,"uuid":"`+testUUIDA+`","name":"Jane","aliases":[],"image_url":"","gender":"","scene_count":3}],"limit":100,"page":2,"total":101}`)

	byUUID(a, 3)
	wantAnswer(t, r, http.MethodGet, "/actors/"+testUUIDA, "", 200, mustJSON(t, data.ActorWithCount{Actor: a, SceneCount: 3}))
	// A failed count is not an error
	e.GetByUUID(testUUIDA).Return(&a, nil)
	e.GetSceneCount(uint(5)).Return(int64(9), errTestDB)
	wantAnswer(t, r, http.MethodGet, "/actors/"+testUUIDA, "", 200, mustJSON(t, data.ActorWithCount{Actor: a}))

	byUUID(a, 0)
	stored()
	e.GetActorScenes(uint(5), 1, 20).Return([]data.Scene{}, int64(0), nil)
	wantAnswer(t, r, http.MethodGet, "/actors/"+testUUIDA+"/scenes?page=0&limit=-3", "", 200, `{"data":[],"limit":20,"page":1,"total":0}`)
	byUUID(a, 0)
	e.GetByID(uint(5)).Return(nil, gorm.ErrRecordNotFound)
	wantAnswer(t, r, http.MethodGet, "/actors/"+testUUIDA+"/scenes", "", 500, `{"error":"Failed to get actor scenes"}`)

	// Dates that cannot be parsed are ignored
	var saved data.Actor
	save := func(x *data.Actor) error { saved = *x; return nil }
	e.Create(gomock.Any()).DoAndReturn(save)
	w, _ := doAliasRequest(t, r, http.MethodPost, "/admin/actors", `{"name":"New","birthday":"1990-02-03","date_of_death":"soon","height_cm":170,"fake_boobs":true,"gender":"female"}`)
	if w.Code != 201 || w.Body.String() != mustJSON(t, saved) {
		t.Fatalf("create: %d %s", w.Code, w.Body.String())
	}
	if saved.Birthday == nil || saved.Birthday.Format("2006-01-02") != "1990-02-03" || saved.DateOfDeath != nil ||
		*saved.HeightCm != 170 || !saved.FakeBoobs || saved.Gender != "female" {
		t.Fatalf("created %+v", saved)
	}
	e.Create(gomock.Any()).Return(errTestDB)
	wantAnswer(t, r, http.MethodPost, "/admin/actors", `{"name":"New"}`, 500, `{"error":"Failed to create actor"}`)

	stored()
	e.Update(gomock.Any()).DoAndReturn(save)
	w, _ = doAliasRequest(t, r, http.MethodPut, "/admin/actors/5", `{"birthday":"x","date_of_death":"2020-01-02","eye_color":"blue","weight_kg":60,"same_sex_only":true}`)
	if w.Code != 200 || w.Body.String() != mustJSON(t, saved) {
		t.Fatalf("update: %d %s", w.Code, w.Body.String())
	}
	if saved.Birthday != nil || saved.DateOfDeath == nil || saved.EyeColor != "blue" || *saved.WeightKg != 60 || !saved.SameSexOnly || saved.Name != "Jane" {
		t.Fatalf("updated %+v", saved)
	}
	stored()
	wantAnswer(t, r, http.MethodPut, "/admin/actors/5", `{"name":""}`, 400, `{"error":"actor name is required"}`)
	stored()
	e.FindByNameOrAlias([]string{"Janie"}, uint(5)).Return([]data.Actor{b}, nil)
	if w, body := doAliasRequest(t, r, http.MethodPut, "/admin/actors/5?strict=true", `{"name":"Janie"}`); w.Code != 409 || body["field"] != "name" {
		t.Fatalf("strict rename: %d %v", w.Code, body)
	}

	stored()
	e.Delete(uint(5)).Return(nil)
	wantAnswer(t, r, http.MethodDelete, "/admin/actors/5", "", 204, "")

	list := `{"data":` + mustJSON(t, []data.Actor{a}) + `}`
	d.scenes.EXPECT().GetByID(uint(8)).Return(&data.Scene{ID: 8}, nil).Times(2)
	e.GetSceneActors(uint(8)).Return([]data.Actor{a}, nil).Times(2)
	wantAnswer(t, r, http.MethodGet, "/scenes/8/actors", "", 200, list)
	e.SetSceneActors(uint(8), []uint{5}).Return(nil)
	d.scenes.EXPECT().UpdateActors(uint(8), []string{"Jane"}).Return(errTestDB) // only logged
	wantAnswer(t, r, http.MethodPut, "/scenes/8/actors", `{"actor_ids":[5]}`, 200, list)

	e.FindByNameOrAlias([]string{"x"}, uint(0)).Return(nil, errTestDB)
	wantAnswer(t, r, http.MethodGet, "/actors/resolve?name=x", "", 500, `{"error":"failed to resolve actor: db down","code":"INTERNAL_ERROR"}`)
	wantAnswer(t, r, http.MethodGet, "/actors/resolve", "", 400, `{"error":"name is required","code":"VALIDATION_ERROR"}`)

	byUUID(a, 1)
	e.GetByUUID(testUUIDB).Return(nil, gorm.ErrRecordNotFound)
	wantAnswer(t, r, http.MethodPost, "/actors/"+testUUIDA+"/merge", `{"source_uuid":"`+testUUIDB+`"}`, 404, `{"error":"Actor not found"}`)
	byUUID(a, 1)
	byUUID(a, 1)
	wantAnswer(t, r, http.MethodGet, "/actors/"+testUUIDA+"/merge-preview?source_uuid="+testUUIDA, "", 400,
		`{"error":"cannot merge an actor into itself","code":"VALIDATION_ERROR"}`)
	byUUID(a, 1)
	byUUID(b, 2)
	stored()
	e.GetByID(uint(6)).Return(&b, nil)
	e.GetMergePreview(uint(5), uint(6)).Return(&data.ActorMergeStats{Scenes: 4}, nil)
	target := a
	target.Aliases = []string{"Janie"}
	wantAnswer(t, r, http.MethodGet, "/actors/"+testUUIDA+"/merge-preview?source_uuid="+testUUIDB, "", 200,
		`{"aliases_added":["Janie"],"image_from_source":false,"likes":0,"ratings":0,"scenes":4,"shared_scenes":0,"source":`+
			mustJSON(t, b)+`,"target":`+mustJSON(t, target)+`}`)
}

func TestStudioEndpoints(t *testing.T) {
	r, d := newEntityTestRouter(t)
	a := data.Studio{ID: 5, UUID: uuid.MustParse(testUUIDA), Name: "Acme"}
	b := data.Studio{ID: 6, UUID: uuid.MustParse(testUUIDB), Name: "Acme Films"}
	e := d.studios.EXPECT()
	byUUID := func(x data.Studio, scenes int64) {
		e.GetByUUID(x.UUID.String()).Return(&x, nil)
		e.GetSceneCount(x.ID).Return(scenes, nil)
	}
	stored := func() { x := a; e.GetByID(uint(5)).Return(&x, nil) }

	e.Search("ac", 2, 100, "name_desc").Return([]data.StudioWithCount{{Studio: a, SceneCount: 3}}, int64(101), nil)
	wantAnswer(t, r, http.MethodGet, "/studios?q=ac&page=2&limit=500&sort=name_desc", "", 200,
		`{"data":[{"id":5,"uuid":"`+testUUIDA+`","name":"Acme","aliases":[],"short_name":"","logo":"","scene_count":3}],"limit":100,"page":2,"total":101}`)

	byUUID(a, 3)
	wantAnswer(t, r, http.MethodGet, "/studios/"+testUUIDA, "", 200, mustJSON(t, data.StudioWithCount{Studio: a, SceneCount: 3}))
	e.GetByUUID(testUUIDA).Return(&a, nil)
	e.GetSceneCount(uint(5)).Return(int64(9), errTestDB)
	wantAnswer(t, r, http.MethodGet, "/studios/"+testUUIDA, "", 200, mustJSON(t, data.StudioWithCount{Studio: a}))

	byUUID(a, 0)
	stored()
	e.GetStudioScenes(uint(5), 1, 20).Return([]data.Scene{}, int64(0), nil)
	wantAnswer(t, r, http.MethodGet, "/studios/"+testUUIDA+"/scenes?page=0&limit=-3", "", 200, `{"data":[],"limit":20,"page":1,"total":0}`)
	byUUID(a, 0)
	e.GetByID(uint(5)).Return(nil, gorm.ErrRecordNotFound)
	wantAnswer(t, r, http.MethodGet, "/studios/"+testUUIDA+"/scenes", "", 500, `{"error":"Failed to get studio scenes"}`)

	var saved data.Studio
	save := func(x *data.Studio) error { saved = *x; return nil }
	e.Create(gomock.Any()).DoAndReturn(save)
	w, _ := doAliasRequest(t, r, http.MethodPost, "/admin/studios", `{"name":"New","short_name":"N","url":"https://n.example","rating":4.5,"porndb_id":"p1","parent_id":3,"logo":"/l.png"}`)
	if w.Code != 201 || w.Body.String() != mustJSON(t, saved) {
		t.Fatalf("create: %d %s", w.Code, w.Body.String())
	}
	if saved.ShortName != "N" || saved.URL != "https://n.example" || *saved.Rating != 4.5 || saved.PornDBID != "p1" || *saved.ParentID != 3 || saved.Logo != "/l.png" {
		t.Fatalf("created %+v", saved)
	}
	e.Create(gomock.Any()).Return(errTestDB)
	wantAnswer(t, r, http.MethodPost, "/admin/studios", `{"name":"New"}`, 500, `{"error":"Failed to create studio"}`)

	stored()
	e.Update(gomock.Any()).DoAndReturn(save)
	w, _ = doAliasRequest(t, r, http.MethodPut, "/admin/studios/5", `{"description":"d","favicon":"/f.png","poster":"/p.png","network_id":4}`)
	if w.Code != 200 || w.Body.String() != mustJSON(t, saved) {
		t.Fatalf("update: %d %s", w.Code, w.Body.String())
	}
	if saved.Description != "d" || saved.Favicon != "/f.png" || saved.Poster != "/p.png" || *saved.NetworkID != 4 || saved.Name != "Acme" {
		t.Fatalf("updated %+v", saved)
	}
	stored()
	wantAnswer(t, r, http.MethodPut, "/admin/studios/5", `{"name":""}`, 400, `{"error":"studio name is required"}`)
	stored()
	e.FindByNameOrAlias([]string{"Acme Films"}, uint(5)).Return([]data.Studio{b}, nil)
	if w, body := doAliasRequest(t, r, http.MethodPut, "/admin/studios/5?strict=1", `{"name":"Acme Films"}`); w.Code != 409 || body["field"] != "name" {
		t.Fatalf("strict rename: %d %v", w.Code, body)
	}

	stored()
	e.Delete(uint(5)).Return(nil)
	wantAnswer(t, r, http.MethodDelete, "/admin/studios/5", "", 204, "")

	d.scenes.EXPECT().GetByID(uint(8)).Return(&data.Scene{ID: 8}, nil).Times(3)
	e.GetSceneStudio(uint(8)).Return(nil, nil)
	wantAnswer(t, r, http.MethodGet, "/scenes/8/studio", "", 200, `{"data":null}`)
	five := uint(5)
	stored()
	e.SetSceneStudio(uint(8), &five).Return(nil)
	wantAnswer(t, r, http.MethodPut, "/scenes/8/studio", `{"studio_id":5}`, 200, `{"data":`+mustJSON(t, a)+`}`)
	e.SetSceneStudio(uint(8), nil).Return(nil)
	wantAnswer(t, r, http.MethodPut, "/scenes/8/studio", `{"studio_id":null}`, 200, `{"data":null}`)

	e.FindByNameOrAlias([]string{"x"}, uint(0)).Return(nil, errTestDB)
	wantAnswer(t, r, http.MethodGet, "/studios/resolve?name=x", "", 500, `{"error":"failed to resolve studio: db down","code":"INTERNAL_ERROR"}`)
	e.FindByNameOrAlias([]string{"x"}, uint(0)).Return(nil, nil)
	wantAnswer(t, r, http.MethodGet, "/studios/resolve?name=x", "", 404, `{"error":"Studio not found"}`)

	byUUID(a, 1)
	e.GetByUUID(testUUIDB).Return(nil, gorm.ErrRecordNotFound)
	wantAnswer(t, r, http.MethodPost, "/studios/"+testUUIDA+"/merge", `{"source_uuid":"`+testUUIDB+`"}`, 404, `{"error":"Studio not found"}`)
	byUUID(a, 1)
	byUUID(a, 1)
	wantAnswer(t, r, http.MethodGet, "/studios/"+testUUIDA+"/merge-preview?source_uuid="+testUUIDA, "", 400,
		`{"error":"cannot merge a studio into itself","code":"VALIDATION_ERROR"}`)
	byUUID(a, 1)
	byUUID(b, 2)
	stored()
	e.GetByID(uint(6)).Return(&b, nil)
	e.GetMergePreview(uint(5), uint(6)).Return(&data.StudioMergeStats{Scenes: 4}, nil)
	target := a
	target.Aliases = []string{"Acme Films"}
	wantAnswer(t, r, http.MethodGet, "/studios/"+testUUIDA+"/merge-preview?source_uuid="+testUUIDB, "", 200,
		`{"aliases_added":["Acme Films"],"child_studios":0,"likes":0,"logo_from_source":false,"ratings":0,"scenes":4,"source":`+
			mustJSON(t, b)+`,"target":`+mustJSON(t, target)+`}`)
}

func uploadRequest(t *testing.T, r *gin.Engine, path, field, filename string, size int) *httptest.ResponseRecorder {
	t.Helper()
	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	part, err := mw.CreateFormFile(field, filename)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := part.Write(bytes.Repeat([]byte("x"), size)); err != nil {
		t.Fatal(err)
	}
	if err := mw.Close(); err != nil {
		t.Fatal(err)
	}
	req := httptest.NewRequest(http.MethodPost, path, &buf)
	req.Header.Set("Content-Type", mw.FormDataContentType())
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	return w
}

func TestActorImageAndStudioLogoUploads(t *testing.T) {
	for _, e := range []struct {
		name, path, field, required, updateErr, notFound, url string
		get                                                   func(entityTestDeps, error)
		update                                                func(entityTestDeps, error, *string)
	}{
		{"actor", "/admin/actors/5/image", "image", "Image file is required", "Failed to update actor image", "Actor not found", "/actor-images/",
			func(d entityTestDeps, err error) { d.actors.EXPECT().GetByID(uint(5)).Return(&data.Actor{ID: 5}, err) },
			func(d entityTestDeps, err error, got *string) {
				d.actors.EXPECT().Update(gomock.Any()).DoAndReturn(func(a *data.Actor) error { *got = a.ImageURL; return err })
			}},
		{"studio", "/admin/studios/5/logo", "logo", "Logo file is required", "Failed to update studio logo", "Studio not found", "/studio-logos/",
			func(d entityTestDeps, err error) {
				d.studios.EXPECT().GetByID(uint(5)).Return(&data.Studio{ID: 5}, err)
			},
			func(d entityTestDeps, err error, got *string) {
				d.studios.EXPECT().Update(gomock.Any()).DoAndReturn(func(s *data.Studio) error { *got = s.Logo; return err })
			}},
	} {
		t.Run(e.name, func(t *testing.T) {
			r, d := newEntityTestRouter(t)
			check := func(w *httptest.ResponseRecorder, status int, msg string) {
				t.Helper()
				if want := `{"error":"` + msg + `"}`; w.Code != status || w.Body.String() != want {
					t.Errorf("got %d %s, want %d %s", w.Code, w.Body.String(), status, want)
				}
			}
			files := func() int {
				entries, _ := os.ReadDir(d.dir)
				return len(entries)
			}
			check(uploadRequest(t, r, e.path, "other", "a.png", 3), 400, e.required)
			check(uploadRequest(t, r, e.path, e.field, "a.png", 10*1024*1024+1), 400, "File size must be less than 10MB")
			check(uploadRequest(t, r, e.path, e.field, "a.svg", 3), 400, "Invalid image extension. Allowed: jpg, jpeg, png, webp, gif")
			if files() != 0 {
				t.Fatal("a refused upload was stored")
			}

			// The stored file goes when the entity cannot be updated
			e.get(d, gorm.ErrRecordNotFound)
			check(uploadRequest(t, r, e.path, e.field, "a.png", 3), 404, e.notFound)
			var url string
			e.get(d, nil)
			e.update(d, errTestDB, &url)
			check(uploadRequest(t, r, e.path, e.field, "a.png", 3), 500, e.updateErr)
			if files() != 0 {
				t.Fatal("the file of a failed upload was kept")
			}

			e.get(d, nil)
			e.update(d, nil, &url)
			w := uploadRequest(t, r, e.path, e.field, "A.JPEG", 3)
			if w.Code != 200 || !regexp.MustCompile(`^`+e.url+`[0-9a-f-]{36}\.jpeg$`).MatchString(url) || !strings.Contains(w.Body.String(), url) {
				t.Fatalf("upload: %d %s (url %q)", w.Code, w.Body.String(), url)
			}
			content, err := os.ReadFile(filepath.Join(d.dir, filepath.Base(url)))
			if err != nil || string(content) != "xxx" {
				t.Fatalf("stored file: %q %v", content, err)
			}
		})
	}
}
