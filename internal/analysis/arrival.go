package analysis

import (
	"cmp"
	"path/filepath"
	"slices"
	"strings"

	"github.com/br-arruda/golang-coupling/internal/churn"
	"github.com/br-arruda/golang-coupling/internal/coupling"
	"github.com/br-arruda/golang-coupling/internal/discovery"
	"github.com/br-arruda/golang-coupling/internal/manifest"
)

// describeArrivals gives each package whose volatility is another with the commits that its files had in other directories, or with some of
// them, what the history infers of these files. Where the project declares the volatility, no commit changes it, and there is nothing to
// tell. However few the files are, the package is told, with how many of its own they are: a floor would leave out right ones (ADR-005).
func describeArrivals(project *coupling.Project, found *discovery.Discovery, history churn.History) {
	if len(history.DoubtfulArrivals) == 0 {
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
		all, hasArrived := history.DoubtfulArrivals[place]
		if !hasArrived {
			continue
		}
		traits.Arrival = &coupling.Arrival{Files: files[traits.Directory], Without: traits.Volatility, WithAll: traits.Volatility}
		traits.Arrival.Without.Commits, traits.Arrival.Without.Days = history.DirectoryCommits[place], history.DirectoryDays[place]
		traits.Arrival.WithAll.Commits, traits.Arrival.WithAll.Days = all.Commits, all.Days
		if !traits.CountsArrived() && !traits.MayLackArrived() {
			continue
		}
		from := map[string][]coupling.ArrivedFile{}
		add := func(files []churn.ArrivedFile, areCounted bool) {
			for _, file := range files {
				path, was := filepath.Join(history.Root, filepath.FromSlash(file.Path)), filepath.Join(history.Root, filepath.FromSlash(file.Was))
				name := directoryName(found.Root, filepath.Dir(was))
				from[name] = append(from[name], coupling.ArrivedFile{
					Path: pathFrom(found.Root, path), Was: pathFrom(found.Root, was), IsChanged: file.IsChanged, IsCounted: areCounted})
			}
		}
		counted := history.Arrivals[place].Files
		add(counted, true)
		add(slices.DeleteFunc(slices.Clone(all.Files), func(each churn.ArrivedFile) bool {
			return slices.ContainsFunc(counted, func(one churn.ArrivedFile) bool { return one.Path == each.Path && one.Was == each.Was })
		}), false)
		for name, files := range from {
			slices.SortStableFunc(files, func(a, b coupling.ArrivedFile) int { return cmp.Compare(a.Path, b.Path) })
			traits.Arrival.From = append(traits.Arrival.From, coupling.Origin{Directory: name, Files: files})
		}
		slices.SortFunc(traits.Arrival.From, func(a, b coupling.Origin) int {
			return cmp.Or(cmp.Compare(len(b.Files), len(a.Files)), cmp.Compare(a.Directory, b.Directory))
		})
		project.Describe(pkg, traits)
	}
}

// arrivalsIn are those of the packages of the project, in the words of the manifest: those with commits of files elsewhere that decide their
// volatility, and those that such commits, which do not count, would give another one. A package may be of both.
func arrivalsIn(project *coupling.Project) (counted, lacking []manifest.Arrival) {
	for _, pkg := range project.Packages() {
		traits, _ := project.Traits(pkg)
		told := func(areCounted bool, wouldBe coupling.VolatilityEvidence) manifest.Arrival {
			arrival := manifest.Arrival{Package: project.DisplayName(pkg), Files: traits.Arrival.Files, Is: volatilityIn(traits.Volatility), WouldBe: volatilityIn(wouldBe)}
			for _, each := range traits.Arrival.From {
				if each = each.Only(areCounted); len(each.Files) > 0 {
					arrival.From = append(arrival.From, manifest.Origin{Directory: each.Directory, Files: len(each.Files), Changed: each.Changed()})
				}
			}
			slices.SortStableFunc(arrival.From, func(a, b manifest.Origin) int { return cmp.Compare(b.Files, a.Files) })
			return arrival
		}
		if traits.CountsArrived() {
			counted = append(counted, told(true, traits.Arrival.Without))
		}
		if traits.MayLackArrived() {
			lacking = append(lacking, told(false, traits.Arrival.WithAll))
		}
	}
	for _, each := range [][]manifest.Arrival{counted, lacking} {
		slices.SortFunc(each, func(a, b manifest.Arrival) int { return cmp.Compare(a.Package, b.Package) })
	}
	return counted, lacking
}

func volatilityIn(evidence coupling.VolatilityEvidence) manifest.Volatility {
	told := manifest.Volatility{Commits: evidence.Commits, IsCut: evidence.HistoryCut}
	if level := evidence.Volatility(); level.Known() {
		told.Level = string(level)
	}
	return told
}
