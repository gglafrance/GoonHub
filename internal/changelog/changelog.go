// Package changelog holds the "What's new" entries shown to the users after an update
// (docs/WHATS_NEW.md). The entries are YAML files under releases/, one file per release,
// embedded in the binary: they ship with the code that they describe.
package changelog

import (
	"bytes"
	"embed"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"path"
	"regexp"
	"sort"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"go.yaml.in/yaml/v3"
)

//go:embed releases/*.yaml
var embedded embed.FS

// Entry categories.
const (
	CategoryNew      = "new"
	CategoryImproved = "improved"
	CategoryFixed    = "fixed"
)

// Limits of the fields (characters).
const (
	MaxIDLength          = 64
	MaxTitleLength       = 100
	MaxDescriptionLength = 600
	MaxLinkLength        = 200
	MaxLinkLabelLength   = 40
	MaxIconLength        = 64
)

// DateLayout is the layout of a release date (YYYY-MM-DD).
const DateLayout = "2006-01-02"

var (
	idPattern         = regexp.MustCompile(`^[a-z0-9][a-z0-9-]*$`)
	permissionPattern = regexp.MustCompile(`^[a-z0-9_]+:[a-z0-9_]+$`)
	iconPattern       = regexp.MustCompile(`^heroicons:[a-z0-9]+(-[a-z0-9]+)*$`)
)

// Entry is one change of a release.
type Entry struct {
	// ID is unique across the whole changelog and never changes: the users' read state is
	// stored by ID
	ID       string `yaml:"id" json:"id"`
	Category string `yaml:"category" json:"category"`
	Title    string `yaml:"title" json:"title"`
	// Icon is an optional Heroicons name ("heroicons:play-circle") shown next to the entry;
	// the category icon is used without it
	Icon string `yaml:"icon" json:"icon,omitempty"`
	// Description is short text with the small markdown subset of the UI (bold, italic,
	// code, links, lists)
	Description string `yaml:"description" json:"description"`
	// Link is an app path ("/playlists", "/settings?tab=app") opened by the entry's button
	Link      string `yaml:"link" json:"link,omitempty"`
	LinkLabel string `yaml:"link_label" json:"link_label,omitempty"`
	// Permissions: the entry is only shown to users holding at least one of them (none: every
	// user). Use it for the features a user cannot use.
	Permissions []string `yaml:"permissions" json:"-"`
}

// Release is a group of entries shipped together.
type Release struct {
	ID    string `yaml:"id" json:"id"`
	Date  string `yaml:"date" json:"date"`
	Title string `yaml:"title" json:"title"`
	// History releases were written after the fact: they are listed on the What's new page
	// but never count as unread nor open the window
	History bool    `yaml:"history" json:"history"`
	Entries []Entry `yaml:"entries" json:"entries"`

	// day is Date parsed (midnight UTC)
	day time.Time
}

// Day returns the release date at midnight UTC.
func (r *Release) Day() time.Time { return r.day }

// Changelog is the parsed and validated list of releases, newest first.
type Changelog struct {
	Releases []Release
}

// Load parses the changelog embedded in the binary.
func Load() (*Changelog, error) {
	return Parse(embedded, "releases")
}

// Parse reads every *.yaml file of dir in fsys (one release per file) and validates them.
// Unknown keys, duplicate ids and invalid values are refused.
func Parse(fsys fs.FS, dir string) (*Changelog, error) {
	names, err := fs.Glob(fsys, path.Join(dir, "*.yaml"))
	if err != nil {
		return nil, fmt.Errorf("failed to list the changelog files: %w", err)
	}
	cl := &Changelog{}
	for _, name := range names {
		raw, err := fs.ReadFile(fsys, name)
		if err != nil {
			return nil, fmt.Errorf("failed to read %s: %w", name, err)
		}
		release, err := parseRelease(raw)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", path.Base(name), err)
		}
		cl.Releases = append(cl.Releases, *release)
	}
	if err := cl.validate(); err != nil {
		return nil, err
	}
	sort.SliceStable(cl.Releases, func(i, j int) bool {
		a, b := cl.Releases[i], cl.Releases[j]
		if !a.day.Equal(b.day) {
			return a.day.After(b.day)
		}
		return a.ID > b.ID
	})
	return cl, nil
}

func parseRelease(raw []byte) (*Release, error) {
	dec := yaml.NewDecoder(bytes.NewReader(raw))
	dec.KnownFields(true)
	var r Release
	if err := dec.Decode(&r); err != nil {
		if errors.Is(err, io.EOF) {
			return nil, errors.New("empty file")
		}
		return nil, fmt.Errorf("invalid YAML: %w", err)
	}
	var extra yaml.Node
	if err := dec.Decode(&extra); !errors.Is(err, io.EOF) {
		return nil, errors.New("one release per file (several YAML documents found)")
	}
	r.Title = strings.TrimSpace(r.Title)
	day, err := time.Parse(DateLayout, strings.TrimSpace(r.Date))
	if err != nil {
		return nil, fmt.Errorf("release %q: date %q is not YYYY-MM-DD", r.ID, r.Date)
	}
	r.Date = day.Format(DateLayout)
	r.day = day
	for i := range r.Entries {
		e := &r.Entries[i]
		e.Title = strings.TrimSpace(e.Title)
		e.Description = strings.TrimSpace(e.Description)
		e.Link = strings.TrimSpace(e.Link)
		e.LinkLabel = strings.TrimSpace(e.LinkLabel)
		e.Icon = strings.TrimSpace(e.Icon)
		if e.Category == "" {
			e.Category = CategoryNew
		}
	}
	return &r, nil
}

func (cl *Changelog) validate() error {
	releaseIDs := map[string]bool{}
	entryIDs := map[string]string{}
	for _, r := range cl.Releases {
		if err := checkID(r.ID); err != nil {
			return fmt.Errorf("release %q: %w", r.ID, err)
		}
		if releaseIDs[r.ID] {
			return fmt.Errorf("release %q: duplicate release id", r.ID)
		}
		releaseIDs[r.ID] = true
		if err := checkText(r.Title, MaxTitleLength, false); err != nil {
			return fmt.Errorf("release %q: title: %w", r.ID, err)
		}
		if len(r.Entries) == 0 {
			return fmt.Errorf("release %q: no entries", r.ID)
		}
		for _, e := range r.Entries {
			if err := checkEntry(e); err != nil {
				return fmt.Errorf("release %q, entry %q: %w", r.ID, e.ID, err)
			}
			if other, dup := entryIDs[e.ID]; dup {
				return fmt.Errorf("release %q, entry %q: id already used in release %q", r.ID, e.ID, other)
			}
			entryIDs[e.ID] = r.ID
		}
	}
	return nil
}

func checkEntry(e Entry) error {
	if err := checkID(e.ID); err != nil {
		return err
	}
	switch e.Category {
	case CategoryNew, CategoryImproved, CategoryFixed:
	default:
		return fmt.Errorf("category %q is not new, improved or fixed", e.Category)
	}
	if err := checkText(e.Title, MaxTitleLength, false); err != nil {
		return fmt.Errorf("title: %w", err)
	}
	if err := checkText(e.Description, MaxDescriptionLength, true); err != nil {
		return fmt.Errorf("description: %w", err)
	}
	if e.Icon != "" && (len(e.Icon) > MaxIconLength || !iconPattern.MatchString(e.Icon)) {
		return fmt.Errorf("icon %q is not a heroicons name like heroicons:play-circle", e.Icon)
	}
	if e.Link != "" {
		if !IsAppPath(e.Link) || utf8.RuneCountInString(e.Link) > MaxLinkLength {
			return fmt.Errorf("link %q must be an app path starting with a single / (at most %d characters)", e.Link, MaxLinkLength)
		}
		if err := checkText(e.LinkLabel, MaxLinkLabelLength, false); err != nil {
			return fmt.Errorf("link_label: %w", err)
		}
	} else if e.LinkLabel != "" {
		return errors.New("link_label without a link")
	}
	for _, p := range e.Permissions {
		if !permissionPattern.MatchString(p) {
			return fmt.Errorf("permission %q is not a permission name", p)
		}
	}
	return nil
}

// IsAppPath reports whether a link is a path of the app ("/x", not "//host" nor a URL).
func IsAppPath(link string) bool {
	return strings.HasPrefix(link, "/") && !strings.HasPrefix(link, "//") && !strings.ContainsAny(link, " \\\t\r\n")
}

func checkID(id string) error {
	if !idPattern.MatchString(id) || len(id) > MaxIDLength {
		return fmt.Errorf("id must match %s (at most %d characters)", idPattern, MaxIDLength)
	}
	return nil
}

// checkText refuses empty text, text over max characters and control characters (newlines
// and tabs allowed when multiline).
func checkText(s string, max int, multiline bool) error {
	if s == "" {
		return errors.New("required")
	}
	if n := utf8.RuneCountInString(s); n > max {
		return fmt.Errorf("%d characters, at most %d", n, max)
	}
	for _, r := range s {
		if unicode.IsControl(r) && !(multiline && (r == '\n' || r == '\t')) {
			return fmt.Errorf("control character %U", r)
		}
	}
	return nil
}

// Permissions returns every permission named by the entries (sorted, unique).
func (cl *Changelog) Permissions() []string {
	set := map[string]bool{}
	for _, r := range cl.Releases {
		for _, e := range r.Entries {
			for _, p := range e.Permissions {
				set[p] = true
			}
		}
	}
	out := make([]string, 0, len(set))
	for p := range set {
		out = append(out, p)
	}
	sort.Strings(out)
	return out
}

// Visible reports whether a user holding the permissions (has) may see the entry.
func (e Entry) Visible(has func(string) bool) bool {
	if len(e.Permissions) == 0 {
		return true
	}
	for _, p := range e.Permissions {
		if has(p) {
			return true
		}
	}
	return false
}
