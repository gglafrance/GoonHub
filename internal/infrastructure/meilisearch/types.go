package meilisearch

import "goonhub/internal/searchquery"

// SceneDocument represents a scene document in Meilisearch.
type SceneDocument struct {
	ID               uint     `json:"id"`
	Title            string   `json:"title"`
	OriginalFilename string   `json:"original_filename"`
	Path             string   `json:"path"`
	Description      string   `json:"description"`
	Studio           string   `json:"studio"`
	Actors           []string `json:"actors"`
	ActorAliases     []string `json:"actor_aliases"`
	TagIDs           []uint   `json:"tag_ids"`
	TagNames         []string `json:"tag_names"`
	Duration         float64  `json:"duration"`
	Size             int64    `json:"size"`
	// Height is the short side of the frame (data.ResolutionSide), what the resolution filter
	// compares: a portrait 1080x1920 video is indexed as 1080.
	Height           int    `json:"height"`
	CreatedAt        int64  `json:"created_at"`
	ProcessingStatus string `json:"processing_status"`
	ViewCount        int    `json:"view_count"`
	// SourceSite is the normalized site of the scene's source URL ("pornhub.com"), "" when
	// the scene has no source. Always sent (never omitted) so that "no source" filters match.
	SourceSite string `json:"source_site"`
	// AlternativeTitles are the names of the deleted copies of the scene (a file attribute,
	// like original_filename and path)
	AlternativeTitles []string `json:"alternative_titles"`
}

// SearchParams contains parameters for searching scenes.
type SearchParams struct {
	Query       string
	TagIDs      []uint
	Actors      []string
	Studio      string
	MinDuration *float64
	MaxDuration *float64
	MinSize     *int64 // bytes
	MaxSize     *int64 // bytes
	// Metadata presence (nil = any)
	HasActors *bool
	HasTags   *bool
	HasStudio *bool
	// SourceSites keeps scenes from one of these normalized sites (OR); HasSource filters on
	// having a source URL at all (nil = any)
	SourceSites []string
	HasSource   *bool
	// ExcludeSceneIDs removes scenes (negative user filters: unwatched, unrated...)
	ExcludeSceneIDs  []uint
	MinHeight        *int
	MaxHeight        *int
	DateAfter        *int64
	DateBefore       *int64
	ProcessingStatus string
	SceneIDs         []uint // Pre-filtered scene IDs (for user-specific filters)
	Sort             string
	SortDir          string
	Offset           int
	Limit            int
	MatchingStrategy string // Meilisearch matching strategy: "last", "all", or "frequency"
	FetchAllIDs      bool   // When true, fetch all matching IDs (ignore Offset/Limit, skip sort)
	// AttributesToSearchOn restricts the query to these attributes (nil: see
	// ExcludeFileAttributes, else every searchable attribute)
	AttributesToSearchOn []string
	// ExcludeFileAttributes searches the query on the non-file attributes only
	// (ContentSearchAttributes): the user may not see paths nor file names. Ignored when
	// AttributesToSearchOn is set.
	ExcludeFileAttributes bool
}

// searchOn returns the attributesToSearchOn of a search (nil: the index's searchable
// attributes).
func (p SearchParams) searchOn() []string {
	if len(p.AttributesToSearchOn) > 0 {
		return append([]string{}, p.AttributesToSearchOn...)
	}
	if p.ExcludeFileAttributes {
		return append([]string{}, ContentSearchAttributes...)
	}
	return nil
}

// SearchableAttributes are the attributes the query is matched against, by default.
var SearchableAttributes = []string{
	"title",
	"original_filename",
	"alternative_titles",
	"path",
	"description",
	"actors",
	"actor_aliases",
	"tag_names",
	"studio",
}

// ContentSearchAttributes are the searchable attributes without the file ones
// (original_filename, alternative_titles, path).
var ContentSearchAttributes = []string{
	"title",
	"description",
	"actors",
	"actor_aliases",
	"tag_names",
	"studio",
}

// fieldAttributes are the attributes of each field of the search text ("Search in", title:...).
var fieldAttributes = map[searchquery.Field][]string{
	searchquery.FieldTitle:       {"title"},
	searchquery.FieldFile:        {"original_filename", "alternative_titles", "path"},
	searchquery.FieldDescription: {"description"},
	searchquery.FieldActors:      {"actors", "actor_aliases"},
	searchquery.FieldTags:        {"tag_names"},
	searchquery.FieldStudio:      {"studio"},
}

// AttributesOf returns the searchable attributes of fields, in SearchableAttributes order
// (nil for no field).
func AttributesOf(fields []searchquery.Field) []string {
	want := map[string]bool{}
	for _, f := range fields {
		for _, a := range fieldAttributes[f] {
			want[a] = true
		}
	}
	if len(want) == 0 {
		return nil
	}
	out := make([]string, 0, len(want))
	for _, a := range SearchableAttributes {
		if want[a] {
			out = append(out, a)
		}
	}
	return out
}

// SearchResult contains the result of a search query.
type SearchResult struct {
	IDs        []uint
	TotalCount int64
}

// FacetCount is one value of a facet with the number of matching documents.
type FacetCount struct {
	Value string
	Count int64
}
