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

func TestAChangeProfileSeparatesPropagationFromTheCostOfAChange(t *testing.T) {
	for _, test := range []struct {
		strength, distance, volatility float64
		want                           ChangeProfile
	}{
		{0, 0, 0, ChangeProfile{Classification: Acceptable}},
		{0, 0, 1, ChangeProfile{Classification: LocalComplexity}},
		{0, 1, 0, ChangeProfile{Classification: LooseCoupling}},
		{0, 1, 1, ChangeProfile{Classification: LooseCoupling, HighChangeCost: true}},
		{1, 0, 0, ChangeProfile{Classification: HighCohesion}},
		{1, 0, 1, ChangeProfile{Classification: HighCohesion, Unstable: true}},
		{1, 1, 0, ChangeProfile{Classification: Acceptable}},
		{1, 1, 1, ChangeProfile{GlobalComplexity, true, true, true}},

		{0.75, 0.5, 0.75, ChangeProfile{GlobalComplexity, true, true, true}},
		{0.749, 0.5, 0.75, ChangeProfile{Classification: LooseCoupling, HighChangeCost: true}},
		{0.75, 0.499, 0.75, ChangeProfile{Classification: HighCohesion, Unstable: true}},
		{0.75, 0.5, 0.749, ChangeProfile{Classification: Acceptable}},
		{0.25, 0.25, 0.5, ChangeProfile{Classification: Acceptable}},
	} {
		if got := changeProfile(test.strength, test.distance, test.volatility); got != test.want {
			t.Errorf("strength %v, distance %v, volatility %v: got %+v, want %+v",
				test.strength, test.distance, test.volatility, got, test.want)
		}
	}
}

func TestACouplingIsClassifiedByItsThreeDimensions(t *testing.T) {
	for _, test := range []struct {
		strength   Strength
		distance   Distance
		volatility Volatility
		want       string
	}{
		{Intrusive, AdjacentPackage, HighVolatility, "High Cohesion"},
		{Functional, AdjacentPackage, HighVolatility, "High Cohesion"},
		{Model, DifferentPackage, HighVolatility, "Loose Coupling"},
		{Contract, DifferentPackage, HighVolatility, "Loose Coupling"},
		{Functional, DifferentPackage, MediumVolatility, "Acceptable"},
		{Model, AdjacentPackage, MediumVolatility, "Acceptable"},
		{Functional, DifferentPackage, HighVolatility, "Global Complexity"},
		{Intrusive, ExternalModule, HighVolatility, "Global Complexity"},
		{Model, AdjacentPackage, HighVolatility, "Local Complexity"},
		{Contract, AdjacentPackage, HighVolatility, "Local Complexity"},
	} {
		c := Coupling{Strength: test.strength, Distance: test.distance, Volatility: test.volatility}
		if got := c.ChangeProfile().Classification; string(got) != test.want {
			t.Errorf("%s at %s with %s is classified as %q, want %q",
				test.strength, test.distance, test.volatility, got, test.want)
		}
	}
}

func TestACouplingIsNotClassifiedByAVolatilityThatIsNotKnown(t *testing.T) {
	for _, test := range []struct {
		strength Strength
		distance Distance
		want     string
	}{
		{Functional, AdjacentPackage, "High Cohesion"},
		{Model, DifferentPackage, "Loose Coupling"},
		{Functional, DifferentPackage, "Not Classified"},
		{Model, AdjacentPackage, "Not Classified"},
	} {
		for _, volatility := range []Volatility{UnknownVolatility, ""} {
			c := Coupling{Strength: test.strength, Distance: test.distance, Volatility: volatility}
			if got, want := c.ChangeProfile(), (ChangeProfile{Classification: Classification(test.want)}); got != want {
				t.Errorf("%s at %s with the volatility %q has the profile %+v, want %+v",
					test.strength, test.distance, volatility, got, want)
			}
		}
	}
}
