package balance

import (
	"slices"

	"github.com/br-arruda/golang-coupling/internal/coupling"
)

// SetTestSupportAside is the comparison with the issues that went away only because a package of the earlier project is test support
// in the later one told as such, and not as resolved. They are those about the package, and those of a hub that would be one still with
// these dependents. A package is the same as it is for an issue: by its directory, by its import path, or, when it is no more, by where its
// files went.
func (c Comparison) SetTestSupportAside(before, now *coupling.Project, limits Limits) Comparison {
	isSupport := map[string]bool{}
	for _, each := range now.TestSupport() {
		isSupport[now.DisplayName(each)], isSupport[each.ImportPath] = true, true
	}
	isProduct := map[string]bool{}
	for _, each := range now.Packages() {
		isProduct[now.DisplayName(each)] = true
	}
	for _, each := range c.Moves {
		isSupport[each.Was] = isSupport[each.Was] || isSupport[each.Now] && !isProduct[each.Was]
	}
	left := func(pkg coupling.Package) bool {
		return isSupport[before.DisplayName(pkg)] || isSupport[pkg.ImportPath]
	}
	isLeft, dependents := map[string]bool{}, map[string]int{}
	for _, each := range before.Packages() {
		isLeft[each.ImportPath] = left(each)
		for _, dependent := range before.Dependents(each) {
			if left(dependent) {
				dependents[before.DisplayName(each)]++
			}
		}
	}
	for _, each := range now.Packages() {
		if name := now.DisplayName(each); dependents[name] > 0 {
			dependents[name] += len(now.Dependents(each))
		}
	}
	names := before.DisplayNames()
	isOfSupport := func(issue Issue) bool {
		isStillOne := issue.Kind == HighAfferentCoupling && dependents[names[issue.Target]] > int(limits.Dependents)
		return isLeft[issue.Source] || isLeft[issue.Target] || isStillOne
	}
	c.OfTestSupport = slices.DeleteFunc(slices.Clone(c.Resolved), func(each Issue) bool { return !isOfSupport(each) })
	c.Resolved = slices.DeleteFunc(slices.Clone(c.Resolved), isOfSupport)
	return c
}
