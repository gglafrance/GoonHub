// Package glicko rates items from pairwise comparisons with the Glicko system (Glickman, 1999):
// a rating and a deviation, its uncertainty. Compared with Elo, an item seen a few times moves
// fast and one seen often moves slowly, and the deviation tells how far the rating can be
// trusted. Each comparison is its own rating period (the tastes of one person, no inactivity
// inflation), so the ratings are a pure function of the seeds and of the ordered comparisons:
// replaying the same history gives the same bits (docs/DUELS.md).
package glicko

import "math"

const (
	// StartValue and StartDeviation are the rating of an item nothing is known about.
	StartValue     = 1500.0
	StartDeviation = 350.0
	// SeedDeviation is the deviation of an item seeded from a 0.5 to 5 star rating: a real hint,
	// but one the comparisons can still overturn.
	SeedDeviation = 200.0
	// MinDeviation keeps a much compared item movable (tastes change).
	MinDeviation = 40.0
	// SeedStep is the rating distance between two half stars.
	SeedStep = 100.0

	minStars = 0.5
	maxStars = 5.0
)

// Scores of the first item of a comparison.
const (
	Win  = 1.0
	Draw = 0.5
	Loss = 0.0
)

var q = math.Ln10 / 400

// Rating is the strength of an item and its uncertainty (one standard deviation).
type Rating struct {
	Value     float64
	Deviation float64
}

// Start is the rating of an unknown item.
func Start() Rating { return Rating{Value: StartValue, Deviation: StartDeviation} }

// Seed is the first rating of an item its user rated (0.5 to 5 stars, by halves); any other
// value (0: not rated) gives Start. The middle of the scale (2.75) is StartValue.
func Seed(stars float64) Rating {
	if stars < minStars || stars > maxStars || math.IsNaN(stars) {
		return Start()
	}
	return Rating{Value: StartValue + (stars*2-5.5)*SeedStep, Deviation: SeedDeviation}
}

func g(deviation float64) float64 {
	return 1 / math.Sqrt(1+3*q*q*deviation*deviation/(math.Pi*math.Pi))
}

// Expected is the expected score of a against b (0 to 1).
func Expected(a, b Rating) float64 {
	return 1 / (1 + math.Pow(10, -g(b.Deviation)*(a.Value-b.Value)/400))
}

// information is what one comparison against b tells about a (1/d² in Glickman's paper).
func information(a, b Rating) float64 {
	gb := g(b.Deviation)
	e := Expected(a, b)
	return q * q * gb * gb * e * (1 - e)
}

func updateOne(a, b Rating, score float64) Rating {
	inv := 1/(a.Deviation*a.Deviation) + information(a, b)
	return Rating{
		Value:     a.Value + q/inv*g(b.Deviation)*(score-Expected(a, b)),
		Deviation: math.Max(MinDeviation, math.Sqrt(1/inv)),
	}
}

// Update returns the ratings of a and b after one comparison; score is the score of a (Win,
// Draw or Loss). Both are computed from the ratings before the comparison.
func Update(a, b Rating, score float64) (Rating, Rating) {
	return updateOne(a, b, score), updateOne(b, a, 1-score)
}

// Gain is how much uncertainty one comparison removes from both items, whatever its result:
// the bigger, the more informative the pair (uncertain items of close ratings).
func Gain(a, b Rating) float64 {
	after := func(x, y Rating) float64 {
		return math.Sqrt(1 / (1/(x.Deviation*x.Deviation) + information(x, y)))
	}
	return (a.Deviation - after(a, b)) + (b.Deviation - after(b, a))
}

// typicalInformation is what a comparison between two evenly matched items of a middling
// deviation tells, for the estimates.
var typicalInformation = func() float64 {
	x := Rating{Value: StartValue, Deviation: SeedDeviation}
	return information(x, x)
}()

// ComparisonsNeeded estimates how many more comparisons bring a deviation down to target.
func ComparisonsNeeded(deviation, target float64) int {
	if deviation <= target || target <= 0 {
		return 0
	}
	return int(math.Ceil((1/(target*target) - 1/(deviation*deviation)) / typicalInformation))
}

// Settled is how far an item is from unknown (0) to a target deviation (1), in information
// (1/deviation²), which grows evenly with the comparisons.
func Settled(deviation, target float64) float64 {
	if deviation <= target {
		return 1
	}
	start := 1 / (StartDeviation * StartDeviation)
	goal := 1 / (target * target)
	if goal <= start {
		return 1
	}
	return math.Max(0, math.Min(1, (1/(deviation*deviation)-start)/(goal-start)))
}
