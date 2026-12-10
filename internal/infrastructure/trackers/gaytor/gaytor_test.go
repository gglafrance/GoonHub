package gaytor

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"goonhub/internal/infrastructure/trackers"
)

func fixture(t *testing.T, name string) []byte {
	t.Helper()
	b, err := os.ReadFile("testdata/" + name)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func newSession(t *testing.T, srv *httptest.Server, cookies string) *trackers.Session {
	t.Helper()
	s, err := trackers.NewSession(trackers.SessionConfig{BaseURL: srv.URL, Cookies: cookies, Interval: time.Millisecond, InteractiveGap: time.Millisecond})
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func TestListParsesTheModernRows(t *testing.T) {
	var gotQuery, gotCookie string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/v1/search/view" {
			http.NotFound(w, r)
			return
		}
		gotQuery = r.URL.RawQuery
		gotCookie = r.Header.Get("Cookie")
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write(fixture(t, "search_modern.json"))
	}))
	defer srv.Close()
	page, err := New().List(context.Background(), newSession(t, srv, "uid=1; pass=secret"), trackers.ListRequest{Cursor: "added:x|id:y"})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(gotQuery, "view=modern") || !strings.Contains(gotQuery, "cursor=added") || strings.Contains(gotQuery, "setview") {
		t.Fatalf("query = %s", gotQuery)
	}
	if !strings.Contains(gotCookie, "uid=1") || !strings.Contains(gotCookie, "pass=secret") {
		t.Fatalf("cookies not sent: %q", gotCookie)
	}
	if page.Total != 700432 || !page.HasMore || page.Next != "added:2026-12-09 20:11:03|id:Zz9" || len(page.Torrents) != 2 {
		t.Fatalf("page = %+v", page)
	}
	a := page.Torrents[0]
	if a.ExternalID != "AbC_def-123" || a.Title != "Sample Studio - Sample Scene - 720p" || a.Category != "12" || a.CategoryName != "Hunks" {
		t.Fatalf("row = %+v", a)
	}
	if len(a.Subcategories) != 2 || a.Subcategories[0] != "Oral-Sex" || a.Subcategories[1] != "Bareback" {
		t.Fatalf("subcategories = %v", a.Subcategories)
	}
	if len(a.Images) != 2 || a.Images[0].Thumb != BaseURL+"/ti/2026/50/1001.jpg" || a.Images[0].Full != BaseURL+"/ti/2026/50/1002.jpg" {
		t.Fatalf("images = %+v", a.Images)
	}
	if a.Size != 1610612736 || a.FileCount != 1 || a.Snatched != 3 || a.Seeders != 2 || a.Leechers != 0 || a.Dead || a.Freeleech {
		t.Fatalf("figures = %+v", a)
	}
	if !a.AddedAt.Equal(time.Date(2026, 12, 10, 10, 50, 27, 0, time.UTC)) {
		t.Fatalf("added = %v", a.AddedAt)
	}
	if !strings.HasPrefix(a.Description, "A sample description.") || strings.Contains(a.Description, "[color") || strings.Contains(a.Description, "Description for") {
		t.Fatalf("description = %q", a.Description)
	}
	if a.Extra["studio"] != "Sample Studio" || a.Extra["starring"] != "Actor One, Actor Two" {
		t.Fatalf("extra = %v", a.Extra)
	}
	b := page.Torrents[1]
	if b.ExternalID != "Zz9" || b.Seeders != 0 || b.Leechers != 4 || !b.Dead || !b.Freeleech || b.Size != 734527488 {
		t.Fatalf("second = %+v", b)
	}
}

func TestListSignedOut(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(r.URL.Path, "/login.php") {
			_, _ = w.Write([]byte("<html><head><title>Connexion</title></head><body><form><input type=password></form></body></html>"))
			return
		}
		http.Redirect(w, r, "/login.php?returnto=x", http.StatusFound)
	}))
	defer srv.Close()
	_, err := New().List(context.Background(), newSession(t, srv, ""), trackers.ListRequest{})
	if !errors.Is(err, trackers.ErrSignedOut) {
		t.Fatalf("err = %v", err)
	}
}

func TestParseDetails(t *testing.T) {
	d, err := ParseDetails(fixture(t, "details.html"))
	if err != nil {
		t.Fatal(err)
	}
	if d.Title != "Sample Studio - Sample Scene - 720p" || d.Category != "12" || d.CategoryName != "Hunks" {
		t.Fatalf("details = %+v", d)
	}
	if strings.Join(d.Tags, ",") != "720p,bareback,muscular" || !d.TagsKnown {
		t.Fatalf("tags = %v", d.Tags)
	}
	if d.Size != 1612924116 || !d.SizeExact || d.FileCount != 1 || d.Snatched != 1 || d.Seeders != 2 || d.Leechers != 0 {
		t.Fatalf("figures = %+v", d)
	}
	if d.Uploader != "" || len(d.Subcategories) != 2 {
		t.Fatalf("uploader/subcats = %q %v", d.Uploader, d.Subcategories)
	}
	if len(d.Images) != 2 || d.Images[0].Full != BaseURL+"/ti/2026/50/1002.jpg" || d.Images[1].Thumb != BaseURL+"/ti/2026/50/1003.jpg" ||
		d.Images[1].Full != "https://static.gaytor.rent/ti/2026/50/1004.jpg" {
		t.Fatalf("images = %+v", d.Images)
	}
	if !strings.Contains(d.Description, "Running Time: 1h 30min\nStudio: Sample Studio") || d.Extra["studio"] != "Sample Studio" {
		t.Fatalf("description = %q extra = %v", d.Description, d.Extra)
	}
}

func TestParseFiles(t *testing.T) {
	files, err := ParseFiles(fixture(t, "filelist.html"))
	if err != nil {
		t.Fatal(err)
	}
	if len(files) != 2 || files[0].Path != "Sample Scene - 720p.mp4" || files[0].Size != 1612924116 || files[1].Size != 1229 {
		t.Fatalf("files = %+v", files)
	}
}

func TestDownload(t *testing.T) {
	torrent := []byte("d8:announce3:url4:infod4:name1:aee")
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case strings.HasPrefix(r.URL.Path, "/download.php/ok/"):
			_, _ = w.Write(torrent)
		default:
			_, _ = w.Write([]byte("<html><body>You have used all your download slots today, see the rationator.</body></html>"))
		}
	}))
	defer srv.Close()
	s := newSession(t, srv, "")
	data, name, err := New().Download(context.Background(), s, "ok", `A "title": with/slashes`)
	if err != nil || string(data) != string(torrent) || name != "A title withslashes.torrent" {
		t.Fatalf("download = %q %q %v", data, name, err)
	}
	if _, _, err := New().Download(context.Background(), s, "quota", "x"); !errors.Is(err, trackers.ErrQuota) {
		t.Fatalf("quota err = %v", err)
	}
}
