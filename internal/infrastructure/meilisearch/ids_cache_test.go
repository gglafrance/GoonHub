package meilisearch

import (
	"crypto/sha256"
	"fmt"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
)

// fakeIndex answers the index read and the documents fetch, counting the latter.
type fakeIndex struct {
	updatedAt string
	ids       string
	fetches   int
}

func (f *fakeIndex) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if strings.HasSuffix(r.URL.Path, "/documents/fetch") {
		f.fetches++
		fmt.Fprintf(w, `{"results":[%s],"total":3}`, f.ids)
		return
	}
	if f.updatedAt == "" {
		w.WriteHeader(http.StatusInternalServerError)
		return
	}
	fmt.Fprintf(w, `{"uid":"scenes","createdAt":"x","updatedAt":%q}`, f.updatedAt)
}

func TestAllIDsKeptUntilTheIndexChanges(t *testing.T) {
	fake := &fakeIndex{updatedAt: "1", ids: `{"id":3},{"id":1}`}
	srv := httptest.NewServer(fake)
	defer srv.Close()
	c := &Client{host: srv.URL, indexName: "scenes", maxTotalHits: 100, httpClient: srv.Client()}
	read := func(filters []string, want []uint, fetches int) {
		t.Helper()
		got, err := c.allIDs(SearchParams{}, filters)
		if err != nil {
			t.Fatal(err)
		}
		slices.Sort(got)
		if !slices.Equal(got, want) || fake.fetches != fetches {
			t.Fatalf("got %v after %d fetches, want %v after %d", got, fake.fetches, want, fetches)
		}
		for i := range got {
			got[i] = 0 // the kept set must not be shared with the callers
		}
	}
	read(nil, []uint{1, 3}, 1)
	read(nil, []uint{1, 3}, 1)
	read([]string{"a = 1"}, []uint{1, 3}, 2) // another search
	fake.updatedAt, fake.ids = "2", `{"id":3},{"id":1},{"id":2}`
	read(nil, []uint{1, 2, 3}, 3)
	read(nil, []uint{1, 2, 3}, 3)
	c.maxTotalHits = 99
	read(nil, []uint{1, 2, 3}, 4) // another cap
	// the version can not be read: nothing is served from the kept sets
	fake.updatedAt = ""
	read(nil, []uint{1, 2, 3}, 5)
	read(nil, []uint{1, 2, 3}, 6)
}

func TestIDsCacheBounds(t *testing.T) {
	var c idsCache
	key := func(i int) [sha256.Size]byte { return sha256.Sum256([]byte{byte(i)}) }
	c.put("v", key(0), make([]uint, maxCachedIDs+1))
	if len(c.sets) != 0 {
		t.Fatal("a set over the bound was kept")
	}
	for i := 0; i < maxCachedIDSets+5; i++ {
		c.put("v", key(i), []uint{uint(i)})
	}
	if len(c.sets) != maxCachedIDSets || len(c.keys) != maxCachedIDSets || c.size != maxCachedIDSets {
		t.Fatalf("%d sets, %d keys, %d ids", len(c.sets), len(c.keys), c.size)
	}
	if _, ok := c.get("v", key(4)); ok {
		t.Fatal("the oldest sets must go first")
	}
	c.put("v", key(100), make([]uint, maxCachedIDs-1))
	if c.size > maxCachedIDs || len(c.sets) != 2 {
		t.Fatalf("%d sets, %d ids", len(c.sets), c.size)
	}
	if _, ok := c.get("w", key(100)); ok {
		t.Fatal("served for another version")
	}
}
