// Package searchquery parses the text of a scene search: the matching mode (Smart, All words,
// Exact text), the fields searched ("Search in") and the inline syntax ("phrase", -exclude,
// field:value, OR). It is the only parser of the search text: every caller (search page,
// picker, saved searches, smart playlists, profile lists, homepage sections) goes through it on
// the server. See docs/SEARCH.md.
package searchquery

import (
	"strings"
	"unicode"
	"unicode/utf8"
)

// Mode is how the words of the query are matched.
type Mode string

const (
	// ModeSmart is the tolerant relevance search (typos, prefix of the last word, scenes with
	// every word first, then fewer).
	ModeSmart Mode = "smart"
	// ModeWords requires every word as a whole word: no typo, no prefix, any order.
	ModeWords Mode = "words"
	// ModeExact requires the literal text (case-insensitive substring, symbols included).
	ModeExact Mode = "exact"
)

// ParseMode maps a match_type value to a mode. The values of the old match types keep working:
// broad and frequency are Smart, strict is All words. Anything else is Smart.
func ParseMode(s string) Mode {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "words", "strict":
		return ModeWords
	case "exact":
		return ModeExact
	}
	return ModeSmart
}

// KnownMode reports whether s is a match_type value (current or legacy, "" included).
func KnownMode(s string) bool {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "", "smart", "words", "exact", "broad", "strict", "frequency":
		return true
	}
	return false
}

// Field is a group of scene attributes a term is searched in. FieldAny is the search scope.
type Field string

const (
	FieldAny         Field = ""
	FieldTitle       Field = "title"
	FieldFile        Field = "file" // file name, stored path, alternative titles (names of deleted copies)
	FieldDescription Field = "description"
	FieldActors      Field = "actors" // names and aliases
	FieldTags        Field = "tags"
	FieldStudio      Field = "studio"
)

// AllFields are the fields of the "Search in" choice, in display order.
var AllFields = []Field{FieldTitle, FieldFile, FieldDescription, FieldActors, FieldTags, FieldStudio}

// prefixes are the field prefixes of the inline syntax (lower case), with their aliases.
var prefixes = map[string]Field{
	"title":       FieldTitle,
	"file":        FieldFile,
	"filename":    FieldFile,
	"path":        FieldFile,
	"desc":        FieldDescription,
	"description": FieldDescription,
	"actor":       FieldActors,
	"actors":      FieldActors,
	"tag":         FieldTags,
	"tags":        FieldTags,
	"studio":      FieldStudio,
}

// ParseScope reads the "Search in" values (search_in, comma separated values accepted in each
// entry). Unknown values are ignored, the result is in AllFields order without duplicates. nil
// means every field.
func ParseScope(values []string) []Field {
	seen := map[Field]bool{}
	for _, v := range values {
		for _, part := range strings.Split(v, ",") {
			f := Field(strings.ToLower(strings.TrimSpace(part)))
			if IsField(f) {
				seen[f] = true
			}
		}
	}
	if len(seen) == 0 || len(seen) == len(AllFields) {
		return nil
	}
	out := make([]Field, 0, len(seen))
	for _, f := range AllFields {
		if seen[f] {
			out = append(out, f)
		}
	}
	return out
}

// IsField reports whether f is one of AllFields.
func IsField(f Field) bool {
	for _, k := range AllFields {
		if k == f {
			return true
		}
	}
	return false
}

// ScopeStrings returns the fields as strings (nil for nil).
func ScopeStrings(fields []Field) []string {
	if fields == nil {
		return nil
	}
	out := make([]string, len(fields))
	for i, f := range fields {
		out[i] = string(f)
	}
	return out
}

// Term is one searched text: a word or a quoted phrase, in a field or in the scope.
type Term struct {
	Field  Field
	Text   string
	Quoted bool
}

// Clause is a condition of the query: one term, or several joined by OR (any of them). An
// excluded clause has a single term.
type Clause struct {
	Terms   []Term
	Exclude bool
}

// Query is a parsed search text: every clause must hold.
type Query struct {
	Clauses []Clause
	// Syntax is true when the text used the inline syntax (quotes, -, field:, OR)
	Syntax bool
	// Dropped are the parts left out because the query is too long (MaxClauses, MaxTerms)
	Dropped []string
}

// Limits of a parsed query: they bound the work of a search (each field or OR clause may cost a
// request).
const (
	MaxQueryRunes = 500
	MaxClauses    = 16
	MaxTerms      = 32
)

// IsEmpty reports whether the query has no clause.
func (q Query) IsEmpty() bool { return len(q.Clauses) == 0 }

// HasPositive reports whether a clause is not an exclusion.
func (q Query) HasPositive() bool {
	for _, c := range q.Clauses {
		if !c.Exclude {
			return true
		}
	}
	return false
}

// token is one element of the text before the clauses are built.
type token struct {
	or      bool // the OR operator
	exclude bool
	field   Field
	text    string
	quoted  bool
	raw     string
}

// Parse parses a search text for a mode. Syntax, the same in every mode:
//
//   - words are separated by spaces;
//   - "a phrase" is searched as one piece (an unclosed quote runs to the end; \" is a quote);
//   - -word or -"a phrase" excludes the scenes containing it;
//   - title:, file: (alias filename:, path:), desc:, actor:, tag:, studio: search the next word
//     or quoted phrase in that field only (case-insensitive prefix);
//   - OR between two terms (upper case) keeps the scenes having either; it joins the word or
//     phrase right before and after it. Next to an exclusion it is ignored.
//
// In Exact mode, consecutive plain words (no quote, no prefix, no -, no OR) form one literal
// text: Big Tits [MEN] is the text "Big Tits [MEN]".
func Parse(raw string, mode Mode) Query {
	if utf8.RuneCountInString(raw) > MaxQueryRunes {
		raw = string([]rune(raw)[:MaxQueryRunes])
	}
	tokens := tokenize(raw)
	var q Query
	for _, t := range tokens {
		if t.or || t.exclude || t.field != FieldAny || t.quoted {
			q.Syntax = true
			break
		}
	}
	tokens = resolveOr(tokens)

	n := len(tokens)
	inOr := make([]bool, n) // the term is an operand of an OR
	for i, t := range tokens {
		if t.or {
			inOr[i-1], inOr[i+1] = true, true
		}
	}

	terms := 0
	addClause := func(c Clause, raw string) {
		if len(q.Clauses) >= MaxClauses || terms+len(c.Terms) > MaxTerms {
			q.Dropped = append(q.Dropped, raw)
			return
		}
		terms += len(c.Terms)
		q.Clauses = append(q.Clauses, c)
	}

	for i := 0; i < n; i++ {
		t := tokens[i]
		if t.or {
			continue
		}
		if inOr[i] {
			// a chain a OR b OR c
			c := Clause{Terms: []Term{{Field: t.field, Text: t.text, Quoted: t.quoted}}}
			raws := []string{t.raw}
			for i+2 < n && tokens[i+1].or {
				i += 2
				u := tokens[i]
				c.Terms = append(c.Terms, Term{Field: u.field, Text: u.text, Quoted: u.quoted})
				raws = append(raws, u.raw)
			}
			addClause(c, strings.Join(raws, " OR "))
			continue
		}
		if mode == ModeExact && isPlain(t) {
			// consecutive plain words are one literal text
			words := []string{t.text}
			for i+1 < n && isPlain(tokens[i+1]) && !inOr[i+1] {
				i++
				words = append(words, tokens[i].text)
			}
			text := strings.Join(words, " ")
			addClause(Clause{Terms: []Term{{Text: text}}}, text)
			continue
		}
		addClause(Clause{Terms: []Term{{Field: t.field, Text: t.text, Quoted: t.quoted}}, Exclude: t.exclude}, t.raw)
	}
	return q
}

// isPlain reports whether a token is a plain word: no quote, no prefix, not excluded.
func isPlain(t token) bool {
	return !t.or && !t.exclude && !t.quoted && t.field == FieldAny
}

// resolveOr keeps the OR tokens that join two terms that are not exclusions. An OR next to an
// exclusion is dropped (a OR -b reads as a -b); any other one (at an end, doubled) is the plain
// word "OR".
func resolveOr(tokens []token) []token {
	out := make([]token, 0, len(tokens))
	for i, t := range tokens {
		if !t.or {
			out = append(out, t)
			continue
		}
		prevOK := i > 0 && !tokens[i-1].or && !tokens[i-1].exclude
		nextOK := i+1 < len(tokens) && !tokens[i+1].or && !tokens[i+1].exclude
		switch {
		case prevOK && nextOK:
			out = append(out, t)
		case (i > 0 && tokens[i-1].exclude) || (i+1 < len(tokens) && tokens[i+1].exclude):
			// dropped
		default:
			out = append(out, token{text: "OR", raw: "OR"})
		}
	}
	return out
}

// tokenize splits the text into tokens, dropping empty ones ("" or -"").
func tokenize(raw string) []token {
	rs := []rune(raw)
	var out []token
	i := 0
	for i < len(rs) {
		if unicode.IsSpace(rs[i]) {
			i++
			continue
		}
		start := i
		t := token{}
		if rs[i] == '-' && i+1 < len(rs) && !unicode.IsSpace(rs[i+1]) {
			t.exclude = true
			i++
		}
		if f, end, ok := fieldPrefix(rs, i); ok {
			t.field = f
			i = end
		}
		if i < len(rs) && rs[i] == '"' {
			t.quoted = true
			var b strings.Builder
			i++
			for i < len(rs) {
				if rs[i] == '\\' && i+1 < len(rs) && rs[i+1] == '"' {
					b.WriteRune('"')
					i += 2
					continue
				}
				if rs[i] == '"' {
					i++
					break
				}
				b.WriteRune(rs[i])
				i++
			}
			t.text = strings.TrimSpace(collapseSpaces(b.String()))
		} else {
			for i < len(rs) && !unicode.IsSpace(rs[i]) {
				i++
			}
			wordStart := start
			if t.exclude {
				wordStart++
			}
			if t.field != FieldAny {
				wordStart = indexAfterColon(rs, wordStart)
			}
			t.text = string(rs[wordStart:i])
		}
		t.raw = string(rs[start:i])
		if t.text == "" {
			continue
		}
		if !t.exclude && !t.quoted && t.field == FieldAny && t.text == "OR" {
			t = token{or: true, raw: "OR"}
		}
		out = append(out, t)
	}
	return out
}

// fieldPrefix reads a known field prefix ("title:") at rs[i]. It needs a value right after the
// colon (no space): "title: x" is the word "title:" then x.
func fieldPrefix(rs []rune, i int) (Field, int, bool) {
	j := i
	for j < len(rs) && j-i <= 12 && (unicode.IsLetter(rs[j])) {
		j++
	}
	if j == i || j >= len(rs) || rs[j] != ':' {
		return FieldAny, i, false
	}
	f, ok := prefixes[strings.ToLower(string(rs[i:j]))]
	if !ok {
		return FieldAny, i, false
	}
	if j+1 >= len(rs) || unicode.IsSpace(rs[j+1]) {
		return FieldAny, i, false
	}
	return f, j + 1, true
}

// indexAfterColon returns the index after the first colon at or after i.
func indexAfterColon(rs []rune, i int) int {
	for j := i; j < len(rs); j++ {
		if rs[j] == ':' {
			return j + 1
		}
	}
	return i
}

// collapseSpaces turns every run of white space into one space.
func collapseSpaces(s string) string {
	return strings.Join(strings.Fields(s), " ")
}

// HasWordChar reports whether s contains a letter or a digit (Smart and All words ignore
// everything else).
func HasWordChar(s string) bool {
	for _, r := range s {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			return true
		}
	}
	return false
}

// HasSymbols reports whether s contains punctuation or symbols that Smart and All words ignore
// (brackets, @, #, dots, dashes...). Apostrophes and commas are not counted: they rarely matter.
func HasSymbols(s string) bool {
	for _, r := range s {
		switch r {
		case '\'', '’', ',':
			continue
		}
		if unicode.IsPunct(r) || unicode.IsSymbol(r) {
			return true
		}
	}
	return false
}
