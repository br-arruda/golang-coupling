package balance

import (
	"slices"

	"github.com/br-arruda/golang-coupling/internal/coupling"
)

// CountsInGrade says whether an issue does, as one that is Low or only a diagnostic does not.
func CountsInGrade(issue Issue) bool { return issue.Severity > Low && !issue.Kind.Diagnostic() }

// NotPaired are the packages that are no more and those that are new, where the first ones had the kinds of issue that the others have, among
// the issues that are looked at, and nothing shows that any of them is the same one: a person may know it. So are those that a package has such
// an issue with, as generated code that moved and that another package writes in. The moves and the packages that are in others are those that
// are known, all by their names.
func (c Comparison) NotPaired(isLookedAt func(Issue) bool, now, then *coupling.Project, moves []coupling.PackageMove, joined []coupling.InferredMove) (gone, came []string) {
	places, was := now.DisplayNames(), then.DisplayNames()
	isTold := map[string]bool{}
	for _, each := range moves {
		isTold[each.Was], isTold[each.Now] = true, true
	}
	for _, each := range joined {
		isTold[each.Was] = true
	}
	// of has the packages by the kind of the issue and, for those at the other end of it, by the package that the issue is of.
	of := func(issues []Issue, side, other map[string]string) map[[2]string][]string {
		isThere, found := map[string]bool{}, map[[2]string][]string{}
		for _, place := range other {
			isThere[place] = true
		}
		for _, issue := range issues {
			if !isLookedAt(issue) {
				continue
			}
			for as, end := range map[[2]string]string{{string(issue.Kind)}: issue.Source, {string(issue.Kind), "with " + side[issue.Source]}: issue.Target} {
				if place, isPackage := side[end]; isPackage && !isThere[place] && !isTold[place] {
					found[as] = append(found[as], place)
				}
			}
		}
		return found
	}
	resolved, added := of(c.Resolved, was, places), of(c.New, places, was)
	for kind, packages := range resolved {
		if len(added[kind]) > 0 {
			gone, came = append(gone, packages...), append(came, added[kind]...)
		}
	}
	slices.Sort(gone)
	slices.Sort(came)
	return slices.Compact(gone), slices.Compact(came)
}
