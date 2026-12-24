package coupling

import "slices"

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
	// Signatures are those of its functions and of its methods that have parameters.
	Signatures []Signature
	// Prelude says whether the project declared that the package is expected to be used everywhere.
	Prelude bool
	// Volatility is what is known of how much the package is expected to change.
	Volatility VolatilityEvidence
	// Exports is what the history says of how much of that its dependents see.
	Exports ExportEvidence
}

// ExportEvidence is what the commits of the window did to the declarations that a package exports. Its zero value says that
// nobody looked, which is no sign of stability.
type ExportEvidence struct {
	// Read says whether the commits were looked at.
	Read bool
	// Commits is the number of those that changed, removed or added a declaration, a lower bound when the history is cut.
	Commits int
	// Changed are the names of these declarations, "Name" or "Type.Method", in alphabetical order.
	Changed []string
	// Generated and Files say of a package that was not looked at because a tool wrote most of its files how many of them it
	// wrote, and how many there are. They are 0 for any other.
	Generated, Files int
	// Unreadable says of a package to look at that the repository did not give the earlier versions of its files.
	Unreadable bool
}

// VolatilityOfExports is the evidence of how volatile is what the dependents of the package see: what the project declared
// of the package, or else the commits that changed what it exports. Where nobody looked at them, it is that of the package.
func (t Traits) VolatilityOfExports() VolatilityEvidence {
	evidence := t.Volatility
	if t.Exports.Read {
		evidence.Commits = t.Exports.Commits
	}
	return evidence
}

// LeftUnchanged says whether the history shows that no commit of the window changed a declaration with one of these names.
// It does not when nobody looked, nor when it lacks commits.
func (t Traits) LeftUnchanged(names ...string) bool {
	return t.Exports.Read && !t.Volatility.HistoryCut && !slices.ContainsFunc(names, func(name string) bool {
		return slices.Contains(t.Exports.Changed, name)
	})
}

// Signature is what a function or a method takes, and where it is declared. Its receiver is no parameter.
type Signature struct {
	// Name is the one of the function, with the name of its type in front when it is a method: "Client.Do".
	Name string
	// File is the path from the analyzed directory, with "/".
	File string
	Line int
	// Parameters is the number of them, and Basic of those whose type is one that Go predeclares for a boolean, a number or
	// a string, or a pointer to it, a slice of it or an array of it.
	Parameters, Basic int
}

// VolatilityEvidence gathers all that says how volatile a package is. The strongest evidence decides, and the others stay
// at hand: the commits of a package that has a subdomain still tell whether it changes more than expected.
type VolatilityEvidence struct {
	// Subdomain is the one that the project declared for the package, empty when it declared none.
	Subdomain Subdomain
	// Override is the level that the project declared for the package, empty when it declared none.
	Override Volatility
	// HistoryRead says whether Commits and Days were counted; without it, no commit is not a sign of stability.
	HistoryRead bool
	// Commits is the number of commits of the window that changed the package.
	Commits int
	// Days is the number of days, in UTC, on which those commits were made. They tell a package that keeps changing from
	// one that many commits wrote at once. The volatility does not rest on them.
	Days int
	// HistoryCut says whether the history lacks commits, as in a shallow clone, so that Commits and Days are lower bounds.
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

// IsDeclaredHigh says whether the project itself declares the package volatile, by its subdomain or by its level.
func (e VolatilityEvidence) IsDeclaredHigh() bool {
	return e.Volatility() == HighVolatility && e.Basis() != HistoryBasis
}

// ofHistory is the one that the commits give. When some may be missing, only High is certain: no further commit lowers it.
func (e VolatilityEvidence) ofHistory() Volatility {
	volatility := VolatilityOfCommits(e.Commits)
	if e.HistoryCut && volatility != HighVolatility {
		return UnknownVolatility
	}
	return volatility
}
