package analysis

import (
	"cmp"
	"go/ast"
	"go/constant"
	"path"
	"slices"
	"strconv"
	"strings"

	"github.com/br-arruda/golang-coupling/internal/coupling"
	"github.com/br-arruda/golang-coupling/internal/review"
	"github.com/br-arruda/golang-coupling/internal/source"
)

// lookForUses finds who uses each declaration that was removed or changed, and who depends on its package.
func (r *reviewer) lookForUses() {
	unknown := &r.review.Unknown
	for i := range r.review.Packages {
		pkg := &r.review.Packages[i]
		unknown.Structs = append(unknown.Structs, pkg.Settle(func(name string) bool {
			return len(r.now.literalsOf(r.now.packageIn(pkg.Directory), name)) > 0
		})...)
		switch {
		case !pkg.IsTouched() || pkg.Command: // nothing that another package relies on is otherwise
		case pkg.Is == review.Removed:
			r.before.addDependents(pkg)
		default:
			r.now.addDependents(pkg)
		}
		addUses(pkg, r.before, r.now)
	}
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
	// known are the packages of this side for a file that names them, by their directories.
	known map[string]source.KnownPackage
	// asNow writes the import paths of this side in a text of a type as those of now.
	asNow *strings.Replacer
}

// seeFrom keeps what the packages of a side are for the files that name them. A package that is in the same directory now with
// another import path, as after its module got another one, is the same: it stands in the texts by the path of now.
func (w *whole) seeFrom(now whole) {
	w.known = map[string]source.KnownPackage{}
	isNow := map[string]bool{}
	for _, each := range now.packages {
		isNow[each.Written()] = true
	}
	at := map[string]string{} // the directories, by import path
	var other []string
	for directory, each := range w.packages {
		as := each.Written()
		if there, isThere := now.packages[directory]; isThere && !isNow[as] && there.Written() != as {
			as = there.Written()
			other = append(other, strconv.Quote(each.Written())+".", strconv.Quote(as)+".")
		}
		at[each.ImportPath] = directory
		w.known[directory] = source.KnownPackage{Name: each.Name, As: as, Constants: map[string]constant.Value{}}
	}
	for name, each := range w.Constants {
		if known, isKnown := w.known[at[name.Package.ImportPath]]; isKnown {
			known.Constants[name.Name] = each.Value
		}
	}
	w.asNow = strings.NewReplacer(other...)
}

// knownIn are the packages for a file of this one, by the import paths that it writes.
func (w whole) knownIn(pkg source.Package) map[string]source.KnownPackage {
	known := map[string]source.KnownPackage{}
	for directory, each := range w.known {
		of := w.packages[directory]
		if places := w.found.PlacesOf(pkg.Module, of.Written()); len(places) == 0 || places[0] == of.Dir {
			known[of.Written()] = each
		}
	}
	return known
}

func wholeOf(found *source.Discovery, absent absent, reading *source.Reading) whole {
	of := whole{side: sideOf(found, absent), Reading: reading}
	// An import names a package that a sparse checkout does not have, so the reading would go to it.
	for _, each := range reading.Unread {
		directory := pathFrom(of.root, each.Directory)
		if slices.ContainsFunc(absent.files, func(file string) bool { return path.Dir(file) == directory }) {
			of.reached[directory] = true
		}
	}
	return of
}

// packageIn is the one in a directory, as the model names it, empty when this side has none there.
func (w whole) packageIn(directory string) coupling.Package {
	found := w.packages[directory]
	return coupling.Package{ImportPath: found.ImportPath, ModulePath: found.Module.Path}
}

// tiedIn are the names of a package that are not exported and that a //go:linkname of another one reaches.
func (w whole) tiedIn(pkg coupling.Package) []string {
	var tied []string
	for _, each := range w.Project.Declarations(pkg) {
		if !ast.IsExported(each.Name[strings.LastIndex(each.Name, ".")+1:]) {
			tied = append(tied, each.Name)
		}
	}
	return tied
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
			were := before.Project.UsesOf(was, each.Name)
			each.Uses.Found, each.Uses.OfParts = before.usersOf(were, each.Name, removed)
			left := now.lostUsesOf(each.Name, was, is)
			for i := range left {
				if left[i].Reference.Name == each.Name {
					left[i].Reference.Kind = kindOfUse(left[i], each.Kind, were)
				}
			}
			each.Uses.Left, _ = now.usersOf(left, each.Name, removed)
			if owner := ownerIn(each.Name); each.Kind == coupling.FieldDeclaration && unkeyed[owner] {
				each.Uses.LiteralsUnder = owner
			}
			if each.Unembedded {
				each.Uses.Left = append(each.Uses.Left, lostWith(ownerIn(each.Name), before, now, was, is, removed)...)
			}
		case changed[each.Name] && each.Change != review.Added:
			each.Uses = &review.Uses{}
			uses := now.Project.UsesOf(is, each.Name)
			if each.Unkeyed {
				uses = now.withLiterals(uses, is, each.Name)
			}
			each.Uses.Found, each.Uses.OfParts = now.usersOf(uses, each.Name, changed)
			if each.Unkeyed {
				putUnkeyedFirst(each.Uses.Found)
			}
			if each.Unembedded || each.Kind == coupling.TypeDeclaration {
				each.Uses.Left = lostWith(ownerIn(each.Name), before, now, was, is, removed)
			}
		}
	}
}

// literalsOf are the literals with no keys of a type, by package.
func (w whole) literalsOf(pkg coupling.Package, name string) []coupling.Use {
	var found []coupling.Use
	for _, each := range w.Literals {
		if each.Target == pkg && each.Reference.Name == name {
			found = append(found, coupling.Use{Package: each.Source, Reference: each.Reference})
		}
	}
	return found
}

// withLiterals adds to the uses of a type the literals with no keys that give nothing to a field of it, so that none of the uses
// shows them: those of a type that has no field any more, or that another one tells.
func (w whole) withLiterals(uses []coupling.Use, pkg coupling.Package, name string) []coupling.Use {
	type line struct {
		of   coupling.Package
		file string
		line int
	}
	at := func(use coupling.Use) line { return line{use.Package, use.Reference.File, use.Reference.Line} }
	shown := map[line]bool{}
	for _, each := range uses {
		shown[at(each)] = shown[at(each)] || w.Unkeyed[each]
	}
	for _, each := range w.literalsOf(pkg, name) {
		if !shown[at(each)] {
			uses = append(uses, each)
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
	for _, each := range w.Project.UsesOf(is, name) { // a directive names what it ties to, whether or not anything declares it
		if each.Reference.Kind == coupling.Linkname {
			uses = append(uses, each)
		}
	}
	return uses
}

// lostWith are the uses of what a type had from one that it embedded, and has no longer: all those of a name that it does not
// have, but for the names that were removed, which are told by themselves, and for those that it did not have either.
func lostWith(owner string, before, now whole, was, is coupling.Package, removed map[string]bool) []review.User {
	never := map[string]bool{}
	for _, each := range before.lostUsesOf(owner, was, was) {
		never[each.Reference.Name] = true
	}
	left := slices.DeleteFunc(now.lostUsesOf(owner, was, is), func(use coupling.Use) bool {
		return use.Reference.Name == owner || never[use.Reference.Name] || isOfListedPart(use.Reference.Name, owner, removed)
	})
	users, _ := now.usersOf(left, owner, nil)
	return users
}

// kindOfUse is that of a use of a declaration that is gone, by what its place tells and by what the declaration was: a field
// and a variable may hold a function that is called, a type is called to convert a value, and a method may be given as a value. Only the declaration tells a struct from another type, so
// how a type is used is that of the same place at the revision, when it was there.
func kindOfUse(left coupling.Use, of coupling.DeclarationKind, were []coupling.Use) coupling.Kind {
	told := left.Reference.Kind
	switch {
	case told == coupling.Linkname:
		return told
	case of == coupling.FieldDeclaration && told == coupling.Call:
		return coupling.FieldRead
	case of == coupling.VariableDeclaration && told != coupling.VariableWrite:
		return coupling.VariableRead
	case of == coupling.ConstantDeclaration:
		return coupling.ConstantUse
	case of == coupling.TypeDeclaration:
		for _, was := range were {
			left.Reference.Kind = was.Reference.Kind
			if was == left {
				return was.Reference.Kind
			}
		}
		return coupling.TypeUse
	case (of == coupling.FunctionDeclaration || of == coupling.MethodDeclaration) && told != coupling.Call:
		return coupling.FunctionValue
	default:
		return told
	}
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
	elements := strings.Split(pkg.Written(), "/")
	for i, each := range slices.Backward(elements) {
		if each != "internal" {
			continue
		}
		allowed := path.Join(elements[:i]...) // Go lets only what is below it import the package
		switch {
		case !isBelow(allowed, pkg.Module.Declared()):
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
