package gaytorrents

import (
	"bytes"
	"encoding/xml"
	"fmt"
	"net/url"
	"path"
	"regexp"
	"strconv"
	"strings"
	"time"

	"goonhub/internal/infrastructure/trackers"

	"github.com/PuerkitoBio/goquery"
)

// Categories of the site (the "type" parameter of the list).
var Categories = func() []trackers.Category {
	porn := []string{"Amateur", "Anal", "Asian", "Bareback", "Bears", "Bisexual", "Black-Men", "Chubs", "Clips",
		"Cross-Generation", "DVD-R", "Fetish", "Group-Sex", "HD-Movies", "Hunks", "Images", "Interracial", "Jocks",
		"Latino", "Mature", "Member", "MiddleEast", "Military", "Muscle", "Oral-Sex", "Solo", "Transsexual", "Twinks",
		"Vintage", "Wrestling"}
	nonporn := []string{"Anime", "Applications", "Asian-BL", "Comedy", "Comics", "Coming-Out", "Documentary", "Drama",
		"DVD-R", "Gay-Movies", "Misc", "Short-Film", "Softcore", "Thriller", "TV-Episode"}
	out := []trackers.Category{{ID: "porn", Name: "Porn"}, {ID: "nonporn", Name: "NonPorn"}}
	for _, c := range porn {
		out = append(out, trackers.Category{ID: "porn/" + c, Name: c, Parent: "porn"})
	}
	for _, c := range nonporn {
		out = append(out, trackers.Category{ID: "nonporn/" + c, Name: c, Parent: "nonporn"})
	}
	return out
}()

// siteZone is the time zone of the dates of the site (EET, as Jackett reads them).
var siteZone = time.FixedZone("EET", 2*3600)

func query(href, key string) string {
	u, err := url.Parse(strings.TrimSpace(href))
	if err != nil {
		return ""
	}
	return u.Query().Get(key)
}

func abs(src string) string {
	src = strings.TrimSpace(src)
	switch {
	case src == "":
		return ""
	case strings.HasPrefix(src, "//"):
		return "https:" + src
	case strings.HasPrefix(src, "http://"), strings.HasPrefix(src, "https://"):
		return src
	case strings.HasPrefix(src, "/"):
		return BaseURL + src
	}
	return BaseURL + "/" + src
}

var flPrefixRe = regexp.MustCompile(`^\s*\[(F?FL)\]\s*`)

// parseDate reads "11:41 10-Dec-2026".
func parseDate(s string) time.Time {
	s = strings.TrimSpace(s)
	for _, layout := range []string{"15:04 02-Jan-2006", "15:04 2-Jan-2006", "02-Jan-2006 15:04", "02-01-2006 15:04", "15:04 02-01-2006"} {
		if t, err := time.ParseInLocation(layout, s, siteZone); err == nil {
			return t.UTC()
		}
	}
	return time.Time{}
}

func pick(row *goquery.Selection, sels ...string) *goquery.Selection {
	for _, sel := range sels {
		if s := row.Find(sel).First(); s.Length() > 0 {
			return s
		}
	}
	return row.Find("__none__")
}

// parseRow reads one ul.Torrent-List of the list (or of a search result).
func parseRow(row *goquery.Selection) (trackers.Torrent, bool) {
	link := row.Find(`a[href*="torrentdetails.php"]`).First()
	if link.Length() == 0 {
		return trackers.Torrent{}, false
	}
	t := trackers.Torrent{ExternalID: query(link.AttrOr("href", ""), "torrentid")}
	if t.ExternalID == "" {
		return trackers.Torrent{}, false
	}
	title := strings.TrimSpace(link.Text())
	if m := flPrefixRe.FindStringSubmatch(title); m != nil {
		t.Freeleech = true
		title = strings.TrimSpace(title[len(m[0]):])
	}
	t.Title = title
	if fl := pick(row, "li.Torrent-List-FL"); fl.Length() > 0 && (fl.Find("img").Length() > 0 || strings.Contains(strings.ToUpper(fl.Text()), "FL")) {
		t.Freeleech = true
	}
	if a := row.Find(`a[href*="torrentslist.php?type="], a[href*="torrentslist.php?type"]`).First(); a.Length() > 0 {
		t.Category = query(a.AttrOr("href", ""), "type")
		t.CategoryName = path.Base(t.Category)
	}
	t.Size = trackers.ParseSize(pick(row, "li.Torrent-List-Size", "li.TorrentList3").Text())
	t.Seeders = trackers.ParseInt(pick(row, "li.Torrent-List-Seeds", "li.TorrentList6").Text())
	t.Leechers = trackers.ParseInt(pick(row, "li.Torrent-List-Peers", "li.TorrentList7").Text())
	t.AddedAt = parseDate(pick(row, "li.Torrent-List-Date", "li.TorrentList8").Text())
	up := strings.TrimSpace(pick(row, "li.Torrent-List-UL-ns a", "li.Torrent-List-UL a").Text())
	if up != "" && !strings.HasPrefix(up, "Private") {
		t.Uploader = up
	}
	t.Dead = t.Seeders == 0
	return t, true
}

var lastPageRe = regexp.MustCompile(`[?&]page=(\d+)`)

// ParseList reads torrentslist.php: the rows and the number of the last page.
func ParseList(body []byte) ([]trackers.Torrent, int, error) {
	doc, err := goquery.NewDocumentFromReader(bytes.NewReader(body))
	if err != nil {
		return nil, 0, fmt.Errorf("%w: unreadable list", trackers.ErrUnexpected)
	}
	var rows []trackers.Torrent
	seen := map[string]bool{}
	doc.Find("ul.Torrent-List").Each(func(_ int, ul *goquery.Selection) {
		if t, ok := parseRow(ul); ok && !seen[t.ExternalID] {
			seen[t.ExternalID] = true
			rows = append(rows, t)
		}
	})
	last := 1
	doc.Find(`a[href*="torrentslist.php"]`).Each(func(_ int, a *goquery.Selection) {
		if m := lastPageRe.FindStringSubmatch(a.AttrOr("href", "")); m != nil {
			if n, _ := strconv.Atoi(m[1]); n > last {
				last = n
			}
		}
	})
	if len(rows) == 0 && doc.Find("ul.isuser").Length() == 0 {
		return nil, 0, trackers.ErrSignedOut
	}
	return rows, last, nil
}

type searchXML struct {
	Torrents []struct {
		Data string `xml:"torrentdata"`
	} `xml:"torrent"`
	Count string `xml:"torrentcount"`
	Max   string `xml:"maxtorrents"`
}

// ParseSearchXML reads the AJAX search: rows, total count, page size.
func ParseSearchXML(body []byte) ([]trackers.Torrent, int, int, error) {
	var sx searchXML
	if err := xml.Unmarshal(body, &sx); err != nil {
		if trackers.LooksLikeHTML(body) {
			return nil, 0, 0, trackers.ErrSignedOut
		}
		return nil, 0, 0, fmt.Errorf("%w: unreadable search answer", trackers.ErrUnexpected)
	}
	var rows []trackers.Torrent
	seen := map[string]bool{}
	for _, it := range sx.Torrents {
		doc, err := goquery.NewDocumentFromReader(strings.NewReader(it.Data))
		if err != nil {
			continue
		}
		doc.Find("ul.Torrent-List").Each(func(_ int, ul *goquery.Selection) {
			if t, ok := parseRow(ul); ok && !seen[t.ExternalID] {
				seen[t.ExternalID] = true
				rows = append(rows, t)
			}
		})
	}
	total, _ := strconv.Atoi(strings.TrimSpace(sx.Count))
	per, _ := strconv.Atoi(strings.TrimSpace(sx.Max))
	return rows, total, per, nil
}

// ParseDetails reads torrentdetails.php.
func ParseDetails(body []byte) (*trackers.Details, error) {
	doc, err := goquery.NewDocumentFromReader(bytes.NewReader(body))
	if err != nil {
		return nil, fmt.Errorf("%w: unreadable details", trackers.ErrUnexpected)
	}
	facts := doc.Find("dl.userinfo_extra").First()
	title := strings.TrimSpace(doc.Find("h2#file_name").First().Text())
	if facts.Length() == 0 && title == "" {
		return nil, trackers.ErrNotFound
	}
	d := &trackers.Details{Torrent: trackers.Torrent{Title: title, TagsKnown: true, Extra: map[string]string{}}}
	if m := flPrefixRe.FindStringSubmatch(d.Title); m != nil {
		d.Freeleech = true
		d.Title = strings.TrimSpace(d.Title[len(m[0]):])
	}
	facts.Find("dt").Each(func(_ int, dt *goquery.Selection) {
		key := strings.ToLower(strings.TrimSpace(dt.Text()))
		dd := dt.NextFiltered("dd")
		val := trackers.CleanText(dd.Text())
		switch key {
		case "uploaded":
			d.AddedAt = parseDate(val)
		case "upped by":
			if val != "" && !strings.HasPrefix(val, "Private") {
				d.Uploader = val
			}
		case "seeders":
			d.Seeders = trackers.ParseInt(val)
		case "leechers":
			d.Leechers = trackers.ParseInt(val)
		case "complete":
			d.Snatched = trackers.ParseInt(val)
		case "freeleech":
			d.Freeleech = d.Freeleech || strings.EqualFold(val, "yes")
		case "tags":
			var tags []string
			dd.Find("a").Each(func(_ int, a *goquery.Selection) { tags = append(tags, a.Text()) })
			if len(tags) == 0 && val != "" && !strings.EqualFold(val, "n/a") {
				tags = strings.Split(val, ",")
			}
			d.Tags = trackers.UniqueTags(tags)
		case "infourl":
			if href := dd.Find("a").AttrOr("href", ""); strings.HasPrefix(href, "http") {
				d.Extra["info_url"] = trackers.Truncate(href, 500)
			}
		case "size":
			d.Size = trackers.ParseSize(val)
		case "resolution", "bitrate":
			if val != "" && !strings.EqualFold(val, "n/a") {
				d.Extra[key] = trackers.Truncate(val, 60)
			}
		case "health":
			if val != "" {
				d.Extra["health"] = trackers.Truncate(val, 20)
			}
		case "category":
			if a := dd.Find("a").First(); a.Length() > 0 {
				d.Category = query(a.AttrOr("href", ""), "type")
				d.CategoryName = path.Base(d.Category)
			}
		}
	})
	d.Dead = d.Seeders == 0
	doc.Find("#displayimages a").Each(func(_ int, a *goquery.Selection) {
		full := abs(a.AttrOr("href", ""))
		img := a.Find("img").First()
		thumb := abs(img.AttrOr("src", img.AttrOr("data-src", "")))
		if full == "" && thumb == "" {
			return
		}
		if thumb == "" {
			thumb = full
		}
		if full == "" {
			full = thumb
		}
		d.Images = append(d.Images, trackers.Image{Thumb: thumb, Full: full})
	})
	if desc := doc.Find("#description").First(); desc.Length() > 0 {
		if h, err := desc.Html(); err == nil {
			d.Description = trackers.Truncate(trackers.PlainText(h), 20000)
		}
	}
	if len(d.Extra) == 0 {
		d.Extra = nil
	}
	return d, nil
}

// ParseFiles reads GT_torrents/getfiles.php (rows: icon, size, file name).
func ParseFiles(body []byte) ([]trackers.File, error) {
	doc, err := goquery.NewDocumentFromReader(bytes.NewReader(body))
	if err != nil {
		return nil, fmt.Errorf("%w: unreadable file list", trackers.ErrUnexpected)
	}
	var files []trackers.File
	doc.Find("tr").Each(func(_ int, tr *goquery.Selection) {
		sizeCell := tr.Find("td.filesize").First()
		if sizeCell.Length() == 0 {
			return
		}
		sizeText := strings.TrimSpace(sizeCell.Text())
		if strings.EqualFold(sizeText, "size") {
			return
		}
		name := strings.TrimSpace(sizeCell.NextAll().Filter("td").First().Text())
		if name == "" {
			return
		}
		files = append(files, trackers.File{Path: name, Size: trackers.ParseSize(sizeText)})
	})
	return files, nil
}
