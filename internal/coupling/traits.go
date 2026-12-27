package coupling

import "slices"

// Traits is what the analysis learned of a package of the project.
type Traits struct {
	// Directory is the absolute path of the package, empty when it is one of the Candidates.
	Directory string
	// Candidates are the absolute paths of the directories of which one is that of the package, when nothing says which.
	Candidates []string
	// Command says whether the package is a program: its name is main.
	Command bool
	// Functions is the number of its package-level functions, without the methods.
	Functions int
	// Methods is the number of its methods that have a body.
	Methods int
	// Types is the number of its named types.
	Types int
	// Statements is the number of those of its own code, in its functions, its methods and its function literals.
	Statements int
	// ReadWhole says that no file of it was left out, without which what is counted of it is a lower bound.
	ReadWhole bool
	// Signatures are those of its functions and of its methods that have parameters.
	Signatures []Signature
	// Prelude says whether the project declared that the package is expected to be used everywhere.
	Prelude bool
	// Volatility is what is known of how much the package is expected to change.
	Volatility VolatilityEvidence
	// Arrival is what the history says of the files that came to it from other directories, nil where its volatility is the same with the
	// commits that they had there and without them. It is inferred.
	Arrival *Arrival
	// Used is what the history says of how much of that reaches its dependents.
	Used UseEvidence
	// Unfound is what nobody could tell of how its dependents use it.
	Unfound Unfound
	// MostChangedWith is the dependency that the most commits of the package changed too. It is only of a package with more
	// dependencies than the limit, and has no commit when there is none or nobody looked.
	MostChangedWith Companion
}

// Arrival is how a package got files from other directories within the window of the history.
type Arrival struct {
	// From are the directories where the window first has these files, the one of the most of them first.
	From []Origin
	// Files is how many the package has now, whether or not they were read, tests left out.
	Files int
	// Without is the evidence of the package without any commit that changed these files where they were, and WithAll with all of them.
	// The Volatility of the package has those of the files that are certainly the same.
	Without, WithAll VolatilityEvidence
}

// CountsArrived says whether the volatility of the package is another by the commits that files had in other directories.
func (t Traits) CountsArrived() bool {
	return t.Arrival != nil && t.Arrival.Without.Volatility() != t.Volatility.Volatility()
}

// MayLackArrived says whether it would be another one with those of the files that only may be the same, which it does not count.
func (t Traits) MayLackArrived() bool {
	return t.Arrival != nil && t.Arrival.WithAll.Volatility() != t.Volatility.Volatility()
}

// Origin is a directory, as its DisplayName, that files came from.
type Origin struct {
	Directory string
	Files     []ArrivedFile
}

// ArrivedFile is a file with the path that it had, both from the analyzed directory.
type ArrivedFile struct {
	Path, Was string
	// IsChanged says that its text was another one after the move, so that its name and its lines tell that it is the same file, or all but its package clause.
	IsChanged bool
	// IsCounted says that the volatility of the package counts the commits that it had there.
	IsCounted bool
}

// Only gives the origin with those of its files that are counted, or with the others.
func (o Origin) Only(areCounted bool) Origin {
	return Origin{o.Directory, slices.DeleteFunc(slices.Clone(o.Files), func(each ArrivedFile) bool { return each.IsCounted != areCounted })}
}

// Changed is how many of the files are.
func (o Origin) Changed() int {
	count := 0
	for _, each := range o.Files {
		if each.IsChanged {
			count++
		}
	}
	return count
}

// Companion is a package that commits changed together with another, and how many.
type Companion struct {
	Package Package
	Commits int
}

// VolatilityForWriters is the evidence of how volatile the package is for those that write its variables: that of the
// package. Where nobody could read what its commits changed, the wide ones are of it too, as each may have changed one.
func (t Traits) VolatilityForWriters() VolatilityEvidence {
	evidence := t.Volatility
	if t.Used.Unreadable {
		evidence.Commits = t.CommitsWithWide()
	}
	return evidence
}

// VolatilityForDependents is the evidence of how volatile is what the dependents of the package use of it: what the project
// declared of the package, or else the commits that changed a declaration that one of them uses. Where nobody could read
// that, all of them may have, the wide ones too, and where nobody looked at it, it is that of the package. Where something of
// how they use it was not found, those count that changed any declaration that the package offers.
func (t Traits) VolatilityForDependents() VolatilityEvidence {
	evidence := t.VolatilityForWriters()
	if t.Used.Read {
		evidence.Commits = len(t.Used.Changes)
	}
	return evidence
}

// CommitsWithWide is the number of commits of the window that changed the package, those that are wide too.
func (t Traits) CommitsWithWide() int { return t.Volatility.Commits + t.Used.Wide }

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

// MostVolatile is the evidence, of these, that gives the highest volatility, where one that is not known gives way only to High.
func MostVolatile(all []VolatilityEvidence) VolatilityEvidence {
	var found VolatilityEvidence
	for i, each := range all {
		if i == 0 || each.Volatility() != found.Volatility() && higher(found.Volatility(), each.Volatility()) == each.Volatility() {
			found = each
		}
	}
	return found
}

// IsDeclared says whether the project itself declares how volatile the package is, by its subdomain or by its level.
func (e VolatilityEvidence) IsDeclared() bool { return e.Subdomain != "" || e.Override != "" }

// IsDeclaredHigh says whether the project itself declares the package volatile, by its subdomain or by its level.
func (e VolatilityEvidence) IsDeclaredHigh() bool {
	return e.IsDeclared() && e.Volatility() == HighVolatility
}

// ofHistory is the one that the commits give. When some may be missing, only High is certain: no further commit lowers it.
func (e VolatilityEvidence) ofHistory() Volatility {
	volatility := VolatilityOfCommits(e.Commits)
	if e.HistoryCut && volatility != HighVolatility {
		return UnknownVolatility
	}
	return volatility
}
