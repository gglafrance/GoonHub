package matching

import "testing"

// Two parts of a scene align equally well with the query: the segment must not depend on the
// order of the map of the bins.
func TestAlignmentsSettleEqualScoresTheSameWay(t *testing.T) {
	build := func(firstLen, secondLen int) alignments {
		a := newAlignments(2)
		for i := range firstLen {
			a.add(7, i, i+100)
		}
		for i := range secondLen {
			a.add(7, 50+i, 50+i+400)
		}
		return a
	}
	tests := []struct {
		name                string
		firstLen, secondLen int
		start, end, delta   int
	}{
		{"the longest", 10, 20, 50, 69, 400},
		{"then the first", 20, 20, 0, 19, 100},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			for range 50 {
				got := build(tt.firstLen, tt.secondLen).matches("audio", 5, 0.5, 5)
				if len(got) != 1 {
					t.Fatalf("got %d matches, want 1", len(got))
				}
				if m := got[0]; m.QueryStart != tt.start || m.QueryEnd != tt.end || m.Delta != tt.delta {
					t.Fatalf("got segment %d-%d shift %d, want %d-%d shift %d", m.QueryStart, m.QueryEnd, m.Delta, tt.start, tt.end, tt.delta)
				}
			}
		})
	}
	t.Run("then the lowest shift", func(t *testing.T) {
		for range 50 {
			a := newAlignments(2)
			for i := range 20 {
				a.add(7, i, i+300)
				a.add(7, i, i+100)
			}
			if got := a.matches("audio", 5, 0.5, 5); len(got) != 1 || got[0].Delta != 100 {
				t.Fatalf("got %+v, want the shift 100", got)
			}
		}
	})
}
