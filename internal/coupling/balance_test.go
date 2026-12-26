package coupling

import (
	"slices"
	"testing"
)

func TestTheScoreFallsOnlyForAStrongCouplingToAFarPackageByItsVolatility(t *testing.T) {
	left := map[Volatility]float64{LowVolatility: 1, MediumVolatility: 0.5, HighVolatility: 0, UnknownVolatility: 0, "": 0}
	for volatility, rest := range left {
		for _, distance := range []Distance{SameFunction, AdjacentPackage, DifferentPackage, ExternalModule} {
			for _, weak := range []Strength{Model, Contract} {
				wantScore(t, Coupling{Strength: weak, Distance: distance, Volatility: volatility}, 1)
			}
		}
		for _, strong := range []Strength{Intrusive, Functional} {
			for _, near := range []Distance{SameFunction, AdjacentPackage} {
				wantScore(t, Coupling{Strength: strong, Distance: near, Volatility: volatility}, 1)
			}
			for _, far := range []Distance{DifferentPackage, ExternalModule} {
				wantScore(t, Coupling{Strength: strong, Distance: far, Volatility: volatility}, rest)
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
		HighCohesion: {1}, LooseCoupling: {1}, Acceptable: {1}, GlobalComplexity: {0, 0.5}, NotClassified: {0},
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

func TestAChangeProfileSeparatesPropagationFromTheCostOfAChange(t *testing.T) {
	for _, test := range []struct {
		strength, distance, volatility float64
		want                           ChangeProfile
	}{
		{0, 0, 0, ChangeProfile{Classification: LooseCoupling}},
		{0, 0, 1, ChangeProfile{Classification: LooseCoupling}},
		{0, 1, 0, ChangeProfile{Classification: LooseCoupling}},
		{0, 1, 1, ChangeProfile{Classification: LooseCoupling, HighChangeCost: true}},
		{1, 0, 0, ChangeProfile{Classification: HighCohesion}},
		{1, 0, 1, ChangeProfile{Classification: HighCohesion, Unstable: true}},
		{1, 1, 0, ChangeProfile{Classification: Acceptable}},
		{1, 1, 1, ChangeProfile{GlobalComplexity, true, true, true}},

		{0.75, 0.5, 0.75, ChangeProfile{GlobalComplexity, true, true, true}},
		{0.749, 0.5, 0.75, ChangeProfile{Classification: LooseCoupling, HighChangeCost: true}},
		{0.75, 0.499, 0.75, ChangeProfile{Classification: HighCohesion, Unstable: true}},
		{0.75, 0.5, 0.749, ChangeProfile{Classification: GlobalComplexity}},
		{0.25, 0.25, 0.5, ChangeProfile{Classification: LooseCoupling}},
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
		{Functional, DifferentPackage, LowVolatility, "Acceptable"},
		{Functional, DifferentPackage, MediumVolatility, "Global Complexity"},
		{Model, AdjacentPackage, MediumVolatility, "Loose Coupling"},
		{Functional, DifferentPackage, HighVolatility, "Global Complexity"},
		{Intrusive, ExternalModule, HighVolatility, "Global Complexity"},
		{Model, AdjacentPackage, HighVolatility, "Loose Coupling"},
		{Contract, AdjacentPackage, HighVolatility, "Loose Coupling"},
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
		{Model, AdjacentPackage, "Loose Coupling"},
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
