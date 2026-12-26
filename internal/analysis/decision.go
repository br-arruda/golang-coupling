package analysis

import (
	"path"
	"path/filepath"
	"slices"
	"strings"

	"github.com/br-arruda/golang-coupling/internal/balance"
	"github.com/br-arruda/golang-coupling/internal/config"
	"github.com/br-arruda/golang-coupling/internal/ownership"
	"github.com/br-arruda/golang-coupling/internal/review"
	"github.com/br-arruda/golang-coupling/internal/source"
)

// decidedFor are the decisions about the package in this directory, nil when there is no context, or when it has none.
func (a *Analysis) decidedFor(directory string) *review.Recorded {
	if a.context == nil || len(a.context.Decisions) == 0 {
		return nil
	}
	recorded := &review.Recorded{File: NameInside(a.Root, a.context.File())}
	for _, each := range a.context.Decisions {
		if a.selects(each.Packages, directory) {
			recorded.Decisions = append(recorded.Decisions, each)
		}
	}
	return recorded
}

// Decide has a review tell its answer to each decision of the context of this analysis, which is the one of now. The analysis of the
// revision and the comparison with it are the ones that the review tells, nil where nothing was compared, and the owners are those of Owners.
func (a *Analysis) Decide(of *review.Review, then *Analysis, comparison *balance.Comparison, owners *ownership.Told) {
	if of.Decided == nil {
		return
	}
	sides, grounds := []*source.Discovery{a.found}, review.Grounds{
		Decisions: a.context.Decisions, Comparison: comparison, Now: a.Manifest.Notes, Crossed: owners.Crossed, NoOwners: owners.Note(),
		Selects: func(of config.Decision, directory string) bool { return a.selects(of.Packages, directory) },
	}
	if then != nil {
		sides, grounds.Then = append(sides, then.found), then.Manifest.Notes
	}
	grounds.Packages = neighboursIn(sides...)
	grounds.Unseen = func(of config.Decision) []review.Missing { return a.unseenOf(of.Packages, grounds.Packages) }
	of.Decide(grounds)
}

// unseenOf is what these patterns stand for and that nobody read. The packages that were are given.
func (a *Analysis) unseenOf(packages []string, read []review.Neighbour) []review.Missing {
	var notRead []string
	for _, each := range slices.Concat(a.facts.PackagesNotRead, a.facts.NotSearched, a.facts.ModulesNotFound, a.facts.BehindGoMod, a.facts.Submodules, a.facts.Closed, a.facts.Mixed) {
		notRead = append(notRead, strings.TrimSuffix(strings.TrimPrefix(each, "./"), "/go.mod"))
	}
	for _, each := range a.facts.NotCheckedOut {
		notRead = append(notRead, path.Dir(each))
	}
	in := func(directory string) string { return filepath.Join(a.Root, filepath.FromSlash(directory)) }
	why := map[review.Why][]string{}
	for _, each := range packages {
		pattern, isSelected := config.Pattern{Pattern: each}, func(directory string) bool { return a.selects([]string{each}, directory) }
		selectsOne := slices.ContainsFunc(read, func(each review.Neighbour) bool { return isSelected(each.Directory) })
		var places []string
		for _, directory := range notRead {
			if isSelected(directory) || !selectsOne && a.context.StartsIn(in(directory), pattern) {
				places = append(places, directory)
			}
		}
		switch {
		case !a.context.StartsIn(a.Root, pattern):
			why[review.PatternOutside] = append(why[review.PatternOutside], each)
		case len(places) > 0:
			why[review.PlaceNotRead] = append(why[review.PlaceNotRead], places...)
		case !selectsOne:
			why[review.PatternSelectsNone] = append(why[review.PatternSelectsNone], each)
		}
	}
	var missing []review.Missing
	for _, each := range []review.Why{review.PatternOutside, review.PatternSelectsNone, review.PlaceNotRead} {
		if names := slices.Compact(slices.Sorted(slices.Values(why[each]))); len(names) > 0 {
			missing = append(missing, review.Missing{Triggers: config.Triggers, Why: each, Names: names})
		}
	}
	return missing
}
