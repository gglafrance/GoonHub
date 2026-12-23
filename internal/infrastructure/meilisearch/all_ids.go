package meilisearch

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"sync"

	meili "github.com/meilisearch/meilisearch-go"
)

// Every matching ID of a search (SearchParams.FetchAllIDs: the random and per-user sorts order
// all of them in Go, then paginate). A placeholder search returning ~100k hits costs
// Meilisearch about 13 us per hit (~1.2 s for 95k scenes) even when only the id is retrieved.
// Without a query the result set is only the filter, so the IDs are read from the documents
// fetch route (about 3.5 us per document) with the same filter, split into id ranges fetched in
// parallel. The caller orders the IDs by a total order, so the order they come in does not
// matter, only the set does: it is exactly the set of the search (see allIDs).

// DefaultIDFetchParallelism is the default number of id ranges fetched concurrently.
const DefaultIDFetchParallelism = 8

// minIDsPerRange is the smallest share of a range: below it a single request is cheaper (a
// variable for the tests).
var minIDsPerRange int64 = 4000

// SetIDFetchParallelism sets the number of id ranges fetched concurrently by allIDs (1 or
// less: a single request).
func (c *Client) SetIDFetchParallelism(n int) {
	if n < 1 {
		n = 1
	}
	c.idFetchParallelism = n
}

type idHit struct {
	ID uint `json:"id"`
}

// allIDs returns the IDs of every scene the search matches, in no particular order. With a
// query the hits come from the search itself (only the ids decoded). Without one they come
// from the documents fetch route; if more documents match than maxTotalHits, the search would
// keep only maxTotalHits of them, so it falls back to the search to keep the same set.
// The sets are kept until the index changes (idsCache).
func (c *Client) allIDs(params SearchParams, filters []string) ([]uint, error) {
	key, err := c.idSetKey(params, filters)
	if err != nil {
		return nil, fmt.Errorf("failed to encode the search: %w", err)
	}
	version, verr := c.indexVersion()
	if verr == nil {
		if ids, ok := c.ids.get(version, key); ok {
			return ids, nil
		}
	}
	ids, err := c.readAllIDs(params, filters)
	if err == nil && verr == nil {
		slices.Sort(ids) // the callers sort by id among equal keys
		c.ids.put(version, key, ids)
	}
	return ids, err
}

func (c *Client) readAllIDs(params SearchParams, filters []string) ([]uint, error) {
	if params.Query == "" {
		ids, complete, err := c.fetchAllIDs(filters)
		if err != nil {
			return nil, err
		}
		if complete {
			return ids, nil
		}
	}
	return c.searchAllIDs(params, filters)
}

// searchAllIDs runs the search with maxTotalHits as the limit and decodes only the ids.
func (c *Client) searchAllIDs(params SearchParams, filters []string) ([]uint, error) {
	req := &meili.SearchRequest{
		AttributesToRetrieve: []string{"id"},
		Limit:                c.maxTotalHits,
	}
	if len(filters) > 0 {
		req.Filter = filters
	}
	if params.MatchingStrategy != "" {
		req.MatchingStrategy = params.MatchingStrategy
	}
	if on := params.searchOn(); on != nil {
		req.AttributesToSearchOn = on
	}
	raw, err := c.client.Index(c.indexName).SearchRaw(params.Query, req)
	if err != nil {
		return nil, fmt.Errorf("search failed: %w", err)
	}
	var resp struct {
		Hits []idHit `json:"hits"`
	}
	if err := json.Unmarshal(*raw, &resp); err != nil {
		return nil, fmt.Errorf("failed to decode search hits: %w", err)
	}
	return hitIDs(resp.Hits), nil
}

// idStats reads how many documents match the filters and their smallest and largest id
// (facet stats of the id attribute).
func (c *Client) idStats(filters []string) (count int64, minID, maxID uint64, err error) {
	req := &meili.SearchRequest{
		AttributesToRetrieve: []string{"id"},
		Limit:                1,
		Facets:               []string{"id"},
	}
	if len(filters) > 0 {
		req.Filter = filters
	}
	raw, err := c.client.Index(c.indexName).SearchRaw("", req)
	if err != nil {
		return 0, 0, 0, fmt.Errorf("id stats search failed: %w", err)
	}
	var resp struct {
		EstimatedTotalHits int64 `json:"estimatedTotalHits"`
		FacetStats         map[string]struct {
			Min float64 `json:"min"`
			Max float64 `json:"max"`
		} `json:"facetStats"`
	}
	if err := json.Unmarshal(*raw, &resp); err != nil {
		return 0, 0, 0, fmt.Errorf("failed to decode id stats: %w", err)
	}
	stats, ok := resp.FacetStats["id"]
	if !ok || resp.EstimatedTotalHits == 0 {
		return 0, 0, 0, nil
	}
	return resp.EstimatedTotalHits, uint64(stats.Min), uint64(stats.Max), nil
}

// idRange is an inclusive range of ids.
type idRange struct{ lo, hi uint64 }

// splitIDRanges splits [minID, maxID] into at most parts contiguous ranges covering it.
func splitIDRanges(minID, maxID uint64, parts int) []idRange {
	span := maxID - minID + 1
	if parts < 1 {
		parts = 1
	}
	if uint64(parts) > span {
		parts = int(span)
	}
	ranges := make([]idRange, 0, parts)
	lo := minID
	for i := 0; i < parts; i++ {
		// Share the remainder over the first ranges
		size := span / uint64(parts)
		if uint64(i) < span%uint64(parts) {
			size++
		}
		ranges = append(ranges, idRange{lo: lo, hi: lo + size - 1})
		lo += size
	}
	return ranges
}

// rangeCount picks the number of id ranges for count matching documents.
func rangeCount(count int64, parallelism int) int {
	n := int((count + minIDsPerRange - 1) / minIDsPerRange)
	if n > parallelism {
		n = parallelism
	}
	if n < 1 {
		n = 1
	}
	return n
}

// fetchAllIDs reads the ids of the documents matching filters from the documents fetch route.
// complete is false when more documents match than maxTotalHits (the caller then uses the
// search, which keeps only maxTotalHits of them).
func (c *Client) fetchAllIDs(filters []string) (ids []uint, complete bool, err error) {
	parts := 1
	var ranges []idRange
	if c.idFetchParallelism > 1 {
		count, minID, maxID, err := c.idStats(filters)
		if err != nil {
			return nil, false, err
		}
		if count == 0 {
			// Nothing matched at the time of the stats: the fetch below confirms it, so that a
			// scene indexed in between is not missed
			ranges = nil
		} else {
			parts = rangeCount(count, c.idFetchParallelism)
			if parts > 1 {
				ranges = splitIDRanges(minID, maxID, parts)
				parts = len(ranges)
			}
		}
	}

	if len(ranges) <= 1 {
		hits, total, err := c.fetchIDs(joinFilters(filters))
		if err != nil {
			return nil, false, err
		}
		if total > c.maxTotalHits {
			return nil, false, nil
		}
		return hitIDs(hits), true, nil
	}

	type part struct {
		hits  []idHit
		total int64
		err   error
	}
	results := make([]part, parts)
	var wg sync.WaitGroup
	for i, r := range ranges {
		wg.Add(1)
		go func(i int, r idRange) {
			defer wg.Done()
			rangeFilter := "id >= " + strconv.FormatUint(r.lo, 10) + " AND id <= " + strconv.FormatUint(r.hi, 10)
			// The first and last ranges are open: a scene indexed after the stats with an id
			// out of [minID, maxID] is still read, as one request would read it
			switch {
			case i == 0 && i == len(ranges)-1:
				rangeFilter = ""
			case i == 0:
				rangeFilter = "id <= " + strconv.FormatUint(r.hi, 10)
			case i == len(ranges)-1:
				rangeFilter = "id >= " + strconv.FormatUint(r.lo, 10)
			}
			f := filters
			if rangeFilter != "" {
				f = append(append(make([]string, 0, len(filters)+1), filters...), rangeFilter)
			}
			hits, total, err := c.fetchIDs(joinFilters(f))
			results[i] = part{hits: hits, total: total, err: err}
		}(i, r)
	}
	wg.Wait()

	var total int64
	size := 0
	for _, p := range results {
		if p.err != nil {
			return nil, false, p.err
		}
		total += p.total
		size += len(p.hits)
	}
	if total > c.maxTotalHits {
		return nil, false, nil
	}
	ids = make([]uint, 0, size)
	for _, p := range results {
		for _, h := range p.hits {
			ids = append(ids, h.ID)
		}
	}
	return ids, true, nil
}

// joinFilters turns the filter list of a search (all must match) into one filter expression.
func joinFilters(filters []string) string {
	if len(filters) == 0 {
		return ""
	}
	if len(filters) == 1 {
		return filters[0]
	}
	return "(" + strings.Join(filters, ") AND (") + ")"
}

// fetchIDs reads the ids of the documents matching filter (all documents when empty) with
// POST /indexes/{index}/documents/fetch, at most maxTotalHits of them, and how many match.
func (c *Client) fetchIDs(filter string) ([]idHit, int64, error) {
	body := map[string]interface{}{
		"fields": []string{"id"},
		"limit":  c.maxTotalHits,
		"offset": 0,
	}
	if filter != "" {
		body["filter"] = filter
	}
	payload, err := json.Marshal(body)
	if err != nil {
		return nil, 0, fmt.Errorf("failed to encode documents fetch: %w", err)
	}
	req, err := http.NewRequest(http.MethodPost, c.host+"/indexes/"+c.indexName+"/documents/fetch", bytes.NewReader(payload))
	if err != nil {
		return nil, 0, fmt.Errorf("failed to build documents fetch: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")
	// Meilisearch is next to the server: compressing the ids costs more than sending them
	req.Header.Set("Accept-Encoding", "identity")
	if c.apiKey != "" {
		req.Header.Set("Authorization", "Bearer "+c.apiKey)
	}
	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, 0, fmt.Errorf("documents fetch failed: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		msg, _ := io.ReadAll(io.LimitReader(resp.Body, 512))
		return nil, 0, fmt.Errorf("documents fetch failed: status %d: %s", resp.StatusCode, strings.TrimSpace(string(msg)))
	}
	var out struct {
		Results []idHit `json:"results"`
		Total   int64   `json:"total"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
		return nil, 0, fmt.Errorf("failed to decode documents fetch: %w", err)
	}
	return out.Results, out.Total, nil
}

func hitIDs(hits []idHit) []uint {
	ids := make([]uint, len(hits))
	for i, h := range hits {
		ids[i] = h.ID
	}
	return ids
}
