package searchquery

import (
	"reflect"
	"strings"
	"testing"
)

// c builds a clause of terms; x an excluded one.
func c(terms ...Term) Clause { return Clause{Terms: terms} }
func x(t Term) Clause        { return Clause{Terms: []Term{t}, Exclude: true} }
func w(text string) Term     { return Term{Text: text} }
func p(text string) Term     { return Term{Text: text, Quoted: true} }
func f(field Field, text string, quoted bool) Term {
	return Term{Field: field, Text: text, Quoted: quoted}
}

func TestParse(t *testing.T) {
	cases := []struct {
		name   string
		raw    string
		mode   Mode
		want   []Clause
		syntax bool
	}{
		{"empty", "", ModeSmart, nil, false},
		{"spaces only", "   \t ", ModeSmart, nil, false},
		{"words", "big  party", ModeSmart, []Clause{c(w("big")), c(w("party"))}, false},
		{"symbols kept in a word", "[MEN]", ModeSmart, []Clause{c(w("[MEN]"))}, false},
		{"phrase", `"big party" now`, ModeSmart, []Clause{c(p("big party")), c(w("now"))}, true},
		{"phrase spaces collapsed", `"  big    party "`, ModeWords, []Clause{c(p("big party"))}, true},
		{"unbalanced quote runs to the end", `men "big par`, ModeSmart, []Clause{c(w("men")), c(p("big par"))}, true},
		{"escaped quote in a phrase", `"12\" vinyl"`, ModeExact, []Clause{c(p(`12" vinyl`))}, true},
		{"empty phrase dropped", `"" men`, ModeSmart, []Clause{c(w("men"))}, false},
		{"exclusion", "men -trailer", ModeSmart, []Clause{c(w("men")), x(w("trailer"))}, true},
		{"excluded phrase", `-"behind the scenes"`, ModeSmart, []Clause{x(p("behind the scenes"))}, true},
		{"lone dash is a word", "a - b", ModeSmart, []Clause{c(w("a")), c(w("-")), c(w("b"))}, false},
		{"dash inside a word", "x264-HD", ModeSmart, []Clause{c(w("x264-HD"))}, false},
		{"field prefix", `title:"[MEN]" -trailer`, ModeSmart,
			[]Clause{c(f(FieldTitle, "[MEN]", true)), x(w("trailer"))}, true},
		{"field prefix word", "tag:blonde studio:Brazzers", ModeWords,
			[]Clause{c(f(FieldTags, "blonde", false)), c(f(FieldStudio, "Brazzers", false))}, true},
		{"prefix aliases and case", "FILE:x Path:y filename:z desc:d description:e actor:a actors:b tags:t", ModeSmart,
			[]Clause{c(f(FieldFile, "x", false)), c(f(FieldFile, "y", false)), c(f(FieldFile, "z", false)),
				c(f(FieldDescription, "d", false)), c(f(FieldDescription, "e", false)),
				c(f(FieldActors, "a", false)), c(f(FieldActors, "b", false)), c(f(FieldTags, "t", false))}, true},
		{"excluded field", "-tag:solo men", ModeSmart, []Clause{x(f(FieldTags, "solo", false)), c(w("men"))}, true},
		{"prefix with a space is a word", "title: men", ModeSmart, []Clause{c(w("title:")), c(w("men"))}, false},
		{"unknown prefix is a word", "http://site.com", ModeSmart, []Clause{c(w("http://site.com"))}, false},
		{"prefix keeps the colon of the value", "title:a:b", ModeSmart, []Clause{c(f(FieldTitle, "a:b", false))}, true},
		{"or", "blonde OR brunette", ModeSmart, []Clause{c(w("blonde"), w("brunette"))}, true},
		{"or chain", "a OR b OR c d", ModeSmart, []Clause{c(w("a"), w("b"), w("c")), c(w("d"))}, true},
		{"or with fields and phrases", `tag:anal OR title:"back door"`, ModeWords,
			[]Clause{c(f(FieldTags, "anal", false), f(FieldTitle, "back door", true))}, true},
		{"lower case or is a word", "a or b", ModeSmart, []Clause{c(w("a")), c(w("or")), c(w("b"))}, false},
		{"or at the start is a word", "OR men", ModeSmart, []Clause{c(w("OR")), c(w("men"))}, true},
		{"or at the end is a word", "men OR", ModeSmart, []Clause{c(w("men")), c(w("OR"))}, true},
		{"doubled or", "a OR OR b", ModeSmart, []Clause{c(w("a")), c(w("OR")), c(w("OR")), c(w("b"))}, true},
		{"or next to an exclusion is dropped", "a OR -b", ModeSmart, []Clause{c(w("a")), x(w("b"))}, true},
		{"quoted OR is a phrase", `a "OR" b`, ModeSmart, []Clause{c(w("a")), c(p("OR")), c(w("b"))}, true},
		{"unicode", "Café crème -été", ModeSmart, []Clause{c(w("Café")), c(w("crème")), x(w("été"))}, true},
		{"unicode exact", "naïve [ÉTÉ]", ModeExact, []Clause{c(w("naïve [ÉTÉ]"))}, false},
		// Exact: consecutive plain words are one literal text
		{"exact joins plain words", "Big  Tits [MEN]", ModeExact, []Clause{c(w("Big Tits [MEN]"))}, false},
		{"exact stops at syntax", `Big Tits -trailer [MEN] title:x y`, ModeExact,
			[]Clause{c(w("Big Tits")), x(w("trailer")), c(w("[MEN]")), c(f(FieldTitle, "x", false)), c(w("y"))}, true},
		{"exact keeps or operands apart", "a b OR c d", ModeExact, []Clause{c(w("a")), c(w("b"), w("c")), c(w("d"))}, true},
		{"exact quoted literal dash", `"-HD"`, ModeExact, []Clause{c(p("-HD"))}, true},
		{"exact leading dash excludes", "-HD", ModeExact, []Clause{x(w("HD"))}, true},
		{"exact symbols", "S01E02 1080p @site", ModeExact, []Clause{c(w("S01E02 1080p @site"))}, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := Parse(tc.raw, tc.mode)
			if !reflect.DeepEqual(got.Clauses, tc.want) {
				t.Fatalf("Parse(%q, %s) = %+v, want %+v", tc.raw, tc.mode, got.Clauses, tc.want)
			}
			if got.Syntax != tc.syntax {
				t.Fatalf("Parse(%q).Syntax = %v, want %v", tc.raw, got.Syntax, tc.syntax)
			}
		})
	}
}

func TestParseLimits(t *testing.T) {
	words := make([]string, MaxClauses+3)
	for i := range words {
		words[i] = "w"
	}
	q := Parse(strings.Join(words, " "), ModeSmart)
	if len(q.Clauses) != MaxClauses || len(q.Dropped) != 3 {
		t.Fatalf("clauses %d dropped %d, want %d and 3", len(q.Clauses), len(q.Dropped), MaxClauses)
	}

	ors := make([]string, MaxTerms+5)
	for i := range ors {
		ors[i] = "o"
	}
	q = Parse(strings.Join(ors, " OR ")+" tail", ModeSmart)
	// an OR chain longer than MaxTerms is dropped whole
	if len(q.Clauses) != 1 || q.Clauses[0].Terms[0].Text != "tail" || len(q.Dropped) != 1 {
		t.Fatalf("long OR chain: %+v", q)
	}

	long := strings.Repeat("a", MaxQueryRunes+100)
	q = Parse(long, ModeExact)
	if len([]rune(q.Clauses[0].Terms[0].Text)) != MaxQueryRunes {
		t.Fatalf("text not cut to %d runes", MaxQueryRunes)
	}
}

func TestParseMode(t *testing.T) {
	cases := map[string]Mode{
		"": ModeSmart, "smart": ModeSmart, "broad": ModeSmart, "frequency": ModeSmart, "nope": ModeSmart,
		"words": ModeWords, "strict": ModeWords, " STRICT ": ModeWords, "exact": ModeExact, "Exact": ModeExact,
	}
	for in, want := range cases {
		if got := ParseMode(in); got != want {
			t.Fatalf("ParseMode(%q) = %s, want %s", in, got, want)
		}
	}
	for _, ok := range []string{"", "smart", "words", "exact", "broad", "strict", "frequency"} {
		if !KnownMode(ok) {
			t.Fatalf("KnownMode(%q) = false", ok)
		}
	}
	if KnownMode("fuzzy") {
		t.Fatal("KnownMode(fuzzy) = true")
	}
}

func TestParseScope(t *testing.T) {
	cases := []struct {
		in   []string
		want []Field
	}{
		{nil, nil},
		{[]string{""}, nil},
		{[]string{"title"}, []Field{FieldTitle}},
		{[]string{"tags,TITLE", "title", "bogus"}, []Field{FieldTitle, FieldTags}},
		{[]string{"title,file,description,actors,tags,studio"}, nil}, // every field = all
		{[]string{"studio", "file"}, []Field{FieldFile, FieldStudio}},
	}
	for _, tc := range cases {
		if got := ParseScope(tc.in); !reflect.DeepEqual(got, tc.want) {
			t.Fatalf("ParseScope(%v) = %v, want %v", tc.in, got, tc.want)
		}
	}
}

func TestSymbolsAndWordChars(t *testing.T) {
	for s, want := range map[string]bool{
		"[MEN]": true, "x264-HD": true, "@site": true, "1080p": false, "S01E02": false,
		"don't": false, "a, b": false, "a.b": true, "#1": true, "naïve": false,
	} {
		if got := HasSymbols(s); got != want {
			t.Fatalf("HasSymbols(%q) = %v, want %v", s, got, want)
		}
	}
	for s, want := range map[string]bool{"[]": false, "-": false, "a": true, "é": true, "9": true} {
		if got := HasWordChar(s); got != want {
			t.Fatalf("HasWordChar(%q) = %v, want %v", s, got, want)
		}
	}
}
