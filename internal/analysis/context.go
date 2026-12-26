package analysis

import (
	"cmp"
	"path/filepath"
	"slices"
	"strings"

	"github.com/br-arruda/golang-coupling/internal/churn"
	"github.com/br-arruda/golang-coupling/internal/config"
	"github.com/br-arruda/golang-coupling/internal/manifest"
	"github.com/br-arruda/golang-coupling/internal/review"
)

// Context reads what a person declares for who changes the directory of these options: the named file or, when it is empty, the
// nearest one from the directory upward. No analysis reads it.
func (o Options) Context(named string) (*config.Context, error) {
	place, err := churn.Locate(o.Path)
	if err != nil {
		return nil, err
	}
	context, err := config.LoadContext(place.Directory, withoutLinks(named))
	if err != nil {
		return nil, cmp.Or(closedTo(place), err)
	}
	return context, nil
}

// Declare has the review of a change and the focus on a package tell the rules of this context. The report is already made, and is
// as it was: what a person declares is judged by nothing. A context with no file changes nothing.
func (a *Analysis) Declare(context *config.Context) {
	if context.File() == "" {
		return
	}
	a.context = context
	a.facts.ContextOutside = outside(a.settings.analyzed, context.File())
	for _, each := range placesOf(a.found, a.reading.Unread).withNothing(context.Unmatched, context.StartsIn) {
		a.facts.RulesUnmatched = append(a.facts.RulesUnmatched, each.Key+": "+each.Pattern)
	}
	a.Manifest = manifest.New(a.facts)
}

// sharedBy are the rules that select one of these packages, nil when there is no context.
func (a *Analysis) sharedBy(touched []review.Neighbour) *review.Shared {
	if a.context == nil {
		return nil
	}
	shared := &review.Shared{File: NameInside(a.Root, a.context.File())}
	var there []review.Neighbour
	for _, each := range slices.Concat(a.found.Packages, a.found.TestSupport) {
		is := review.Neighbour{ImportPath: each.ImportPath, Directory: pathFrom(a.Root, each.Dir)}
		if !slices.Contains(touched, is) {
			there = append(there, is)
		}
	}
	slices.SortFunc(there, func(one, other review.Neighbour) int { return strings.Compare(one.Directory, other.Directory) })
	for _, rule := range a.context.Rules {
		of := func(all []review.Neighbour) []review.Neighbour {
			return slices.DeleteFunc(slices.Clone(all), func(each review.Neighbour) bool {
				return !a.context.Selects(rule, filepath.Join(a.Root, filepath.FromSlash(each.Directory)))
			})
		}
		if its := of(touched); len(its) > 0 {
			shared.Rules = append(shared.Rules, review.SharedRule{
				ID: rule.ID, Description: rule.Description, Verification: rule.Verification, Touched: its, Others: of(there),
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
