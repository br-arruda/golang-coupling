package analysis

import (
	"cmp"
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

// inside is what a review keeps of a package that has something to compare, to follow what changed in it.
type inside struct {
	// seen are the names of now that other packages can see, in order.
	seen []string
	// parts are what is otherwise in each struct, and interfaces what each method of an interface is in.
	parts      map[string]review.Parts
	interfaces map[string]string
}

// starts are the names from which a change is followed.
type starts struct {
	// from are those that are not as they were, and those that are and that name what is new or gone.
	from names
	// changed are all that are not as they were, told or a part of what is told. Those of told have users that the review tells as such, but
	// for who only passes one that is there. Those of apart are new or gone, so only who names one with the text that it had is told nowhere.
	changed, told, apart names
}

// follow goes from what changed inside each package to the names of it that use that, by themselves or through others, and then from
// package to package in the same way. It goes on from no name that changed and that others use: its users are told as such.
func (r *reviewer) follow() {
	if !r.now.found.FollowsInside {
		return
	}
	all := starts{names{}, names{}, names{}, names{}}
	for i := range r.review.Packages {
		if pkg := &r.review.Packages[i]; !pkg.Command { // no other package names what a command declares
			r.followInside(pkg, all)
		}
	}
	r.followAcross(all)
}

// followInside tells what reaches each declaration of a package that is not as it was, and adds what starts there.
func (r *reviewer) followInside(pkg *review.Package, all starts) {
	kept, of := r.insides[pkg.Directory], r.now.packageIn(pkg.Directory)
	at := func(name string) source.TypeName { return source.TypeName{Package: of, Name: name} }
	for _, each := range pkg.Declarations {
		all.changed[at(each.Name)] = true
		all.told[at(each.Name)] = each.Change != review.Added
		if in := kept.interfaces[each.Name]; in != "" {
			all.changed[at(in)] = true
		}
		for _, part := range slices.Concat(kept.parts[each.Name].Changed, kept.parts[each.Name].Apart) {
			all.changed[at(each.Name+"."+part)] = true
		}
	}
	shown := slices.DeleteFunc(slices.Clone(kept.seen), func(each string) bool { return all.changed[at(each)] })
	reach := reachIn(func(name string) []string { return r.now.insideUsersOf(at(name)) }, shown)
	for i := range pkg.Declarations {
		each := &pkg.Declarations[i]
		from, apart := kept.startsOf(*each)
		for _, name := range apart {
			all.apart[at(name)] = true
			for _, user := range r.now.insideUsersOf(at(name)) {
				if !all.changed[at(user)] {
					from = append(from, user)
				}
			}
		}
		r.review.IsFollowed = r.review.IsFollowed || each.Change != review.Added || len(from) > 0
		for _, name := range from {
			all.from[at(name)] = true
		}
		each.ReachedBy = reach.shownFrom(from)
	}
}

// startsOf are the names of a package from which the change of one of its declarations is followed, and those of it that are new or gone.
//
// A struct is followed by the fields that are not as they were, as each of its methods, and each function that takes or makes one, has its
// own name, whatever they do with that field. Its name counts where something else of it changed, as when it is an alias now.
func (i inside) startsOf(declaration review.Declaration) (from, apart []string) {
	name := declaration.Name
	if in := i.interfaces[name]; in != "" {
		from = append(from, in)
	}
	if declaration.Change == review.Added || declaration.Change == review.Removed {
		return from, []string{name}
	}
	parts, isStruct := i.parts[name]
	if !isStruct {
		return append(from, name), nil
	}
	for _, part := range parts.Changed {
		from = append(from, name+"."+part)
	}
	for _, part := range parts.Apart {
		apart = append(apart, name+"."+part)
	}
	if parts.InAnotherOrder {
		from = append(from, source.Unkeyed(name))
	}
	isOfMembers := declaration.Unkeyed && declaration.Otherwise == ""
	if len(from)+len(apart) == 0 && !isOfMembers {
		from = append(from, name)
	}
	return from, apart
}

// followAcross goes from package to package, the nearest first.
func (r *reviewer) followAcross(all starts) {
	r.reached = map[string]*reached{}
	uses, seen := map[coupling.Package]map[string][]coupling.Use{}, names{}
	at := r.now.thatReach(all.from, seen)
	maps.Copy(at, all.apart)
	for steps := 1; len(at) > 0; steps++ {
		next := names{}
		for name := range at {
			if uses[name.Package] == nil {
				uses[name.Package] = r.now.Project.UsesByName(name.Package)
			}
			users := slices.Clone(r.now.Beside[name])
			switch {
			case !all.told[name]:
				users = append(users, r.now.besides(uses[name.Package][name.Name])...)
			case all.apart[name]: // it is gone, and who passed it is told with the others
				continue
			}
			for _, user := range users {
				if all.apart[name] && all.changed[user] {
					continue
				}
				r.reach(r.now.neighbour(user.Package).Directory, steps, all.asItWas(name))
				next[user] = true
			}
		}
		at = r.now.thatReach(next, seen)
	}
}

// asItWas is a name or, for a part that is not told by itself and for one that is new or gone, the type that it is in.
func (s starts) asItWas(name source.TypeName) source.TypeName {
	if owner, _, isPart := strings.Cut(name.Name, "."); isPart && s.changed[name] {
		name.Name = owner
	}
	return name
}

// besides are the declarations that make these uses, each by the field where it is in one of a struct. A directive is in none.
func (w whole) besides(uses []coupling.Use) []source.TypeName {
	var all []source.TypeName
	for _, use := range uses {
		if use.Reference.Kind == coupling.Linkname {
			continue
		}
		for each := range strings.SplitSeq(cmp.Or(w.InField[use], use.Reference.In), ", ") {
			all = append(all, source.TypeName{Package: use.Package, Name: each})
		}
	}
	return all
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

// insideUsersOf are the declarations of its package that use a name.
func (w whole) insideUsersOf(name source.TypeName) []string {
	var all []string
	for _, users := range w.Inside[name] {
		all = append(all, strings.Split(users, ", ")...)
	}
	return all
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
		for _, user := range w.insideUsersOf(next) {
			left = append(left, source.TypeName{Package: next.Package, Name: user})
		}
	}
	return found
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
