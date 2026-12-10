// Package gaytor reads gaytor.rent (formerly GayTorrent.ru). Its login form has a captcha
// (Cloudflare Turnstile): accounts give the cookies and the User-Agent of a signed-in browser.
// The list comes from the JSON search API of the site (/api/v1/search/view, keyset cursor,
// newest first, view "modern" = 50 rows with description and pictures); the tags are only on the
// details page. Downloads count against a daily quota tied to the ratio: the crawl never
// downloads.
package gaytor

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"

	"goonhub/internal/infrastructure/trackers"

	"github.com/PuerkitoBio/goquery"
)

// ID of the driver.
const ID = "gaytor"

// BaseURL of the site.
const BaseURL = "https://www.gaytor.rent"

// Driver reads gaytor.rent.
type Driver struct{}

// New creates the driver.
func New() *Driver { return &Driver{} }

// Info implements trackers.Driver.
func (d *Driver) Info() trackers.DriverInfo {
	return trackers.DriverInfo{
		ID:         ID,
		Name:       "gaytor.rent",
		BaseURL:    BaseURL,
		Auth:       []trackers.AuthKind{trackers.AuthCookie},
		TagsInList: false,
		Categories: Categories,
		Notes: []string{
			"The login form has a captcha: sign in with a browser (keep me signed in: 1 year), then paste its cookies and its User-Agent.",
			"The session is tied to the browser and to the connection: sign in with a browser profile used only for GoonHub, through the same connection as this account (proxy or direct). Cookies used from elsewhere are refused and that session is signed out everywhere.",
			"Downloading a .torrent counts against the daily quota of the account (tied to the ratio). Indexing never downloads.",
			"Tags are only on the details page: they are read for new torrents, and for older ones when \"Details\" is \"All\".",
			"Torrents hidden by the content filter of the account are not listed.",
		},
		ImageHosts: []string{"gaytor.rent"},
	}
}

// Login implements trackers.Driver: cookie accounts have nothing to do.
func (d *Driver) Login(ctx context.Context, s *trackers.Session) error {
	return trackers.ErrSignedOut
}

// DetailsURL implements trackers.Driver.
func (d *Driver) DetailsURL(id string) string {
	return BaseURL + "/details.php?id=" + url.QueryEscape(id)
}

func signedOut(resp *trackers.Response) bool {
	if resp == nil {
		return false
	}
	if strings.Contains(resp.FinalPath, "login.php") {
		return true
	}
	head := resp.Body[:min(len(resp.Body), 4096)]
	return bytes.Contains(head, []byte("<title>Connexion</title>")) || bytes.Contains(head, []byte("<title>Login</title>"))
}

var privatePageRe = regexp.MustCompile(`^(.+?)'s private page`)

// Verify implements trackers.Driver (reads my.php).
func (d *Driver) Verify(ctx context.Context, s *trackers.Session) (*trackers.AccountStatus, error) {
	resp, err := s.Get(ctx, "my.php", nil, nil)
	if err != nil {
		return nil, err
	}
	if signedOut(resp) || resp.Status == http.StatusForbidden || resp.Status == http.StatusUnauthorized {
		return nil, trackers.ErrSignedOut
	}
	doc, err := goquery.NewDocumentFromReader(bytes.NewReader(resp.Body))
	if err != nil {
		return nil, trackers.ErrUnexpected
	}
	if doc.Find(`a[href$="logout.php"], a[href*="/logout.php"]`).Length() == 0 && doc.Find(`meta[name="dc-uid"]`).Length() == 0 {
		return nil, trackers.ErrSignedOut
	}
	st := &trackers.AccountStatus{Facts: map[string]string{}}
	if m := privatePageRe.FindStringSubmatch(strings.TrimSpace(doc.Find("title").First().Text())); m != nil {
		st.Username = m[1]
	}
	for _, f := range []struct{ sel, key string }{{"#activeseed", "seeding"}, {"#activeleech", "leeching"}, {"#bonus", "bonus"}} {
		if v := strings.TrimSpace(doc.Find(f.sel).First().Text()); v != "" {
			st.Facts[f.key] = trackers.Truncate(v, 40)
		}
	}
	return st, nil
}

type searchResponse struct {
	OK    bool `json:"ok"`
	Error *struct {
		Code    string `json:"code"`
		Message string `json:"message"`
	} `json:"error"`
	Data struct {
		HTML       string `json:"html"`
		Total      int    `json:"total"`
		TotalPages int    `json:"total_pages"`
		HasMore    bool   `json:"has_more"`
		CursorNext string `json:"cursor_next"`
	} `json:"data"`
}

// List implements trackers.Driver: newest first, keyset cursor (stable while torrents are
// added). Oldest is not needed (the cursor is stable) and ignored.
func (d *Driver) List(ctx context.Context, s *trackers.Session, req trackers.ListRequest) (*trackers.Page, error) {
	q := url.Values{}
	q.Set("search", req.Query)
	q.Set("incldead", "1")
	q.Set("inname", "1")
	q.Set("view", "modern")
	if req.Cursor != "" {
		q.Set("cursor", req.Cursor)
	} else {
		q.Set("page", "0")
	}
	headers := map[string]string{"Accept": "application/json", "Referer": BaseURL + "/search.php", "X-Requested-With": "XMLHttpRequest"}
	resp, err := s.Get(ctx, "api/v1/search/view", q, headers)
	if err != nil && !errors.Is(err, trackers.ErrNotFound) {
		return nil, err
	}
	if signedOut(resp) || resp.Status == http.StatusUnauthorized || resp.Status == http.StatusForbidden {
		return nil, trackers.ErrSignedOut
	}
	if trackers.LooksLikeHTML(resp.Body) {
		return nil, trackers.ErrSignedOut
	}
	var sr searchResponse
	if err := json.Unmarshal(resp.Body, &sr); err != nil {
		return nil, fmt.Errorf("%w: search answer is not JSON", trackers.ErrUnexpected)
	}
	if !sr.OK {
		if sr.Error != nil && (sr.Error.Code == "unauthorized" || sr.Error.Code == "unauthenticated" || sr.Error.Code == "login_required") {
			return nil, trackers.ErrSignedOut
		}
		code := "error"
		if sr.Error != nil {
			code = sr.Error.Code
		}
		return nil, fmt.Errorf("%w: search failed (%s)", trackers.ErrUnexpected, trackers.Truncate(code, 40))
	}
	rows, err := ParseRows(sr.Data.HTML)
	if err != nil {
		return nil, err
	}
	page := &trackers.Page{Torrents: rows, Total: sr.Data.Total, HasMore: sr.Data.HasMore && sr.Data.CursorNext != ""}
	if page.HasMore {
		page.Next = sr.Data.CursorNext
	}
	return page, nil
}

// Details implements trackers.Driver.
func (d *Driver) Details(ctx context.Context, s *trackers.Session, id string) (*trackers.Details, error) {
	resp, err := s.Get(ctx, "details.php", url.Values{"id": {id}}, nil)
	if err != nil {
		return nil, err
	}
	if signedOut(resp) {
		return nil, trackers.ErrSignedOut
	}
	det, err := ParseDetails(resp.Body)
	if err != nil {
		return nil, err
	}
	det.ExternalID = id
	return det, nil
}

// Files implements trackers.Driver (the file list popup of the site).
func (d *Driver) Files(ctx context.Context, s *trackers.Session, id string) ([]trackers.File, error) {
	resp, err := s.Get(ctx, "api/v1/torrents/"+url.PathEscape(id)+"/filelist", nil,
		map[string]string{"Accept": "text/html", "Referer": d.DetailsURL(id)})
	if err != nil {
		return nil, err
	}
	if signedOut(resp) || resp.Status == http.StatusUnauthorized || resp.Status == http.StatusForbidden {
		return nil, trackers.ErrSignedOut
	}
	return ParseFiles(resp.Body)
}

// Download implements trackers.Driver: /download.php/<id>/<title>.torrent.
func (d *Driver) Download(ctx context.Context, s *trackers.Session, id, title string) ([]byte, string, error) {
	name := safeName(title)
	if name == "" {
		name = "torrent"
	}
	resp, err := s.Do(ctx, trackers.Request{Path: "download.php/" + url.PathEscape(id) + "/" + url.PathEscape(name) + ".torrent",
		MaxBytes: trackers.MaxTorrentBytes, Headers: map[string]string{"Accept": "application/x-bittorrent,*/*", "Referer": d.DetailsURL(id)}})
	if err != nil {
		return nil, "", err
	}
	if signedOut(resp) {
		return nil, "", trackers.ErrSignedOut
	}
	if !trackers.IsTorrentFile(resp.Body) {
		low := bytes.ToLower(resp.Body)
		if bytes.Contains(low, []byte("rationator")) || bytes.Contains(low, []byte("download limit")) ||
			bytes.Contains(low, []byte("slots")) || bytes.Contains(low, []byte("quota")) {
			return nil, "", trackers.ErrQuota
		}
		return nil, "", fmt.Errorf("%w: the answer is not a .torrent", trackers.ErrUnexpected)
	}
	return resp.Body, name + ".torrent", nil
}

var unsafeNameRe = regexp.MustCompile(`[\\/:*?"<>|'\x00-\x1f]+`)

func safeName(s string) string {
	s = unsafeNameRe.ReplaceAllString(strings.TrimSpace(s), "")
	return trackers.Truncate(strings.TrimSpace(s), 180)
}

// parseTime reads the datetime attribute (UTC ISO 8601).
func parseTime(s string) time.Time {
	s = strings.TrimSpace(s)
	for _, layout := range []string{time.RFC3339, "2006-01-02T15:04:05", "2006-01-02 15:04:05"} {
		if t, err := time.Parse(layout, s); err == nil {
			return t.UTC()
		}
	}
	return time.Time{}
}
