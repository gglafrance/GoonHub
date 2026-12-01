package core

import (
	"regexp"
	"testing"
)

func TestRSSMatcherWildcards(t *testing.T) {
	tests := []struct {
		must, mustNot string
		regex         bool
		title         string
		want          bool
	}{
		{"", "", false, "anything", true},
		{"jane doe", "", false, "Brand.24.01.01.Doe.Jane.XXX", true}, // tokens in any order
		{"jane doe", "", false, "Jane Smith", false},
		{"jane*doe", "", false, "JANE.DOE.1080p", true},
		{"jane*doe", "", false, "Doe Jane", false},
		{"jane | john", "", false, "John Smith", true},     // OR of expressions
		{"j?ne", "", false, "June", true},                  // ? is one character
		{"[jk]ane", "", false, "Kane", true},               // character class
		{"[!j]ane", "", false, "Jane", false},              // negated class
		{"a.b", "", false, "aXb", false},                   // "." is literal
		{"jane", "720p | 480p", false, "Jane.720p", false}, // must not contain
		{"jane", "720p | 480p", false, "Jane.2160p", true}, // must not contain
		{"jane", "", true, "xJANEx", true},                 // regex, case-insensitive
		{`^jane\b`, "", true, "Jane Doe", true},            // regex
		{`^jane\b`, "doe", true, "Jane Doe", false},        // regex must not contain
		{"jane", "|", false, "Jane", false},                // "|" holds two empty expressions: both match
	}
	for _, tc := range tests {
		m, err := newRSSMatcher(tc.must, tc.mustNot, tc.regex)
		if err != nil {
			t.Fatalf("%q: %v", tc.must, err)
		}
		if got := m.Match(tc.title); got != tc.want {
			t.Errorf("must %q not %q regex %v on %q = %v, want %v", tc.must, tc.mustNot, tc.regex, tc.title, got, tc.want)
		}
	}
	if _, err := newRSSMatcher("(?<=x)y", "", true); err == nil {
		t.Fatal("expected a PCRE-only regex to be refused by the preview")
	}
}

func TestFollowNames(t *testing.T) {
	got := FollowNames("  Jane   Doe ", []string{"jane doe", "JD", "Jane D.", "", "A.J.", "Mary-Jane O'Neil"})
	want := []string{"Jane Doe", "Jane D.", "Mary-Jane O'Neil"}
	if len(got) != len(want) {
		t.Fatalf("names %q", got)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("names %q, want %q", got, want)
		}
	}
}

func TestBuildFollowExpression(t *testing.T) {
	if BuildFollowExpression(nil) != "" {
		t.Fatal("expected an empty expression without names")
	}
	expr := BuildFollowExpression(FollowNames("Jane Doe", []string{"Jane D. (2)", "Ms+Star*", "Zoë Ünal", "a|b c"}))
	m, err := newRSSMatcher(expr, "", true)
	if err != nil {
		t.Fatalf("expression %q does not compile: %v", expr, err)
	}
	tests := map[string]bool{
		"Brand.24.01.01.Jane.Doe.XXX.1080p": true,
		"Jane Doe - Title [1080p]":          true,
		"JaneDoe.mp4":                       true,
		"jane_doe":                          true,
		"Jane-Doe in something":             true,
		"Janet Doe":                         false, // whole words only
		"Jane Doerr":                        false,
		"MaryJane Doe":                      false,
		"Jane D. (2) stars":                 true, // metacharacters escaped
		"Jane DX (2)":                       false,
		"Ms+Star* returns":                  true,
		"MsStar returns":                    false,
		"Zoë.Ünal":                          true,
		"a|b c":                             true, // the "|" of a name is literal
		"a":                                 false,
		"b c":                               false,
	}
	for title, want := range tests {
		if got := m.Match(title); got != want {
			t.Errorf("%q on %q = %v, want %v", expr, title, got, want)
		}
	}
	// the expression only uses constructs PCRE (qBittorrent) and RE2 share
	if regexp.MustCompile(`\(\?<|\(\?=|\(\?!|\\[0-9]`).MatchString(expr) {
		t.Fatalf("expression %q uses lookarounds or backreferences", expr)
	}
}
