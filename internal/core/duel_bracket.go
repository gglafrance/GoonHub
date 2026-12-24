package core

import (
	"math/rand/v2"

	"goonhub/internal/data"
)

// Tournament brackets (docs/DUELS.md, "Tournament"): 8, 16 or 32 entrants, one match at a
// time, a winner. The matches are numbered round after round (data.DuelBracket).

// DuelBracketSizes are the sizes of a tournament.
var DuelBracketSizes = []int{8, 16, 32}

func validBracketSize(n int) bool {
	for _, size := range DuelBracketSizes {
		if n == size {
			return true
		}
	}
	return false
}

// newBracket builds a bracket: entrants are given best first when seeded, so that the best two
// can only meet in the final; else they are drawn.
func newBracket(entrants []uint, seeded bool, rng *rand.Rand) *data.DuelBracket {
	n := len(entrants)
	b := &data.DuelBracket{Entrants: make([]uint, n), Winners: make([]uint, n-1)}
	if !seeded {
		copy(b.Entrants, entrants)
		rng.Shuffle(n, func(i, j int) { b.Entrants[i], b.Entrants[j] = b.Entrants[j], b.Entrants[i] })
		return b
	}
	for i, seed := range bracketSeeding(n) {
		b.Entrants[i] = entrants[seed]
	}
	return b
}

// bracketSeeding is the usual order of the seeds: 0 against n-1, and so on.
func bracketSeeding(n int) []int {
	order := []int{0}
	for len(order) < n {
		next := make([]int, 0, 2*len(order))
		for _, s := range order {
			next = append(next, s, 2*len(order)-1-s)
		}
		order = next
	}
	return order
}

// bracketSides returns the entrants of a match, 0 while a side is not known.
func bracketSides(b *data.DuelBracket, match int) (uint, uint) {
	half := len(b.Entrants) / 2
	if match < half {
		return b.Entrants[2*match], b.Entrants[2*match+1]
	}
	child := 2 * (match - half)
	return b.Winners[child], b.Winners[child+1]
}

// bracketParent returns the match the winner of a match goes to, -1 for the final.
func bracketParent(b *data.DuelBracket, match int) int {
	if match == len(b.Winners)-1 {
		return -1
	}
	return len(b.Entrants)/2 + match/2
}

// bracketNext returns the next match to play, -1 once the final is decided.
func bracketNext(b *data.DuelBracket) int {
	for i, w := range b.Winners {
		if w == 0 {
			return i
		}
	}
	return -1
}

// bracketWalkovers decides the matches whose entrants cannot all play (trashed, hidden...):
// the other one goes through; when neither can, the left one does and loses the next match the
// same way. It reports whether something changed.
func bracketWalkovers(b *data.DuelBracket, playable func(uint) bool) bool {
	changed := false
	for i := range b.Winners {
		if b.Winners[i] != 0 {
			continue
		}
		left, right := bracketSides(b, i)
		if left == 0 || right == 0 {
			continue
		}
		switch {
		case !playable(right):
			b.Winners[i] = left
		case !playable(left):
			b.Winners[i] = right
		default:
			continue
		}
		changed = true
	}
	return changed
}

// bracketClear takes back the result of a match and those decided after it from it.
func bracketClear(b *data.DuelBracket, match int) {
	for match >= 0 && match < len(b.Winners) {
		b.Winners[match] = 0
		match = bracketParent(b, match)
	}
}
