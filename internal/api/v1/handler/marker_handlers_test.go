package handler

import (
	"net/http"
	"testing"

	"goonhub/internal/config"
	"goonhub/internal/core"
	"goonhub/internal/data"
	"goonhub/internal/mocks"

	"github.com/gin-gonic/gin"
	"go.uber.org/mock/gomock"
	"go.uber.org/zap"
	"gorm.io/gorm"
)

func newMarkerTestRouter(t *testing.T, signedIn bool) (*gin.Engine, markerLabelTestDeps) {
	t.Helper()
	ctrl := gomock.NewController(t)
	d := markerLabelTestDeps{
		markers: mocks.NewMockMarkerRepository(ctrl),
		labels:  mocks.NewMockMarkerLabelRepository(ctrl),
		scenes:  mocks.NewMockSceneRepository(ctrl),
		tags:    mocks.NewMockTagRepository(ctrl),
	}
	cfg := &config.Config{}
	cfg.Processing.MarkerThumbnailDir = t.TempDir()
	h := NewMarkerHandler(core.NewMarkerService(d.markers, d.labels, d.scenes, d.tags, cfg, zap.NewNop()), 100)
	h.SetLabelService(core.NewMarkerLabelService(d.labels, d.tags, zap.NewNop()))
	r := signedInRouter(signedIn)
	r.GET("/scenes/:id/markers", h.ListMarkers)
	r.POST("/scenes/:id/markers", h.CreateMarker)
	r.PUT("/scenes/:id/markers/:markerID", h.UpdateMarker)
	r.DELETE("/scenes/:id/markers/:markerID", h.DeleteMarker)
	r.GET("/markers", h.ListLabelGroups)
	r.GET("/markers/labels", h.ListLabelSuggestions)
	r.GET("/markers/by-label", h.ListMarkersByLabel)
	r.GET("/markers/all", h.ListAllMarkers)
	r.GET("/markers/label-tags", h.GetLabelTags)
	r.PUT("/markers/label-tags", h.SetLabelTags)
	r.GET("/markers/:markerID/tags", h.GetMarkerTags)
	r.PUT("/markers/:markerID/tags", h.SetMarkerTags)
	r.POST("/markers/:markerID/tags", h.AddMarkerTags)
	return r, d
}

func TestMarkerEndpoints_InvalidRequests(t *testing.T) {
	anonymous, _ := newMarkerTestRouter(t, false)
	r, d := newMarkerTestRouter(t, true)

	const badScene, badMarker, badBody = `{"error":"Invalid scene ID"}`, `{"error":"Invalid marker ID"}`, `{"error":"Invalid request body"}`
	for _, ep := range []struct{ method, path, want string }{
		{http.MethodGet, "/scenes/x/markers", badScene},
		{http.MethodPost, "/scenes/x/markers", badScene},
		{http.MethodPut, "/scenes/x/markers/y", badMarker},
		{http.MethodDelete, "/scenes/x/markers/y", badMarker},
		{http.MethodGet, "/markers/y/tags", badMarker},
		{http.MethodPut, "/markers/y/tags", badMarker},
		{http.MethodPost, "/markers/y/tags", badMarker},
		{http.MethodGet, "/markers/by-label", `{"error":"label query parameter is required"}`},
		{http.MethodPost, "/scenes/1/markers", badBody},
		{http.MethodPut, "/scenes/1/markers/2", badBody},
		{http.MethodPut, "/markers/2/tags", badBody},
		{http.MethodPost, "/markers/2/tags", badBody},
	} {
		wantAnswer(t, anonymous, ep.method, ep.path, "", 401, `{"error":"authentication required","code":"UNAUTHORIZED"}`)
		wantAnswer(t, r, ep.method, ep.path, "[", 400, ep.want)
	}
	for _, path := range []string{"/markers", "/markers/labels", "/markers/all"} {
		wantAnswer(t, anonymous, http.MethodGet, path, "", 401, `{"error":"authentication required","code":"UNAUTHORIZED"}`)
	}
	for _, method := range []string{http.MethodGet, http.MethodPut} {
		wantAnswer(t, r, method, "/markers/label-tags?label=%20", `{}`, 400, `{"error":"label query parameter is required"}`)
	}
	wantAnswer(t, r, http.MethodPut, "/markers/label-tags?label=a", `[`, 400, badBody)

	// Endpoints on one marker: unknown, failed read, and somebody else's
	for _, ep := range []struct{ method, path string }{
		{http.MethodPut, "/scenes/1/markers/2"}, {http.MethodDelete, "/scenes/1/markers/2"},
		{http.MethodGet, "/markers/2/tags"}, {http.MethodPut, "/markers/2/tags"}, {http.MethodPost, "/markers/2/tags"},
	} {
		d.markers.EXPECT().GetByID(uint(2)).Return(nil, gorm.ErrRecordNotFound)
		wantAnswer(t, r, ep.method, ep.path, `{"tag_ids":[]}`, 404, `{"error":"marker not found","code":"NOT_FOUND"}`)
		d.markers.EXPECT().GetByID(uint(2)).Return(nil, errTestDB)
		wantAnswer(t, r, ep.method, ep.path, `{"tag_ids":[]}`, 500, `{"error":"failed to get marker: db down","code":"INTERNAL_ERROR"}`)
		d.markers.EXPECT().GetByID(uint(2)).Return(&data.UserSceneMarker{ID: 2, UserID: 5}, nil)
		wantAnswer(t, r, ep.method, ep.path, `{"tag_ids":[]}`, 403, `{"error":"you do not own this marker","code":"FORBIDDEN"}`)
	}
	d.scenes.EXPECT().GetByID(uint(1)).Return(nil, gorm.ErrRecordNotFound).Times(2)
	wantAnswer(t, r, http.MethodGet, "/scenes/1/markers", "", 404, `{"error":"scene not found","code":"NOT_FOUND"}`)
	wantAnswer(t, r, http.MethodPost, "/scenes/1/markers", `{"timestamp":3}`, 404, `{"error":"scene not found","code":"NOT_FOUND"}`)
}

func TestMarkerTagEndpoints(t *testing.T) {
	r, d := newMarkerTestRouter(t, true)
	e := d.markers.EXPECT()
	e.GetByID(uint(2)).Return(&data.UserSceneMarker{ID: 2, UserID: 1}, nil).AnyTimes()
	tags := []data.MarkerTagInfo{{ID: 4, Name: "Kiss", Color: "#FFFFFF"}}
	list := `{"tags":` + mustJSON(t, tags) + `}`

	e.GetMarkerTags(uint(2)).Return(nil, nil)
	wantAnswer(t, r, http.MethodGet, "/markers/2/tags", "", 200, `{"tags":[]}`)
	e.GetMarkerTags(uint(2)).Return(nil, errTestDB)
	wantAnswer(t, r, http.MethodGet, "/markers/2/tags", "", 500, `{"error":"failed to get marker tags: db down","code":"INTERNAL_ERROR"}`)

	for _, c := range []struct {
		method, failure string
		write           func(ids []uint, err error)
	}{
		{http.MethodPut, "failed to set marker tags", func(ids []uint, err error) { e.SetMarkerTags(uint(2), ids).Return(err) }},
		{http.MethodPost, "failed to add marker tags", func(ids []uint, err error) { e.AddMarkerTags(uint(2), ids).Return(err) }},
	} {
		d.tags.EXPECT().GetByIDs([]uint{4, 9}).Return([]data.Tag{{ID: 4}}, nil)
		wantAnswer(t, r, c.method, "/markers/2/tags", `{"tag_ids":[4,9]}`, 400, `{"error":"one or more tags do not exist","code":"VALIDATION_ERROR"}`)
		d.tags.EXPECT().GetByIDs([]uint{4}).Return(nil, errTestDB)
		wantAnswer(t, r, c.method, "/markers/2/tags", `{"tag_ids":[4]}`, 500, `{"error":"failed to validate tags: db down","code":"INTERNAL_ERROR"}`)

		d.tags.EXPECT().GetByIDs([]uint{4}).Return([]data.Tag{{ID: 4}}, nil).Times(3)
		c.write([]uint{4}, errTestDB)
		wantAnswer(t, r, c.method, "/markers/2/tags", `{"tag_ids":[4]}`, 500, `{"error":"`+c.failure+`: db down","code":"INTERNAL_ERROR"}`)
		c.write([]uint{4}, nil)
		e.GetMarkerTags(uint(2)).Return(tags, nil)
		wantAnswer(t, r, c.method, "/markers/2/tags", `{"tag_ids":[4]}`, 200, list)
		c.write([]uint{4}, nil)
		e.GetMarkerTags(uint(2)).Return(nil, errTestDB)
		wantAnswer(t, r, c.method, "/markers/2/tags", `{"tag_ids":[4]}`, 500, `{"error":"failed to get marker tags: db down","code":"INTERNAL_ERROR"}`)
		// No tag to check: written as is
		c.write([]uint{}, nil)
		e.GetMarkerTags(uint(2)).Return(nil, nil)
		wantAnswer(t, r, c.method, "/markers/2/tags", `{"tag_ids":[]}`, 200, `{"tags":[]}`)
	}
}

func TestMarkerListEndpoints(t *testing.T) {
	r, d := newMarkerTestRouter(t, true)
	e := d.markers.EXPECT()
	marker := data.UserSceneMarker{ID: 2, UserID: 1, SceneID: 7, Timestamp: 3}

	d.scenes.EXPECT().GetByID(uint(7)).Return(&data.Scene{ID: 7}, nil).Times(2)
	e.GetByUserAndScene(uint(1), uint(7)).Return([]data.UserSceneMarker{marker}, nil)
	e.GetMarkerTagsMultiple([]uint{2}).Return(nil, errTestDB) // listed without tags
	wantAnswer(t, r, http.MethodGet, "/scenes/7/markers", "", 200,
		`{"markers":`+mustJSON(t, []data.MarkerWithTags{{UserSceneMarker: marker, Tags: []data.MarkerTagInfo{}}})+`}`)
	e.GetByUserAndScene(uint(1), uint(7)).Return(nil, errTestDB)
	wantAnswer(t, r, http.MethodGet, "/scenes/7/markers", "", 500, `{"error":"failed to list markers: db down","code":"INTERNAL_ERROR"}`)

	e.GetLabelSuggestionsForUser(uint(1), maxMarkerLabelSuggestions).Return([]data.MarkerLabelSuggestion{}, nil)
	wantAnswer(t, r, http.MethodGet, "/markers/labels", "", 200, `{"labels":[]}`)
	e.GetLabelSuggestionsForUser(uint(1), maxMarkerLabelSuggestions).Return(nil, errTestDB)
	wantAnswer(t, r, http.MethodGet, "/markers/labels", "", 500, `{"error":"failed to get label suggestions: db down","code":"INTERNAL_ERROR"}`)

	// Each listing has its default sort; the page is clamped to 1..100 items
	const empty = `{"data":[],"pagination":{"page":2,"limit":100,"total_items":0,"total_pages":0}}`
	const failed = `","code":"INTERNAL_ERROR"}`
	e.GetLabelGroupsForUser(uint(1), 100, 100, data.MarkerListOptions{SortBy: "count_desc"}).Return(nil, int64(0), nil)
	wantAnswer(t, r, http.MethodGet, "/markers?page=2&limit=500", "", 200, empty)
	e.GetLabelGroupsForUser(uint(1), 0, 20, data.MarkerListOptions{SortBy: "count_desc"}).Return(nil, int64(0), errTestDB)
	wantAnswer(t, r, http.MethodGet, "/markers?page=0&limit=0&sort=nope", "", 500, `{"error":"failed to get label groups: db down`+failed)
	e.GetMarkersByLabelForUser(uint(1), "Kiss", 100, 100, data.MarkerListOptions{RangesOnly: true}).Return(nil, int64(0), nil)
	wantAnswer(t, r, http.MethodGet, "/markers/by-label?label=Kiss&page=2&limit=500&ranges_only=true", "", 200, empty)
	e.GetMarkersByLabelForUser(uint(1), "Kiss", 0, 20, data.MarkerListOptions{}).Return(nil, int64(0), errTestDB)
	wantAnswer(t, r, http.MethodGet, "/markers/by-label?label=Kiss", "", 500, `{"error":"failed to get markers by label: db down`+failed)
	e.GetAllMarkersForUser(uint(1), 100, 100, data.MarkerListOptions{SortBy: "label_asc"}).Return(nil, int64(0), nil)
	wantAnswer(t, r, http.MethodGet, "/markers/all?page=2&limit=500", "", 200, empty)
	e.GetAllMarkersForUser(uint(1), 0, 20, data.MarkerListOptions{SortBy: "recent"}).Return(nil, int64(0), errTestDB)
	wantAnswer(t, r, http.MethodGet, "/markers/all?sort=recent", "", 500, `{"error":"failed to get all markers: db down`+failed)
}

func TestDeleteMarkerEndpoint(t *testing.T) {
	r, d := newMarkerTestRouter(t, true)
	d.markers.EXPECT().GetByID(uint(2)).Return(&data.UserSceneMarker{ID: 2, UserID: 1}, nil).Times(2)
	d.markers.EXPECT().Delete(uint(2)).Return(errTestDB)
	wantAnswer(t, r, http.MethodDelete, "/scenes/7/markers/2", "", 500, `{"error":"failed to delete marker: db down","code":"INTERNAL_ERROR"}`)
	d.markers.EXPECT().Delete(uint(2)).Return(nil)
	wantAnswer(t, r, http.MethodDelete, "/scenes/7/markers/2", "", 204, "")
}
