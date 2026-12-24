package coupling

// Traits is what the analysis learned of a package of the project.
type Traits struct {
	// Directory is the absolute path of the package.
	Directory string
	// Command says whether the package is a program: its name is main.
	Command bool
	// Functions is the number of its package-level functions, without the methods.
	Functions int
	// Types is the number of its named types.
	Types int
	// Prelude says whether the project declared that the package is expected to be used everywhere.
	Prelude bool
	// Volatility is what is known of how much the package is expected to change.
	Volatility VolatilityEvidence
}

// VolatilityEvidence gathers all that says how volatile a package is. The strongest evidence decides, and the others stay
// at hand: the commits of a package that has a subdomain still tell whether it changes more than expected.
type VolatilityEvidence struct {
	// Subdomain is the one that the project declared for the package, empty when it declared none.
	Subdomain Subdomain
	// Override is the level that the project declared for the package, empty when it declared none.
	Override Volatility
	// HistoryRead says whether Commits was counted; without it, no commit is not a sign of stability.
	HistoryRead bool
	// Commits is the number of commits of the window that changed the package.
	Commits int
	// HistoryCut says whether the history lacks commits, as in a shallow clone, so that Commits is a lower bound.
	HistoryCut bool
}

// Basis is the evidence that decides the volatility of a package. Its text is its name.
type Basis string

// The bases, from the strongest to none.
const (
	SubdomainBasis Basis = "Subdomain"
	OverrideBasis  Basis = "Override"
	HistoryBasis   Basis = "History"
	NoBasis        Basis = "None"
)

// Basis is the strongest evidence that there is.
func (e VolatilityEvidence) Basis() Basis {
	switch {
	case e.Subdomain != "":
		return SubdomainBasis
	case e.Override != "":
		return OverrideBasis
	case e.HistoryRead:
		return HistoryBasis
	default:
		return NoBasis
	}
}

// Volatility is the one that the strongest evidence gives, not known when there is none or when it does not tell.
func (e VolatilityEvidence) Volatility() Volatility {
	switch e.Basis() {
	case SubdomainBasis:
		return e.Subdomain.Volatility()
	case OverrideBasis:
		return e.Override
	case HistoryBasis:
		return e.ofHistory()
	default:
		return UnknownVolatility
	}
}

// ofHistory is the one that the commits give. When some may be missing, only High is certain: no further commit lowers it.
func (e VolatilityEvidence) ofHistory() Volatility {
	volatility := VolatilityOfCommits(e.Commits)
	if e.HistoryCut && volatility != HighVolatility {
		return UnknownVolatility
	}
	return volatility
}
