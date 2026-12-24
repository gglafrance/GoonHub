package meilisearch

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"

	meili "github.com/meilisearch/meilisearch-go"
	"go.uber.org/zap"
)

// maxValuesPerFacet bounds the values returned per facet (the source sites listed for the
// filter UI). Meilisearch's default of 100 would hide sites on larger libraries.
const maxValuesPerFacet = 1000

// Client wraps the Meilisearch client with application-specific functionality.
type Client struct {
	client       *meili.Client
	indexName    string
	logger       *zap.Logger
	maxTotalHits int64
	// host and apiKey are kept for the raw documents fetch of allIDs (not covered by the SDK)
	host   string
	apiKey string
	// idFetchParallelism bounds the concurrent requests of allIDs (see all_ids.go)
	idFetchParallelism int
	httpClient         *http.Client
	// ids keeps the results of allIDs until the index changes (see ids_cache.go)
	ids idsCache
}

// NewClient creates a new Meilisearch client wrapper.
func NewClient(host, apiKey, indexName string, maxTotalHits int64, logger *zap.Logger) (*Client, error) {
	client := meili.NewClient(meili.ClientConfig{
		Host:   host,
		APIKey: apiKey,
	})

	if maxTotalHits <= 0 {
		maxTotalHits = 100000
	}

	c := &Client{
		client:             client,
		indexName:          indexName,
		logger:             logger,
		maxTotalHits:       maxTotalHits,
		host:               strings.TrimRight(host, "/"),
		apiKey:             apiKey,
		idFetchParallelism: DefaultIDFetchParallelism,
		httpClient:         &http.Client{},
	}

	// Verify connection and ensure index exists
	if err := c.EnsureIndex(); err != nil {
		return nil, fmt.Errorf("failed to ensure index: %w", err)
	}

	return c, nil
}

// filterableAttributes and sortableAttributes are sets: Meilisearch gives them back sorted.
var (
	filterableAttributes = []string{
		"studio",
		"actors",
		"tag_ids",
		"duration",
		"size",
		"height",
		"created_at",
		"processing_status",
		"id",
		"source_site",
	}
	sortableAttributes = []string{
		"created_at",
		"title",
		"duration",
		"size",
		"view_count",
	}
)

// sameSet reports whether two lists hold the same values, in any order.
func sameSet(a, b []string) bool {
	x, y := slices.Clone(a), slices.Clone(b)
	slices.Sort(x)
	slices.Sort(y)
	return slices.Equal(slices.Compact(x), slices.Compact(y))
}

// EnsureIndex creates the scenes index if it doesn't exist and configures its settings. Only
// the settings that differ are sent: each one is a task to wait for, even when it changes
// nothing.
func (c *Client) EnsureIndex() error {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	index := c.client.Index(c.indexName)
	// Current settings; nil (no index yet, or not readable) sends all of them
	current, err := index.GetSettings()
	if err != nil {
		current = nil
		// Create index if not exists
		_, err := c.client.CreateIndex(&meili.IndexConfig{
			Uid:        c.indexName,
			PrimaryKey: "id",
		})
		if err != nil {
			// Ignore "index already exists" error
			if !strings.Contains(err.Error(), "index_already_exists") {
				return fmt.Errorf("failed to create index: %w", err)
			}
		}
	}
	changed := 0
	apply := func(name string, same bool, update func() (*meili.TaskInfo, error)) error {
		if current != nil && same {
			return nil
		}
		changed++
		task, err := update()
		if err != nil {
			return fmt.Errorf("failed to update %s: %w", name, err)
		}
		if _, err := c.client.WaitForTask(task.TaskUID, meili.WaitParams{Context: ctx, Interval: 100 * time.Millisecond}); err != nil {
			return fmt.Errorf("failed to wait for %s task: %w", name, err)
		}
		return nil
	}
	cur := meili.Settings{}
	if current != nil {
		cur = *current
	}

	// Searchable attributes: their order is their weight
	if err := apply("searchable attributes", slices.Equal(cur.SearchableAttributes, SearchableAttributes), func() (*meili.TaskInfo, error) {
		searchable := slices.Clone(SearchableAttributes)
		return index.UpdateSearchableAttributes(&searchable)
	}); err != nil {
		return err
	}
	if err := apply("filterable attributes", sameSet(cur.FilterableAttributes, filterableAttributes), func() (*meili.TaskInfo, error) {
		filterable := slices.Clone(filterableAttributes)
		return index.UpdateFilterableAttributes(&filterable)
	}); err != nil {
		return err
	}
	if err := apply("sortable attributes", sameSet(cur.SortableAttributes, sortableAttributes), func() (*meili.TaskInfo, error) {
		sortable := slices.Clone(sortableAttributes)
		return index.UpdateSortableAttributes(&sortable)
	}); err != nil {
		return err
	}
	// Faceting (filterable attributes are facetable: source_site is listed by facet)
	if err := apply("faceting settings", cur.Faceting != nil && cur.Faceting.MaxValuesPerFacet == maxValuesPerFacet, func() (*meili.TaskInfo, error) {
		return index.UpdateFaceting(&meili.Faceting{MaxValuesPerFacet: maxValuesPerFacet})
	}); err != nil {
		return err
	}
	// Pagination (maxTotalHits)
	if err := apply("pagination settings", cur.Pagination != nil && cur.Pagination.MaxTotalHits == c.maxTotalHits, func() (*meili.TaskInfo, error) {
		return index.UpdatePagination(&meili.Pagination{MaxTotalHits: c.maxTotalHits})
	}); err != nil {
		return err
	}

	c.logger.Info("meilisearch index configured", zap.String("index", c.indexName), zap.Int64("max_total_hits", c.maxTotalHits),
		zap.Int("settings_changed", changed))
	return nil
}

// UpdateMaxTotalHits updates the pagination maxTotalHits setting on the Meilisearch index.
func (c *Client) UpdateMaxTotalHits(maxTotalHits int64) error {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	index := c.client.Index(c.indexName)
	task, err := index.UpdatePagination(&meili.Pagination{
		MaxTotalHits: maxTotalHits,
	})
	if err != nil {
		return fmt.Errorf("failed to update pagination settings: %w", err)
	}

	if _, err := c.client.WaitForTask(task.TaskUID, meili.WaitParams{Context: ctx, Interval: 100 * time.Millisecond}); err != nil {
		return fmt.Errorf("failed to wait for pagination settings task: %w", err)
	}

	c.maxTotalHits = maxTotalHits
	c.logger.Info("updated meilisearch maxTotalHits", zap.Int64("max_total_hits", maxTotalHits))
	return nil
}

// GetMaxTotalHits returns the current maxTotalHits setting.
func (c *Client) GetMaxTotalHits() int64 {
	return c.maxTotalHits
}

// IndexScene adds or updates a scene document in the index.
// Fire-and-forget: Meilisearch processes the task asynchronously.
func (c *Client) IndexScene(doc SceneDocument) error {
	index := c.client.Index(c.indexName)
	if _, err := index.AddDocuments([]SceneDocument{doc}, "id"); err != nil {
		return fmt.Errorf("failed to index scene: %w", err)
	}

	c.logger.Debug("indexed scene", zap.Uint("id", doc.ID), zap.String("title", doc.Title))
	return nil
}

// UpdateScene updates an existing scene document in the index.
func (c *Client) UpdateScene(doc SceneDocument) error {
	return c.IndexScene(doc) // Meilisearch upserts automatically
}

// DeleteScene removes a scene document from the index.
// Fire-and-forget: Meilisearch processes the task asynchronously.
func (c *Client) DeleteScene(id uint) error {
	index := c.client.Index(c.indexName)
	if _, err := index.DeleteDocument(fmt.Sprintf("%d", id)); err != nil {
		return fmt.Errorf("failed to delete scene: %w", err)
	}

	c.logger.Debug("deleted scene from index", zap.Uint("id", id))
	return nil
}

// BulkDeleteScenes removes multiple scene documents from the index in a single request.
// Fire-and-forget: Meilisearch processes the task asynchronously.
func (c *Client) BulkDeleteScenes(ids []uint) error {
	if len(ids) == 0 {
		return nil
	}

	strIDs := make([]string, len(ids))
	for i, id := range ids {
		strIDs[i] = fmt.Sprintf("%d", id)
	}

	index := c.client.Index(c.indexName)
	if _, err := index.DeleteDocuments(strIDs); err != nil {
		return fmt.Errorf("failed to bulk delete scenes: %w", err)
	}

	c.logger.Debug("bulk deleted scenes from index", zap.Int("count", len(ids)))
	return nil
}

// BulkIndex adds multiple scene documents to the index.
// Fire-and-forget: Meilisearch processes the task asynchronously.
func (c *Client) BulkIndex(docs []SceneDocument) error {
	if len(docs) == 0 {
		return nil
	}

	index := c.client.Index(c.indexName)
	if _, err := index.AddDocuments(docs, "id"); err != nil {
		return fmt.Errorf("failed to bulk index: %w", err)
	}

	c.logger.Info("bulk indexed scenes", zap.Int("count", len(docs)))
	return nil
}

// Search performs a search query and returns matching scene IDs with total count.
func (c *Client) Search(params SearchParams) (*SearchResult, error) {
	index := c.client.Index(c.indexName)

	// Build filter string
	filters := c.buildFilters(params)

	if params.FetchAllIDs {
		// Every matching ID, ordered by the caller (random and per-user sorts)
		ids, err := c.allIDs(params, filters)
		if err != nil {
			return nil, err
		}
		return &SearchResult{IDs: ids, TotalCount: int64(len(ids))}, nil
	}

	// Build sort array
	sort := c.buildSort(params)

	searchReq := &meili.SearchRequest{
		AttributesToRetrieve: []string{"id"},
		ShowMatchesPosition:  false,
	}

	searchReq.Limit = int64(params.Limit)
	searchReq.Offset = int64(params.Offset)

	if len(filters) > 0 {
		searchReq.Filter = filters
	}

	if len(sort) > 0 {
		searchReq.Sort = sort
	}

	if params.MatchingStrategy != "" {
		searchReq.MatchingStrategy = params.MatchingStrategy
	}

	if on := params.searchOn(); on != nil {
		searchReq.AttributesToSearchOn = on
	}

	result, err := index.Search(params.Query, searchReq)
	if err != nil {
		return nil, fmt.Errorf("search failed: %w", err)
	}

	// Extract IDs from hits
	ids := make([]uint, 0, len(result.Hits))
	for _, hit := range result.Hits {
		if m, ok := hit.(map[string]interface{}); ok {
			if id, ok := m["id"].(float64); ok {
				ids = append(ids, uint(id))
			}
		}
	}

	return &SearchResult{
		IDs:        ids,
		TotalCount: result.EstimatedTotalHits,
	}, nil
}

// SourceSiteFacets returns the source sites of the indexed scenes with their scene counts,
// from the source_site facet. Scenes without a source are left out.
func (c *Client) SourceSiteFacets() ([]FacetCount, error) {
	index := c.client.Index(c.indexName)
	result, err := index.Search("", &meili.SearchRequest{
		AttributesToRetrieve: []string{"id"},
		Limit:                1, // only the facet distribution is used (0 means the default 20)
		Facets:               []string{"source_site"},
	})
	if err != nil {
		return nil, fmt.Errorf("source site facet search failed: %w", err)
	}
	return parseFacetDistribution(result.FacetDistribution, "source_site"), nil
}

// parseFacetDistribution reads one facet of a search's facetDistribution
// ({"facet": {"value": count}}), skipping empty values.
func parseFacetDistribution(distribution interface{}, facet string) []FacetCount {
	facets, ok := distribution.(map[string]interface{})
	if !ok {
		return nil
	}
	values, ok := facets[facet].(map[string]interface{})
	if !ok {
		return nil
	}
	counts := make([]FacetCount, 0, len(values))
	for value, raw := range values {
		if value == "" {
			continue
		}
		var count int64
		switch n := raw.(type) {
		case float64:
			count = int64(n)
		case int64:
			count = n
		case int:
			count = int64(n)
		case json.Number:
			parsed, err := n.Int64()
			if err != nil {
				continue
			}
			count = parsed
		default:
			continue
		}
		if count > 0 {
			counts = append(counts, FacetCount{Value: value, Count: count})
		}
	}
	return counts
}

// buildFilters constructs the filter string for Meilisearch.
func (c *Client) buildFilters(params SearchParams) []string {
	var filters []string

	// Tag filter (AND logic - must have all specified tags)
	for _, tagID := range params.TagIDs {
		filters = append(filters, fmt.Sprintf("tag_ids = %d", tagID))
	}

	// Actor filter (OR logic - must have at least one specified actor)
	if len(params.Actors) > 0 {
		actorFilters := make([]string, len(params.Actors))
		for i, actor := range params.Actors {
			actorFilters[i] = fmt.Sprintf("actors = \"%s\"", escapeFilterValue(actor))
		}
		filters = append(filters, "("+strings.Join(actorFilters, " OR ")+")")
	}

	// Studio filter
	if params.Studio != "" {
		filters = append(filters, fmt.Sprintf("studio = \"%s\"", escapeFilterValue(params.Studio)))
	}

	// Duration range
	if params.MinDuration != nil {
		filters = append(filters, fmt.Sprintf("duration >= %f", *params.MinDuration))
	}
	if params.MaxDuration != nil {
		filters = append(filters, fmt.Sprintf("duration <= %f", *params.MaxDuration))
	}

	// Metadata presence
	for _, presence := range []struct {
		field string
		value *bool
	}{
		{"actors", params.HasActors},
		{"tag_ids", params.HasTags},
		{"studio", params.HasStudio},
	} {
		if presence.value == nil {
			continue
		}
		if *presence.value {
			filters = append(filters, presence.field+" IS NOT EMPTY")
		} else {
			filters = append(filters, presence.field+" IS EMPTY")
		}
	}

	// Source site (OR logic - from one of the specified sites)
	if len(params.SourceSites) > 0 {
		sites := make([]string, len(params.SourceSites))
		for i, site := range params.SourceSites {
			sites[i] = fmt.Sprintf("\"%s\"", escapeFilterValue(site))
		}
		filters = append(filters, "source_site IN ["+strings.Join(sites, ", ")+"]")
	}

	// Source presence. Documents indexed before source_site existed have no such attribute:
	// they count as "no source" (IS NOT EMPTY alone would match a missing attribute).
	if params.HasSource != nil {
		if *params.HasSource {
			filters = append(filters, "(source_site EXISTS AND source_site IS NOT EMPTY)")
		} else {
			filters = append(filters, "(source_site NOT EXISTS OR source_site IS EMPTY)")
		}
	}

	// Excluded scenes
	if len(params.ExcludeSceneIDs) > 0 {
		filters = append(filters, "id NOT IN ["+joinIDs(params.ExcludeSceneIDs)+"]")
	}

	// File size range (bytes)
	if params.MinSize != nil {
		filters = append(filters, fmt.Sprintf("size >= %d", *params.MinSize))
	}
	if params.MaxSize != nil {
		filters = append(filters, fmt.Sprintf("size <= %d", *params.MaxSize))
	}

	// Height range
	if params.MinHeight != nil {
		filters = append(filters, fmt.Sprintf("height >= %d", *params.MinHeight))
	}
	if params.MaxHeight != nil {
		filters = append(filters, fmt.Sprintf("height <= %d", *params.MaxHeight))
	}

	// Date range
	if params.DateAfter != nil {
		filters = append(filters, fmt.Sprintf("created_at >= %d", *params.DateAfter))
	}
	if params.DateBefore != nil {
		filters = append(filters, fmt.Sprintf("created_at <= %d", *params.DateBefore))
	}

	// Processing status
	if params.ProcessingStatus != "" {
		filters = append(filters, fmt.Sprintf("processing_status = \"%s\"", params.ProcessingStatus))
	}

	// Pre-filtered scene IDs (for user-specific filters). One IN list: Meilisearch parses it
	// much faster than the equivalent chain of "id = N OR ..." on thousands of IDs.
	if len(params.SceneIDs) > 0 {
		filters = append(filters, "id IN ["+joinIDs(params.SceneIDs)+"]")
	}

	return filters
}

// joinIDs formats IDs as the comma separated body of a filter IN list.
func joinIDs(ids []uint) string {
	var b strings.Builder
	b.Grow(len(ids) * 7)
	for i, id := range ids {
		if i > 0 {
			b.WriteString(", ")
		}
		b.WriteString(strconv.FormatUint(uint64(id), 10))
	}
	return b.String()
}

// buildSort constructs the sort array for Meilisearch.
func (c *Client) buildSort(params SearchParams) []string {
	if params.Sort == "" {
		return nil
	}

	// Map frontend sort fields to Meilisearch fields
	sortField := params.Sort
	switch sortField {
	case "date", "created_at":
		sortField = "created_at"
	case "title", "name":
		sortField = "title"
	case "duration", "length":
		sortField = "duration"
	case "size":
		sortField = "size"
	case "view_count", "views":
		sortField = "view_count"
	default:
		// For relevance or unknown, don't specify sort (use default ranking)
		return nil
	}

	direction := "desc"
	if params.SortDir == "asc" {
		direction = "asc"
	}

	return []string{fmt.Sprintf("%s:%s", sortField, direction)}
}

// escapeFilterValue escapes special characters in filter values.
func escapeFilterValue(s string) string {
	s = strings.ReplaceAll(s, "\\", "\\\\")
	s = strings.ReplaceAll(s, "\"", "\\\"")
	return s
}

// ClearIndex removes all documents from the index.
func (c *Client) ClearIndex() error {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	index := c.client.Index(c.indexName)
	task, err := index.DeleteAllDocuments()
	if err != nil {
		return fmt.Errorf("failed to clear index: %w", err)
	}

	if _, err := c.client.WaitForTask(task.TaskUID, meili.WaitParams{Context: ctx, Interval: 100 * time.Millisecond}); err != nil {
		return fmt.Errorf("failed to wait for clear task: %w", err)
	}

	c.logger.Info("cleared meilisearch index", zap.String("index", c.indexName))
	return nil
}

// DeleteIndex deletes the whole index (throwaway indexes of the integration tests).
func (c *Client) DeleteIndex() error {
	if _, err := c.client.DeleteIndex(c.indexName); err != nil {
		return fmt.Errorf("failed to delete index: %w", err)
	}
	return nil
}

// Health checks if Meilisearch is healthy.
func (c *Client) Health() error {
	health, err := c.client.Health()
	if err != nil {
		return fmt.Errorf("meilisearch health check failed: %w", err)
	}
	if health.Status != "available" {
		return fmt.Errorf("meilisearch unhealthy: %s", health.Status)
	}
	return nil
}
