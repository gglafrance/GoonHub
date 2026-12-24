package handler

import (
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
)

func TestMarkerListOptionsQueryAndLiveOnly(t *testing.T) {
	gin.SetMode(gin.TestMode)
	c, _ := gin.CreateTestContext(httptest.NewRecorder())
	c.Request = httptest.NewRequest("GET", "/markers/all?q=+Kiss+&live_only=true&labels=a,,b&sort=recent", nil)

	opts := markerListOptions(c, "label_asc")
	if opts.Query != "Kiss" {
		t.Fatalf("query: got %q", opts.Query)
	}
	if !opts.LiveScenesOnly {
		t.Fatal("live_only=true not read")
	}
	if opts.SortBy != "recent" || len(opts.Labels) != 2 {
		t.Fatalf("unexpected options: %+v", opts)
	}

	c, _ = gin.CreateTestContext(httptest.NewRecorder())
	c.Request = httptest.NewRequest("GET", "/markers/all", nil)
	opts = markerListOptions(c, "label_asc")
	if opts.Query != "" || opts.LiveScenesOnly || opts.SortBy != "label_asc" {
		t.Fatalf("defaults: %+v", opts)
	}
}

func TestMarkerListOptionsIDs(t *testing.T) {
	gin.SetMode(gin.TestMode)
	c, _ := gin.CreateTestContext(httptest.NewRecorder())
	c.Request = httptest.NewRequest("GET", "/markers/all?ids=5,,x,0,7,5,-3,9", nil)
	opts := markerListOptions(c, "label_asc")
	if len(opts.IDs) != 3 || opts.IDs[0] != 5 || opts.IDs[1] != 7 || opts.IDs[2] != 9 {
		t.Fatalf("ids: got %v, want [5 7 9]", opts.IDs)
	}

	c, _ = gin.CreateTestContext(httptest.NewRecorder())
	c.Request = httptest.NewRequest("GET", "/markers/all", nil)
	if opts = markerListOptions(c, "label_asc"); opts.IDs != nil {
		t.Fatalf("no ids: got %v", opts.IDs)
	}
}

func TestSplitQueryIDsCapped(t *testing.T) {
	if got := splitQueryIDs("1,2,3,4", 2); len(got) != 2 || got[0] != 1 || got[1] != 2 {
		t.Fatalf("cap: got %v", got)
	}
}
