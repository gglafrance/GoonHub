package gaytor

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/url"
	"path"
	"regexp"
	"strings"

	"goonhub/internal/infrastructure/trackers"

	"github.com/PuerkitoBio/goquery"
)

// Categories of the site (main categories and subcategories share the ids).
var Categories = []trackers.Category{
	{ID: "69", Name: "AI"}, {ID: "62", Name: "Amateur"}, {ID: "29", Name: "Anal"}, {ID: "46", Name: "Anime Games"},
	{ID: "30", Name: "Asian"}, {ID: "43", Name: "Bareback"}, {ID: "19", Name: "BDSM"}, {ID: "17", Name: "Bears"},
	{ID: "59", Name: "Bisexual"}, {ID: "44", Name: "Black"}, {ID: "50", Name: "Books & Magazines"}, {ID: "9", Name: "Chubbies"},
	{ID: "7", Name: "Clips"}, {ID: "48", Name: "Comic & Yaoi"}, {ID: "5", Name: "Daddies / Sons"}, {ID: "67", Name: "Dildos"},
	{ID: "66", Name: "Fan Sites"}, {ID: "34", Name: "Fetish"}, {ID: "68", Name: "Fisting"}, {ID: "27", Name: "Grey / Older"},
	{ID: "32", Name: "Group-Sex"}, {ID: "63", Name: "Homemade"}, {ID: "12", Name: "Hunks"}, {ID: "33", Name: "Images"},
	{ID: "53", Name: "Interracial"}, {ID: "57", Name: "Jocks"}, {ID: "35", Name: "Latino"}, {ID: "36", Name: "Mature"},
	{ID: "58", Name: "Media Programs"}, {ID: "37", Name: "Member"}, {ID: "54", Name: "Middle Eastern"}, {ID: "38", Name: "Military"},
	{ID: "39", Name: "Oral-Sex"}, {ID: "64", Name: "Scat"}, {ID: "56", Name: "Softcore"}, {ID: "40", Name: "Solo"},
	{ID: "61", Name: "Straight older"}, {ID: "60", Name: "Straight younger"}, {ID: "45", Name: "Themed Movie"}, {ID: "47", Name: "Trans"},
	{ID: "70", Name: "Trans/FTM"}, {ID: "1", Name: "TV / Episodes"}, {ID: "41", Name: "Twinks"}, {ID: "42", Name: "Vintage"},
	{ID: "51", Name: "Voyeur"}, {ID: "65", Name: "Wrestling and Sports"}, {ID: "28", Name: "Youngblood"},
}

var categoryNames = func() map[string]string {
	m := make(map[string]string, len(Categories))
	for _, c := range Categories {
		m[c.ID] = c.Name
	}
	return m
}()

// CategoryName returns the name of a category id ("" when unknown).
func CategoryName(id string) string { return categoryNames[id] }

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

type hoverThumb struct {
	P    string `json:"p"`
	Full string `json:"full"`
}

func picURL(p string) string {
	if p == "" {
		return ""
	}
	if strings.HasPrefix(p, "/") || strings.HasPrefix(p, "http") {
		return abs(p)
	}
	return BaseURL + "/ti/" + strings.TrimPrefix(p, "/")
}

// ParseRows reads the rows of the "modern" view (the html of the search API).
func ParseRows(fragment string) ([]trackers.Torrent, error) {
	doc, err := goquery.NewDocumentFromReader(strings.NewReader("<table><tbody>" + fragment + "</tbody></table>"))
	if err != nil {
		return nil, fmt.Errorf("%w: unreadable list", trackers.ErrUnexpected)
	}
	var out []trackers.Torrent
	seen := map[string]bool{}
	doc.Find("tr").Each(func(_ int, row *goquery.Selection) {
		link := row.Find(`a.torrent_title[href*="details.php"]`).First()
		if link.Length() == 0 {
			link = row.Find(`a[href*="details.php?id="]`).Not(`[href*="toseeders"]`).Not(`[href*="todlers"]`).First()
		}
		if link.Length() == 0 {
			return
		}
		t := parseRow(row, link)
		if t.ExternalID == "" || seen[t.ExternalID] {
			return
		}
		seen[t.ExternalID] = true
		out = append(out, t)
	})
	if len(out) == 0 && strings.TrimSpace(fragment) != "" && !strings.Contains(fragment, "details.php") {
		// an empty search answers an empty list or a "nothing found" message, both without rows
		return nil, nil
	}
	return out, nil
}

var lineFactRe = regexp.MustCompile(`^([A-Z][A-Za-z ]{1,24}):\s*(.+)$`)

func parseRow(row, link *goquery.Selection) trackers.Torrent {
	href, _ := link.Attr("href")
	t := trackers.Torrent{ExternalID: query(href, "id"), Extra: map[string]string{}}
	t.Title = strings.TrimSpace(link.AttrOr("title", ""))
	if t.Title == "" {
		t.Title = strings.TrimSpace(link.Text())
	}
	// pictures: data-hover-thumbs of the title (thumb + full), else the thumbnails
	if raw, ok := link.Attr("data-hover-thumbs"); ok {
		var thumbs []hoverThumb
		if json.Unmarshal([]byte(raw), &thumbs) == nil {
			for _, th := range thumbs {
				img := trackers.Image{Thumb: picURL(th.P), Full: picURL(th.Full)}
				if img.Full == "" {
					img.Full = img.Thumb
				}
				if img.Thumb != "" || img.Full != "" {
					t.Images = append(t.Images, img)
				}
			}
		}
	}
	if len(t.Images) == 0 {
		row.Find("img.thumbnailimage").Each(func(_ int, img *goquery.Selection) {
			if src := abs(img.AttrOr("src", "")); src != "" {
				t.Images = append(t.Images, trackers.Image{Thumb: src, Full: src})
			}
		})
	}
	// category: the first category link of the row, subcategories in .browsesubcats
	row.Find(`a[href*="cat="]`).EachWithBreak(func(_ int, a *goquery.Selection) bool {
		if a.ParentsFiltered(".browsesubcats").Length() > 0 {
			return true
		}
		t.Category = query(a.AttrOr("href", ""), "cat")
		t.CategoryName = strings.TrimSpace(a.Find("img").AttrOr("alt", ""))
		return false
	})
	if t.CategoryName == "" {
		t.CategoryName = CategoryName(t.Category)
	}
	row.Find(`.browsesubcats a[href*="cat="]`).Each(func(_ int, a *goquery.Selection) {
		id := query(a.AttrOr("href", ""), "cat")
		name := CategoryName(id)
		if name == "" {
			name = subcatFromImage(a.Find("img").AttrOr("data-sc-img", a.Find("img").AttrOr("src", "")))
		}
		if name != "" && name != t.CategoryName {
			t.Subcategories = append(t.Subcategories, name)
		}
	})
	// description: the full BBCode when the row has it, else the visible text
	if full, ok := row.Find("span.dc-descr-more").Attr("data-descr-full"); ok {
		t.Description = descriptionFromFull(full)
	}
	if desc := row.Find("div.description_text").First(); desc.Length() > 0 {
		text := blockText(desc)
		if t.Description == "" {
			t.Description = text
		}
		for _, line := range strings.Split(text, "\n") {
			if m := lineFactRe.FindStringSubmatch(strings.TrimSpace(line)); m != nil && len(t.Extra) < 12 {
				key := strings.ToLower(strings.TrimSpace(m[1]))
				t.Extra[key] = trackers.Truncate(strings.TrimSpace(m[2]), 300)
			}
		}
	}
	t.Description = trackers.Truncate(t.Description, 20000)
	if dt, ok := row.Find("div.tadded time").Attr("datetime"); ok {
		t.AddedAt = parseTime(dt)
	}
	t.FileCount = trackers.ParseInt(row.Find("div.tfiles").First().Text())
	t.Size = trackers.ParseSize(row.Find("div.tsize").First().Text())
	t.Snatched = trackers.ParseInt(row.Find("div.ttimes").First().Text())
	t.Seeders, t.Leechers = peers(row)
	t.Dead = t.Seeders == 0
	text := strings.ToUpper(row.Text())
	t.Freeleech = strings.Contains(text, "FREELEECH")
	if len(t.Extra) == 0 {
		t.Extra = nil
	}
	return t
}

func peers(row *goquery.Selection) (seeders, leechers int) {
	if a := row.Find(`a[href*="toseeders=1"]`).First(); a.Length() > 0 {
		seeders = trackers.ParseInt(a.Text())
		// "<b><a>2</a> / 0</b>" or "<b><a>2</a> / <a todlers>3</a></b>"
		if l := row.Find(`a[href*="todlers=1"]`).First(); l.Length() > 0 {
			leechers = trackers.ParseInt(l.Text())
		} else if parts := strings.SplitN(a.Parent().Text(), "/", 2); len(parts) == 2 {
			leechers = trackers.ParseInt(parts[1])
		}
		return
	}
	if l := row.Find(`a[href*="todlers=1"]`).First(); l.Length() > 0 {
		leechers = trackers.ParseInt(l.Text())
	}
	return
}

var subcatImgRe = regexp.MustCompile(`cat_([a-z0-9_-]+)\.(?:jpg|png|gif|webp)$`)

func subcatFromImage(src string) string {
	m := subcatImgRe.FindStringSubmatch(strings.ToLower(path.Base(src)))
	if m == nil {
		return ""
	}
	return m[1]
}

// descriptionFromFull reads data-descr-full: 'Description for "title"<hr>' then BBCode.
func descriptionFromFull(full string) string {
	if i := strings.Index(strings.ToLower(full), "<hr>"); i >= 0 && i < 600 && strings.HasPrefix(strings.TrimSpace(full), "Description for") {
		full = full[i+4:]
	}
	return trackers.PlainText(full)
}

// blockText is the text of a block with its <br> as line breaks.
func blockText(sel *goquery.Selection) string {
	h, err := sel.Html()
	if err != nil {
		return trackers.CleanText(sel.Text())
	}
	return trackers.PlainText(h)
}

var exactBytesRe = regexp.MustCompile(`\(([0-9][0-9,.\s]*)\s*(?:bytes|B)\)`)

// ParseDetails reads details.php.
func ParseDetails(body []byte) (*trackers.Details, error) {
	doc, err := goquery.NewDocumentFromReader(bytes.NewReader(body))
	if err != nil {
		return nil, fmt.Errorf("%w: unreadable details", trackers.ErrUnexpected)
	}
	title := strings.TrimSpace(doc.Find(".dc-details-title-display").First().Text())
	if title == "" {
		title = strings.TrimSpace(doc.Find("h1.dc-details-title").First().Text())
	}
	info := doc.Find("table.dc-details-info-table")
	if title == "" && info.Length() == 0 {
		if doc.Find(`input[type="password"]`).Length() > 0 {
			return nil, trackers.ErrSignedOut
		}
		return nil, trackers.ErrNotFound
	}
	d := &trackers.Details{Torrent: trackers.Torrent{Title: title, TagsKnown: true, Extra: map[string]string{}}}
	if badge := doc.Find("a.dc-details-cat-badge").First(); badge.Length() > 0 {
		d.Category = query(badge.AttrOr("href", ""), "cat")
		d.CategoryName = strings.TrimSpace(badge.Find(".dc-details-cat-badge-label").Text())
		if d.CategoryName == "" {
			d.CategoryName = CategoryName(d.Category)
		}
	}
	doc.Find("a.dc-details-subcat-chip").Each(func(_ int, a *goquery.Selection) {
		if name := strings.TrimSpace(a.Text()); name != "" {
			d.Subcategories = append(d.Subcategories, name)
		}
	})
	var tags []string
	doc.Find(".dc-tagcloud .dc-tag-chip").Each(func(_ int, chip *goquery.Selection) {
		label := chip.Find(".dc-tag-chip-label").First()
		tag := strings.TrimSpace(label.Text())
		if tag == "" {
			tag = query(label.AttrOr("href", ""), "slug")
		}
		tags = append(tags, tag)
	})
	d.Tags = trackers.UniqueTags(tags)
	info.Find("tr").Each(func(_ int, tr *goquery.Selection) {
		key := strings.ToLower(strings.TrimSpace(tr.Find("th").First().Text()))
		val := trackers.CleanText(tr.Find("td").First().Text())
		switch {
		case strings.HasPrefix(key, "size"):
			if m := exactBytesRe.FindStringSubmatch(val); m != nil {
				d.Size = int64(trackers.ParseInt(m[1]))
				d.SizeExact = d.Size > 0
			}
			if d.Size == 0 {
				d.Size = trackers.ParseSize(val)
			}
		case strings.HasPrefix(key, "num files"):
			d.FileCount = trackers.ParseInt(val)
		case strings.HasPrefix(key, "snatched"):
			d.Snatched = trackers.ParseInt(val)
		case strings.HasPrefix(key, "peers"):
			fields := strings.Fields(val)
			if len(fields) >= 2 {
				d.Seeders, d.Leechers = trackers.ParseInt(fields[0]), trackers.ParseInt(fields[1])
			}
		case strings.HasPrefix(key, "rating"):
			if !strings.HasPrefix(strings.ToLower(val), "none") {
				d.Extra["rating"] = trackers.Truncate(val, 60)
			}
		}
	})
	d.Dead = d.Seeders == 0
	if up := strings.TrimSpace(doc.Find(".dc-details-uploader i").First().Text()); up != "" && up != "(Anonymous)" {
		d.Uploader = up
	}
	if desc := doc.Find(".dc-details-descr-display").First(); desc.Length() > 0 {
		d.Description = trackers.Truncate(blockText(desc), 20000)
		for _, line := range strings.Split(d.Description, "\n") {
			if m := lineFactRe.FindStringSubmatch(strings.TrimSpace(line)); m != nil && len(d.Extra) < 12 {
				d.Extra[strings.ToLower(strings.TrimSpace(m[1]))] = trackers.Truncate(strings.TrimSpace(m[2]), 300)
			}
		}
	}
	doc.Find("#lightGallery a.mythumb, .dc-gallery a.mythumb").Each(func(_ int, a *goquery.Selection) {
		full := abs(a.AttrOr("href", ""))
		img := a.Find("img").First()
		thumb := abs(img.AttrOr("src", img.AttrOr("data-src", "")))
		if thumb == "" {
			thumb = full
		}
		if full != "" || thumb != "" {
			d.Images = append(d.Images, trackers.Image{Thumb: thumb, Full: full})
		}
	})
	d.Freeleech = strings.Contains(strings.ToUpper(doc.Find(".dc-details-header").Text()), "FREELEECH")
	if len(d.Extra) == 0 {
		d.Extra = nil
	}
	return d, nil
}

// ParseFiles reads the file list popup (table: file name, size "1.50 GB (1,612,924,116 B)").
func ParseFiles(body []byte) ([]trackers.File, error) {
	doc, err := goquery.NewDocumentFromReader(bytes.NewReader(body))
	if err != nil {
		return nil, fmt.Errorf("%w: unreadable file list", trackers.ErrUnexpected)
	}
	var files []trackers.File
	doc.Find("tbody tr").Each(func(_ int, tr *goquery.Selection) {
		tds := tr.Find("td")
		if tds.Length() < 2 {
			return
		}
		name := strings.TrimSpace(tds.Eq(0).Text())
		sizeText := tds.Eq(1).Text()
		var size int64
		if m := exactBytesRe.FindStringSubmatch(sizeText); m != nil {
			size = int64(trackers.ParseInt(m[1]))
		}
		if size == 0 {
			size = trackers.ParseSize(sizeText)
		}
		if name != "" {
			files = append(files, trackers.File{Path: name, Size: size})
		}
	})
	return files, nil
}
