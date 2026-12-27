package analysis

import (
	"cmp"
	"slices"

	"github.com/br-arruda/golang-coupling/internal/churn"
	"github.com/br-arruda/golang-coupling/internal/coupling"
	"github.com/br-arruda/golang-coupling/internal/review"
)

// Focus tells who relies on a package of the project, and the packages whose tests may cover a change of it.
func (a *Analysis) Focus(pkg coupling.Package) *review.Focus {
	now := wholeOf(a.found, a.absent, a.reading)
	directory := now.neighbour(pkg).Directory
	found := now.packages[directory]
	of := review.Package{Directory: directory, ImportPath: pkg.ImportPath, Name: found.Name, Command: found.Name == "main"}
	of.Audience = audienceOf(found, of.Command, now.found)
	if !of.Command {
		of.Declarations = now.offeredBy(pkg)
	}
	now.addDependents(&of)

	about := &review.Review{Packages: []review.Package{of}}
	reviewer := reviewer{review: about, before: now, now: now, packages: map[string][]churn.Difference{}, touched: map[string]touched{
		directory: {code: true, isHere: true, isUncompared: true}, // any of its names may be about to change
	}}
	reviewer.findTests(a.settings)
	return &review.Focus{
		Name: a.Name, Package: of, Tests: about.Tests, Manifest: a.Manifest,
		Shared:        a.sharedBy([]review.Neighbour{{ImportPath: of.ImportPath, Directory: of.Directory}}, nil),
		Recorded:      a.decidedFor(of.Directory),
		OtherPlatform: len(a.facts.NotBuilt), BehindTags: len(a.facts.BehindTags),
	}
}

// offeredBy are the declarations of a package that another one can name, each with its uses, those with the most users first.
func (w whole) offeredBy(pkg coupling.Package) []review.Declaration {
	declared, isListed := w.Project.Declarations(pkg), map[string]bool{}
	for _, each := range declared {
		isListed[each.Name] = true
	}
	var all []review.Declaration
	for _, each := range declared {
		uses := &review.Uses{}
		uses.Found, uses.OfParts = w.usersOf(w.Project.UsesOf(pkg, each.Name), each.Name, isListed)
		all = append(all, review.Declaration{Name: each.Name, Kind: each.Kind, Visible: true, File: each.File, Line: each.Line, Uses: uses})
	}
	slices.SortStableFunc(all, func(a, b review.Declaration) int {
		return cmp.Or(cmp.Compare(len(b.Uses.Found), len(a.Uses.Found)), cmp.Compare(countOf(b.Uses.Found), countOf(a.Uses.Found)))
	})
	return all
}

// countOf is how many references all these users make.
func countOf(users []review.User) int {
	count := 0
	for _, each := range users {
		count += len(each.References)
	}
	return count
}
