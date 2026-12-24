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

// Volatility is how much a package is expected to change. Its text is the name of the level.
type Volatility string

// The volatilities, from the most stable to the most volatile.
const (
	LowVolatility    Volatility = "Low"
	MediumVolatility Volatility = "Medium"
	HighVolatility   Volatility = "High"
)

var volatilityValues = map[Volatility]float64{LowVolatility: 0, MediumVolatility: 0.5, HighVolatility: 1}

// Value places the volatility between 0 and 1, the most volatile.
func (v Volatility) Value() float64 { return volatilityValues[v] }

// VolatilityOfChanges is the volatility of a package that this number of commits changed. The limits are for the commits
// of a whole package, which gathers several files, and not for those of one file (ADR-005).
func VolatilityOfChanges(changes int) Volatility {
	switch {
	case changes <= 5:
		return LowVolatility
	case changes <= 25:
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
	if s == Core {
		return HighVolatility
	}
	return LowVolatility
}
