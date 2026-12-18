package meilisearch

import (
	"reflect"
	"testing"

	"goonhub/internal/searchquery"
)

func TestAttributesOf(t *testing.T) {
	if got := AttributesOf(nil); got != nil {
		t.Fatalf("no field = %v", got)
	}
	got := AttributesOf([]searchquery.Field{searchquery.FieldTags, searchquery.FieldFile, searchquery.FieldTitle})
	if !reflect.DeepEqual(got, []string{"title", "original_filename", "alternative_titles", "path", "tag_names"}) {
		t.Fatalf("attributes = %v", got)
	}
	// every field maps to searchable attributes, and together they are all of them
	if got := AttributesOf(searchquery.AllFields); !reflect.DeepEqual(got, SearchableAttributes) {
		t.Fatalf("all fields = %v, want %v", got, SearchableAttributes)
	}
}

func TestSearchOn(t *testing.T) {
	if got := (SearchParams{}).searchOn(); got != nil {
		t.Fatalf("default = %v", got)
	}
	if got := (SearchParams{ExcludeFileAttributes: true}).searchOn(); !reflect.DeepEqual(got, ContentSearchAttributes) {
		t.Fatalf("content = %v", got)
	}
	explicit := SearchParams{AttributesToSearchOn: []string{"title"}, ExcludeFileAttributes: true}
	if got := explicit.searchOn(); !reflect.DeepEqual(got, []string{"title"}) {
		t.Fatalf("explicit = %v", got)
	}
}
