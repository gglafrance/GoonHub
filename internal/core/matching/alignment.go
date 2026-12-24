package matching

// alignment is a group of hits of one scene that share the same shift (delta) with the query.
// Positions are counted once each (not the raw hits): a query position that hits the same scene
// several times (repeated values, several chunk partitions) must not inflate the score.
type alignment struct {
	queryPositions map[int]struct{}
	minQuery       int
	maxQuery       int
	deltaSum       int
	deltaCount     int
}

// alignments groups the hits by scene, then by delta bin of deltaTolerance positions.
type alignments struct {
	deltaTolerance int
	scenes         map[uint]map[int]*alignment
}

func newAlignments(deltaTolerance int) alignments {
	if deltaTolerance <= 0 {
		deltaTolerance = 2
	}
	return alignments{deltaTolerance: deltaTolerance, scenes: make(map[uint]map[int]*alignment)}
}

// add records that a position of the query hits a position of a scene.
func (a alignments) add(sceneID uint, queryPos, scenePos int) {
	delta := scenePos - queryPos
	binKey := floorDiv(delta, a.deltaTolerance)

	bins := a.scenes[sceneID]
	if bins == nil {
		bins = make(map[int]*alignment)
		a.scenes[sceneID] = bins
	}
	al := bins[binKey]
	if al == nil {
		al = &alignment{queryPositions: make(map[int]struct{}), minQuery: queryPos, maxQuery: queryPos}
		bins[binKey] = al
	}
	al.queryPositions[queryPos] = struct{}{}
	al.deltaSum += delta
	al.deltaCount++
	al.minQuery = min(al.minQuery, queryPos)
	al.maxQuery = max(al.maxQuery, queryPos)
}

// matches returns the best alignment of each scene that passes the three gates (minCount,
// minSpan, densityThreshold). Every bin goes through the gates before the densest is selected:
// a large sparse bin must not win over a smaller dense one that is a valid match. Equal scores
// are settled the same way every time (see better).
func (a alignments) matches(matchType string, minCount int, densityThreshold float64, minSpan int) []MatchResult {
	var results []MatchResult
	for sceneID, bins := range a.scenes {
		var bestScore float64
		var best *alignment
		var bestBin int
		for bin, al := range bins {
			count := len(al.queryPositions)
			span := al.maxQuery - al.minQuery + 1
			if count < minCount || (minSpan > 0 && span < minSpan) {
				continue
			}
			// span >= count >= 1: the positions are distinct
			score := float64(count) / float64(span)
			if score < densityThreshold || score < bestScore {
				continue
			}
			if best == nil || score > bestScore || better(al, best, bin, bestBin) {
				bestScore, best, bestBin = score, al, bin
			}
		}
		if best != nil {
			results = append(results, MatchResult{
				SceneID:         sceneID,
				ConfidenceScore: bestScore,
				MatchType:       matchType,
				QueryStart:      best.minQuery,
				QueryEnd:        best.maxQuery,
				Delta:           best.deltaSum / best.deltaCount,
			})
		}
	}
	return results
}

// better chooses between two alignments of the same score: the one with more positions, then the
// one starting first, then the lowest shift. The order of the bins (a map) must not decide, or
// the segment of a match would change from one run to the next.
func better(a, b *alignment, binA, binB int) bool {
	if len(a.queryPositions) != len(b.queryPositions) {
		return len(a.queryPositions) > len(b.queryPositions)
	}
	if a.minQuery != b.minQuery {
		return a.minQuery < b.minQuery
	}
	return binA < binB
}
