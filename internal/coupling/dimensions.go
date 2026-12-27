package coupling

// Strength is how much knowledge the source of a coupling shares with its target. Its text is the name of the level.
type Strength string

// The strengths, from the strongest to the weakest.
const (
	Intrusive  Strength = "Intrusive"
	Functional Strength = "Functional"
	Model      Strength = "Model"
	Contract   Strength = "Contract"
)

var strengthValues = map[Strength]float64{Intrusive: 1, Functional: 0.75, Model: 0.5, Contract: 0.25}

// Value places the strength between 0 and 1, the strongest.
func (s Strength) Value() float64 { return strengthValues[s] }

// IsStrong says whether the strength is on the strong side of the cut of ADR-007: Functional or Intrusive.
func (s Strength) IsStrong() bool { return isStrong(s.Value()) }

func isStrong(strength float64) bool { return strength >= Functional.Value() }

// Distance is how far apart the two packages of a coupling are. Its text is the name of the level.
type Distance string

// The distances, from the closest to the farthest.
const (
	// SameFunction completes the vocabulary of the model: no two packages are at this distance (ADR-003).
	SameFunction     Distance = "SameFunction"
	AdjacentPackage  Distance = "AdjacentPackage"
	DifferentPackage Distance = "DifferentPackage"
	ExternalModule   Distance = "ExternalModule"
)

var distanceValues = map[Distance]float64{SameFunction: 0, AdjacentPackage: 0.25, DifferentPackage: 0.5, ExternalModule: 1}

// Value places the distance between 0 and 1, the farthest.
func (d Distance) Value() float64 { return distanceValues[d] }

// IsFar says whether the distance is on the far side of the cut of ADR-003: a different package or an external module.
func (d Distance) IsFar() bool { return isFar(d.Value()) }

func isFar(distance float64) bool { return distance >= DifferentPackage.Value() }

// Volatility is how much a package is expected to change. Its text is the name of the level.
type Volatility string

// The volatilities, from the most stable to the most volatile.
const (
	LowVolatility    Volatility = "Low"
	MediumVolatility Volatility = "Medium"
	HighVolatility   Volatility = "High"
	// UnknownVolatility is none of the levels: nothing says how much the package is expected to change.
	UnknownVolatility Volatility = "Unknown"
)

var volatilityValues = map[Volatility]float64{LowVolatility: 0, MediumVolatility: 0.5, HighVolatility: 1}

// Value places the volatility between 0 and 1, the most volatile. What is not known is not stable: it weighs as High.
func (v Volatility) Value() float64 {
	if !v.Known() {
		return volatilityValues[HighVolatility]
	}
	return volatilityValues[v]
}

// Known says whether the volatility is one of the levels.
func (v Volatility) Known() bool {
	_, known := volatilityValues[v]
	return known
}

// higher is the greater of two volatilities. What is not known gives way only to High, which nothing exceeds.
func higher(one, other Volatility) Volatility {
	if one.Value() > other.Value() || one.Value() == other.Value() && one.Known() {
		return one
	}
	return other
}

// The most commits with which the volatility of a package is still of a level. More than the last is High.
const (
	MostCommitsOfLow    = 5
	MostCommitsOfMedium = 25
)

// VolatilityOfCommits is the volatility of a package that this number of commits changed. The limits are for the commits
// of a whole package, which gathers several files, and not for those of one file (ADR-005).
func VolatilityOfCommits(commits int) Volatility {
	switch {
	case commits <= MostCommitsOfLow:
		return LowVolatility
	case commits <= MostCommitsOfMedium:
		return MediumVolatility
	default:
		return HighVolatility
	}
}

// Subdomain is the part a package plays in the business, in the sense of domain-driven design.
type Subdomain string

// The subdomains.
const (
	// Core is what sets the business apart.
	Core Subdomain = "Core"
	// Supporting is what the business needs and does not set it apart.
	Supporting Subdomain = "Supporting"
	// Generic is a problem already solved, the same for every business.
	Generic Subdomain = "Generic"
)

// Volatility is the essential one: that of the business, whatever the history of the code.
func (s Subdomain) Volatility() Volatility {
	switch s {
	case Core:
		return HighVolatility
	case Supporting, Generic:
		return LowVolatility
	default:
		return UnknownVolatility
	}
}
