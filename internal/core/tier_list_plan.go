package core

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"math"
	"sort"

	"goonhub/internal/data"
)

// Placing the items of a tier list (docs/TIER_LISTS.md), without any database access: moves by
// hand, and the refresh from the duel ranking.

// tierRating is what the ranking says of an item.
type tierRating struct {
	value    float64
	reliable bool
}

// tierPlanInput is what a refresh works on.
type tierPlanInput struct {
	list  data.TierList
	items []data.TierListItem
	// live are the items of the list the owner sees at the moment; the others (trashed scenes)
	// stay where they are
	live map[uint]bool
	// pool are the items to take, in order; hasPool is false for a list without a pool
	pool    []uint
	hasPool bool
	ratings map[uint]tierRating
	// maxItems is the most items of a list (the ones there stay even above)
	maxItems int
}

// TierMove is a change of a refresh: From and To are tier keys, "" for the tray.
type TierMove struct {
	ItemID uint
	From   string
	To     string
	// Added and Removed: taken from the pool, or not in it anymore
	Added   bool
	Removed bool
}

// tierPlan is the result of a refresh.
type tierPlan struct {
	items []data.TierListItem
	moves []TierMove
	// hash names the result: applying is refused when it would not be the previewed one
	hash string
	// skipped counts the items of the pool that do not fit
	skipped int
}

// planTierRefresh places the items from the ranking:
//   - the items of the pool come in, those taken from it by an earlier refresh and not in it
//     anymore leave;
//   - an item with a reliable rating goes to its tier: by its place among the ranked items of
//     the list (share), or by its rating (rating); an item without one waits in the tray;
//   - an item placed by hand never moves, and still counts in the shares.
func planTierRefresh(in tierPlanInput) tierPlan {
	inPool := make(map[uint]bool, len(in.pool))
	for _, id := range in.pool {
		inPool[id] = true
	}
	var plan tierPlan
	had := make(map[uint]bool, len(in.items))
	before := make(map[uint]string, len(in.items))
	kept := make([]data.TierListItem, 0, len(in.items)+len(in.pool))
	for _, it := range in.items {
		had[it.ItemID] = true
		before[it.ItemID] = it.Tier()
		if in.hasPool && it.FromPool && !it.Manual && in.live[it.ItemID] && !inPool[it.ItemID] {
			plan.moves = append(plan.moves, TierMove{ItemID: it.ItemID, From: it.Tier(), Removed: true})
			continue
		}
		kept = append(kept, it)
	}
	added := map[uint]bool{}
	for _, id := range in.pool {
		if had[id] {
			continue
		}
		had[id] = true
		if len(kept) >= in.maxItems {
			plan.skipped++
			continue
		}
		added[id] = true
		kept = append(kept, data.TierListItem{ItemID: id, FromPool: true, Position: math.MaxInt32})
	}

	seen := func(id uint) bool { return in.live[id] || added[id] }
	target := tierTargets(in.list, kept, in.ratings, seen)
	auto := func(it data.TierListItem) bool { return !it.Manual && seen(it.ItemID) }

	// Each tier: the items placed by hand keep their place, the others fill around by rating
	fixed, moving := map[string][]data.TierListItem{}, map[string][]data.TierListItem{}
	for _, it := range kept {
		tier := it.Tier()
		if auto(it) {
			tier = target[it.ItemID]
			moving[tier] = append(moving[tier], it)
		} else {
			fixed[tier] = append(fixed[tier], it)
		}
	}
	for _, key := range append(tierKeys(in.list.Tiers), "") {
		auto := moving[key]
		if key != "" {
			sort.SliceStable(auto, func(i, j int) bool {
				a, b := in.ratings[auto[i].ItemID].value, in.ratings[auto[j].ItemID].value
				if a != b {
					return a > b
				}
				return auto[i].ItemID < auto[j].ItemID
			})
		}
		merged := mergeFixed(fixed[key], auto)
		for i := range merged {
			merged[i].Position = i
			merged[i].TierKey = tierPtr(key)
			plan.items = append(plan.items, merged[i])
			id := merged[i].ItemID
			if added[id] || before[id] != key {
				plan.moves = append(plan.moves, TierMove{ItemID: id, From: before[id], To: key, Added: added[id]})
			}
		}
	}
	plan.hash = hashTierItems(plan.items)
	return plan
}

// tierTargets gives the tier of each ranked item placed automatically ("" when none).
func tierTargets(list data.TierList, items []data.TierListItem, ratings map[uint]tierRating, seen func(uint) bool) map[uint]string {
	ranked := make([]data.TierListItem, 0, len(items))
	for _, it := range items {
		if seen(it.ItemID) && ratings[it.ItemID].reliable {
			ranked = append(ranked, it)
		}
	}
	sort.SliceStable(ranked, func(i, j int) bool {
		a, b := ratings[ranked[i].ItemID].value, ratings[ranked[j].ItemID].value
		if a != b {
			return a > b
		}
		return ranked[i].ItemID < ranked[j].ItemID
	})
	out := make(map[uint]string, len(ranked))
	total := 0.0
	for _, t := range list.Tiers {
		total += t.Share
	}
	for i, it := range ranked {
		if list.AutoBy == data.TierAutoByRating {
			for _, t := range list.Tiers {
				if t.MinRating == nil || ratings[it.ItemID].value >= *t.MinRating {
					out[it.ItemID] = t.Key
					break
				}
			}
			continue
		}
		// The middle of the place of the item, so that a tier of 10 % gets 1 item out of 10
		place, sum := (float64(i)+0.5)/float64(len(ranked))*total, 0.0
		for _, t := range list.Tiers {
			if sum += t.Share; t.Share > 0 && place < sum {
				out[it.ItemID] = t.Key
				break
			}
		}
	}
	return out
}

// mergeFixed puts the fixed items at their positions and the others around, in order.
func mergeFixed(fixed, auto []data.TierListItem) []data.TierListItem {
	sort.SliceStable(fixed, func(i, j int) bool { return fixed[i].Position < fixed[j].Position })
	out := make([]data.TierListItem, 0, len(fixed)+len(auto))
	for len(fixed) > 0 || len(auto) > 0 {
		if len(fixed) > 0 && (fixed[0].Position <= len(out) || len(auto) == 0) {
			out, fixed = append(out, fixed[0]), fixed[1:]
			continue
		}
		out, auto = append(out, auto[0]), auto[1:]
	}
	return out
}

func tierKeys(tiers data.Tiers) []string {
	keys := make([]string, len(tiers))
	for i, t := range tiers {
		keys[i] = t.Key
	}
	return keys
}

func tierPtr(key string) *string {
	if key == "" {
		return nil
	}
	return &key
}

func hashTierItems(items []data.TierListItem) string {
	h := sha256.New()
	for _, it := range items {
		fmt.Fprintf(h, "%d:%s:%d:%t:%t;", it.ItemID, it.Tier(), it.Position, it.Manual, it.FromPool)
	}
	return hex.EncodeToString(h.Sum(nil)[:16])
}

// orderTierItems sorts items tier after tier (tray last) and numbers their positions again;
// items of a tier that does not exist anymore go to the tray, free to be placed again.
func orderTierItems(tiers data.Tiers, items []data.TierListItem) []data.TierListItem {
	place := func(it data.TierListItem) int {
		if it.TierKey == nil {
			return len(tiers)
		}
		return tiers.Index(*it.TierKey)
	}
	out := append([]data.TierListItem(nil), items...)
	for i := range out {
		if out[i].TierKey != nil && place(out[i]) < 0 {
			out[i].TierKey, out[i].Manual = nil, false
			// After those of the tray
			out[i].Position += math.MaxInt32 / 2
		}
	}
	sort.SliceStable(out, func(i, j int) bool {
		if a, b := place(out[i]), place(out[j]); a != b {
			return a < b
		}
		return out[i].Position < out[j].Position
	})
	last, position := "", 0
	for i := range out {
		if i == 0 || out[i].Tier() != last {
			last, position = out[i].Tier(), 0
		}
		out[i].Position = position
		position++
	}
	return out
}

// moveTierItems puts items, in the order given, in a tier ("" = tray) before another item of it
// (0, or one not there: at the end). They are then placed by hand. Unknown items are ignored.
func moveTierItems(tiers data.Tiers, items []data.TierListItem, ids []uint, tier string, before uint) []data.TierListItem {
	byID := make(map[uint]data.TierListItem, len(items))
	for _, it := range items {
		byID[it.ItemID] = it
	}
	moving := make([]data.TierListItem, 0, len(ids))
	moved := make(map[uint]bool, len(ids))
	for _, id := range ids {
		it, ok := byID[id]
		if !ok || moved[id] {
			continue
		}
		moved[id] = true
		it.TierKey, it.Manual = tierPtr(tier), true
		moving = append(moving, it)
	}
	out := make([]data.TierListItem, 0, len(items))
	target := make([]data.TierListItem, 0, len(items))
	for _, it := range orderTierItems(tiers, items) {
		switch {
		case moved[it.ItemID]:
			// Dropped on itself or on another moved item: the place is the next one that stays
			if it.ItemID == before {
				before = nextStaying(tiers, items, it, moved)
			}
		case it.Tier() == tier:
			target = append(target, it)
		default:
			out = append(out, it)
		}
	}
	at := len(target)
	for i, it := range target {
		if before != 0 && it.ItemID == before {
			at = i
		}
	}
	target = append(target[:at], append(moving, target[at:]...)...)
	for i := range target {
		target[i].Position = i
	}
	return orderTierItems(tiers, append(out, target...))
}

// nextStaying returns the item after it, in its tier, that does not move (0: none).
func nextStaying(tiers data.Tiers, items []data.TierListItem, it data.TierListItem, moved map[uint]bool) uint {
	found := false
	for _, other := range orderTierItems(tiers, items) {
		if other.ItemID == it.ItemID {
			found = true
			continue
		}
		if found && other.Tier() == it.Tier() && !moved[other.ItemID] {
			return other.ItemID
		}
	}
	return 0
}
