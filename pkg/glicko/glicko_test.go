package glicko

import (
	"math"
	"testing"
)

func near(a, b, tolerance float64) bool { return math.Abs(a-b) <= tolerance }

// The worked example of Glickman's paper, one opponent of it: 1500 (200) beats 1400 (30).
func TestUpdateMatchesTheReference(t *testing.T) {
	a, b := Rating{1500, 200}, Rating{1400, 30}
	if e := Expected(a, b); !near(e, 0.639, 0.001) {
		t.Fatalf("expected score = %v", e)
	}
	if v := g(30); !near(v, 0.9955, 0.0001) {
		t.Fatalf("g(30) = %v", v)
	}
	won, _ := Update(a, b, Win)
	// 1/(1/200² + q²·g²·E(1-E)) with the figures above
	if !near(won.Value, 1563.56, 0.5) || !near(won.Deviation, 175.2, 0.5) {
		t.Fatalf("after a win = %+v", won)
	}
}

func TestUpdateIsSymmetric(t *testing.T) {
	a, b := Rating{1620, 180}, Rating{1480, 300}
	for _, score := range []float64{Win, Draw, Loss} {
		a1, b1 := Update(a, b, score)
		b2, a2 := Update(b, a, 1-score)
		if a1 != a2 || b1 != b2 {
			t.Fatalf("score %v: %v %v != %v %v", score, a1, b1, a2, b2)
		}
		if a1.Deviation >= a.Deviation || b1.Deviation >= b.Deviation {
			t.Fatalf("score %v: a comparison must reduce the uncertainty", score)
		}
	}
	if a1, b1 := Update(Start(), Start(), Draw); a1.Value != StartValue || b1.Value != StartValue {
		t.Fatalf("a draw between equals moved them: %v %v", a1, b1)
	}
}

func TestUncertainItemsMoveMore(t *testing.T) {
	sure, unsure := Rating{1500, 60}, Rating{1500, 350}
	a, b := Update(sure, unsure, Loss)
	if sure.Value-a.Value >= b.Value-unsure.Value {
		t.Fatalf("the sure item moved by %v, the unsure one by %v", sure.Value-a.Value, b.Value-unsure.Value)
	}
}

func TestDeviationHasAFloor(t *testing.T) {
	a, b := Start(), Start()
	for i := 0; i < 5000; i++ {
		a, b = Update(a, b, Draw)
	}
	if a.Deviation != MinDeviation || b.Deviation != MinDeviation {
		t.Fatalf("deviations = %v %v", a.Deviation, b.Deviation)
	}
	if won, _ := Update(a, b, Win); won.Value <= a.Value {
		t.Fatal("an item at the floor must still move")
	}
}

func TestSeed(t *testing.T) {
	cases := []struct {
		stars float64
		want  Rating
	}{
		{0, Start()}, {-1, Start()}, {5.5, Start()}, {math.NaN(), Start()},
		{0.5, Rating{1050, SeedDeviation}}, {2.5, Rating{1450, SeedDeviation}},
		{3, Rating{1550, SeedDeviation}}, {5, Rating{1950, SeedDeviation}},
	}
	for _, c := range cases {
		if got := Seed(c.stars); got != c.want {
			t.Errorf("Seed(%v) = %+v, want %+v", c.stars, got, c.want)
		}
	}
}

func TestGainPrefersCloseAndUncertainPairs(t *testing.T) {
	x := Rating{1500, 200}
	if Gain(x, Rating{1520, 200}) <= Gain(x, Rating{1900, 200}) {
		t.Fatal("a close opponent must tell more")
	}
	if Gain(x, Rating{1500, 300}) <= Gain(x, Rating{1500, 50}) {
		t.Fatal("an uncertain opponent must have more to gain")
	}
}

func TestSettledAndComparisonsNeeded(t *testing.T) {
	if Settled(StartDeviation, 150) != 0 || Settled(150, 150) != 1 || Settled(100, 150) != 1 {
		t.Fatal("wrong bounds")
	}
	if s := Settled(200, 150); s <= 0 || s >= 1 {
		t.Fatalf("Settled(200) = %v", s)
	}
	if n := ComparisonsNeeded(StartDeviation, 150); n < 4 || n > 9 {
		t.Fatalf("from scratch = %d", n)
	}
	if ComparisonsNeeded(150, 150) != 0 || ComparisonsNeeded(StartDeviation, 150) <= ComparisonsNeeded(SeedDeviation, 150) {
		t.Fatal("a seeded item must need fewer comparisons")
	}
}
