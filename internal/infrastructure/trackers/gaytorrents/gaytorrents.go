// Package gaytorrents reads gay-torrents.net, a vBulletin forum with a torrent section. Accounts
// sign in with their user name and password (the vBulletin login form), or with the cookies of a
// signed-in browser. The crawl reads torrentslist.php (20 torrents a page plus the stickies,
// sorted by publication, oldest first for stable pages); the live search uses the AJAX search
// of the site. Tags, pictures and the full description come with the details page.
package gaytorrents

import (
	"bytes"
	"context"
	"crypto/md5"
	"encoding/hex"
	"fmt"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"

	"goonhub/internal/infrastructure/trackers"

	"github.com/PuerkitoBio/goquery"
)

// ID of the driver.
const ID = "gaytorrents"

// BaseURL of the site.
const BaseURL = "https://www.gay-torrents.net"

// Driver reads gay-torrents.net.
type Driver struct{}

// New creates the driver.
func New() *Driver { return &Driver{} }

// Info implements trackers.Driver.
func (d *Driver) Info() trackers.DriverInfo {
	return trackers.DriverInfo{
		ID:         ID,
		Name:       "gay-torrents.net",
		BaseURL:    BaseURL,
		Auth:       []trackers.AuthKind{trackers.AuthCredentials, trackers.AuthCookie},
		TagsInList: false,
		Categories: Categories,
		Notes: []string{
			"GoonHub signs in with the user name and the password, and again when the session ends.",
			"Tags and pictures are on the details page: they are read for new torrents, and for older ones when \"Details\" is \"All\".",
		},
		ImageHosts: []string{"gay-torrents.net"},
	}
}

// DetailsURL implements trackers.Driver.
func (d *Driver) DetailsURL(id string) string {
	return BaseURL + "/torrentdetails.php?torrentid=" + url.QueryEscape(id)
}

var notLoggedIn = []byte("You are not logged in")

func signedOut(resp *trackers.Response) bool {
	return resp != nil && (bytes.Contains(resp.Body, notLoggedIn) || strings.Contains(resp.FinalPath, "login.php"))
}

// Login implements trackers.Driver: the vBulletin login form.
func (d *Driver) Login(ctx context.Context, s *trackers.Session) error {
	user, pass := s.Username(), s.Password()
	if user == "" || pass == "" {
		return trackers.ErrSignedOut
	}
	// what the browser form sends: its script fills the md5 fields and empties the password
	// field (vbulletin_md5.js, md5hash(..., 1))
	md5utf := md5.Sum([]byte(pass))
	md5latin := md5utf
	if latin, ok := toLatin1(pass); ok {
		md5latin = md5.Sum(latin)
	}
	form := url.Values{
		"vb_login_username":        {user},
		"vb_login_password":        {""},
		"vb_login_md5password":     {hex.EncodeToString(md5latin[:])},
		"vb_login_md5password_utf": {hex.EncodeToString(md5utf[:])},
		"cookieuser":               {"1"},
		"s":                        {""},
		"securitytoken":            {"guest"},
		"do":                       {"login"},
		"url":                      {"/torrentslist.php"},
	}
	resp, err := s.Do(ctx, trackers.Request{Method: http.MethodPost, Path: "login.php", Query: url.Values{"do": {"login"}},
		Form: form, Headers: map[string]string{"Referer": BaseURL + "/forum.php", "Origin": BaseURL}})
	if err != nil {
		return err
	}
	low := bytes.ToLower(resp.Body)
	if bytes.Contains(low, []byte("invalid username or password")) || bytes.Contains(low, []byte("you have entered an invalid")) ||
		bytes.Contains(low, []byte("wrong username or password")) {
		return trackers.ErrBadCredentials
	}
	if bytes.Contains(low, []byte("login failures")) || bytes.Contains(low, []byte("strikes")) {
		return fmt.Errorf("%w: too many failed logins, wait 15 minutes", trackers.ErrBadCredentials)
	}
	// the cookie prefix is the forum's own ("ENvbb_" on this site)
	if s.HasCookieSuffix("userid") || bytes.Contains(low, []byte("thank you for logging in")) {
		return nil
	}
	return trackers.ErrBadCredentials
}

// toLatin1 encodes s in ISO-8859-1 (false when a rune does not fit).
func toLatin1(s string) ([]byte, bool) {
	out := make([]byte, 0, len(s))
	for _, r := range s {
		if r > 0xff {
			return nil, false
		}
		out = append(out, byte(r))
	}
	return out, true
}

// Verify implements trackers.Driver (the user menu of torrentslist.php).
func (d *Driver) Verify(ctx context.Context, s *trackers.Session) (*trackers.AccountStatus, error) {
	var st *trackers.AccountStatus
	err := s.WithLogin(ctx, func() error {
		resp, err := s.Get(ctx, "torrentslist.php", nil, nil)
		if err != nil {
			return err
		}
		if signedOut(resp) {
			return trackers.ErrSignedOut
		}
		doc, err := goquery.NewDocumentFromReader(bytes.NewReader(resp.Body))
		if err != nil {
			return trackers.ErrUnexpected
		}
		menu := doc.Find("ul.isuser")
		if menu.Length() == 0 {
			return trackers.ErrSignedOut
		}
		st = &trackers.AccountStatus{}
		st.Username = strings.TrimSpace(menu.Find("li.welcomelink a").First().Text())
		if st.Username == "" {
			st.Username = strings.TrimSpace(doc.Find(".welcomelink a").First().Text())
		}
		return nil
	})
	return st, err
}

// List implements trackers.Driver. Crawl: torrentslist.php (cursor = page number, 1-based);
// search (Query): the AJAX search (cursor = page number, 0-based).
func (d *Driver) List(ctx context.Context, s *trackers.Session, req trackers.ListRequest) (*trackers.Page, error) {
	if strings.TrimSpace(req.Query) != "" {
		return d.search(ctx, s, req)
	}
	page := 1
	if req.Cursor != "" {
		if n, err := strconv.Atoi(req.Cursor); err == nil && n > 0 {
			page = n
		}
	}
	order := "0"
	if req.Oldest {
		order = "1"
	}
	var out *trackers.Page
	err := s.WithLogin(ctx, func() error {
		resp, err := s.Get(ctx, "torrentslist.php", url.Values{"sort": {"0"}, "order": {order}, "page": {strconv.Itoa(page)}}, nil)
		if err != nil {
			return err
		}
		if signedOut(resp) {
			return trackers.ErrSignedOut
		}
		rows, last, err := ParseList(resp.Body)
		if err != nil {
			return err
		}
		out = &trackers.Page{Torrents: rows, Total: last * 20}
		if page < last {
			out.HasMore = true
			out.Next = strconv.Itoa(page + 1)
		}
		return nil
	})
	return out, err
}

var longWordRe = regexp.MustCompile(`(^|\s)(\w{4,})`)

// searchTerms is the AJAX search text: words of 4+ letters are required (+word), "with" breaks
// the search (Jackett does the same).
func searchTerms(q string) string {
	q = strings.TrimSpace(q)
	q = regexp.MustCompile(`(?i)\bwith\b`).ReplaceAllString(q, " ")
	return strings.Join(strings.Fields(longWordRe.ReplaceAllString(q, "$1+$2")), " ")
}

func (d *Driver) search(ctx context.Context, s *trackers.Session, req trackers.ListRequest) (*trackers.Page, error) {
	page := 0
	if req.Cursor != "" {
		if n, err := strconv.Atoi(req.Cursor); err == nil && n >= 0 {
			page = n
		}
	}
	var out *trackers.Page
	err := s.WithLogin(ctx, func() error {
		resp, err := s.Get(ctx, "GT_torrents/GT_ajax_search.php", url.Values{"filename": {searchTerms(req.Query)}, "page": {strconv.Itoa(page)}},
			map[string]string{"Accept": "text/xml,application/xml,*/*", "X-Requested-With": "XMLHttpRequest", "Referer": BaseURL + "/torrentslist.php"})
		if err != nil {
			return err
		}
		if signedOut(resp) {
			return trackers.ErrSignedOut
		}
		rows, total, perPage, err := ParseSearchXML(resp.Body)
		if err != nil {
			return err
		}
		out = &trackers.Page{Torrents: rows, Total: total}
		if perPage <= 0 {
			perPage = 20
		}
		if (page+1)*perPage < total && len(rows) > 0 {
			out.HasMore = true
			out.Next = strconv.Itoa(page + 1)
		}
		return nil
	})
	return out, err
}

// Details implements trackers.Driver (torrentdetails.php).
func (d *Driver) Details(ctx context.Context, s *trackers.Session, id string) (*trackers.Details, error) {
	var det *trackers.Details
	err := s.WithLogin(ctx, func() error {
		resp, err := s.Get(ctx, "torrentdetails.php", url.Values{"torrentid": {id}}, nil)
		if err != nil {
			return err
		}
		if signedOut(resp) {
			return trackers.ErrSignedOut
		}
		det, err = ParseDetails(resp.Body)
		return err
	})
	if err != nil {
		return nil, err
	}
	det.ExternalID = id
	return det, nil
}

// Files implements trackers.Driver (GT_torrents/getfiles.php).
func (d *Driver) Files(ctx context.Context, s *trackers.Session, id string) ([]trackers.File, error) {
	var files []trackers.File
	err := s.WithLogin(ctx, func() error {
		resp, err := s.Get(ctx, "GT_torrents/getfiles.php", url.Values{"id": {id}}, map[string]string{"Referer": d.DetailsURL(id)})
		if err != nil {
			return err
		}
		if signedOut(resp) {
			return trackers.ErrSignedOut
		}
		files, err = ParseFiles(resp.Body)
		return err
	})
	return files, err
}

// Download implements trackers.Driver (torrentdetails.php?do=download).
func (d *Driver) Download(ctx context.Context, s *trackers.Session, id, title string) ([]byte, string, error) {
	var data []byte
	var name string
	err := s.WithLogin(ctx, func() error {
		resp, err := s.Do(ctx, trackers.Request{Path: "torrentdetails.php", Query: url.Values{"torrentid": {id}, "do": {"download"}},
			MaxBytes: trackers.MaxTorrentBytes, Headers: map[string]string{"Accept": "application/x-bittorrent,*/*", "Referer": d.DetailsURL(id)}})
		if err != nil {
			return err
		}
		if signedOut(resp) {
			return trackers.ErrSignedOut
		}
		if !trackers.IsTorrentFile(resp.Body) {
			return fmt.Errorf("%w: the answer is not a .torrent", trackers.ErrUnexpected)
		}
		data = resp.Body
		name = filenameFrom(resp.Header.Get("Content-Disposition"), title)
		return nil
	})
	return data, name, err
}

var dispositionRe = regexp.MustCompile(`(?i)filename\*?=(?:UTF-8'')?"?([^";]+)"?`)

func filenameFrom(disposition, title string) string {
	if m := dispositionRe.FindStringSubmatch(disposition); m != nil {
		if n, err := url.PathUnescape(m[1]); err == nil && strings.HasSuffix(strings.ToLower(n), ".torrent") {
			return n
		}
	}
	name := regexp.MustCompile(`[\\/:*?"<>|\x00-\x1f]+`).ReplaceAllString(strings.TrimSpace(title), "")
	if name == "" {
		name = "torrent"
	}
	return trackers.Truncate(name, 180) + ".torrent"
}
