package gaytorrents

import (
	"context"
	"crypto/md5"
	"encoding/hex"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync/atomic"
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

func TestParseList(t *testing.T) {
	rows, last, err := ParseList(fixture(t, "list.html"))
	if err != nil {
		t.Fatal(err)
	}
	if last != 9487 || len(rows) != 2 {
		t.Fatalf("last = %d rows = %d", last, len(rows))
	}
	a := rows[0]
	if a.ExternalID != "aaaa1111" || a.Title != "Sticky Studio - Old Scene.m4v" || !a.Freeleech || a.Category != "porn/Anal" || a.CategoryName != "Anal" {
		t.Fatalf("sticky = %+v", a)
	}
	if a.Seeders != 82 || a.Leechers != 1 || a.Uploader != "" || a.Size != 239725445 {
		t.Fatalf("sticky figures = %+v", a)
	}
	b := rows[1]
	if b.Uploader != "uploader1" || b.Freeleech || b.Size != 5336496865 || b.CategoryName != "Documentary" {
		t.Fatalf("row = %+v", b)
	}
	if !b.AddedAt.Equal(time.Date(2026, 12, 10, 9, 41, 0, 0, time.UTC)) {
		t.Fatalf("date = %v", b.AddedAt)
	}
}

func TestParseDetails(t *testing.T) {
	d, err := ParseDetails(fixture(t, "details.html"))
	if err != nil {
		t.Fatal(err)
	}
	if d.Title != "A Documentary (2026) USA" || strings.Join(d.Tags, ",") != "documentary,nonporn" || !d.TagsKnown {
		t.Fatalf("details = %+v", d)
	}
	if d.Seeders != 1 || d.Leechers != 4 || d.Snatched != 0 || d.Uploader != "uploader1" || d.Category != "nonporn/Documentary" {
		t.Fatalf("facts = %+v", d)
	}
	if d.Extra["info_url"] != "https://www.imdb.com/title/tt0000001" || d.Extra["resolution"] != "" || d.Extra["health"] != "0.2500" {
		t.Fatalf("extra = %v", d.Extra)
	}
	if len(d.Images) != 2 || d.Images[0].Thumb != "https://cdn.gay-torrents.net/TorrentsUpload/abc1_thumb.jpg" || d.Images[1].Thumb != d.Images[1].Full {
		t.Fatalf("images = %+v", d.Images)
	}
	if d.Description != "A Documentary (2026)\nUSA\nhttps://www.imdb.com/title/tt0000001\nDirected by Someone." {
		t.Fatalf("description = %q", d.Description)
	}
}

func TestParseFilesAndSearch(t *testing.T) {
	files, err := ParseFiles(fixture(t, "files.html"))
	if err != nil || len(files) != 2 || files[0].Path != "Movie.2026.1080p.mkv" || files[1].Size != 104550 {
		t.Fatalf("files = %+v %v", files, err)
	}
	rows, total, per, err := ParseSearchXML(fixture(t, "search.xml"))
	if err != nil || total != 45 || per != 20 || len(rows) != 1 || rows[0].Title != "Found Scene" || !rows[0].Freeleech {
		t.Fatalf("search = %+v %d %d %v", rows, total, per, err)
	}
}

func md5hex(s string) string {
	sum := md5.Sum([]byte(s))
	return hex.EncodeToString(sum[:])
}

func TestSearchTerms(t *testing.T) {
	if got := searchTerms("Sean Cody with Brandon raw"); got != "+Sean +Cody +Brandon raw" {
		t.Fatalf("terms = %q", got)
	}
}

// The session signs in with the credentials when the list answers "not logged in", then
// retries once.
func TestListSignsInAgain(t *testing.T) {
	var logins atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/login.php":
			_ = r.ParseForm()
			// md5("pw")
			if r.PostForm.Get("vb_login_username") != "user" || r.PostForm.Get("vb_login_md5password_utf") != md5hex("pw") || r.PostForm.Get("vb_login_password") != "" {
				_, _ = w.Write([]byte("You have entered an invalid username or password."))
				return
			}
			logins.Add(1)
			http.SetCookie(w, &http.Cookie{Name: "ENvbb_userid", Value: "1", Path: "/"})
			http.SetCookie(w, &http.Cookie{Name: "ENvbb_sessionhash", Value: "abc", Path: "/"})
			_, _ = w.Write([]byte("Thank you for logging in"))
		case "/torrentslist.php":
			if c, err := r.Cookie("ENvbb_sessionhash"); err != nil || c.Value != "abc" {
				_, _ = w.Write([]byte("<html>You are not logged in or you do not have permission</html>"))
				return
			}
			if r.URL.Query().Get("order") != "1" || r.URL.Query().Get("page") != "3" {
				t.Errorf("query = %s", r.URL.RawQuery)
			}
			_, _ = w.Write(fixture(t, "list.html"))
		}
	}))
	defer srv.Close()
	d := New()
	s, err := trackers.NewSession(trackers.SessionConfig{BaseURL: srv.URL, Username: "user", Password: "pw", Interval: time.Millisecond})
	if err != nil {
		t.Fatal(err)
	}
	s.Driver = d
	page, err := d.List(context.Background(), s, trackers.ListRequest{Cursor: "3", Oldest: true})
	if err != nil {
		t.Fatal(err)
	}
	if logins.Load() != 1 || len(page.Torrents) != 2 || page.Next != "4" || !page.HasMore {
		t.Fatalf("logins = %d page = %+v", logins.Load(), page)
	}
	if !strings.Contains(s.CookieHeader(), "ENvbb_sessionhash=abc") {
		t.Fatalf("cookies = %q", s.CookieHeader())
	}
	bad, _ := trackers.NewSession(trackers.SessionConfig{BaseURL: srv.URL, Username: "user", Password: "nope", Interval: time.Millisecond})
	bad.Driver = d
	if _, err := d.List(context.Background(), bad, trackers.ListRequest{}); !errors.Is(err, trackers.ErrBadCredentials) {
		t.Fatalf("bad credentials err = %v", err)
	}
}
