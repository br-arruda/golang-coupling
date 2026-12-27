package analysis

import (
	"cmp"
	"path/filepath"
	"slices"

	"github.com/br-arruda/golang-coupling/internal/churn"
	"github.com/br-arruda/golang-coupling/internal/config"
	"github.com/br-arruda/golang-coupling/internal/discovery"
	"github.com/br-arruda/golang-coupling/internal/legible"
	"github.com/br-arruda/golang-coupling/internal/manifest"
	"github.com/br-arruda/golang-coupling/internal/review"
)

// declare has the review of a change and the focus on a package tell the rules of this context, which is nil when none was asked for. The
// report is already made, and is as it was: what a person declares is judged by nothing. A context with no file changes nothing.
func (a *Analysis) declare(context *config.Context) {
	if context == nil || context.File() == "" {
		return
	}
	a.context = context
	a.facts.ContextOutside = outside(a.settings.analyzed, context.File())
	a.facts.RulesUnmatched = a.unmatchedOf(context)
	a.Manifest = manifest.New(a.facts)
}

// unmatchedOf are the patterns of the rules that select no package, now nor in these directories, given by their paths from the analyzed one.
func (a *Analysis) unmatchedOf(context *config.Context, directories ...string) []string {
	places := placesOf(a.found, a.reading.Unread)
	for _, each := range directories {
		places.directories = append(places.directories, filepath.Join(a.Root, filepath.FromSlash(each)))
	}
	var unmatched []string
	for _, each := range places.withNothing(context.Unmatched, context.StartsIn) {
		unmatched = append(unmatched, legible.Cut(each.Key)+": "+legible.Cut(each.Pattern))
	}
	return unmatched
}

// share has the review tell the rules that its change touches, when the analysis of now has a context, and whether the file of the rules and
// of the decisions is itself among what changed. The decisions have their answers from Decide.
func (r *Revision) share(made *review.Review, was *discovery.Discovery, now *Analysis, changed []churn.Difference) {
	removed, hasChanged := "", false
	for _, each := range changed {
		if slices.Contains(config.CodeOwnersFiles, each.Path) {
			made.OwnersFiles = append(made.OwnersFiles, review.OwnersFile{Path: each.Path, IsRemoved: !each.After})
		}
		file := filepath.Join(r.at.Root, filepath.FromSlash(each.Path))
		switch {
		case each.After && now.context != nil:
			hasChanged = hasChanged || file == now.context.File()
		case !each.After && r.options.ContextFile == "" && filepath.Base(file) == config.ContextFile && now.wouldRead(file):
			removed = NameInside(now.Root, file)
		}
	}
	made.ContextHasChanged = hasChanged
	if now.context != nil {
		uncompared := slices.DeleteFunc(made.Uncompared(neighboursIn(now.found, was)), func(each review.Uncompared) bool { return each.Reason == review.NotGo })
		if made.Shared = now.sharedBy(changedIn(made), uncompared); made.Shared != nil {
			made.Shared.HasChanged = hasChanged
		}
		if len(now.context.Decisions) > 0 {
			made.Decided = &review.Decided{File: NameInside(now.Root, now.context.File()), HasChanged: hasChanged}
		}
	}
	if removed != "" {
		made.Shared = cmp.Or(made.Shared, &review.Shared{})
		made.Shared.Removed = removed
	}
}

// wouldRead says whether this file, which is not there now, would be read in the place of the one that is.
func (a *Analysis) wouldRead(file string) bool {
	directory := filepath.Dir(file)
	return isWithin(directory, a.Root) && (a.context == nil || !isWithin(directory, a.context.File()))
}

// neighboursIn are the packages of these sides of a project, those of test support too, by directory. One that is in the same directory on
// more than one side is told once, as the first has it.
func neighboursIn(sides ...*discovery.Discovery) []review.Neighbour {
	var all []review.Neighbour
	isThere := map[string]bool{}
	for _, side := range sides {
		for _, each := range slices.Concat(side.Packages, side.TestSupport) {
			if directory := pathFrom(side.Root, each.Dir); !isThere[directory] {
				isThere[directory] = true
				all = append(all, review.Neighbour{ImportPath: each.ImportPath, Directory: directory})
			}
		}
	}
	slices.SortFunc(all, byPlace)
	return all
}

// selects says whether these patterns of the context select a directory, given by its path from the analyzed one.
func (a *Analysis) selects(packages []string, directory string) bool {
	return a.context.Selects(packages, filepath.Join(a.Root, filepath.FromSlash(directory)))
}

// sharedBy are the rules that select one of these packages, compared or not, nil when there is no context, or when it has no rule and something else.
func (a *Analysis) sharedBy(touched []review.Neighbour, uncompared []review.Uncompared) *review.Shared {
	if a.context == nil || len(a.context.Rules) == 0 && len(a.context.Decisions)+len(a.context.Components) > 0 {
		return nil
	}
	shared := &review.Shared{File: NameInside(a.Root, a.context.File())}
	there := slices.DeleteFunc(neighboursIn(a.found), func(is review.Neighbour) bool {
		return slices.Contains(touched, is) || slices.ContainsFunc(uncompared, func(each review.Uncompared) bool { return each.Directory == is.Directory })
	})
	for _, rule := range a.context.Rules {
		isOut := func(each review.Neighbour) bool { return !a.selects(rule.Packages, each.Directory) }
		of := func(all []review.Neighbour) []review.Neighbour { return slices.DeleteFunc(slices.Clone(all), isOut) }
		its := slices.DeleteFunc(slices.Clone(uncompared), func(each review.Uncompared) bool { return isOut(each.Neighbour) })
		if touched := of(touched); len(touched)+len(its) > 0 {
			shared.Rules = append(shared.Rules, review.SharedRule{
				ID: rule.ID, Description: rule.Description, Verification: rule.Verification, Touched: touched, Uncompared: its, Others: of(there),
			})
		}
	}
	return shared
}

// changedIn are the packages of a review that are not as they were.
func changedIn(of *review.Review) []review.Neighbour {
	var changed []review.Neighbour
	for _, each := range of.Packages {
		if each.HasChanged() {
			changed = append(changed, review.Neighbour{ImportPath: each.ImportPath, Directory: each.Directory})
		}
	}
	return changed
}

// NameInside is a file by its path from the analyzed directory, with "/", or by its name alone when it is not in it.
func NameInside(root, file string) string {
	inside, err := filepath.Rel(root, file)
	if err != nil || !filepath.IsLocal(inside) {
		inside = filepath.Base(file)
	}
	return filepath.ToSlash(inside)
}
