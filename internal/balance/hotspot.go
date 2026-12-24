package balance

import (
	"cmp"
	"slices"

	"github.com/br-arruda/golang-coupling/internal/coupling"
)

// Hotspot is a package to look at before others, because of its issues and of how far a change of it reaches.
type Hotspot struct {
	Package coupling.Package
	// Score is the weight of the issues that count for the grade plus the number of packages that a change may reach. It
	// only ranks the packages of one project.
	Score int
	// Issues are those that have the package as their source or their target, in the order of the list that they come from.
	Issues []Issue
}

var hotspotWeights = map[Severity]int{Critical: 8, High: 4, Medium: 2}

// Hotspots ranks the packages with an issue that counts for the grade, from the highest score, and by import path among
// those of one score. The other issues of such a package are listed with it and weigh nothing.
func Hotspots(project *coupling.Project, issues []Issue) []Hotspot {
	of := map[string][]Issue{}
	for _, issue := range issues {
		of[issue.Source] = append(of[issue.Source], issue)
		if issue.Target != issue.Source {
			of[issue.Target] = append(of[issue.Target], issue)
		}
	}
	var ranked []Hotspot
	for _, pkg := range project.Packages() {
		weight := 0
		for _, issue := range graded(of[pkg.ImportPath]) {
			weight += hotspotWeights[issue.Severity]
		}
		if weight > 0 {
			score := weight + len(project.Reach(pkg, 0).Paths)
			ranked = append(ranked, Hotspot{Package: pkg, Score: score, Issues: of[pkg.ImportPath]})
		}
	}
	slices.SortStableFunc(ranked, func(a, b Hotspot) int { return cmp.Compare(b.Score, a.Score) })
	return ranked
}
