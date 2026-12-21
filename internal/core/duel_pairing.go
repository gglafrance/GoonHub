package core

import (
	"math"
	"math/rand/v2"
	"sort"

	"goonhub/pkg/glicko"
)

// Pairing of an endless duel session (docs/DUELS.md, "Pairing"): which two items to show next.
// The most uncertain items come first, against the opponent the answer teaches the most about
// (glicko.Gain: close ratings, high uncertainty), never two pairs already compared, two copies
// of a video, nor an item seen a moment ago while others wait.

const (
	// pairingChunk is how many anchors are looked at with one read of their past opponents
	pairingChunk = 25
	// pairingAnchorJitter and pairingGainJitter keep the order of the pairs from being always
	// the same: they shuffle near-equal candidates, not good and bad ones
	pairingAnchorJitter = 0.10
	pairingGainJitter   = 0.15
)

// pairingItem is an item that can be shown.
type pairingItem struct {
	id     uint
	rating glicko.Rating
	// copyGroup: two items of the same group are copies of one video (0: no copy)
	copyGroup uint
	// cooldown: shown a moment ago
	cooldown bool
}

// pairKey names a pair whatever its sides.
type pairKey struct{ low, high uint }

func newPairKey(a, b uint) pairKey {
	if a > b {
		a, b = b, a
	}
	return pairKey{a, b}
}

// opponentsReader returns, for some items, who they were compared with and the id of the last
// duel of each pair (math.MaxInt64: skipped, not comparable). DuelRepository.Opponents.
type opponentsReader func(ids []uint) (map[uint]map[uint]int64, error)

// pickPairs returns up to count pairs without a common item when possible. exclude are pairs
// already waiting on the client. Fewer pairs than asked, or none, mean that everything was
// compared. rng gives the jitter and the sides.
func pickPairs(items []pairingItem, count int, exclude map[pairKey]bool, opponents opponentsReader, rng *rand.Rand) ([][2]uint, error) {
	if len(items) < 2 || count <= 0 {
		return nil, nil
	}
	anchors := append([]pairingItem(nil), items...)
	weight := make(map[uint]float64, len(anchors))
	for _, it := range anchors {
		weight[it.id] = it.rating.Deviation * (1 + pairingAnchorJitter*(2*rng.Float64()-1))
	}
	sort.SliceStable(anchors, func(i, j int) bool {
		a, b := anchors[i], anchors[j]
		if a.cooldown != b.cooldown {
			return b.cooldown
		}
		if weight[a.id] != weight[b.id] {
			return weight[a.id] > weight[b.id]
		}
		return a.id < b.id
	})

	used := make(map[uint]bool, 2*count)
	taken := make(map[pairKey]bool, len(exclude)+count)
	for k := range exclude {
		taken[k] = true
		used[k.low], used[k.high] = true, true
	}
	var out [][2]uint
	// First with items not in another pair, then with any
	for _, distinct := range []bool{true, false} {
		for start := 0; start < len(anchors) && len(out) < count; start += pairingChunk {
			chunk := anchors[start:min(start+pairingChunk, len(anchors))]
			ids := make([]uint, 0, len(chunk))
			for _, a := range chunk {
				if !distinct || !used[a.id] {
					ids = append(ids, a.id)
				}
			}
			if len(ids) == 0 {
				continue
			}
			past, err := opponents(ids)
			if err != nil {
				return nil, err
			}
			for _, a := range chunk {
				if len(out) >= count {
					break
				}
				if distinct && used[a.id] {
					continue
				}
				best, ok := bestOpponent(a, items, func(b pairingItem) bool {
					_, compared := past[a.id][b.id]
					return !compared && !taken[newPairKey(a.id, b.id)] && (!distinct || !used[b.id])
				}, rng)
				if !ok {
					continue
				}
				taken[newPairKey(a.id, best)] = true
				used[a.id], used[best] = true, true
				pair := [2]uint{a.id, best}
				if rng.IntN(2) == 1 {
					pair[0], pair[1] = pair[1], pair[0]
				}
				out = append(out, pair)
			}
		}
	}
	return out, nil
}

// bestOpponent returns the allowed opponent whose duel with a teaches the most.
func bestOpponent(a pairingItem, items []pairingItem, allowed func(pairingItem) bool, rng *rand.Rand) (uint, bool) {
	var best uint
	bestScore, found := math.Inf(-1), false
	for _, b := range items {
		if b.id == a.id || (a.copyGroup != 0 && a.copyGroup == b.copyGroup) || !allowed(b) {
			continue
		}
		score := glicko.Gain(a.rating, b.rating) * (1 + pairingGainJitter*rng.Float64())
		if b.cooldown {
			// Only when nothing else is left
			score -= 1e6
		}
		if score > bestScore {
			best, bestScore, found = b.id, score, true
		}
	}
	return best, found
}

// pickRepeats offers again the pairs compared the longest ago, once everything was compared.
// Skipped pairs never come back.
func pickRepeats(items []pairingItem, count int, exclude map[pairKey]bool, opponents opponentsReader, rng *rand.Rand) ([][2]uint, error) {
	if len(items) < 2 || count <= 0 {
		return nil, nil
	}
	groups := make(map[uint]uint, len(items))
	ids := make([]uint, len(items))
	for i, it := range items {
		ids[i], groups[it.id] = it.id, it.copyGroup
	}
	past, err := opponents(ids)
	if err != nil {
		return nil, err
	}
	type repeat struct {
		pair pairKey
		last int64
	}
	var all []repeat
	for a, others := range past {
		for b, last := range others {
			if _, in := groups[b]; !in || a >= b || last == math.MaxInt64 || exclude[newPairKey(a, b)] {
				continue
			}
			if groups[a] != 0 && groups[a] == groups[b] {
				continue
			}
			all = append(all, repeat{pairKey{a, b}, last})
		}
	}
	sort.Slice(all, func(i, j int) bool { return all[i].last < all[j].last })
	out := make([][2]uint, 0, min(count, len(all)))
	for _, r := range all[:min(count, len(all))] {
		pair := [2]uint{r.pair.low, r.pair.high}
		if rng.IntN(2) == 1 {
			pair[0], pair[1] = pair[1], pair[0]
		}
		out = append(out, pair)
	}
	return out, nil
}

// DuelProgress is how settled the ranking of a pool is.
type DuelProgress struct {
	// Items of the pool that can be shown
	Items int `json:"items"`
	// Settled items have a reliable rank
	Settled int `json:"settled"`
	// Percent (0 to 100) counts the items on their way too
	Percent int `json:"percent"`
	// DuelsLeft estimates the answers needed to settle the rest
	DuelsLeft int `json:"duels_left"`
}

// progressItem is what the progress needs of an item.
type progressItem struct {
	duels     int
	deviation float64
}

// duelProgress computes the progress of a pool: the mean, over the items, of how far each is
// from its two conditions (enough duels, a low enough deviation).
func duelProgress(items []progressItem, minDuels int, maxDeviation float64) DuelProgress {
	p := DuelProgress{Items: len(items)}
	if len(items) == 0 {
		return p
	}
	sum, needed := 0.0, 0
	for _, it := range items {
		if it.duels >= minDuels && it.deviation <= maxDeviation {
			p.Settled++
			sum++
			continue
		}
		part := glicko.Settled(it.deviation, maxDeviation)
		if minDuels > 0 {
			part = math.Min(part, float64(it.duels)/float64(minDuels))
		}
		sum += part
		needed += max(minDuels-it.duels, glicko.ComparisonsNeeded(it.deviation, maxDeviation))
	}
	p.Percent = int(math.Floor(100 * sum / float64(len(items))))
	// Each answer is about two items
	p.DuelsLeft = (needed + 1) / 2
	return p
}
