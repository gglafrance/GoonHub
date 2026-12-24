package tv

import (
	"container/heap"
	"math/rand/v2"
	"time"
)

// indexHeap is a min-heap of scene indexes ordered by a key, then by index (deterministic).
type indexHeap struct {
	items []int
	key   func(i int) int64
}

func (h *indexHeap) Len() int { return len(h.items) }
func (h *indexHeap) Less(a, b int) bool {
	ka, kb := h.key(h.items[a]), h.key(h.items[b])
	if ka != kb {
		return ka < kb
	}
	return h.items[a] < h.items[b]
}
func (h *indexHeap) Swap(a, b int) { h.items[a], h.items[b] = h.items[b], h.items[a] }
func (h *indexHeap) Push(x any)    { h.items = append(h.items, x.(int)) }
func (h *indexHeap) Pop() any {
	last := len(h.items) - 1
	x := h.items[last]
	h.items = h.items[:last]
	return x
}

// waitingHeap keeps the scenes that may not air again yet, the soonest free first. The time a
// scene is free is stored with it: it may air on another rule of the channel meanwhile, which is
// checked when it comes out.
type waitingScene struct {
	free  int64
	index int
}
type waitingHeap []waitingScene

func (h waitingHeap) Len() int { return len(h) }
func (h waitingHeap) Less(a, b int) bool {
	if h[a].free != h[b].free {
		return h[a].free < h[b].free
	}
	return h[a].index < h[b].index
}
func (h waitingHeap) Swap(a, b int) { h[a], h[b] = h[b], h[a] }
func (h *waitingHeap) Push(x any)   { *h = append(*h, x.(waitingScene)) }
func (h *waitingHeap) Pop() any {
	old := *h
	x := old[len(old)-1]
	*h = old[:len(old)-1]
	return x
}

// airings remembers when each scene last aired on the channel, whatever the rule.
type airings struct {
	last   map[uint]time.Time
	repeat time.Duration
}

// free is when a scene may air again; ok is false when it never aired.
func (a *airings) free(id uint) (time.Time, bool) {
	last, ok := a.last[id]
	return last.Add(a.repeat), ok
}

const (
	// randomTries is how many random draws are made for a scene that fits before looking at all
	// of them; orderedSkips how many scenes of an ordered pool may be passed over.
	randomTries  = 48
	orderedSkips = 200
)

// deck hands out the scenes of one list: at random, or in the order of the list, a scene coming
// back only once its repeat delay is over.
type deck struct {
	scenes  []Scene
	random  bool
	airings *airings
	ready   []int // random: any order
	next    *indexHeap
	waiting waitingHeap
}

func newDeck(scenes []Scene, random bool, a *airings) *deck {
	d := &deck{scenes: scenes, random: random, airings: a, next: &indexHeap{key: func(i int) int64 { return int64(i) }}}
	for i := range scenes {
		d.makeReady(i)
	}
	return d
}

func (d *deck) makeReady(i int) {
	if d.random {
		d.ready = append(d.ready, i)
	} else {
		heap.Push(d.next, i)
	}
}

func (d *deck) size() int { return len(d.scenes) }

// wait puts a scene aside until it is free.
func (d *deck) wait(i int, free time.Time) {
	heap.Push(&d.waiting, waitingScene{free: free.UnixNano(), index: i})
}

// release brings back the scenes whose delay is over.
func (d *deck) release(at time.Time) {
	for len(d.waiting) > 0 && d.waiting[0].free <= at.UnixNano() {
		i := heap.Pop(&d.waiting).(waitingScene).index
		if free, aired := d.airings.free(d.scenes[i].ID); aired && free.After(at) {
			d.wait(i, free) // aired again on another rule
			continue
		}
		d.makeReady(i)
	}
}

// blocked puts a ready scene aside when it aired too recently (on another rule, or before the
// schedule started).
func (d *deck) blocked(i int, at time.Time) bool {
	free, aired := d.airings.free(d.scenes[i].ID)
	if !aired || !free.After(at) {
		return false
	}
	d.wait(i, free)
	return true
}

// peek returns the first ready scene of an ordered deck (-1: none).
func (d *deck) peek(at time.Time) int {
	d.release(at)
	for d.next.Len() > 0 {
		i := d.next.items[0]
		if !d.blocked(i, at) {
			return i
		}
		heap.Pop(d.next)
	}
	return -1
}

// draw takes the index of a scene that may air at an instant and lasts at most maxDuration
// seconds (0: any), -1 when there is none. The caller airs it (aired).
func (d *deck) draw(rng *rand.Rand, at time.Time, maxDuration int) int {
	d.release(at)
	fits := func(i int) bool { return maxDuration <= 0 || d.scenes[i].Duration <= maxDuration }
	if d.random {
		take := func(pos int) int {
			i := d.ready[pos]
			d.remove(pos)
			return i
		}
		for try := 0; try < randomTries && len(d.ready) > 0; {
			pos := rng.IntN(len(d.ready))
			if d.blocked(d.ready[pos], at) {
				d.remove(pos)
				continue
			}
			if fits(d.ready[pos]) {
				return take(pos)
			}
			try++
		}
		if len(d.ready) == 0 {
			return -1
		}
		start := rng.IntN(len(d.ready))
		for n := 0; n < len(d.ready); n++ {
			pos := (start + n) % len(d.ready)
			i := d.ready[pos]
			if free, aired := d.airings.free(d.scenes[i].ID); fits(i) && (!aired || !free.After(at)) {
				return take(pos)
			}
		}
		return -1
	}
	var skipped []int
	defer func() {
		for _, i := range skipped {
			heap.Push(d.next, i)
		}
	}()
	for len(skipped) <= orderedSkips {
		i := d.peek(at)
		if i < 0 {
			return -1
		}
		heap.Pop(d.next)
		if fits(i) {
			return i
		}
		skipped = append(skipped, i)
	}
	return -1
}

// remove takes a position out of the ready list of a random deck.
func (d *deck) remove(pos int) {
	last := len(d.ready) - 1
	d.ready[pos] = d.ready[last]
	d.ready = d.ready[:last]
}

// aired records that a scene taken from the deck airs from an instant, and puts it aside until
// it may air again.
func (d *deck) aired(index int, at time.Time) {
	id := d.scenes[index].ID
	d.airings.last[id] = at
	free, _ := d.airings.free(id)
	d.wait(index, free)
}

// oldest is the scene of an exhausted deck that aired the longest ago (-1: the deck is empty),
// and when it is free.
func (d *deck) oldest() (int, int64) {
	for len(d.waiting) > 0 {
		w := d.waiting[0]
		free, aired := d.airings.free(d.scenes[w.index].ID)
		if !aired || free.UnixNano() == w.free {
			return w.index, w.free
		}
		heap.Pop(&d.waiting)
		d.wait(w.index, free)
	}
	return -1, 0
}

// takeOldest takes the scene oldest returned.
func (d *deck) takeOldest() int {
	return heap.Pop(&d.waiting).(waitingScene).index
}
