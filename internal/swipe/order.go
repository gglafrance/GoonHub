package swipe

import (
	"sort"

	"goonhub/internal/data"
)

// mix is splitmix64: a well spread 64-bit hash.
func mix(x uint64) uint64 {
	x += 0x9e3779b97f4a7c15
	x = (x ^ (x >> 30)) * 0xbf58476d1ce4e5b9
	x = (x ^ (x >> 27)) * 0x94d049bb133111eb
	return x ^ (x >> 31)
}

// cardOrder sorts the cards in the order of a member: the batches one after the other ("more
// cards" come last), and inside a batch an order of their own, always the same for their seed.
// Everybody having their own order matters: with a common one, "bob voted on 12 cards and we
// have no match on the 12th" would tell what bob refused.
func cardOrder(cards []data.SwipeCardRef, seed int64) []uint {
	sorted := append([]data.SwipeCardRef(nil), cards...)
	rank := func(c data.SwipeCardRef) uint64 { return mix(uint64(seed) ^ mix(uint64(c.SceneID))) }
	sort.Slice(sorted, func(i, j int) bool {
		a, b := sorted[i], sorted[j]
		if a.Batch != b.Batch {
			return a.Batch < b.Batch
		}
		if ra, rb := rank(a), rank(b); ra != rb {
			return ra < rb
		}
		return a.SceneID < b.SceneID
	})
	ids := make([]uint, len(sorted))
	for i, c := range sorted {
		ids[i] = c.SceneID
	}
	return ids
}

// dropTwins keeps, of the scenes that are near-identical copies of one another (links, followed
// from one to the next), the first one in the order of ids; none when one of them is already in
// the deck. Scenes given twice are kept once.
func dropTwins(ids, deck []uint, links [][2]uint) []uint {
	parent := map[uint]uint{}
	var find func(uint) uint
	find = func(x uint) uint {
		p, ok := parent[x]
		if !ok || p == x {
			return x
		}
		root := find(p)
		parent[x] = root
		return root
	}
	for _, l := range links {
		if a, b := find(l[0]), find(l[1]); a != b {
			parent[a] = b
		}
	}
	taken := make(map[uint]bool, len(ids)+len(deck))
	for _, id := range deck {
		taken[find(id)] = true
	}
	out := make([]uint, 0, len(ids))
	for _, id := range ids {
		if root := find(id); !taken[root] {
			taken[root] = true
			out = append(out, id)
		}
	}
	return out
}
