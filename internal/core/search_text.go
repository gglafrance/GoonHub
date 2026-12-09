package core

import (
	"fmt"
	"strings"

	"goonhub/internal/data"
	"goonhub/internal/infrastructure/meilisearch"
	"goonhub/internal/searchquery"
)

// The text of a scene search (docs/SEARCH.md): one parser (internal/searchquery) for every
// caller, three modes, a scope ("Search in") and the inline syntax.
//
//   - Smart and All words run in Meilisearch. The terms searched in the main attribute set (the
//     scope, or the field of the first term when every positive term has a field prefix) form
//     the Meilisearch query; the other clauses (another field, OR) are evaluated as sets of
//     scene IDs (one search per term) that pre-filter (positive) or exclude (excluded) scenes.
//   - Exact text runs in PostgreSQL (data.SceneTextRepository): the matching IDs pre-filter a
//     Meilisearch search without query, so filters, sorts, pages, permissions all apply as
//     usual. Sorted by relevance, the order is the SQL rank.

// TextSearch is the text of a search resolved for the mode, the scope and the user.
type TextSearch struct {
	Mode searchquery.Mode
	// Scope are the fields searched by the terms without prefix, among those the user may
	// search (never empty when there is a query)
	Scope []searchquery.Field
	// AllFields: the user asked for every field (no "Search in" restriction)
	AllFields bool
	Query     searchquery.Query
	// Ignored are the terms left out: a field the user may not search (file: without
	// files:view_paths), or past the query limits
	Ignored []string
	Hint    *TextHint
}

// TextHint suggests a better way to search the text.
type TextHint struct {
	// Kind "exact": the text has symbols that Smart and All words ignore, Exact text would
	// look for them. Kind "quote": an Exact text query made only of an exclusion, the user may
	// have meant the literal text (Query is the quoted version).
	Kind  string
	Text  string
	Query string
}

// Hint kinds of TextHint.
const (
	TextHintExact = "exact"
	TextHintQuote = "quote"
)

// IsEmpty reports whether there is no text to search.
func (t TextSearch) IsEmpty() bool { return t.Query.IsEmpty() }

// ResolveTextSearch parses the text of a search. hideFiles: the user may not see paths and file
// names (no files:view_paths): the file field is never searched.
func ResolveTextSearch(raw, matchType string, searchIn []string, hideFiles bool) TextSearch {
	mode := searchquery.ParseMode(matchType)
	ts := TextSearch{Mode: mode}
	scope := searchquery.ParseScope(searchIn)
	ts.AllFields = scope == nil
	if scope == nil {
		scope = searchquery.AllFields
	}
	for _, f := range scope {
		if f == searchquery.FieldFile && hideFiles {
			continue
		}
		ts.Scope = append(ts.Scope, f)
	}
	if len(ts.Scope) == 0 {
		// only file was asked and the user may not search it: the content fields
		ts.AllFields = true
		for _, f := range searchquery.AllFields {
			if f != searchquery.FieldFile {
				ts.Scope = append(ts.Scope, f)
			}
		}
	}

	q := searchquery.Parse(strings.TrimSpace(raw), mode)
	ts.Ignored = append(ts.Ignored, q.Dropped...)
	q.Dropped = nil
	if hideFiles {
		kept := q.Clauses[:0]
		for _, c := range q.Clauses {
			terms := c.Terms[:0:0]
			for _, t := range c.Terms {
				if t.Field == searchquery.FieldFile {
					ts.Ignored = append(ts.Ignored, "file:"+t.Text)
					continue
				}
				terms = append(terms, t)
			}
			if len(terms) > 0 {
				c.Terms = terms
				kept = append(kept, c)
			}
		}
		q.Clauses = kept
	}
	ts.Query = q
	ts.Hint = textHint(ts)
	return ts
}

// textHint finds the hint of a resolved text (nil when none).
func textHint(ts TextSearch) *TextHint {
	q := ts.Query
	if ts.Mode != searchquery.ModeExact {
		for _, c := range q.Clauses {
			if c.Exclude {
				continue
			}
			for _, t := range c.Terms {
				if searchquery.HasSymbols(t.Text) {
					return &TextHint{Kind: TextHintExact, Text: t.Text}
				}
			}
		}
		return nil
	}
	if len(q.Clauses) == 1 && q.Clauses[0].Exclude && q.Clauses[0].Terms[0].Field == searchquery.FieldAny {
		text := "-" + q.Clauses[0].Terms[0].Text
		return &TextHint{Kind: TextHintQuote, Text: text, Query: `"` + strings.ReplaceAll(text, `"`, `\"`) + `"`}
	}
	return nil
}

// textFilter is what the text adds to a Meilisearch search.
type textFilter struct {
	query    string
	attrs    []string
	strategy string
	// require: the scenes must be among these (hasRequire)
	require    []uint
	hasRequire bool
	exclude    []uint
	// rank: the exact mode relevance order of the required scenes (sorted by relevance)
	rank []uint
}

// meiliAlt is one term of a clause evaluated as a set: a Meilisearch query on attributes.
type meiliAlt struct {
	Query string
	Attrs []string
}

// meiliSet is a clause evaluated as a set of scene IDs: the union of its terms' results.
type meiliSet struct {
	Alts    []meiliAlt
	Exclude bool
}

// meiliPlan is the Meilisearch side of a Smart or All words text.
type meiliPlan struct {
	Query    string
	Attrs    []string // nil: every searchable attribute
	Strategy string
	Sets     []meiliSet
}

// meiliTerm writes a term in the Meilisearch query syntax. Quotes are removed from the text
// (Meilisearch has no escape in phrases); a text without letters nor digits is nothing
// (Meilisearch ignores it). Excluded terms and All words terms are phrases: whole words, no
// typo, no prefix.
func meiliTerm(t searchquery.Term, mode searchquery.Mode, exclude bool) string {
	text := strings.Join(strings.Fields(strings.ReplaceAll(t.Text, `"`, " ")), " ")
	if !searchquery.HasWordChar(text) {
		return ""
	}
	switch {
	case exclude:
		return `-"` + text + `"`
	case mode == searchquery.ModeWords || t.Quoted:
		return `"` + text + `"`
	}
	// a plain word must not read as an exclusion
	return strings.TrimLeft(text, "-")
}

// fieldAttrs returns the Meilisearch attributes of a field (the scope for FieldAny; nil when
// the scope is every searchable attribute).
func (t TextSearch) fieldAttrs(f searchquery.Field) []string {
	if f != searchquery.FieldAny {
		return meilisearch.AttributesOf([]searchquery.Field{f})
	}
	if len(t.Scope) == len(searchquery.AllFields) {
		return nil
	}
	return meilisearch.AttributesOf(t.Scope)
}

// planMeili splits a Smart or All words text into the main Meilisearch query and the clauses
// evaluated as sets.
func planMeili(t TextSearch) meiliPlan {
	plan := meiliPlan{Strategy: "last"}
	if t.Mode == searchquery.ModeWords {
		plan.Strategy = "all"
	}
	clauses := t.Query.Clauses

	// The main attribute set: the scope, unless every positive single term has a field
	// prefix (then the field of the first one)
	mainField := searchquery.FieldAny
	found := false
	for _, c := range clauses {
		if !c.Exclude && len(c.Terms) == 1 && c.Terms[0].Field == searchquery.FieldAny {
			found = true
			break
		}
	}
	if !found {
		for _, c := range clauses {
			if !c.Exclude && len(c.Terms) == 1 {
				mainField = c.Terms[0].Field
				break
			}
		}
	}
	plan.Attrs = t.fieldAttrs(mainField)

	var main []string
	for _, c := range clauses {
		if len(c.Terms) == 1 && c.Terms[0].Field == mainField {
			if s := meiliTerm(c.Terms[0], t.Mode, c.Exclude); s != "" {
				main = append(main, s)
			}
			continue
		}
		set := meiliSet{Exclude: c.Exclude}
		for _, term := range c.Terms {
			// the set of the scenes containing the term (an excluded one: as a phrase, like
			// the exclusions of the main query)
			mode := t.Mode
			if c.Exclude {
				mode = searchquery.ModeWords
			}
			if s := meiliTerm(term, mode, false); s != "" {
				set.Alts = append(set.Alts, meiliAlt{Query: s, Attrs: t.fieldAttrs(term.Field)})
			}
		}
		if len(set.Alts) > 0 {
			plan.Sets = append(plan.Sets, set)
		}
	}
	plan.Query = strings.Join(main, " ")
	return plan
}

// exactQuery is the exact mode query of a text.
func (t TextSearch) exactQuery(ranked bool) data.ExactTextQuery {
	return data.ExactTextQuery{Clauses: t.Query.Clauses, Scope: t.Scope, Ranked: ranked}
}

// SetTextRepository sets the PostgreSQL side of the exact text mode.
func (s *SearchService) SetTextRepository(repo data.SceneTextRepository) {
	s.textRepo = repo
}

// resolveText evaluates the text of a search. base carries the other filters of the search
// (the sets of the Smart and All words clauses are fetched with them: smaller, same result).
func (s *SearchService) resolveText(t TextSearch, base meilisearch.SearchParams, relevance bool) (*textFilter, error) {
	out := &textFilter{}
	if t.IsEmpty() {
		return out, nil
	}
	if t.Mode == searchquery.ModeExact {
		if s.textRepo == nil {
			return nil, fmt.Errorf("exact text search is not available")
		}
		if !t.Query.HasPositive() {
			ids, err := s.textRepo.ExactExcludedSceneIDs(t.exactQuery(false))
			if err != nil {
				return nil, err
			}
			out.exclude = ids
			return out, nil
		}
		ids, err := s.textRepo.ExactSceneIDs(t.exactQuery(relevance))
		if err != nil {
			return nil, err
		}
		out.require, out.hasRequire = ids, true
		if relevance {
			out.rank = ids
		}
		return out, nil
	}

	plan := planMeili(t)
	out.query, out.attrs, out.strategy = plan.Query, plan.Attrs, plan.Strategy
	for _, set := range plan.Sets {
		ids, err := s.meiliSetIDs(set, base)
		if err != nil {
			return nil, err
		}
		if set.Exclude {
			out.exclude = append(out.exclude, ids...)
			continue
		}
		if out.hasRequire {
			out.require = intersect(out.require, ids)
		} else {
			out.require, out.hasRequire = ids, true
		}
		if len(out.require) == 0 {
			return out, nil
		}
	}
	return out, nil
}

// meiliSetIDs returns the scenes matching any term of a set (every match, up to
// maxTotalHits per term).
func (s *SearchService) meiliSetIDs(set meiliSet, base meilisearch.SearchParams) ([]uint, error) {
	seen := map[uint]bool{}
	var ids []uint
	for _, alt := range set.Alts {
		p := base
		p.Query = alt.Query
		p.AttributesToSearchOn = alt.Attrs
		p.MatchingStrategy = "all"
		p.FetchAllIDs = true
		p.SceneIDs, p.ExcludeSceneIDs = nil, nil
		p.Sort, p.SortDir = "", ""
		res, err := s.meiliClient.Search(p)
		if err != nil {
			return nil, fmt.Errorf("meilisearch term search failed: %w", err)
		}
		for _, id := range res.IDs {
			if !seen[id] {
				seen[id] = true
				ids = append(ids, id)
			}
		}
	}
	if ids == nil {
		ids = []uint{}
	}
	return ids, nil
}

// rankPage orders the matching IDs by the exact mode relevance order (IDs missing from it
// last, by ID) and returns the page.
func rankPage(matching, rank []uint, page, limit int) *SearchIDsResult {
	pos := make(map[uint]int64, len(rank))
	for i, id := range rank {
		pos[id] = int64(len(rank) - i) // higher = better, for orderIDsByKey desc
	}
	ordered := orderIDsByKey(matching, pos, true, true)
	if page < 1 {
		page = 1
	}
	if limit < 1 {
		limit = 20
	}
	return &SearchIDsResult{IDs: pageOf(ordered, page, limit), Total: int64(len(ordered))}
}
