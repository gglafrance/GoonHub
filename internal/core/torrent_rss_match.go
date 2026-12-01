package core

import (
	"regexp"
	"sort"
	"strings"
	"unicode"
)

// RSS rule matching (preview of the rules editor) and the "follow a performer" expression.
//
// qBittorrent's rule syntax (rss_autodownloadrule.cpp):
//   - wildcard mode: "must contain" is split on "|" (any expression matches); an expression is
//     split on whitespace and every token must be found in the title (case-insensitive,
//     unanchored); a token is a wildcard: "*" any characters, "?" one character, "[...]" a
//     character class. "Must not contain" rejects a title when any expression matches. A
//     single empty expression means no condition.
//   - regex mode: each field is one case-insensitive PCRE regex.
//
// The preview runs the same logic with Go's regexp (RE2): a PCRE-only construct (lookaround,
// backreference) cannot be previewed (the rule still works in qBittorrent). Episode filters
// and the smart filter are not previewed.

// rssMatcher matches article titles against a rule.
type rssMatcher struct {
	must    [][]*regexp.Regexp // wildcard: OR of AND token lists; regex: one list of one
	mustNot [][]*regexp.Regexp
}

// wildcardToRegexp converts one qBittorrent wildcard token to an unanchored, case-insensitive
// regexp.
func wildcardToRegexp(token string) (*regexp.Regexp, error) {
	var b strings.Builder
	b.WriteString("(?i)")
	runes := []rune(token)
	for i := 0; i < len(runes); i++ {
		switch c := runes[i]; c {
		case '*':
			b.WriteString(".*")
		case '?':
			b.WriteString(".")
		case '[':
			end := -1
			for j := i + 1; j < len(runes); j++ {
				if runes[j] == ']' && j > i+1 && (j > i+2 || runes[i+1] != '!') {
					end = j
					break
				}
			}
			if end < 0 {
				b.WriteString(regexp.QuoteMeta("["))
				continue
			}
			class := runes[i+1 : end]
			b.WriteString("[")
			if class[0] == '!' {
				b.WriteString("^")
				class = class[1:]
			}
			for _, r := range class {
				if r == '\\' || r == ']' || r == '[' || r == '^' {
					b.WriteRune('\\')
				}
				b.WriteRune(r)
			}
			b.WriteString("]")
			i = end
		default:
			b.WriteString(regexp.QuoteMeta(string(c)))
		}
	}
	return regexp.Compile(b.String())
}

// compileRSSField compiles a "must contain" / "must not contain" field.
func compileRSSField(field string, useRegex bool) ([][]*regexp.Regexp, error) {
	if useRegex {
		if field == "" {
			return nil, nil
		}
		re, err := regexp.Compile("(?i)" + field)
		if err != nil {
			return nil, err
		}
		return [][]*regexp.Regexp{{re}}, nil
	}
	exprs := strings.Split(field, "|")
	if len(exprs) == 1 && exprs[0] == "" {
		return nil, nil
	}
	out := make([][]*regexp.Regexp, 0, len(exprs))
	for _, e := range exprs {
		tokens := strings.Fields(e)
		list := make([]*regexp.Regexp, 0, len(tokens))
		for _, tok := range tokens {
			re, err := wildcardToRegexp(tok)
			if err != nil {
				return nil, err
			}
			list = append(list, re)
		}
		out = append(out, list) // an empty expression matches everything
	}
	return out, nil
}

// newRSSMatcher compiles the conditions of a rule.
func newRSSMatcher(mustContain, mustNotContain string, useRegex bool) (*rssMatcher, error) {
	must, err := compileRSSField(mustContain, useRegex)
	if err != nil {
		return nil, err
	}
	mustNot, err := compileRSSField(mustNotContain, useRegex)
	if err != nil {
		return nil, err
	}
	return &rssMatcher{must: must, mustNot: mustNot}, nil
}

func matchesExpr(title string, expr []*regexp.Regexp) bool {
	for _, re := range expr {
		if !re.MatchString(title) {
			return false
		}
	}
	return true
}

// Match reports whether a title passes the rule's conditions.
func (m *rssMatcher) Match(title string) bool {
	if len(m.must) > 0 {
		ok := false
		for _, e := range m.must {
			if matchesExpr(title, e) {
				ok = true
				break
			}
		}
		if !ok {
			return false
		}
	}
	for _, e := range m.mustNot {
		if matchesExpr(title, e) {
			return false
		}
	}
	return true
}

// followMinLetters is the shortest name (letters and digits) a follow rule matches: shorter
// aliases ("AJ") would match far too many titles.
const followMinLetters = 3

// FollowNames returns the names a follow rule matches for an actor: the name and the aliases,
// trimmed, without case-insensitive duplicates nor too short ones, in their given order.
func FollowNames(name string, aliases []string) []string {
	seen := map[string]bool{}
	var out []string
	for _, n := range append([]string{name}, aliases...) {
		n = strings.Join(strings.Fields(n), " ")
		key := strings.ToLower(n)
		if n == "" || seen[key] {
			continue
		}
		letters := 0
		for _, r := range n {
			if unicode.IsLetter(r) || unicode.IsNumber(r) {
				letters++
			}
		}
		if letters < followMinLetters {
			continue
		}
		seen[key] = true
		out = append(out, n)
	}
	return out
}

// followWordSplit splits a name into its words (whitespace and the usual release separators).
func followWordSplit(name string) []string {
	return strings.FieldsFunc(name, func(r rune) bool {
		return unicode.IsSpace(r) || r == '.' || r == '_' || r == '-'
	})
}

// followSeparator matches what separates the words of a name in a release title: nothing,
// spaces, dots, underscores or dashes ("Jane Doe", "Jane.Doe", "JaneDoe", "Jane_Doe").
const followSeparator = `[\s._-]*`

// BuildFollowExpression builds the regex ("use regex" mode) matching any of the names as whole
// words in a title, whatever separates their words. Every regex metacharacter of a name is
// escaped; the boundaries are written without lookarounds so that the same expression works
// in qBittorrent (PCRE) and in the preview (RE2). Empty when no name is usable.
func BuildFollowExpression(names []string) string {
	alts := make([]string, 0, len(names))
	for _, n := range names {
		words := followWordSplit(n)
		if len(words) == 0 {
			continue
		}
		quoted := make([]string, len(words))
		for i, w := range words {
			quoted[i] = regexp.QuoteMeta(w)
		}
		alts = append(alts, strings.Join(quoted, followSeparator))
	}
	if len(alts) == 0 {
		return ""
	}
	// longer alternatives first (a longer name wins over a prefix of it), stable otherwise
	sort.SliceStable(alts, func(i, j int) bool { return len(alts[i]) > len(alts[j]) })
	return `(?:^|[^\p{L}\p{N}])(?:` + strings.Join(alts, "|") + `)(?:$|[^\p{L}\p{N}])`
}
