package balance

import (
	"cmp"
	"maps"
	"slices"

	"github.com/br-arruda/golang-coupling/internal/coupling"
)

// Ends are the import paths of the two packages of a coupling.
type Ends struct{ Source, Target string }

// Unsure is what of the later project cannot be compared, as what it was is not known: every coupling of some packages, by their
// import paths, and some couplings.
type Unsure struct {
	Packages  map[string]bool
	Couplings map[Ends]bool
	// OnlyRead are those of Couplings that no name that is gone made strong ones, as the code of the revision shows by what it did
	// with each: they were strong only by what is there. How many couplings there were, and whether two packages were tied, is as unsure by them.
	OnlyRead map[Ends]bool
	// Lacking are the couplings that the code of the revision has through what its files do not have, by the import paths there.
	// Each may be one more than those that the revision shows, whatever became of its packages.
	Lacking map[Ends]bool
}

func (u Unsure) has(ends Ends) bool {
	return u.Packages[ends.Source] || u.Packages[ends.Target] || u.Couplings[ends]
}

// isKnown says whether what the revision shows of an issue is all that there was: one about a strong coupling that nothing that is gone made
// so. One that it does not show is then new.
func (u Unsure) isKnown(issue Issue) bool {
	return issue.isOfStrongCoupling() && u.OnlyRead[Ends{issue.Source, issue.Target}] &&
		!u.Packages[issue.Source] && !u.Packages[issue.Target]
}

// lacksWayOf says whether the severity that the issue about a strong coupling had at the revision may be less than what it was: a
// write there goes through something that was not found, and the code of its package used names that the files of the revision do not
// have.
func (u Unsure) lacksWayOf(change Change, before *coupling.Project) bool {
	isLacking := func(each Ends) bool { return each.Source == change.Source }
	if !change.Was.isOfStrongCoupling() || !slices.ContainsFunc(slices.Collect(maps.Keys(u.Couplings)), isLacking) {
		return false
	}
	return slices.ContainsFunc(before.Couplings(), func(each coupling.Coupling) bool {
		return each.Source.ImportPath == change.Was.Source && each.Target.ImportPath == change.Was.Target && before.LacksOnTheWay(each)
	})
}

// isOfStrongCoupling says whether the issue is about one strong coupling.
func (i Issue) isOfStrongCoupling() bool {
	return i.Kind == GlobalComplexity || i.Kind == CascadingChangeRisk
}

// SetAside is the comparison with the issues that rest on what is not sure as not compared. They are of these two projects, with
// these limits. An issue rests only on what it is about, and never on another coupling of its packages:
//   - a Global Complexity or a Cascading Change Risk, on the coupling of its source with its target, unless the revision only read what
//     is gone; one that is worse rests also on all that the writes of the revision went through;
//   - a Hidden Coupling, on what ties its two packages, either of which may refer to the other;
//   - a High Afferent Coupling, on the couplings whose target is its package, and a High Efferent Coupling on those whose source is:
//     the ones that it counts;
//   - a God Package, a Primitive Obsession and an Accidental Volatility, on no coupling: on their package alone.
//
// Every issue rests also on the packages that it names, when nobody knows what one of them was.
func (c Comparison) SetAside(unsure Unsure, before, after *coupling.Project, limits Limits) Comparison {
	if len(unsure.Packages)+len(unsure.Couplings)+len(unsure.Lacking) == 0 {
		return c
	}
	hubs := hubs{unsure, before, after, limits}
	isUnsure := func(issue Issue, isUnsureHub func(hub) bool) bool {
		if hub, isHub := hubs.of(issue); isHub {
			return isUnsureHub(hub)
		}
		return unsure.has(Ends{issue.Source, issue.Target}) || issue.Kind == HiddenCoupling && unsure.has(Ends{issue.Target, issue.Source})
	}
	var aside, resolved []Issue
	c.New = slices.DeleteFunc(slices.Clone(c.New), func(each Issue) bool {
		return addWhen(!unsure.isKnown(each) && isUnsure(each, hub.mayHaveBeenOne), &aside, each)
	})
	c.Worsened = slices.DeleteFunc(slices.Clone(c.Worsened), func(each Change) bool {
		isOne := !unsure.isKnown(each.Issue) && isUnsure(each.Issue, func(of hub) bool { return of.mayHaveBeenAsBad(each) })
		return addWhen(isOne || unsure.lacksWayOf(each, before), &aside, each.Issue)
	})
	c.Resolved = slices.DeleteFunc(slices.Clone(c.Resolved), func(each Issue) bool {
		return addWhen(isUnsure(each, hub.mayHaveBeenNone), &resolved, each)
	})
	c.NotCompared = slices.Concat(aside, resolved)
	return c
}

func addWhen(isOne bool, all *[]Issue, issue Issue) bool {
	if isOne {
		*all = append(*all, issue)
	}
	return isOne
}

// hubs has what tells how many couplings a hub had.
type hubs struct {
	unsure        Unsure
	before, after *coupling.Project
	limits        Limits
}

// hub is what is known of the couplings that an issue about a hub counts. How many there are now is known: only at the revision
// may there have been others.
type hub struct {
	limit      uint
	now, known int
	// others are those that the revision may have had and does not show: all that its code lacks, and those of now with a package of
	// which nobody knows what it was.
	others int
	// isUnknown says that nobody knows what the package was, and hasUnknown that it is so of one at the other end.
	isUnknown, hasUnknown bool
}

// of tells the hub that an issue is about, false for an issue of another kind.
func (h hubs) of(issue Issue) (hub, bool) {
	var importPath string
	var counted func(*coupling.Project, coupling.Package) []coupling.Package
	var ends func(Ends) (own, other string) // the end where the hub that counts a coupling is, and the other one
	found := hub{}
	switch issue.Kind {
	case HighAfferentCoupling:
		importPath, found.limit, counted = issue.Target, h.limits.Dependents, (*coupling.Project).Dependents
		ends = func(of Ends) (own, other string) { return of.Target, of.Source }
	case HighEfferentCoupling:
		importPath, found.limit, counted = issue.Source, h.limits.Dependencies, (*coupling.Project).Dependencies
		ends = func(of Ends) (own, other string) { return of.Source, of.Target }
	default:
		return hub{}, false
	}
	pkg := packageBy(h.after, func(each coupling.Package) bool { return each.ImportPath == importPath })
	earlier := h.earlier(pkg, importPath)
	was, now := counted(h.before, earlier), counted(h.after, pkg)
	found.known, found.now, found.isUnknown = len(was), len(now), h.unsure.Packages[importPath]
	for _, each := range slices.Concat(was, now) {
		found.hasUnknown = found.hasUnknown || h.unsure.Packages[each.ImportPath]
	}
	others := map[string]bool{} // by the paths that files write, as those of the two forms may not be the same
	for _, each := range now {
		if h.unsure.Packages[each.ImportPath] {
			others[coupling.WrittenPath(each.ImportPath)] = true
		}
	}
	at := cmp.Or(earlier.ImportPath, importPath) // of a package that the revision does not show, the path is that of now
	for each := range h.unsure.Lacking {
		own, other := ends(each)
		isShown := slices.ContainsFunc(was, func(one coupling.Package) bool { return one.ImportPath == other })
		if own == at && !isShown {
			others[coupling.WrittenPath(other)] = true
		}
	}
	found.others = len(others)
	return found, true
}

// earlier is the package at the revision of one of now: that of its directory or, when there is none, that of its import path, as
// the issues of the two are paired.
func (h hubs) earlier(pkg coupling.Package, importPath string) coupling.Package {
	name := h.after.DisplayName(pkg)
	if found := packageBy(h.before, func(each coupling.Package) bool { return h.before.DisplayName(each) == name }); found != (coupling.Package{}) {
		return found
	}
	places, others := h.after.DisplayNames(), h.before.DisplayNames()
	path, before := cmp.Or(coupling.PathsBeside(places, others)[importPath], importPath), coupling.PathsBeside(others, places)
	return packageBy(h.before, func(each coupling.Package) bool { return before[each.ImportPath] == path })
}

// packageBy is the first package for which the function answers yes, the zero one when there is none.
func packageBy(project *coupling.Project, is func(coupling.Package) bool) coupling.Package {
	all := project.Packages()
	if at := slices.IndexFunc(all, is); at >= 0 {
		return all[at]
	}
	return coupling.Package{}
}

// mayHaveBeenOne says whether the hub, which is new, may be so only because the revision does not show all that it counts.
func (h hub) mayHaveBeenOne() bool {
	return h.isUnknown || h.others > 0 && severityOfCount(h.known+h.others, h.limit) > 0
}

// mayHaveBeenAsBad says the same of one that is worse than it was.
func (h hub) mayHaveBeenAsBad(change Change) bool {
	isMore := change.Severity > change.Was.Severity || h.now > h.known+h.others
	return h.isUnknown || h.others > 0 && (severityOfCount(h.known+h.others, h.limit) != severityOfCount(h.known, h.limit) || !isMore)
}

// mayHaveBeenNone says whether one that is gone may never have been: the revision may show a package that was another one.
func (h hub) mayHaveBeenNone() bool { return h.isUnknown || h.hasUnknown }
