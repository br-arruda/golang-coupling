package balance

import (
	"slices"
	"sync"

	"github.com/br-arruda/golang-coupling/internal/coupling"
)

// Cause is why an issue is new, worsened or resolved though no package of it changed. Its text is short, in kebab-case, and
// never changes.
type Cause string

// The causes. Each is told only when the two analyses show it.
const (
	// OtherDependents is for a package on which other ones depend than did.
	OtherDependents Cause = "other-dependents"
	// OtherUses is for a package that uses another otherwise, as it was read: other packages, or a go.mod, decide what a name is
	// and which packages are of the project.
	OtherUses Cause = "other-uses"
	// OtherTie is for two packages that change together, when what explains it in the code is on one side only, as the import
	// of a test.
	OtherTie Cause = "other-tie"
	// OtherCommits is for a package for which other commits count than did.
	OtherCommits Cause = "other-commits"
	// OtherRank is for a package that is told by how often the others change too.
	OtherRank Cause = "other-rank"
	// NotFound is for all the rest.
	NotFound Cause = "not-found"
)

// Sides are a project as it was and as it is.
type Sides struct{ Before, After *coupling.Project }

// Attributed is an issue that changed, with whether the change touched a package of it.
type Attributed struct {
	Change
	// Causes are why it is there when no package of it changed. There is none when one did.
	Causes []Cause
}

// IsApart says whether no package of the issue changed.
func (a Attributed) IsApart() bool { return len(a.Causes) > 0 }

// Attribution has the issues of a comparison, those with a changed package first.
type Attribution struct{ New, Worsened, Resolved []Attributed }

// Attribute tells the issues with a package that changed, as their source or their target, from the others. The changed
// packages are given by their DisplayName.
func (c Comparison) Attribute(sides Sides, changed []string) Attribution {
	both := bothSides{sideOf(sides.Before), sideOf(sides.After)}
	of := func(changes []Change, at side) []Attributed {
		all := make([]Attributed, len(changes))
		for i, change := range changes {
			all[i].Change = change
			if !slices.Contains(changed, at.names[change.Source]) && !slices.Contains(changed, at.names[change.Target]) {
				all[i].Causes = both.causes(change.Issue, at)
			}
		}
		slices.SortStableFunc(all, func(a, b Attributed) int { return falseFirst(a.IsApart(), b.IsApart()) })
		return all
	}
	return Attribution{
		New: of(NewOnes(c.New), both.after), Worsened: of(c.Worsened, both.after), Resolved: of(NewOnes(c.Resolved), both.before),
	}
}

// side is a project with what is looked for in it.
type side struct {
	*coupling.Project
	// names are those by which the packages are the same on both sides, by import path, and packages has them by these names.
	names    map[string]string
	packages map[string]coupling.Package
	// couplings are made only when one is asked for.
	couplings func() map[[2]coupling.Package]coupling.Coupling
}

func sideOf(project *coupling.Project) side {
	of := side{project, project.DisplayNames(), map[string]coupling.Package{}, sync.OnceValue(func() map[[2]coupling.Package]coupling.Coupling {
		all := map[[2]coupling.Package]coupling.Coupling{}
		for _, each := range project.Couplings() {
			all[[2]coupling.Package{each.Source, each.Target}] = each
		}
		return all
	})}
	for _, each := range project.Packages() {
		of.packages[of.names[each.ImportPath]] = each
	}
	return of
}

// namesOf are the names of these packages, in order.
func (s side) namesOf(packages []coupling.Package) []string {
	names := make([]string, len(packages))
	for i, each := range packages {
		names[i] = s.names[each.ImportPath]
	}
	slices.Sort(names)
	return names
}

type bothSides struct{ before, after side }

// twoSided is a package as each side has it, empty on one that does not.
type twoSided struct{ before, after coupling.Package }

// find looks for the package with this import path on one side. A text that is none, as a count, finds none.
func (s bothSides) find(importPath string, at side) twoSided {
	name := at.names[importPath]
	return twoSided{s.before.packages[name], s.after.packages[name]}
}

// causes looks for what the issue rests on that is not the same on both sides. Its import paths are those of one of them.
func (s bothSides) causes(issue Issue, at side) []Cause {
	source, target := s.find(issue.Source, at), s.find(issue.Target, at)
	packages := []twoSided{source, target}
	var causes []Cause
	tell := func(cause Cause, isSo bool) {
		if isSo {
			causes = append(causes, cause)
		}
	}
	switch issue.Kind {
	case HighAfferentCoupling:
		tell(OtherDependents, s.differ(target, (*coupling.Project).Dependents))
	case HighEfferentCoupling:
		tell(OtherDependents, s.before.IsEntrypoint(source.before) != s.after.IsEntrypoint(source.after))
		tell(OtherUses, s.differ(source, (*coupling.Project).Dependencies))
	case GlobalComplexity, CascadingChangeRisk:
		was, is := s.before.couplings()[[2]coupling.Package{source.before, target.before}], s.after.couplings()[[2]coupling.Package{source.after, target.after}]
		tell(OtherUses, !slices.EqualFunc(was.References, is.References, func(a, b coupling.Reference) bool { return a.Kind == b.Kind && a.Name == b.Name }))
		for _, each := range s.after.WrittenTypes(is) {
			packages = append(packages, s.find(each.Package.ImportPath, s.after))
		}
	case HiddenCoupling:
		if isExpectedTogether(s.before.Project, source.before, target.before) != isExpectedTogether(s.after.Project, source.after, target.after) {
			return []Cause{OtherTie}
		}
		return []Cause{OtherCommits} // their files are the same, so what is not is the commits that changed them together
	case GodPackage, PrimitiveObsession, AccidentalVolatility:
	}
	tell(OtherCommits, slices.ContainsFunc(packages, s.isOfOtherCommits))
	tell(OtherRank, issue.Kind == AccidentalVolatility && len(causes) == 0)
	tell(NotFound, len(causes) == 0)
	return causes
}

// differ says whether the neighbours of a package are not the same on both sides.
func (s bothSides) differ(pkg twoSided, neighbours func(*coupling.Project, coupling.Package) []coupling.Package) bool {
	return !slices.Equal(s.before.namesOf(neighbours(s.before.Project, pkg.before)), s.after.namesOf(neighbours(s.after.Project, pkg.after)))
}

// isOfOtherCommits says whether the commits that count for the package are not those that counted. What was looked at on one side
// alone does not tell.
func (s bothSides) isOfOtherCommits(pkg twoSided) bool {
	was, isBefore := s.before.Traits(pkg.before)
	is, isAfter := s.after.Traits(pkg.after)
	if !isBefore || !isAfter {
		return false
	}
	areLookedAt := was.Used.Read && is.Used.Read
	return was.Volatility != is.Volatility || areLookedAt && (was.Used.Wide != is.Used.Wide || len(was.Used.Changes) != len(is.Used.Changes))
}
