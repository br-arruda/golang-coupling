package coupling

import (
	"slices"
	"testing"
)

func TestTheScoreIsWholeOnOppositeSidesOfTheCutsAndElseWhatTheVolatilityLeaves(t *testing.T) {
	left := map[Volatility]float64{LowVolatility: 1, MediumVolatility: 0.5, HighVolatility: 0, UnknownVolatility: 0, "": 0}
	near, far := []Distance{SameFunction, AdjacentPackage}, []Distance{DifferentPackage, ExternalModule}
	for _, side := range []struct {
		strengths []Strength
		opposite  []Distance
		same      []Distance
	}{
		{[]Strength{Intrusive, Functional}, near, far},
		{[]Strength{Model, Contract}, far, near},
	} {
		for _, strength := range side.strengths {
			for volatility, rest := range left {
				for _, distance := range side.opposite {
					wantScore(t, Coupling{Strength: strength, Distance: distance, Volatility: volatility}, 1)
				}
				for _, distance := range side.same {
					wantScore(t, Coupling{Strength: strength, Distance: distance, Volatility: volatility}, rest)
				}
			}
		}
	}
}

func wantScore(t *testing.T, c Coupling, want float64) {
	t.Helper()
	if got := c.Score(); got != want {
		t.Errorf("the score of %s at %s with the volatility %q is %v, want %v", c.Strength, c.Distance, c.Volatility, got, want)
	}
}

func TestTheScoreOfACouplingSaysWhatItsClassificationSays(t *testing.T) {
	said := map[Classification][]float64{
		HighCohesion: {1}, LooseCoupling: {1}, Acceptable: {0.5, 1}, GlobalComplexity: {0}, LocalComplexity: {0}, NotClassified: {0},
	}
	reached := map[Classification]bool{}
	for _, strength := range []Strength{Intrusive, Functional, Model, Contract} {
		for _, distance := range []Distance{SameFunction, AdjacentPackage, DifferentPackage, ExternalModule} {
			for _, volatility := range []Volatility{LowVolatility, MediumVolatility, HighVolatility, UnknownVolatility} {
				c := Coupling{Strength: strength, Distance: distance, Volatility: volatility}
				classification := c.ChangeProfile().Classification
				reached[classification] = true
				if got := c.Score(); !slices.Contains(said[classification], got) {
					t.Errorf("%s at %s with %s is %s and scores %v, want one of %v",
						strength, distance, volatility, classification, got, said[classification])
				}
			}
		}
	}
	if len(reached) != len(said) {
		t.Errorf("the combinations reach the classifications %v, want all %d", reached, len(said))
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
