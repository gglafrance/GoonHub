// Package trackers reads private torrent trackers with the user's own account: their torrent
// lists (to index them locally), their search (live mode), the details of a torrent (tags,
// description, images, files) and its .torrent file. Every tracker has a Driver; requests go
// through a Session (cookies, User-Agent, proxy, pacing). See docs/TRACKER_INDEX.md.
//
// The drivers only read: they never post, vote, thank, comment, change a preference of the
// account or hide a torrent. Listing never downloads a .torrent (trackers count downloads
// against a daily quota): only Download does, on an explicit user action.
package trackers

import (
	"context"
	"errors"
	"time"
)

// AuthKind is how a tracker account signs in.
type AuthKind string

const (
	// AuthCookie: the session cookies of a browser where the user signed in (and its
	// User-Agent). For trackers whose login form has a captcha.
	AuthCookie AuthKind = "cookie"
	// AuthCredentials: user name and password, GoonHub signs in itself (again when the
	// session ends).
	AuthCredentials AuthKind = "credentials"
)

// Category is a category of a tracker (Parent empty for a main category).
type Category struct {
	ID     string `json:"id"`
	Name   string `json:"name"`
	Parent string `json:"parent,omitempty"`
}

// DriverInfo describes a tracker.
type DriverInfo struct {
	ID      string     `json:"id"`
	Name    string     `json:"name"`
	BaseURL string     `json:"base_url"`
	Auth    []AuthKind `json:"auth"`
	// TagsInList is true when the list pages carry the tags (else they come with the details)
	TagsInList bool       `json:"tags_in_list"`
	Categories []Category `json:"categories"`
	// Notes are shown next to the account settings (download quota, inactivity rules...)
	Notes []string `json:"notes"`
	// ImageHosts are the hosts the image proxy may fetch for this tracker (suffix match)
	ImageHosts []string `json:"-"`
}

// Image is a picture of a torrent: a thumbnail and the full picture (either may be empty).
type Image struct {
	Thumb string `json:"thumb,omitempty"`
	Full  string `json:"full,omitempty"`
}

// File is a file of a torrent.
type File struct {
	Path string `json:"path"`
	Size int64  `json:"size"`
}

// Torrent is a torrent as a tracker lists it. Zero values mean unknown.
type Torrent struct {
	ExternalID string
	Title      string
	// Category is the id of the main category, CategoryName its name
	Category      string
	CategoryName  string
	Subcategories []string
	Tags          []string
	// TagsKnown is true when Tags is the full tag list (else the details will tell)
	TagsKnown   bool
	Description string
	Size        int64
	// SizeExact is true when Size is the exact byte count (not a rounded "1.50 GB")
	SizeExact bool
	FileCount int
	Seeders   int
	Leechers  int
	Snatched  int
	Uploader  string
	AddedAt   time.Time
	Freeleech bool
	Images    []Image
	// Extra holds tracker specific facts: studio, performers, resolution, imdb...
	Extra map[string]string
	// Dead is true when the tracker shows no seeder (kept: it may come back)
	Dead bool
}

// Details is everything the details page of a torrent tells (the files are read apart,
// Driver.Files).
type Details struct {
	Torrent
}

// ListRequest asks a page of the list. Cursor is opaque ("" = first page); Oldest lists from
// the oldest torrent (stable pages for a full crawl on trackers without keyset cursors); Query
// searches the tracker (live mode).
type ListRequest struct {
	Cursor string
	Oldest bool
	Query  string
}

// Page is a page of a list.
type Page struct {
	Torrents []Torrent
	// Next is the cursor of the next page ("" when HasMore is false)
	Next    string
	HasMore bool
	// Total is the number of torrents of the list when the tracker tells it (0 otherwise)
	Total int
}

// AccountStatus is what a signed-in check tells about the account.
type AccountStatus struct {
	Username string `json:"username"`
	// Facts are account figures the page shows (ratio, uploaded, bonus...)
	Facts map[string]string `json:"facts,omitempty"`
}

// Driver reads one tracker.
type Driver interface {
	Info() DriverInfo
	// Login signs in (credentials accounts); cookie accounts have nothing to do.
	Login(ctx context.Context, s *Session) error
	// Verify checks that the session is signed in.
	Verify(ctx context.Context, s *Session) (*AccountStatus, error)
	// List reads a page of the newest torrents (or of a search).
	List(ctx context.Context, s *Session, req ListRequest) (*Page, error)
	// Details reads the details page of a torrent.
	Details(ctx context.Context, s *Session, externalID string) (*Details, error)
	// Files reads the file list of a torrent.
	Files(ctx context.Context, s *Session, externalID string) ([]File, error)
	// Download fetches the .torrent file (may count against the account's download quota);
	// title is the torrent's title (some trackers put it in the download address).
	Download(ctx context.Context, s *Session, externalID, title string) (data []byte, filename string, err error)
	// DetailsURL is the address of the torrent on the tracker (for the "Open" link).
	DetailsURL(externalID string) string
}

// Errors of the drivers and of the session. The messages never contain a cookie, a password,
// a passkey or a full URL.
var (
	// ErrSignedOut: the tracker answered its login page (cookie expired, wrong password)
	ErrSignedOut = errors.New("the tracker session is not signed in")
	// ErrBadCredentials: the login form refused the user name or the password
	ErrBadCredentials = errors.New("the tracker refused the user name or the password")
	// ErrRateLimited: 429, or a page asking to slow down
	ErrRateLimited = errors.New("the tracker asks to slow down")
	// ErrUnreachable: connection, proxy, DNS or TLS failure, timeout, 5xx
	ErrUnreachable = errors.New("the tracker cannot be reached")
	// ErrNotFound: the torrent does not exist (anymore) or is hidden from the account
	ErrNotFound = errors.New("torrent not found on the tracker")
	// ErrQuota: the daily download quota of the account is used up
	ErrQuota = errors.New("the download quota of the account is used up")
	// ErrUnexpected: the page does not look like what the driver knows (layout changed)
	ErrUnexpected = errors.New("the tracker answered an unexpected page")
	// ErrUnsupported: the driver cannot do this (auth kind...)
	ErrUnsupported = errors.New("not supported by this tracker")
)
