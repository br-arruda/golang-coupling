package source

import (
	"go/ast"
	"go/types"
)

// addMember counts a field or a method that nothing gives to the type that it is used on. It is of each package of the project
// that may declare it in what was not read, under the name of the outermost type of that package.
func (u *user) addMember(name *ast.Ident, around []ast.Node) {
	if u.info.Uses[name] != nil || !name.IsExported() {
		return
	}
	on := u.typeWith(name, around)
	if on == nil {
		return
	}
	if object, index, _ := types.LookupFieldOrMethod(on, true, u.pkg.types, name.Name); object != nil || index != nil {
		return // it is there, and is used in a way that Go refuses
	}
	holders, areAllKnown := u.holdersOf(on)
	isOf := map[*unit]bool{}
	for _, holder := range holders {
		pkg := u.otherPackageOf(holder)
		if pkg == nil || isOf[pkg] || !u.mayGiveMore(holder, pkg, areAllKnown, u.pkg) {
			continue
		}
		member := u.nameOf(holder) + "." + name.Name
		if len(isOf) == 0 {
			u.missing[pkg.ImportPath+"."+member] = true
		}
		isOf[pkg] = true
		pkg.unfound[member] = true
	}
}

// typeWith is the type that should have a name as a field or as a method, nil when the name is used in another way or when
// the type is not known.
func (u *user) typeWith(name *ast.Ident, around []ast.Node) types.Type {
	switch parent := around[len(around)-1].(type) {
	case *ast.SelectorExpr:
		return u.info.TypeOf(parent.X) // none when the name is the one in front, which nothing declares
	case *ast.KeyValueExpr:
		if literal, ok := around[len(around)-2].(*ast.CompositeLit); ok && parent.Key == name && structOf(u.info.TypeOf(literal)) != nil {
			return u.info.TypeOf(literal)
		}
	}
	return nil
}

// mayGiveMore says whether a type may have a field or a method that was not found in it, for the package that names it. When it embeds one that is not known,
// that one explains what is missing, unless a file of the package was not read: it may have a method of the type, and nothing
// tells which of the two gives the name. The declaration of an interface has all of its own methods.
func (r *reader) mayGiveMore(holder types.Object, pkg *unit, areAllKnown bool, by *unit) bool {
	if areAllKnown {
		return !r.isTrusted(pkg.ImportPath, by)
	}
	return !pkg.isWhole() && !types.IsInterface(holder.Type())
}

// holdersOf are the declared types that may give a field or a method to a type: itself and those that it embeds, the outer
// ones first. They are not all known when one of them is of a package that was not read.
func (u *user) holdersOf(of types.Type) (holders []types.Object, areAllKnown bool) {
	seen := map[types.Type]bool{}
	areAllKnown = true
	left := []types.Type{of}
	for len(left) > 0 {
		next := types.Unalias(left[0])
		left = left[1:]
		if next == nil || next == types.Typ[types.Invalid] {
			areAllKnown = false
			continue
		}
		if seen[next] {
			continue
		}
		seen[next] = true
		if named, ok := next.(*types.Named); ok {
			holders = append(holders, named.Obj())
		}
		left = append(left, membersFrom(next)...)
	}
	return holders, areAllKnown
}
