package together

import (
	"math"
	"sort"

	"goonhub/internal/data"
)

// Scoring of the roulette (docs/GOON2GETHER.md "Roulette", "Scoring"). Pure functions of the
// tastes and candidates read by the repository: the same input always gives the same ranking.
// Only the draw itself is random, with the uniform value given to pickWeighted.

// Taste modes: how the shared taste was built.
const (
	tasteShared = "shared" // what every member with a taste has in common
	tasteUnion  = "union"  // too little in common: the tastes of everyone together
	tasteNone   = "none"   // nobody present has liked or rated anything: random scenes
)

// Scoring weights.
const (
	scoreTagWeight    = 1.0  // per shared tag weight matched
	scoreTagCap       = 3.0  // most a scene gets from its tags
	scoreActorWeight  = 1.5  // per shared actor weight matched
	scoreActorCap     = 3.0  // most a scene gets from its actors
	scoreLikeWeight   = 2.0  // times the share of the members present who like the scene
	scoreRatingWeight = 1.5  // times (mean rating - 3) / 2 of the members who rated it
	scoreWatchedMalus = 0.5  // times the share of the members present who watched it
	scoreBase         = 0.1  // every candidate can be drawn
	scoreFloor        = 0.05 // lowest score (a disliked scene stays drawable, rarely)
	// includeTagWeight pre-ranks the scenes of the included tags (filter) so that the
	// candidate query finds some even when they are far from the tastes.
	includeTagWeight = 0.25
	// commonTagShare: a tag on more than this share of the library still scores, but is not
	// used to find candidates (its rows would be most of scene_tags)
	commonTagShare = 0.25
)

// taste is one member's taste, weights normalized to (0, 1].
type taste struct {
	tags   map[uint]float64
	actors map[uint]float64
	scenes map[uint]bool
}

func (t taste) empty() bool { return len(t.tags) == 0 && len(t.actors) == 0 && len(t.scenes) == 0 }

// sharedTaste is the taste the roulette draws for: weighted tags, actors and seed scenes.
type sharedTaste struct {
	mode   string
	tags   []data.TasteItem // weight in (0, 1], best first
	actors []data.TasteItem
	scenes []data.TasteItem // positive scenes of the members, weight: share of the members
	names  map[uint]string  // tag names
	anames map[uint]string  // actor names
	df     map[uint]int     // library frequency of the tags
	live   int              // live scenes
}

// tasteOf normalizes a profile: tags weighted by how often the member's positive scenes have
// them times their rarity in the library (IDF: ln(1 + live / df), so that a tag on every scene
// says little), actors by their weight; each list scaled to a maximum of 1 and cut to its
// limit (ties by ID).
func tasteOf(p data.TasteProfile, live, maxTags, maxActors int) taste {
	t := taste{tags: map[uint]float64{}, actors: map[uint]float64{}, scenes: map[uint]bool{}}
	for _, id := range p.Scenes {
		t.scenes[id] = true
	}
	tags := make([]data.TasteItem, 0, len(p.Tags))
	for _, it := range p.Tags {
		df := max(it.DF, 1)
		n := max(live, df)
		w := it.Weight * math.Log(1+float64(n)/float64(df))
		if w > 0 {
			tags = append(tags, data.TasteItem{ID: it.ID, Name: it.Name, Weight: w})
		}
	}
	for _, it := range normalize(tags, maxTags) {
		t.tags[it.ID] = it.Weight
	}
	for _, it := range normalize(append([]data.TasteItem(nil), p.Actors...), maxActors) {
		t.actors[it.ID] = it.Weight
	}
	return t
}

// normalize keeps the limit best items (ties by ID) and scales their weights to a maximum
// of 1. Items without a positive weight are dropped.
func normalize(items []data.TasteItem, limit int) []data.TasteItem {
	kept := items[:0:0]
	for _, it := range items {
		if it.Weight > 0 && !math.IsNaN(it.Weight) && !math.IsInf(it.Weight, 0) {
			kept = append(kept, it)
		}
	}
	sortItems(kept)
	if limit > 0 && len(kept) > limit {
		kept = kept[:limit]
	}
	if len(kept) == 0 {
		return kept
	}
	top := kept[0].Weight
	for i := range kept {
		kept[i].Weight /= top
	}
	return kept
}

// sortItems orders taste items by weight, best first, ties by ID.
func sortItems(items []data.TasteItem) {
	sort.SliceStable(items, func(i, j int) bool {
		if items[i].Weight != items[j].Weight {
			return items[i].Weight > items[j].Weight
		}
		return items[i].ID < items[j].ID
	})
}

// sharedTasteOf combines the tastes of the members present. Members without any like or high
// rating do not narrow it. The intersection (tags and actors every member with a taste has;
// weight: the lowest of their weights) is used when it holds at least minShared tags and
// actors together; else the union (weight: the mean over those members, a missing one counting
// 0). Seed scenes are every member's positive scenes (weight: the share of the members with a
// taste who like it). Names come from the profiles.
func sharedTasteOf(profiles []data.TasteProfile, live, maxTags, maxActors, minShared int) sharedTaste {
	s := sharedTaste{mode: tasteNone, names: map[uint]string{}, anames: map[uint]string{}, df: map[uint]int{}, live: live}
	var tastes []taste
	for _, p := range profiles {
		for _, it := range p.Tags {
			s.names[it.ID] = it.Name
			s.df[it.ID] = it.DF
		}
		for _, it := range p.Actors {
			s.anames[it.ID] = it.Name
		}
		if t := tasteOf(p, live, maxTags, maxActors); !t.empty() {
			tastes = append(tastes, t)
		}
	}
	if len(tastes) == 0 {
		return s
	}
	pick := func(of func(taste) map[uint]float64) (inter, union []data.TasteItem) {
		sum := map[uint]float64{}
		low := map[uint]float64{}
		count := map[uint]int{}
		for _, t := range tastes {
			for id, w := range of(t) {
				sum[id] += w
				count[id]++
				if cur, ok := low[id]; !ok || w < cur {
					low[id] = w
				}
			}
		}
		for id, n := range count {
			union = append(union, data.TasteItem{ID: id, Weight: sum[id] / float64(len(tastes))})
			if n == len(tastes) {
				inter = append(inter, data.TasteItem{ID: id, Weight: low[id]})
			}
		}
		sortItems(inter)
		sortItems(union)
		return inter, union
	}
	interTags, unionTags := pick(func(t taste) map[uint]float64 { return t.tags })
	interActors, unionActors := pick(func(t taste) map[uint]float64 { return t.actors })
	if len(interTags)+len(interActors) >= max(minShared, 1) {
		s.mode, s.tags, s.actors = tasteShared, interTags, interActors
	} else {
		s.mode, s.tags, s.actors = tasteUnion, unionTags, unionActors
	}
	if maxTags > 0 && len(s.tags) > maxTags {
		s.tags = s.tags[:maxTags]
	}
	if maxActors > 0 && len(s.actors) > maxActors {
		s.actors = s.actors[:maxActors]
	}
	for i := range s.tags {
		s.tags[i].Name = s.names[s.tags[i].ID]
	}
	for i := range s.actors {
		s.actors[i].Name = s.anames[s.actors[i].ID]
	}
	liked := map[uint]int{}
	for _, t := range tastes {
		for id := range t.scenes {
			liked[id]++
		}
	}
	for id, n := range liked {
		s.scenes = append(s.scenes, data.TasteItem{ID: id, Weight: float64(n) / float64(len(tastes))})
	}
	sortItems(s.scenes)
	return s
}

// queryTags are the tags of the candidate query: the shared ones but those on more than
// commonTagShare of the library (they still count in the score), and the included tags of the
// filters (a small weight, so that their scenes are found even far from the tastes).
func (s sharedTaste) queryTags(include []uint) []data.TasteItem {
	var out []data.TasteItem
	have := make(map[uint]bool, len(s.tags)+len(include))
	for _, it := range s.tags {
		if s.live > 0 && float64(s.df[it.ID]) > commonTagShare*float64(s.live) {
			continue
		}
		have[it.ID] = true
		out = append(out, it)
	}
	for _, id := range include {
		if !have[id] {
			have[id] = true
			out = append(out, data.TasteItem{ID: id, Weight: includeTagWeight})
		}
	}
	return out
}

// scoredCandidate is a candidate with its score.
type scoredCandidate struct {
	data.RouletteCandidate
	score float64
}

// scoreCandidate scores one candidate for the shared taste and the members present (members:
// how many). See docs/GOON2GETHER.md "Scoring".
func scoreCandidate(s sharedTaste, c data.RouletteCandidate, members int) float64 {
	tagW := weightMap(s.tags)
	actorW := weightMap(s.actors)
	return scoreWith(tagW, actorW, c, members)
}

func weightMap(items []data.TasteItem) map[uint]float64 {
	m := make(map[uint]float64, len(items))
	for _, it := range items {
		m[it.ID] = it.Weight
	}
	return m
}

func scoreWith(tagW, actorW map[uint]float64, c data.RouletteCandidate, members int) float64 {
	var tags, actors float64
	for _, id := range uniqueIDs(c.TagIDs) {
		tags += tagW[id]
	}
	for _, id := range uniqueIDs(c.ActorIDs) {
		actors += actorW[id]
	}
	score := scoreBase + math.Min(tags*scoreTagWeight, scoreTagCap) + math.Min(actors*scoreActorWeight, scoreActorCap)
	if members > 0 {
		score += scoreLikeWeight * float64(min(c.Likes, members)) / float64(members)
		score -= scoreWatchedMalus * float64(min(c.Watched, members)) / float64(members)
	}
	if c.Ratings > 0 {
		mean := c.RatingSum / float64(c.Ratings)
		score += scoreRatingWeight * (mean - 3) / 2
	}
	if math.IsNaN(score) || score < scoreFloor {
		return scoreFloor
	}
	return score
}

func uniqueIDs(ids []uint) []uint {
	seen := make(map[uint]bool, len(ids))
	out := ids[:0:0]
	for _, id := range ids {
		if !seen[id] {
			seen[id] = true
			out = append(out, id)
		}
	}
	return out
}

// rankCandidates scores the candidates (each scene once) and sorts them, best first, ties by
// scene ID.
func rankCandidates(s sharedTaste, cands []data.RouletteCandidate, members int) []scoredCandidate {
	tagW := weightMap(s.tags)
	actorW := weightMap(s.actors)
	seen := make(map[uint]bool, len(cands))
	out := make([]scoredCandidate, 0, len(cands))
	for _, c := range cands {
		if c.SceneID == 0 || seen[c.SceneID] {
			continue
		}
		seen[c.SceneID] = true
		out = append(out, scoredCandidate{RouletteCandidate: c, score: scoreWith(tagW, actorW, c, members)})
	}
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].score != out[j].score {
			return out[i].score > out[j].score
		}
		return out[i].SceneID < out[j].SceneID
	})
	return out
}

// pickWeighted picks among the pool best ranked candidates, each with a chance proportional
// to its score; u is a uniform value in [0, 1). It returns -1 when there is none.
func pickWeighted(ranked []scoredCandidate, pool int, u float64) int {
	n := len(ranked)
	if pool > 0 && pool < n {
		n = pool
	}
	if n == 0 {
		return -1
	}
	total := 0.0
	for _, c := range ranked[:n] {
		total += c.score
	}
	if !(u >= 0) || u >= 1 {
		u = 0
	}
	target := u * total
	acc := 0.0
	for i, c := range ranked[:n] {
		acc += c.score
		if target < acc {
			return i
		}
	}
	return n - 1
}

// reasons names what a drawn scene has of the shared taste: its best matched tags (at most 3)
// and actors (at most 2), by shared weight. Nothing about who likes it is said.
func (s sharedTaste) reasons(c data.RouletteCandidate) (tags, actors []string) {
	has := func(ids []uint) map[uint]bool {
		m := make(map[uint]bool, len(ids))
		for _, id := range ids {
			m[id] = true
		}
		return m
	}
	ct, ca := has(c.TagIDs), has(c.ActorIDs)
	for _, it := range s.tags {
		if ct[it.ID] && it.Name != "" && len(tags) < 3 {
			tags = append(tags, it.Name)
		}
	}
	for _, it := range s.actors {
		if ca[it.ID] && it.Name != "" && len(actors) < 2 {
			actors = append(actors, it.Name)
		}
	}
	return tags, actors
}

// buildReel lays out the reveal reel: up to size scenes of the pool in a random order (rnd
// gives uniform values in [0, 1)), the winner among them in the second half (the reel slows
// down on it). It returns the scenes and the winner's index.
func buildReel(pool []scoredCandidate, winner scoredCandidate, size int, rnd func() float64) ([]RouletteCard, int) {
	others := make([]scoredCandidate, 0, len(pool))
	for _, c := range pool {
		if c.SceneID != winner.SceneID {
			others = append(others, c)
		}
	}
	for i := len(others) - 1; i > 0; i-- {
		j := int(rnd() * float64(i+1))
		if j > i {
			j = i
		}
		others[i], others[j] = others[j], others[i]
	}
	if size < 1 {
		size = 1
	}
	if len(others) > size-1 {
		others = others[:size-1]
	}
	n := len(others) + 1
	lo := n / 2
	at := lo + int(rnd()*float64(n-lo))
	if at >= n {
		at = n - 1
	}
	cards := make([]RouletteCard, 0, n)
	k := 0
	for i := 0; i < n; i++ {
		if i == at {
			cards = append(cards, RouletteCard{SceneID: winner.SceneID, Title: winner.Title})
			continue
		}
		cards = append(cards, RouletteCard{SceneID: others[k].SceneID, Title: others[k].Title})
		k++
	}
	return cards, at
}
