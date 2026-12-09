package response

import (
	"goonhub/internal/core"
	"goonhub/internal/searchquery"
)

// TextQueryInfo is how the text of a scene search was understood (GET /scenes "text_query"):
// the mode, the fields searched, the clauses of the inline syntax, what was ignored and a
// hint. The UI shows it under the search box (docs/SEARCH.md).
type TextQueryInfo struct {
	Mode       string            `json:"mode"`
	SearchIn   []string          `json:"search_in"`
	AllFields  bool              `json:"all_fields"`
	UsesSyntax bool              `json:"uses_syntax"`
	Clauses    []TextQueryClause `json:"clauses"`
	Ignored    []string          `json:"ignored,omitempty"`
	Hint       *TextQueryHint    `json:"hint,omitempty"`
}

// TextQueryClause is one condition: a term, or several joined by OR; exclude removes the
// scenes matching it.
type TextQueryClause struct {
	Terms   []TextQueryTerm `json:"terms"`
	Exclude bool            `json:"exclude,omitempty"`
}

// TextQueryTerm is a searched text, in a field ("" = the fields of search_in).
type TextQueryTerm struct {
	Field  string `json:"field,omitempty"`
	Text   string `json:"text"`
	Quoted bool   `json:"quoted,omitempty"`
}

// TextQueryHint suggests another way to search: kind "exact" (switch to Exact text to find
// the symbols of text) or "quote" (search the literal query instead of an exclusion).
type TextQueryHint struct {
	Kind  string `json:"kind"`
	Text  string `json:"text"`
	Query string `json:"query,omitempty"`
}

// NewTextQueryInfo converts a resolved search text.
func NewTextQueryInfo(t *core.TextSearch) TextQueryInfo {
	info := TextQueryInfo{
		Mode:       string(t.Mode),
		SearchIn:   searchquery.ScopeStrings(t.Scope),
		AllFields:  t.AllFields,
		UsesSyntax: t.Query.Syntax,
		Clauses:    make([]TextQueryClause, 0, len(t.Query.Clauses)),
		Ignored:    t.Ignored,
	}
	for _, c := range t.Query.Clauses {
		out := TextQueryClause{Exclude: c.Exclude, Terms: make([]TextQueryTerm, len(c.Terms))}
		for i, term := range c.Terms {
			out.Terms[i] = TextQueryTerm{Field: string(term.Field), Text: term.Text, Quoted: term.Quoted}
		}
		info.Clauses = append(info.Clauses, out)
	}
	if t.Hint != nil {
		info.Hint = &TextQueryHint{Kind: t.Hint.Kind, Text: t.Hint.Text, Query: t.Hint.Query}
	}
	return info
}
