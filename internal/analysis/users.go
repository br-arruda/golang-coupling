package analysis

import (
	"cmp"
	"path"
	"slices"
	"strings"

	"github.com/br-arruda/golang-coupling/internal/config"
	"github.com/br-arruda/golang-coupling/internal/coupling"
	"github.com/br-arruda/golang-coupling/internal/manifest"
	"github.com/br-arruda/golang-coupling/internal/review"
	"github.com/br-arruda/golang-coupling/internal/source"
)

// lookForUses finds who uses each declaration that was removed or changed, and who depends on its package. It reads the
// project whole, as it is now and, only when that has something to tell, as it was at the revision, which it answers.
func (r *reviewer) lookForUses(settings *config.Config, root string) (atRevision bool) {
	atRevision = slices.ContainsFunc(r.review.Packages, func(pkg review.Package) bool {
		return pkg.Is == review.Removed && !pkg.Command || slices.ContainsFunc(pkg.Declarations, func(each review.Declaration) bool {
			return each.Visible && each.Change == review.Removed
		})
	})
	if !slices.ContainsFunc(r.review.Packages, review.Package.IsTouched) {
		return false
	}
	was := make(chan *source.Reading, 1)
	ofNow, ofRevision := rules{settings, root, root}, rules{settings, r.before.root, root}
	if atRevision {
		go func() { was <- read(r.before.found, ofRevision) }()
	}
	now := whole{side: r.now, Reading: read(r.now.found, ofNow)}
	unknown := &r.review.Unknown
	facts := factsOfReading(ofNow, r.now.found, now.Reading)
	facts.PackagesNotRead = slices.DeleteFunc(facts.PackagesNotRead, r.isRemoved)
	unknown.Manifest = manifest.OfChange(facts)
	var before whole
	if atRevision {
		before = whole{side: r.before, Reading: <-was}
		unknown.AtRevision = manifest.OfChange(factsOfReading(ofRevision, r.before.found, before.Reading)).Notes
	}
	for i := range r.review.Packages {
		pkg := &r.review.Packages[i]
		unknown.Structs = append(unknown.Structs, pkg.Settle(func(name string) bool {
			return slices.ContainsFunc(now.usesOf(now.packageIn(pkg.Directory), name), func(use coupling.Use) bool {
				return now.Unkeyed[use] && strings.Count(use.Reference.Name, ".") <= 1
			})
		})...)
		switch {
		case !pkg.IsTouched() || pkg.Command: // nothing that another package relies on is otherwise
		case pkg.Is == review.Removed:
			before.addDependents(pkg)
		default:
			now.addDependents(pkg)
		}
		addUses(pkg, before, now)
	}
	return atRevision
}

// isRemoved says whether the review tells the package of this name as gone, which is then not one that has to be generated.
func (r *reviewer) isRemoved(name string) bool {
	return slices.ContainsFunc(r.review.Packages, func(each review.Package) bool {
		return each.Is == review.Removed && coupling.DirectoryName(each.Directory) == name
	})
}

// whole is a side with all that its files say.
type whole struct {
	*side
	*source.Reading
}

// packageIn is the one in a directory, as the model names it, empty when this side has none there.
func (w whole) packageIn(directory string) coupling.Package {
	if w.side == nil {
		return coupling.Package{}
	}
	found := w.packages[directory]
	return coupling.Package{ImportPath: found.ImportPath, ModulePath: found.Module.Path}
}

func (w whole) neighbour(pkg coupling.Package) review.Neighbour {
	traits, _ := w.Project.Traits(pkg)
	return review.Neighbour{ImportPath: pkg.ImportPath, Directory: pathFrom(w.root, traits.Directory)}
}

func (w whole) addDependents(pkg *review.Package) {
	for _, path := range w.Project.Reach(w.packageIn(pkg.Directory), 0).Paths {
		neighbour := w.neighbour(path[len(path)-1])
		if len(path) == 2 {
			pkg.Dependents = append(pkg.Dependents, neighbour)
		} else {
			pkg.Further = append(pkg.Further, neighbour)
		}
	}
	for _, each := range [][]review.Neighbour{pkg.Dependents, pkg.Further} {
		slices.SortFunc(each, func(a, b review.Neighbour) int { return cmp.Compare(a.ImportPath, b.ImportPath) })
	}
}

// addUses gives its uses to each declaration that another package can name and that is not new.
func addUses(pkg *review.Package, before, now whole) {
	removed, changed, unkeyed := map[string]bool{}, map[string]bool{}, map[string]bool{}
	for _, each := range pkg.Declarations {
		switch {
		case !each.Visible || each.Change == review.Added:
		case each.Change == review.Removed:
			removed[each.Name] = true
		default:
			changed[each.Name], unkeyed[each.Name] = true, each.Unkeyed
		}
	}
	was, is := before.packageIn(pkg.Directory), now.packageIn(pkg.Directory)
	for i := range pkg.Declarations {
		each := &pkg.Declarations[i]
		switch {
		case removed[each.Name] && each.Change == review.Removed:
			each.Uses = &review.Uses{}
			each.Uses.Found, each.Uses.OfParts = before.usersOf(before.Project.UsesOf(was, each.Name), each.Name, removed)
			each.Uses.Left, _ = now.usersOf(now.lostUsesOf(each.Name, was, is), each.Name, removed)
			if owner := ownerIn(each.Name); each.Kind == coupling.FieldDeclaration && unkeyed[owner] {
				each.Uses.LiteralsUnder = owner
			}
		case changed[each.Name] && each.Change != review.Added:
			each.Uses = &review.Uses{}
			each.Uses.Found, each.Uses.OfParts = now.usersOf(now.usesOf(is, each.Name), each.Name, changed)
			if each.Unkeyed {
				putUnkeyedFirst(each.Uses.Found)
			}
		}
	}
}

// usesOf are the uses of a name and of its parts, by package. The values for a struct that has no field are uses of it.
func (w whole) usesOf(pkg coupling.Package, name string) []coupling.Use {
	uses := w.Project.UsesOf(pkg, name)
	for _, each := range w.Lost {
		if each.Target == pkg && each.Reference.Name == name {
			uses = append(uses, coupling.Use{Package: each.Source, Reference: each.Reference})
		}
	}
	slices.SortStableFunc(uses, func(a, b coupling.Use) int { return cmp.Compare(a.Package.ImportPath, b.Package.ImportPath) })
	return uses
}

// lostUsesOf are the uses of a name and of its parts that nothing declares on this side, in a package that was the
// first and is the second, empty when it is gone. One with a path that is no more is, for this side, of no module.
func (w whole) lostUsesOf(name string, was, is coupling.Package) []coupling.Use {
	uses := w.Project.UsesOf(coupling.Package{ImportPath: was.ImportPath}, name)
	for _, each := range w.Lost {
		if each.Target.ImportPath == is.ImportPath && isOf(each.Reference.Name, name) {
			uses = append(uses, coupling.Use{Package: each.Source, Reference: each.Reference})
		}
	}
	return uses
}

// isOf says whether a name is this one or that of a part of it.
func isOf(name, whole string) bool { return name == whole || strings.HasPrefix(name, whole+".") }

// usersOf groups the uses of a name by package. Those of a part that is one of the listed names too are only counted.
func (w whole) usersOf(uses []coupling.Use, name string, listed map[string]bool) (users []review.User, ofParts int) {
	for _, each := range uses {
		if isOfListedPart(each.Reference.Name, name, listed) {
			ofParts++
			continue
		}
		neighbour, reference := w.neighbour(each.Package), review.Reference{Reference: each.Reference, Unkeyed: w.Unkeyed[each]}
		if last := len(users) - 1; last >= 0 && users[last].Neighbour == neighbour {
			users[last].References = append(users[last].References, reference)
			continue
		}
		users = append(users, review.User{Neighbour: neighbour, References: []review.Reference{reference}})
	}
	return users, ofParts
}

// putUnkeyedFirst puts the values in a literal with no keys before the other uses, and who has one before who has none.
func putUnkeyedFirst(users []review.User) {
	first := func(isFirst, isSecond bool) int {
		switch {
		case isFirst == isSecond:
			return 0
		case isFirst:
			return -1
		default:
			return 1
		}
	}
	for _, each := range users {
		slices.SortStableFunc(each.References, func(a, b review.Reference) int { return first(a.Unkeyed, b.Unkeyed) })
	}
	slices.SortStableFunc(users, func(a, b review.User) int { return first(a.References[0].Unkeyed, b.References[0].Unkeyed) })
}

// isOfListedPart says whether what is used is of a listed name that is longer than this one.
func isOfListedPart(used, name string, listed map[string]bool) bool {
	for part := used; len(part) > len(name); part = part[:max(strings.LastIndex(part, "."), 0)] {
		if listed[part] {
			return true
		}
	}
	return false
}

// audienceOf is who may use a package besides those that were read.
func audienceOf(pkg source.Package, isCommand bool, found *source.Discovery) review.Audience {
	if isCommand {
		return review.Nobody
	}
	elements := strings.Split(pkg.ImportPath, "/")
	for i, each := range slices.Backward(elements) {
		if each != "internal" {
			continue
		}
		allowed := path.Join(elements[:i]...) // Go lets only what is below it import the package
		switch {
		case !isBelow(allowed, pkg.Module.Path):
			return review.Anyone
		case found.Partial && !isBelow(allowed, nameOf(found)):
			return review.RestOfModule
		default:
			return review.WithinInternal
		}
	}
	return review.Anyone
}

func isBelow(importPath, root string) bool {
	return importPath == root || strings.HasPrefix(importPath, root+"/")
}
