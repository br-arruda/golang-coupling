package analysis

import (
	"cmp"
	"go/ast"
	"maps"
	"slices"
	"strings"

	"github.com/br-arruda/golang-coupling/internal/coupling"
	"github.com/br-arruda/golang-coupling/internal/review"
	"github.com/br-arruda/golang-coupling/internal/source"
)

// names are declarations of packages.
type names map[source.TypeName]bool

// reached is what leads from a change to a package.
type reached struct {
	steps int
	// by are the names that the package uses and that may behave otherwise.
	by names
}

// follow goes from what changed inside each package to the names of it that use that, by themselves or through others, and then from
// package to package in the same way. It goes on from no name that changed and that others use: its users are told as such.
func (r *reviewer) follow() {
	if !r.now.found.FollowsInside {
		return
	}
	changed, from := names{}, names{}
	for i := range r.review.Packages {
		pkg := &r.review.Packages[i]
		of := r.now.packageIn(pkg.Directory)
		for _, each := range pkg.Declarations {
			changed[source.TypeName{Package: of, Name: each.Name}] = true
		}
		for at := range pkg.Declarations {
			each := &pkg.Declarations[at]
			if pkg.Command || each.Change == review.Added || each.Change == review.Removed {
				continue // no other package names it, or what used it changed too
			}
			r.review.IsFollowed = true
			start := source.TypeName{Package: of, Name: each.Name}
			from[start] = true
			each.ReachedBy = r.now.shownAmong(r.now.thatReach(names{start: true}, names{}), changed)
		}
	}
	r.followAcross(from, changed)
}

// followAcross goes from package to package, the nearest first.
func (r *reviewer) followAcross(from, changed names) {
	r.reached = map[string]*reached{}
	uses, seen := map[coupling.Package]map[string][]coupling.Use{}, names{}
	at := r.now.thatReach(from, seen)
	for steps := 1; len(at) > 0; steps++ {
		next := names{}
		for name := range at {
			if changed[name] {
				continue
			}
			if uses[name.Package] == nil {
				uses[name.Package] = r.now.Project.UsesByName(name.Package)
			}
			for _, use := range uses[name.Package][name.Name] {
				if use.Reference.Kind == coupling.Linkname {
					continue // it is in no declaration that could be followed
				}
				r.reach(r.now.neighbour(use.Package).Directory, steps, name)
				for each := range strings.SplitSeq(use.Reference.In, ", ") {
					next[source.TypeName{Package: use.Package, Name: each}] = true
				}
			}
		}
		at = r.now.thatReach(next, seen)
	}
}

// reach keeps the name that leads to a package from the nearest one.
func (r *reviewer) reach(directory string, steps int, by source.TypeName) {
	if r.reached[directory] == nil {
		r.reached[directory] = &reached{steps: steps, by: names{}}
	}
	if of := r.reached[directory]; of.steps == steps {
		of.by[by] = true
	}
}

// thatReach are these names and those of their packages that use them, by themselves or through others, but for those that were seen, to
// which it adds them.
func (w whole) thatReach(from, seen names) names {
	found, left := names{}, slices.Collect(maps.Keys(from))
	for len(left) > 0 {
		next := left[len(left)-1]
		left = left[:len(left)-1]
		if seen[next] {
			continue
		}
		seen[next], found[next] = true, true
		for _, users := range w.Inside[next] {
			for each := range strings.SplitSeq(users, ", ") {
				left = append(left, source.TypeName{Package: next.Package, Name: each})
			}
		}
	}
	return found
}

// shownAmong are those of these names of one package that others can write and that are none of those that changed, in order. A method of
// a type that others cannot write is left out: who calls it has it from an interface, or from a value that a name which is here gives.
func (w whole) shownAmong(all, changed names) []string {
	var shown []string
	for each := range all {
		isHidden := slices.ContainsFunc(strings.Split(each.Name, "."), func(part string) bool { return !ast.IsExported(part) })
		if !isHidden && !changed[each] {
			shown = append(shown, each.Name)
		}
	}
	slices.Sort(shown)
	return shown
}

// reachedAmong are the directories with test files that were reached and that are no candidate for a stronger reason.
func (r *reviewer) reachedAmong(tests map[string]source.Tested, candidates []review.Candidate) []review.ReachedCandidate {
	var all []review.ReachedCandidate
	for directory, by := range r.reached {
		tested, isTested := tests[directory]
		if !isTested || slices.ContainsFunc(candidates, func(each review.Candidate) bool { return each.Directory == directory }) {
			continue
		}
		candidate := r.candidateIn(directory, tested)
		candidate.NotBuilt = !slices.ContainsFunc(tested.Files, func(file source.TestedFile) bool { return file.Builds })
		all = append(all, review.ReachedCandidate{Candidate: candidate, MayUse: r.usedAmong(by.by), Steps: by.steps})
	}
	slices.SortFunc(all, func(a, b review.ReachedCandidate) int {
		return cmp.Or(cmp.Compare(a.Steps, b.Steps), byPlace(a.Neighbour, b.Neighbour))
	})
	return all
}

// usedAmong has these names by package, each in order.
func (r *reviewer) usedAmong(all names) []review.Used {
	of := map[review.Neighbour][]string{}
	for each := range all {
		neighbour := r.now.neighbour(each.Package)
		of[neighbour] = append(of[neighbour], each.Name)
	}
	var used []review.Used
	for neighbour, each := range of {
		slices.Sort(each)
		used = append(used, review.Used{Neighbour: neighbour, Names: each})
	}
	slices.SortFunc(used, func(a, b review.Used) int { return byPlace(a.Neighbour, b.Neighbour) })
	return used
}
