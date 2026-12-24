package meilisearch

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"slices"
	"sync"
)

const (
	// maxCachedIDSets and maxCachedIDs bound the kept sets of ids (8 bytes per id)
	maxCachedIDSets = 32
	maxCachedIDs    = 500_000
)

// idsCache keeps the id sets of allIDs for one version of the index: the pages of a random or
// per-user sort (infinite scroll, a page opened again) each need the whole set. The version is the
// updatedAt of the index, that Meilisearch writes in the same transaction as the documents and the
// settings: while it is the same, the set is the same.
type idsCache struct {
	mu      sync.Mutex
	version string
	sets    map[[sha256.Size]byte][]uint
	// keys from the oldest to the newest set
	keys [][sha256.Size]byte
	size int
}

func (c *idsCache) get(version string, key [sha256.Size]byte) ([]uint, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if version != c.version {
		return nil, false
	}
	ids, ok := c.sets[key]
	return slices.Clone(ids), ok
}

// put keeps ids, read after the index had this version. Should the index have changed while they
// were read, it has another version by now and the set is never served.
func (c *idsCache) put(version string, key [sha256.Size]byte, ids []uint) {
	if len(ids) > maxCachedIDs {
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if version != c.version {
		c.version, c.sets, c.keys, c.size = version, map[[sha256.Size]byte][]uint{}, nil, 0
	}
	if _, ok := c.sets[key]; ok {
		return
	}
	for len(c.keys) > 0 && (len(c.keys) >= maxCachedIDSets || c.size+len(ids) > maxCachedIDs) {
		c.size -= len(c.sets[c.keys[0]])
		delete(c.sets, c.keys[0])
		c.keys = c.keys[1:]
	}
	c.sets[key] = slices.Clone(ids)
	c.keys = append(c.keys, key)
	c.size += len(ids)
}

// idSetKey identifies the set of ids of a search.
func (c *Client) idSetKey(params SearchParams, filters []string) ([sha256.Size]byte, error) {
	raw, err := json.Marshal([]any{c.maxTotalHits, params.Query, params.MatchingStrategy, params.searchOn(), filters})
	if err != nil {
		return [sha256.Size]byte{}, err
	}
	return sha256.Sum256(raw), nil
}

// indexVersion reads the updatedAt of the index.
func (c *Client) indexVersion() (string, error) {
	req, err := http.NewRequest(http.MethodGet, c.host+"/indexes/"+c.indexName, nil)
	if err != nil {
		return "", err
	}
	if c.apiKey != "" {
		req.Header.Set("Authorization", "Bearer "+c.apiKey)
	}
	resp, err := c.httpClient.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))
		return "", fmt.Errorf("index read failed: status %d", resp.StatusCode)
	}
	var out struct {
		// the creation date tells a deleted and recreated index apart
		CreatedAt string `json:"createdAt"`
		UpdatedAt string `json:"updatedAt"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
		return "", err
	}
	if out.UpdatedAt == "" {
		return "", fmt.Errorf("index read failed: no updatedAt")
	}
	return out.CreatedAt + "/" + out.UpdatedAt, nil
}
