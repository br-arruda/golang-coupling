package analysis

import (
	"cmp"
	"path/filepath"
	"slices"
	"strings"

	"github.com/br-arruda/golang-coupling/internal/churn"
	"github.com/br-arruda/golang-coupling/internal/coupling"
	"github.com/br-arruda/golang-coupling/internal/manifest"
	"github.com/br-arruda/golang-coupling/internal/source"
)

// describeArrivals gives each package whose volatility would be another with the commits that its files had in other directories what the
// history infers of them. Where the project declares the volatility, no commit changes it, and there is nothing to tell. However few the
// files are, the package is told, with how many of its own they are: a floor would leave out right ones (ADR-005).
func describeArrivals(project *coupling.Project, found *source.Discovery, history churn.History) {
	if len(history.Arrivals) == 0 {
		return
	}
	files := map[string]int{}
	for _, pkg := range found.Packages {
		files[pkg.Dir] += len(pkg.Files)
	}
	for _, each := range found.LeftOut {
		if !strings.HasSuffix(each.Path, "_test.go") {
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
		from := map[string][]coupling.ArrivedFile{}
		for _, file := range arrival.Files {
			path, was := filepath.Join(history.Root, filepath.FromSlash(file.Path)), filepath.Join(history.Root, filepath.FromSlash(file.Was))
			name := directoryName(found.Root, filepath.Dir(was))
			from[name] = append(from[name], coupling.ArrivedFile{Path: pathFrom(found.Root, path), Was: pathFrom(found.Root, was), IsChanged: file.IsChanged})
		}
		for name, files := range from {
			traits.Arrival.From = append(traits.Arrival.From, coupling.Origin{Directory: name, Files: files})
		}
		slices.SortFunc(traits.Arrival.From, func(a, b coupling.Origin) int {
			return cmp.Or(cmp.Compare(len(b.Files), len(a.Files)), cmp.Compare(a.Directory, b.Directory))
		})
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
			told.From = append(told.From, manifest.Origin{Directory: each.Directory, Files: len(each.Files), Changed: each.Changed()})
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
