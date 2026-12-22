package swipe

import (
	"reflect"
	"slices"
	"testing"

	"goonhub/internal/data"
)

func TestCardOrder(t *testing.T) {
	var cards []data.SwipeCardRef
	for i := uint(1); i <= 40; i++ {
		cards = append(cards, data.SwipeCardRef{SceneID: i, Batch: int(i-1) / 20})
	}
	a, b := cardOrder(cards, 1), cardOrder(cards, 2)
	if !reflect.DeepEqual(a, cardOrder(cards, 1)) {
		t.Fatal("the order of a member changes from one call to the next")
	}
	if reflect.DeepEqual(a, b) {
		t.Fatal("two members have the same order")
	}
	for i, id := range a {
		if want := i / 20; int(id-1)/20 != want {
			t.Fatalf("card %d (position %d) is out of its batch", id, i)
		}
	}
	// A card voted on goes away without moving the others
	rest := slices.DeleteFunc(slices.Clone(cards), func(c data.SwipeCardRef) bool { return c.SceneID == a[0] })
	if !reflect.DeepEqual(cardOrder(rest, 1), a[1:]) {
		t.Fatal("a vote reorders the remaining cards")
	}
}

func TestDropTwins(t *testing.T) {
	tests := []struct {
		name  string
		ids   []uint
		deck  []uint
		links [][2]uint
		want  []uint
	}{
		{"no link", []uint{3, 1, 2}, nil, nil, []uint{3, 1, 2}},
		{"given twice", []uint{3, 1, 3}, nil, nil, []uint{3, 1}},
		{"copies keep the first", []uint{3, 1, 2}, nil, [][2]uint{{1, 3}}, []uint{3, 2}},
		{"copies linked by a third scene", []uint{3, 1, 2}, nil, [][2]uint{{1, 9}, {9, 3}}, []uint{3, 2}},
		{"copy of a scene already in the deck", []uint{3, 1, 2}, []uint{7}, [][2]uint{{7, 1}}, []uint{3, 2}},
		{"already in the deck", []uint{3, 1}, []uint{1}, nil, []uint{3}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := dropTwins(tt.ids, tt.deck, tt.links); !reflect.DeepEqual(got, tt.want) {
				t.Fatalf("got %v, want %v", got, tt.want)
			}
		})
	}
}

func TestSharedWeights(t *testing.T) {
	profiles := []data.TasteProfile{
		// 50 likes: tag 1 (rare), tag 2 (on half of the library)
		{UserID: 1, Tags: []data.TasteItem{{ID: 1, Weight: 40, DF: 10}, {ID: 2, Weight: 40, DF: 500}}},
		// 1 like only: counts as much
		{UserID: 2, Tags: []data.TasteItem{{ID: 1, Weight: 1, DF: 10}}, Actors: []data.TasteItem{{ID: 7, Weight: 2}}},
		{UserID: 3},
	}
	tags, actors := sharedWeights(profiles, 1000)
	weight := map[uint]float64{}
	for _, it := range tags {
		weight[it.ID] = it.Weight
	}
	if weight[1] != 2 {
		t.Errorf("shared rare tag weighs %v, want 2 (1 per member)", weight[1])
	}
	if weight[2] <= 0 || weight[2] >= 0.5 {
		t.Errorf("common tag weighs %v, want little", weight[2])
	}
	if len(actors) != 1 || actors[0].ID != 7 || actors[0].Weight != 1 {
		t.Errorf("actors = %+v", actors)
	}
}
