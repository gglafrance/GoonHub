package core

import (
	"fmt"
	"reflect"
	"strings"
	"testing"

	"goonhub/internal/data"
)

// tierText writes items as "s:1,2m a:3 -:4", m marking those placed by hand.
func tierText(tiers data.Tiers, items []data.TierListItem) string {
	var parts []string
	for _, key := range append(tierKeys(tiers), "") {
		var ids []string
		for _, it := range orderTierItems(tiers, items) {
			if it.Tier() != key {
				continue
			}
			id := fmt.Sprint(it.ItemID)
			if it.Manual {
				id += "m"
			}
			ids = append(ids, id)
		}
		if len(ids) > 0 {
			name := key
			if key == "" {
				name = "-"
			}
			parts = append(parts, name+":"+strings.Join(ids, ","))
		}
	}
	return strings.Join(parts, " ")
}

func tierItem(id uint, tier string, position int, flags ...string) data.TierListItem {
	it := data.TierListItem{ItemID: id, TierKey: tierPtr(tier), Position: position}
	for _, f := range flags {
		it.Manual = it.Manual || f == "manual"
		it.FromPool = it.FromPool || f == "pool"
	}
	return it
}

func liveIDs(ids ...uint) map[uint]bool {
	out := map[uint]bool{}
	for _, id := range ids {
		out[id] = true
	}
	return out
}

func rankedFrom(best float64, ids ...uint) map[uint]tierRating {
	out := map[uint]tierRating{}
	for i, id := range ids {
		out[id] = tierRating{value: best - float64(50*i), reliable: true}
	}
	return out
}

func idRange(from, to uint) []uint {
	var ids []uint
	for id := from; id <= to; id++ {
		ids = append(ids, id)
	}
	return ids
}

func TestTierBoundariesByShare(t *testing.T) {
	list := data.TierList{Tiers: DefaultTiers(), AutoBy: data.TierAutoByShare}
	for _, tc := range []struct {
		n    uint
		want string
	}{
		{0, ""},
		{1, "b:1"},
		{2, "a:1 c:2"},
		// Places 10, 30, 50, 70 and 90 against the limits 10, 30, 70 and 90: a place on a limit
		// goes to the tier below
		{5, "a:1 b:2,3 c:4 d:5"},
		{10, "s:1 a:2,3 b:4,5,6,7 c:8,9 d:10"},
		{20, "s:1,2 a:3,4,5,6 b:7,8,9,10,11,12,13,14 c:15,16,17,18 d:19,20"},
	} {
		ids := idRange(1, tc.n)
		plan := planTierRefresh(tierPlanInput{list: list, pool: ids, hasPool: true, ratings: rankedFrom(2400, ids...), maxItems: 500})
		if got := tierText(list.Tiers, plan.items); got != tc.want {
			t.Errorf("%d items: %q, want %q", tc.n, got, tc.want)
		}
	}
	// Shares that do not add up to 100, and a tier without a share
	list.Tiers = data.Tiers{{Key: "x", Share: 1}, {Key: "none"}, {Key: "y", Share: 1}}
	plan := planTierRefresh(tierPlanInput{list: list, pool: idRange(1, 4), hasPool: true, ratings: rankedFrom(2000, 1, 2, 3, 4), maxItems: 500})
	if got := tierText(list.Tiers, plan.items); got != "x:1,2 y:3,4" {
		t.Errorf("shares = %q", got)
	}
}

func TestTierBoundariesByRating(t *testing.T) {
	list := data.TierList{Tiers: DefaultTiers(), AutoBy: data.TierAutoByRating}
	ratings := map[uint]tierRating{
		1: {1800, true}, 2: {1799.9, true}, 3: {1650, true}, 4: {1500, true}, 5: {1349, true}, 6: {-20, true}, 7: {2500, false},
	}
	plan := planTierRefresh(tierPlanInput{list: list, pool: idRange(1, 8), hasPool: true, ratings: ratings, maxItems: 500})
	if got := tierText(list.Tiers, plan.items); got != "s:1 a:2,3 b:4 d:5,6 -:7,8" {
		t.Fatalf("by rating = %q", got)
	}
	// Every tier has a floor: what is under all of them stays in the tray
	floor := 1500.0
	list.Tiers = data.Tiers{{Key: "s", MinRating: &floor}}
	plan = planTierRefresh(tierPlanInput{list: list, pool: idRange(4, 5), hasPool: true, ratings: ratings, maxItems: 500})
	if got := tierText(list.Tiers, plan.items); got != "s:4 -:5" {
		t.Fatalf("with a floor everywhere = %q", got)
	}
}

func TestManualMovesSurviveARefresh(t *testing.T) {
	list := data.TierList{Tiers: DefaultTiers(), AutoBy: data.TierAutoByShare}
	ids := idRange(1, 10)
	in := tierPlanInput{list: list, pool: ids, hasPool: true, ratings: rankedFrom(2400, ids...), maxItems: 500, live: liveIDs(ids...)}
	in.items = planTierRefresh(in).items
	if again := planTierRefresh(in); len(again.moves) != 0 || !reflect.DeepEqual(again.items, in.items) {
		t.Fatalf("a refresh without news moved %+v", again.moves)
	}
	// The worst one second in S, the best one in the tray, 5 first of its tier
	in.items = moveTierItems(list.Tiers, in.items, []uint{10}, "s", 0)
	in.items = moveTierItems(list.Tiers, in.items, []uint{1}, "", 0)
	in.items = moveTierItems(list.Tiers, in.items, []uint{5}, "b", 4)
	if got := tierText(list.Tiers, in.items); got != "s:10m a:2,3 b:5m,4,6,7 c:8,9 -:1m" {
		t.Fatalf("after the moves = %q", got)
	}
	// The ranking is turned upside down
	in.ratings = rankedFrom(2400, 10, 9, 8, 7, 6, 5, 4, 3, 2, 1)
	plan := planTierRefresh(in)
	if got := tierText(list.Tiers, plan.items); got != "s:10m a:9,8 b:5m,7,6,4 c:3,2 -:1m" {
		t.Fatalf("after the refresh = %q", got)
	}
	for _, m := range plan.moves {
		if m.ItemID == 10 || m.ItemID == 1 || m.ItemID == 5 {
			t.Errorf("an item placed by hand moved: %+v", m)
		}
	}
	// They leave neither when they are not in the pool anymore; the others do
	in.pool = []uint{9}
	plan = planTierRefresh(in)
	removed := 0
	for _, m := range plan.moves {
		if m.Removed {
			removed++
		}
	}
	if got := tierText(list.Tiers, plan.items); removed != 6 || !strings.Contains(got, "10m") || !strings.Contains(got, "1m") || !strings.Contains(got, "5m") {
		t.Fatalf("with a smaller pool = %q, %d removed", got, removed)
	}
}

func TestTierRefreshMembership(t *testing.T) {
	list := data.TierList{Tiers: DefaultTiers(), AutoBy: data.TierAutoByShare}
	in := tierPlanInput{
		list: list, hasPool: true, maxItems: 500,
		// 1 added by hand, 2 from the pool, 3 trashed at the moment, 4 without enough duels
		items: []data.TierListItem{tierItem(1, "", 0), tierItem(2, "a", 0, "pool"), tierItem(3, "a", 1, "pool"), tierItem(4, "s", 0, "pool")},
		live:  liveIDs(1, 2, 4), pool: []uint{4, 5},
		ratings: rankedFrom(2000, 5),
	}
	plan := planTierRefresh(in)
	if got := tierText(list.Tiers, plan.items); got != "a:3 b:5 -:1,4" {
		t.Fatalf("items = %q", got)
	}
	want := []TierMove{{ItemID: 2, From: "a", Removed: true}, {ItemID: 5, To: "b", Added: true}, {ItemID: 4, From: "s"}}
	if !reflect.DeepEqual(plan.moves, want) {
		t.Fatalf("moves = %+v", plan.moves)
	}
	// Without a pool nothing comes in nor leaves
	in.hasPool, in.pool = false, nil
	if got := tierText(list.Tiers, planTierRefresh(in).items); got != "a:3 -:1,2,4" {
		t.Fatalf("without a pool = %q", got)
	}
	// The limit
	in.hasPool, in.pool, in.maxItems = true, []uint{2, 4, 5, 6, 7}, 5
	if plan = planTierRefresh(in); len(plan.items) != 5 || plan.skipped != 2 {
		t.Fatalf("%d items, %d skipped", len(plan.items), plan.skipped)
	}
}

func TestMoveTierItems(t *testing.T) {
	tiers := data.Tiers{{Key: "s"}, {Key: "a"}}
	items := []data.TierListItem{tierItem(1, "s", 0), tierItem(2, "s", 1), tierItem(3, "s", 2), tierItem(4, "a", 0), tierItem(5, "", 0)}
	for _, tc := range []struct {
		name   string
		ids    []uint
		tier   string
		before uint
		want   string
	}{
		{"to the end of another tier", []uint{1}, "a", 0, "s:2,3 a:4,1m -:5"},
		{"before an item", []uint{5}, "s", 2, "s:1,5m,2,3 a:4"},
		{"several, in the order given", []uint{5, 4}, "s", 1, "s:5m,4m,1,2,3"},
		{"inside its tier", []uint{3}, "s", 1, "s:3m,1,2 a:4 -:5"},
		{"on itself", []uint{2}, "s", 2, "s:1,2m,3 a:4 -:5"},
		{"a selection on one of its items", []uint{1, 2}, "s", 2, "s:1m,2m,3 a:4 -:5"},
		{"to the tray", []uint{1, 4}, "", 5, "s:2,3 -:1m,4m,5"},
		{"unknown items", []uint{9}, "s", 0, "s:1,2,3 a:4 -:5"},
		{"before an item of another tier", []uint{1}, "a", 2, "s:2,3 a:4,1m -:5"},
	} {
		if got := tierText(tiers, moveTierItems(tiers, items, tc.ids, tc.tier, tc.before)); got != tc.want {
			t.Errorf("%s: %q, want %q", tc.name, got, tc.want)
		}
	}
	// A removed tier gives its items back to the tray, free to be placed again
	items[0].Manual = true
	if got := tierText(tiers[1:], items); got != "a:4 -:5,1,2,3" {
		t.Errorf("without the first tier: %q", got)
	}
}

func TestStarsForPlace(t *testing.T) {
	count := map[float64]int{}
	last := 5.0
	for i := 0; i < 100; i++ {
		v := starsForPlace(i, 100, 0.5, 5)
		if v > last || !validStars(v) {
			t.Fatalf("place %d: %v after %v", i, v, last)
		}
		last = v
		count[v]++
	}
	if len(count) != 10 || count[5] != 10 || count[0.5] != 10 {
		t.Fatalf("spread = %v", count)
	}
	if starsForPlace(0, 1, 2, 4) != 4 || starsForPlace(2, 3, 2, 4) != 2.5 || starsForPlace(9, 10, 3, 3) != 3 {
		t.Fatal("wrong stars for few items")
	}
}
