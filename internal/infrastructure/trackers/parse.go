package trackers

import (
	"html"
	"math"
	"regexp"
	"strconv"
	"strings"
	"unicode"
)

var sizeRe = regexp.MustCompile(`(?i)([0-9][0-9.,]*)\s*([kmgtp]i?b|bytes?|b)\b`)

// ParseSize reads "1.50 GB", "4.97 GiB", "228.62 MiB", "1,612,924,116 bytes" (binary units:
// trackers mean 1024 for both GB and GiB). 0 when unknown.
func ParseSize(s string) int64 {
	m := sizeRe.FindStringSubmatch(s)
	if m == nil {
		return 0
	}
	num := m[1]
	unit := strings.ToLower(m[2])
	// "1,612,924,116" (thousands) or "1,50" (decimal comma)
	if strings.Count(num, ",") >= 1 && strings.Contains(num, ".") {
		num = strings.ReplaceAll(num, ",", "")
	} else if strings.Count(num, ",") == 1 && len(num)-strings.Index(num, ",")-1 != 3 {
		num = strings.ReplaceAll(num, ",", ".")
	} else {
		num = strings.ReplaceAll(num, ",", "")
	}
	f, err := strconv.ParseFloat(num, 64)
	if err != nil || f < 0 {
		return 0
	}
	mult := 1.0
	switch strings.TrimSuffix(strings.TrimSuffix(unit, "b"), "i") {
	case "k":
		mult = 1 << 10
	case "m":
		mult = 1 << 20
	case "g":
		mult = 1 << 30
	case "t":
		mult = 1 << 40
	case "p":
		mult = 1 << 50
	}
	return int64(math.Round(f * mult))
}

var intRe = regexp.MustCompile(`-?[0-9][0-9,]*`)

// ParseInt reads the first integer of s ("1,234", "82|", "1×", "N/A" = 0).
func ParseInt(s string) int {
	m := intRe.FindString(s)
	if m == "" {
		return 0
	}
	m = strings.Map(func(r rune) rune {
		if r == '-' || unicode.IsDigit(r) {
			return r
		}
		return -1
	}, m)
	n, err := strconv.Atoi(m)
	if err != nil {
		return 0
	}
	return n
}

var spaceRe = regexp.MustCompile(`[ \t\x{00a0}]+`)
var blankLinesRe = regexp.MustCompile(`\n{3,}`)

// CleanText collapses the spaces of every line and the runs of blank lines.
func CleanText(s string) string {
	s = strings.ReplaceAll(s, "\r\n", "\n")
	lines := strings.Split(s, "\n")
	for i, l := range lines {
		lines[i] = strings.TrimSpace(spaceRe.ReplaceAllString(l, " "))
	}
	return strings.TrimSpace(blankLinesRe.ReplaceAllString(strings.Join(lines, "\n"), "\n\n"))
}

var bbcodeRe = regexp.MustCompile(`(?i)\[/?(?:b|i|u|s|color|size|font|center|left|right|quote|code|url|img|spoiler|hide|list|\*|align|indent|highlight|youtube|video|table|tr|td|sup|sub)(?:[= ][^\]]*)?\]`)
var tagRe = regexp.MustCompile(`(?is)<br\s*/?>|<hr\s*/?>|</p>|</div>|<[^>]+>`)

// PlainText turns a tracker description (BBCode and/or HTML) into plain text with line
// breaks. Never rendered as HTML.
func PlainText(s string) string {
	s = tagRe.ReplaceAllStringFunc(s, func(t string) string {
		lt := strings.ToLower(t)
		if strings.HasPrefix(lt, "<br") || strings.HasPrefix(lt, "<hr") || lt == "</p>" || lt == "</div>" {
			return "\n"
		}
		return ""
	})
	s = bbcodeRe.ReplaceAllString(s, "")
	s = html.UnescapeString(s)
	return CleanText(s)
}

// Truncate cuts s to n runes at most (with an ellipsis).
func Truncate(s string, n int) string {
	if n <= 0 || len(s) <= n {
		return s
	}
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	return strings.TrimSpace(string(r[:n-1])) + "…"
}

// NormalizeTag lower cases a tag and joins its words with a hyphen-free single space.
func NormalizeTag(t string) string {
	t = strings.ToLower(strings.TrimSpace(t))
	t = strings.Trim(t, ",;")
	return spaceRe.ReplaceAllString(t, " ")
}

// UniqueTags normalizes, drops empties and duplicates, keeps the order.
func UniqueTags(tags []string) []string {
	seen := map[string]bool{}
	out := make([]string, 0, len(tags))
	for _, t := range tags {
		t = NormalizeTag(t)
		if t == "" || seen[t] || len(t) > 64 {
			continue
		}
		seen[t] = true
		out = append(out, t)
	}
	return out
}

// IsTorrentFile reports whether data looks like a bencoded .torrent (a dictionary with an
// info key).
func IsTorrentFile(data []byte) bool {
	return len(data) > 10 && data[0] == 'd' && strings.Contains(string(data[:min(len(data), 1<<16)]), "4:info")
}
