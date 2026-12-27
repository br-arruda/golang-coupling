package balance

import (
	"cmp"
	"slices"

	"github.com/br-arruda/golang-coupling/internal/coupling"
)

// Hotspot is a package to look at before others, because of its issues and of how far a change of it reaches.
type Hotspot struct {
	Package coupling.Package
	// Weight is that of the issues that count for the grade.
	Weight int
	// Reach is how many packages a change of this one may reach. It is never added to the weight: in a large project it is
	// hundreds of times larger, and would hide the issues.
	Reach int
	// Issues are those that have the package as their source or their target, in the order of the list that they come from.
	Issues []Issue
}

var hotspotWeights = map[Severity]int{Critical: 8, High: 4, Medium: 2}

// ByPackage gives the issues that have each package as their source or their target, by its import path and in their order.
func ByPackage(issues []Issue) map[string][]Issue {
	of := map[string][]Issue{}
	for _, issue := range issues {
		of[issue.Source] = append(of[issue.Source], issue)
		if issue.Target != issue.Source {
			of[issue.Target] = append(of[issue.Target], issue)
		}
	}
	return of
}

// Hotspots ranks the packages with an issue that counts for the grade, from the highest weight; those of one weight, from the
// one whose change reaches the most packages; and then by import path. An import that may be of more than one package weighs once in each, as
// the worst that it may be. The other issues of such a package are listed with it and weigh nothing.
func Hotspots(project *coupling.Project, issues []Issue) []Hotspot {
	of := ByPackage(issues)
	var ranked []Hotspot
	for _, pkg := range project.Packages() {
		weight := 0
		for _, issue := range graded(asCounted(once(project, of[pkg.ImportPath]))) {
			weight += hotspotWeights[issue.Severity]
		}
		if weight > 0 {
			reach := len(project.Reach(pkg, 0).Paths)
			ranked = append(ranked, Hotspot{Package: pkg, Weight: weight, Reach: reach, Issues: of[pkg.ImportPath]})
		}
	}
	slices.SortStableFunc(ranked, func(a, b Hotspot) int {
		return cmp.Or(cmp.Compare(b.Weight, a.Weight), cmp.Compare(b.Reach, a.Reach))
	})
	return ranked
}
