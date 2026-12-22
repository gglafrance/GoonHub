package core

import (
	"fmt"
	"math"
	"math/rand/v2"
	"reflect"
	"sort"
	"testing"
	"time"

	"goonhub/pkg/glicko"
)

// duelTable is the history of a fake user.
type duelTable struct {
	last  map[pairKey]int64
	reads int
}

func (h *duelTable) add(a, b uint, id int64) {
	if h.last == nil {
		h.last = map[pairKey]int64{}
	}
	h.last[newPairKey(a, b)] = id
}

func (h *duelTable) opponents(ids []uint) (map[uint]map[uint]int64, error) {
	h.reads++
	out := map[uint]map[uint]int64{}
	for _, id := range ids {
		out[id] = map[uint]int64{}
		for k, last := range h.last {
			if k.low == id {
				out[id][k.high] = last
			} else if k.high == id {
				out[id][k.low] = last
			}
		}
	}
	return out, nil
}

func startItems(n int) []pairingItem {
	items := make([]pairingItem, n)
	for i := range items {
		items[i] = pairingItem{id: uint(i + 1), rating: glicko.Start()}
	}
	return items
}

func testRNG(seed uint64) *rand.Rand { return rand.New(rand.NewPCG(seed, 7)) }

func TestPickPairsTinyPools(t *testing.T) {
	var h duelTable
	for n := 0; n < 2; n++ {
		if pairs, err := pickPairs(startItems(n), 3, nil, h.opponents, testRNG(1)); err != nil || len(pairs) != 0 {
			t.Fatalf("%d items: %v, %v", n, pairs, err)
		}
	}
	// Two items: one pair, whatever is asked, then nothing
	pairs, err := pickPairs(startItems(2), 3, nil, h.opponents, testRNG(1))
	if err != nil || len(pairs) != 1 || newPairKey(pairs[0][0], pairs[0][1]) != (pairKey{1, 2}) {
		t.Fatalf("two items: %v, %v", pairs, err)
	}
	if again, _ := pickPairs(startItems(2), 1, map[pairKey]bool{{1, 2}: true}, h.opponents, testRNG(1)); len(again) != 0 {
		t.Fatalf("the pair on screen was given again: %v", again)
	}
	h.add(1, 2, 10)
	if again, _ := pickPairs(startItems(2), 1, nil, h.opponents, testRNG(1)); len(again) != 0 {
		t.Fatalf("a compared pair was given again: %v", again)
	}
	// Three items: the preloaded pairs share an item, but are three different ones
	h = duelTable{}
	if pairs, _ = pickPairs(startItems(3), 5, nil, h.opponents, testRNG(1)); len(pairs) != 3 {
		t.Fatalf("three items: %v", pairs)
	}
}

// Every pair of a pool comes once, then none; the repeats start with the oldest, without the
// skipped ones.
func TestPickPairsUntilEverythingIsCompared(t *testing.T) {
	const n = 9
	items, rng := startItems(n), testRNG(3)
	var h duelTable
	for i := 0; i < n*(n-1)/2; i++ {
		pairs, err := pickPairs(items, 1, nil, h.opponents, rng)
		if err != nil || len(pairs) != 1 {
			t.Fatalf("pair %d: %v, %v", i, pairs, err)
		}
		k := newPairKey(pairs[0][0], pairs[0][1])
		if _, seen := h.last[k]; seen {
			t.Fatalf("pair %v given twice", k)
		}
		h.add(k.low, k.high, int64(i+1))
	}
	if pairs, _ := pickPairs(items, 1, nil, h.opponents, rng); len(pairs) != 0 {
		t.Fatalf("a pair after everything was compared: %v", pairs)
	}
	var oldest, second pairKey
	for k, last := range h.last {
		if last == 1 {
			oldest = k
		} else if last == 2 {
			second = k
		}
	}
	h.last[oldest] = math.MaxInt64
	repeats, err := pickRepeats(items, 1, nil, h.opponents, rng)
	if err != nil || len(repeats) != 1 || newPairKey(repeats[0][0], repeats[0][1]) != second {
		t.Fatalf("repeats = %v (%v), want %v", repeats, err, second)
	}
}

func TestPickPairsRules(t *testing.T) {
	var h duelTable
	// Copies of the same video never meet, even when nothing else is left
	items := startItems(3)
	items[0].copyGroup, items[1].copyGroup = 5, 5
	for seed := uint64(0); seed < 30; seed++ {
		pairs, _ := pickPairs(items, 3, nil, h.opponents, testRNG(seed))
		if len(pairs) != 2 {
			t.Fatalf("pairs = %v", pairs)
		}
		for _, p := range pairs {
			if newPairKey(p[0], p[1]) == (pairKey{1, 2}) {
				t.Fatal("two copies of a video were paired")
			}
		}
	}
	// Items of the last duels wait
	items = startItems(6)
	items[0].cooldown, items[1].cooldown = true, true
	for seed := uint64(0); seed < 30; seed++ {
		pairs, _ := pickPairs(items, 1, nil, h.opponents, testRNG(seed))
		if pairs[0][0] <= 2 || pairs[0][1] <= 2 {
			t.Fatalf("an item just seen came back at once: %v", pairs)
		}
	}
	// The uncertain item meets the one with a close rating
	items = []pairingItem{
		{id: 1, rating: glicko.Rating{Value: 1900, Deviation: 300}},
		{id: 2, rating: glicko.Rating{Value: 1880, Deviation: 80}},
		{id: 3, rating: glicko.Rating{Value: 1200, Deviation: 80}},
		{id: 4, rating: glicko.Rating{Value: 1100, Deviation: 80}},
	}
	for seed := uint64(0); seed < 30; seed++ {
		pairs, _ := pickPairs(items, 1, nil, h.opponents, testRNG(seed))
		if newPairKey(pairs[0][0], pairs[0][1]) != (pairKey{1, 2}) {
			t.Fatalf("pair = %v", pairs)
		}
	}
}

// The ranking found is the real one after about three answers per item, and the progress says so.
func TestPairingSettlesTheRanking(t *testing.T) {
	const n = 60
	rng := testRNG(11)
	ratings := make(map[uint]glicko.Rating, n)
	duels := map[uint]int{}
	var h duelTable
	state := func() ([]pairingItem, []progressItem) {
		items, progress := make([]pairingItem, 0, n), make([]progressItem, 0, n)
		for id := uint(1); id <= n; id++ {
			items = append(items, pairingItem{id: id, rating: ratings[id]})
			progress = append(progress, progressItem{duels: duels[id], deviation: ratings[id].Deviation})
		}
		return items, progress
	}
	for id := uint(1); id <= n; id++ {
		ratings[id] = glicko.Start()
	}
	_, start := state()
	if p := duelProgress(start, 5, 150); p.Percent != 0 || p.Settled != 0 || p.DuelsLeft < n {
		t.Fatalf("progress at the start = %+v", p)
	}
	last, answers := -1, 0
	for ; answers < 10*n; answers++ {
		items, progress := state()
		p := duelProgress(progress, 5, 150)
		if p.Percent < last {
			t.Fatalf("the progress went back from %d to %d", last, p.Percent)
		}
		last = p.Percent
		if p.Settled == n {
			if p.Percent != 100 || p.DuelsLeft != 0 {
				t.Fatalf("progress at the end = %+v", p)
			}
			break
		}
		pairs, err := pickPairs(items, 1, nil, h.opponents, rng)
		if err != nil || len(pairs) != 1 {
			t.Fatalf("answer %d: %v, %v", answers, pairs, err)
		}
		a, b := pairs[0][0], pairs[0][1]
		score := glicko.Loss
		if a < b { // the lower the id, the better
			score = glicko.Win
		}
		ratings[a], ratings[b] = glicko.Update(ratings[a], ratings[b], score)
		duels[a]++
		duels[b]++
		h.add(a, b, int64(answers))
	}
	if answers < 2*n || answers > 5*n {
		t.Fatalf("%d answers for %d items", answers, n)
	}
	order := make([]uint, 0, n)
	for id := uint(1); id <= n; id++ {
		order = append(order, id)
	}
	sort.Slice(order, func(i, j int) bool { return ratings[order[i]].Value > ratings[order[j]].Value })
	sum := 0.0
	for place, id := range order {
		d := float64(place) - float64(id-1)
		sum += d * d
	}
	if rho := 1 - 6*sum/float64(n*(n*n-1)); rho < 0.9 {
		t.Fatalf("rank correlation %.3f after %d answers", rho, answers)
	}
}

func TestPickPairsIsFastOnAFullPool(t *testing.T) {
	const n = 5000
	items, rng := startItems(n), testRNG(5)
	for i := range items {
		items[i].rating = glicko.Rating{Value: 1000 + rng.Float64()*1000, Deviation: 60 + rng.Float64()*290}
	}
	var h duelTable
	start := time.Now()
	pairs, err := pickPairs(items, 3, nil, h.opponents, rng)
	if err != nil || len(pairs) != 3 || h.reads != 1 {
		t.Fatalf("pairs = %v, %d reads, %v", pairs, h.reads, err)
	}
	if d := time.Since(start); d > time.Second {
		t.Fatalf("three pairs took %s", d)
	}
}

func TestBracket(t *testing.T) {
	entrants := []uint{1, 2, 3, 4, 5, 6, 7, 8}
	b := newBracket(entrants, true, testRNG(1))
	if want := []uint{1, 8, 4, 5, 2, 7, 3, 6}; !reflect.DeepEqual(b.Entrants, want) {
		t.Fatalf("seeding = %v, want %v", b.Entrants, want)
	}
	all := func(uint) bool { return true }
	for match := bracketNext(b); match >= 0; match = bracketNext(b) {
		left, right := bracketSides(b, match)
		if left == 0 || right == 0 {
			t.Fatalf("match %d has no entrants yet: %v", match, b.Winners)
		}
		if bracketWalkovers(b, all) {
			t.Fatal("a walkover between two playable entrants")
		}
		b.Winners[match] = min(left, right)
	}
	if b.Winners[6] != 1 || b.Winners[4] != 1 || b.Winners[5] != 2 {
		t.Fatalf("winners = %v", b.Winners)
	}
	for match, want := range []int{4, 4, 5, 5, 6, 6, -1} {
		if got := bracketParent(b, match); got != want {
			t.Errorf("parent of %d = %d, want %d", match, got, want)
		}
	}
	bracketClear(b, 1)
	if want := []uint{1, 0, 2, 3, 0, 2, 0}; !reflect.DeepEqual(b.Winners, want) {
		t.Fatalf("after the undo of match 1: %v, want %v", b.Winners, want)
	}

	// Entrants that went away lose: 7 and 2 (the whole third match), then 3 wins the half
	b = newBracket(entrants, true, testRNG(1))
	gone := map[uint]bool{7: true, 2: true, 6: true}
	if !bracketWalkovers(b, func(id uint) bool { return !gone[id] }) {
		t.Fatal("no walkover")
	}
	if want := []uint{0, 0, 2, 3, 0, 3, 0}; !reflect.DeepEqual(b.Winners, want) {
		t.Fatalf("walkovers = %v, want %v", b.Winners, want)
	}
	for _, size := range DuelBracketSizes {
		seen := map[int]bool{}
		for _, s := range bracketSeeding(size) {
			seen[s] = true
		}
		if len(seen) != size || !validBracketSize(size) {
			t.Fatal(fmt.Sprintf("seeding of %d = %v", size, bracketSeeding(size)))
		}
	}
}
