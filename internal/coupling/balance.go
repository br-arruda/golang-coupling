package coupling

import "math"

// Score is the balance of the coupling, from 0 to 1, the best: strength and distance make up for each other, and a
// stable target makes up for both.
func (c Coupling) Score() float64 {
	return max(math.Abs(c.Strength.Value()-c.Distance.Value()), 1-c.Volatility.Value())
}

// Interpretation is how a score reads. Its text is the name of the reading.
type Interpretation string

// The interpretations, from the best to the worst.
const (
	ScoreBalanced         Interpretation = "Balanced"
	ScoreAcceptable       Interpretation = "Acceptable"
	ScoreNeedsReview      Interpretation = "NeedsReview"
	ScoreNeedsRefactoring Interpretation = "NeedsRefactoring"
	ScoreCritical         Interpretation = "Critical"
)

// Interpret reads a score of balance.
func Interpret(score float64) Interpretation {
	switch {
	case score >= 0.8:
		return ScoreBalanced
	case score >= 0.6:
		return ScoreAcceptable
	case score >= 0.4:
		return ScoreNeedsReview
	case score >= 0.2:
		return ScoreNeedsRefactoring
	default:
		return ScoreCritical
	}
}
