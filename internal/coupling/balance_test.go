package coupling

import "testing"

func TestTheScoreIsTheBestOfTheAlignmentAndTheStability(t *testing.T) {
	distances := []Distance{SameFunction, AdjacentPackage, DifferentPackage, ExternalModule}
	for strength, scores := range map[Strength]struct{ medium, high [4]float64 }{
		Intrusive:  {medium: [4]float64{1, 0.75, 0.5, 0.5}, high: [4]float64{1, 0.75, 0.5, 0}},
		Functional: {medium: [4]float64{0.75, 0.5, 0.5, 0.5}, high: [4]float64{0.75, 0.5, 0.25, 0.25}},
		Model:      {medium: [4]float64{0.5, 0.5, 0.5, 0.5}, high: [4]float64{0.5, 0.25, 0, 0.5}},
		Contract:   {medium: [4]float64{0.5, 0.5, 0.5, 0.75}, high: [4]float64{0.25, 0, 0.25, 0.75}},
	} {
		for i, distance := range distances {
			for volatility, want := range map[Volatility]float64{
				LowVolatility:    1,
				MediumVolatility: scores.medium[i],
				HighVolatility:   scores.high[i],
			} {
				c := Coupling{Strength: strength, Distance: distance, Volatility: volatility}
				if got := c.Score(); got != want {
					t.Errorf("the score of %s at %s with %s is %v, want %v", strength, distance, volatility, got, want)
				}
			}
		}
	}
}

func TestEachReadingOfAScoreStartsAtItsLimit(t *testing.T) {
	for _, test := range []struct {
		score float64
		want  Interpretation
		name  string
	}{
		{1, ScoreBalanced, "Balanced"},
		{0.8, ScoreBalanced, "Balanced"},
		{0.799, ScoreAcceptable, "Acceptable"},
		{0.6, ScoreAcceptable, "Acceptable"},
		{0.599, ScoreNeedsReview, "NeedsReview"},
		{0.4, ScoreNeedsReview, "NeedsReview"},
		{0.399, ScoreNeedsRefactoring, "NeedsRefactoring"},
		{0.2, ScoreNeedsRefactoring, "NeedsRefactoring"},
		{0.199, ScoreCritical, "Critical"},
		{0, ScoreCritical, "Critical"},
	} {
		if got := Interpret(test.score); got != test.want || string(got) != test.name {
			t.Errorf("the score %v reads as %q, want %q", test.score, got, test.name)
		}
	}
}
