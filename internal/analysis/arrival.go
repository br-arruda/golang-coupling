package analysis

import (
	"cmp"
	"maps"
	"path/filepath"
	"slices"

	"github.com/br-arruda/golang-coupling/internal/churn"
	"github.com/br-arruda/golang-coupling/internal/coupling"
	"github.com/br-arruda/golang-coupling/internal/manifest"
	"github.com/br-arruda/golang-coupling/internal/source"
)

// describeArrivals gives each package whose volatility would be another with the commits that its files had in other directories what the
// history infers of them. Where the project declares the volatility, no commit changes it, and there is nothing to tell. However few the
// files are, the package is told, with how many: in the 91 states of story 167 no wrong pair of files gave another volatility, and
// a floor of a half would have left out the one move that hid an issue.
func describeArrivals(project *coupling.Project, found *source.Discovery, history churn.History) {
	if len(history.Arrivals) == 0 {
		return
	}
	files := map[string]int{}
	for _, pkg := range found.Packages {
		files[pkg.Dir] += len(pkg.Files)
	}
	for _, each := range found.LeftOut {
		if each.Reason != source.TestFile {
			files[filepath.Dir(each.Path)]++
		}
	}
	for _, pkg := range project.Packages() {
		traits, _ := project.Traits(pkg)
		if !traits.Volatility.HistoryRead || traits.Directory == "" {
			continue
		}
		place, _ := placeOf(project, pkg, history.Root)
		arrival, hasArrived := history.Arrivals[place]
		with := traits.Volatility
		with.Commits, with.Days = arrival.Commits, arrival.Days
		if !hasArrived || with.Volatility() == traits.Volatility.Volatility() {
			continue
		}
		traits.Arrival = &coupling.Arrival{Files: files[traits.Directory], Volatility: with}
		for _, directory := range slices.Sorted(maps.Keys(arrival.From)) {
			name := directoryName(found.Root, filepath.Join(history.Root, filepath.FromSlash(directory)))
			traits.Arrival.From = append(traits.Arrival.From, coupling.Origin{Directory: name, Files: arrival.From[directory]})
		}
		slices.SortStableFunc(traits.Arrival.From, func(a, b coupling.Origin) int { return cmp.Compare(b.Files, a.Files) })
		project.Describe(pkg, traits)
	}
}

// arrivalsIn are those of the packages of the project, in the words of the manifest.
func arrivalsIn(project *coupling.Project) []manifest.Arrival {
	var all []manifest.Arrival
	for _, pkg := range project.Packages() {
		traits, _ := project.Traits(pkg)
		if traits.Arrival == nil {
			continue
		}
		told := manifest.Arrival{
			Package: project.DisplayName(pkg), Files: traits.Arrival.Files, Is: volatilityIn(traits.Volatility), WouldBe: volatilityIn(traits.Arrival.Volatility),
		}
		for _, each := range traits.Arrival.From {
			told.From = append(told.From, manifest.Origin(each))
		}
		all = append(all, told)
	}
	slices.SortFunc(all, func(a, b manifest.Arrival) int { return cmp.Compare(a.Package, b.Package) })
	return all
}

func volatilityIn(evidence coupling.VolatilityEvidence) manifest.Volatility {
	told := manifest.Volatility{Commits: evidence.Commits, IsCut: evidence.HistoryCut}
	if level := evidence.Volatility(); level.Known() {
		told.Level = string(level)
	}
	return told
}
