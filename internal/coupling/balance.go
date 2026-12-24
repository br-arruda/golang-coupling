package coupling

// ScoringVersion is the one of the values of the levels, of the formula of the score and of the rule of the grade. It
// changes with any of them, so that a program that keeps the scores of two analyses knows whether it may compare them. It
// counts from the first release (ADR-003): what changed before that, when no score had been released, left it as it is.
const ScoringVersion = "1"

// Score is the balance of the coupling, from 0 to 1, the best, by the same two cuts as its classification. A coupling that
// is weak, or near, is whole whatever its volatility; of one that is strong and far it is what the volatility leaves. The
// values of the levels of these two only order them, so how far apart they are is no part of the score.
func (c Coupling) Score() float64 {
	if !c.Strength.IsStrong() || !c.Distance.IsFar() {
		return 1
	}
	return 1 - c.Volatility.Value()
}

// Classification names what the dimensions of a coupling make of it. Its text is the name a person reads.
type Classification string

// The classifications.
const (
	// HighCohesion is strong and near.
	HighCohesion Classification = "High Cohesion"
	// LooseCoupling is weak, wherever its packages are. The model calls local complexity what is weak, near and volatile, two
	// things that share little and sit together, but a reference between neighbouring directories does not show that.
	LooseCoupling Classification = "Loose Coupling"
	// Acceptable is a global complexity that a stable target makes up for.
	Acceptable Classification = "Acceptable"
	// GlobalComplexity is strong and far, of a target that may change: a Medium volatility makes up for it only in part.
	GlobalComplexity Classification = "Global Complexity"
	// NotClassified is a global complexity of which nobody knows whether a stable target makes up for it.
	NotClassified Classification = "Not Classified"
)

// ChangeProfile is what to expect when the target of a coupling changes. Whether a change propagates and what a
// propagated change costs are independent of each other; neither is a probability or an estimate of effort.
// A flag is false also when the volatility is not known, because then it cannot be said.
type ChangeProfile struct {
	Classification Classification
	// Unstable: the coupling is strong and its target volatile, so changes propagate to the source.
	Unstable bool
	// HighChangeCost: the target is far and volatile.
	HighChangeCost bool
	// HighMaintenanceEffort: the coupling is strong and its target far and volatile.
	HighMaintenanceEffort bool
}

// ChangeProfile assesses the coupling by its three dimensions. With a volatility that is not known it says only what holds
// for any: whether the coupling is one of high cohesion or a loose one.
func (c Coupling) ChangeProfile() ChangeProfile {
	profile := changeProfile(c.Strength.Value(), c.Distance.Value(), c.Volatility.Value())
	if c.Volatility.Known() {
		return profile
	}
	switch profile.Classification {
	case HighCohesion, LooseCoupling:
		return ChangeProfile{Classification: profile.Classification}
	default:
		return ChangeProfile{Classification: NotClassified}
	}
}

func changeProfile(strength, distance, volatility float64) ChangeProfile {
	strong, far, volatile := isStrong(strength), isFar(distance), volatility >= 0.75
	stable := volatility == LowVolatility.Value()
	return ChangeProfile{
		Classification:        classify(strong, far, stable),
		Unstable:              strong && volatile,
		HighChangeCost:        far && volatile,
		HighMaintenanceEffort: strong && far && volatile,
	}
}

func classify(strong, far, stable bool) Classification {
	switch {
	case !strong:
		return LooseCoupling
	case !far:
		return HighCohesion
	case stable:
		return Acceptable
	default:
		return GlobalComplexity
	}
}
