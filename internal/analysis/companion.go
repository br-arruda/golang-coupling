package analysis

import (
	"github.com/br-arruda/golang-coupling/internal/churn"
	"github.com/br-arruda/golang-coupling/internal/coupling"
)

// describeCompanions gives each package with more dependencies than the limit the one of them that the most of its commits
// changed too, the first by import path among those of as many. It takes the commits that were read for the volatility, and asks
// git for nothing.
func describeCompanions(project *coupling.Project, history churn.History, maxDependencies uint) {
	for _, pkg := range project.Packages() {
		dependencies := project.Dependencies(pkg)
		traits, _ := project.Traits(pkg)
		if uint(len(dependencies)) <= maxDependencies || !traits.Volatility.HistoryRead {
			continue
		}
		place, _ := placeOf(project, pkg, history.Root) // covered, as its history was read
		with := history.ChangedWith(place)
		for _, each := range dependencies {
			if at, covered := placeOf(project, each, history.Root); covered && with[at] > traits.MostChangedWith.Commits {
				traits.MostChangedWith = coupling.Companion{Package: each, Commits: with[at]}
			}
		}
		describe(project, pkg, traits)
	}
}
