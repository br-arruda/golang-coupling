package source

import (
	"go/ast"
	"go/token"
	"go/types"
	"slices"

	"github.com/br-arruda/golang-coupling/internal/coupling"
)

// Tie is one package that uses another.
type Tie struct{ Source, Target coupling.Package }

// onlyReads says whether the file shows that a use of a name which nothing declares is no more than a read, whatever the name was
// of: it writes no variable of that name, lets nothing else write it by its address, and converts nothing to a type of that name
// through unsafe. What the file cannot show is no read. A value that is copied is one: who gets it cannot set the variable.
func (u *user) onlyReads(at place, name *ast.Ident) bool {
	return !u.mayBeWritten(at) && !u.mayConvert(at, name)
}

// mayBeWritten says whether a variable in this place is written, or its address given away: by "&", by a slice of it, which may be
// an array, and by what is selected in it, which may be a method that takes the address by itself.
func (u *user) mayBeWritten(at place) bool {
	for held := true; held; at, held = at.holder() {
		if isAssigned(at) {
			return true
		}
		switch parent := at.parent().(type) {
		case *ast.SelectorExpr, *ast.SliceExpr:
			return true
		case *ast.UnaryExpr:
			if parent.Op == token.AND {
				return true
			}
		case *ast.CallExpr:
			name, ok := ast.Unparen(parent.Fun).(*ast.Ident)
			if ok && slices.Contains(writersOfGo, name.Name) && parent.Args != nil && parent.Args[0] == at.node {
				return true
			}
		}
	}
	return false
}

// mayConvert says whether a type that is named in this place may be the one to which a pointer is converted through unsafe, for what
// the declaration shows. The name is given when nothing declares it, so that nobody knows whether it is a type. A type that
// is known is not converted so when all of the declaration is known.
func (u *user) mayConvert(at place, lost *ast.Ident) bool {
	for {
		switch parent := at.parent().(type) {
		case *ast.CallExpr:
			if parent.Fun != at.node || len(parent.Args) != 1 {
				return false
			}
			of := u.info.TypeOf(parent.Args[0])
			switch {
			case isUnsafePointer(of) && lost != nil:
				return true
			case isNoUnsafePointer(of):
				return false
			}
			return u.lacksAnyBeside(at.around[1], lost)
		case ast.Stmt, ast.Decl:
			return false
		}
		at = at.outward()
	}
}

// isNoUnsafePointer says whether a type is known, and is another one.
func isNoUnsafePointer(of types.Type) bool {
	return of != nil && of.Underlying() != types.Typ[types.Invalid] && !isUnsafePointer(of)
}

// lacksAnyBeside says whether a declaration, or a part of one, names anything of the project, but for this name, that was not found: it
// may be a type that is an unsafe pointer.
func (u *user) lacksAnyBeside(declaration ast.Node, name *ast.Ident) bool {
	lacks := false
	ast.PreorderStack(declaration, []ast.Node{nil}, func(node ast.Node, around []ast.Node) bool {
		switch node := node.(type) {
		case *ast.SelectorExpr:
			isThere := u.info.Uses[node.Sel] != nil || u.skipped(node.Sel, append(around[:len(around):len(around)], node)) != nil
			if qualifier, ok := node.X.(*ast.Ident); ok && node.Sel != name && !isThere {
				lacks = lacks || u.mayBeOfProject(u.meaningOf(qualifier, around))
			}
		case *ast.Ident:
			_, isOfSelector := around[len(around)-1].(*ast.SelectorExpr) // which is looked at whole
			lacks = lacks || node != name && !isOfSelector && u.importsWithADot() && u.info.ObjectOf(node) == nil
		}
		return !lacks
	})
	return lacks
}

// mayBeOfProject says whether what is in front of a name that was not found is a package of the project, read or not. Of one that nothing
// declares, it is so when the file imports such a package whose name is not known.
func (u *user) mayBeOfProject(qualifier types.Object) bool {
	isOne := func(importPath string) bool { return u.byPath[importPath] != nil || u.unreadAt(importPath) != nil }
	if qualifier == nil || qualifier.Parent() == types.Universe {
		return len(u.unexplained(isOne)) > 0
	}
	imported, isPackage := qualifier.(*types.PkgName)
	return isPackage && isOne(imported.Imported().Path())
}

// ofUnknown is a place that names a type, or what may be one, to which the declaration converts a value whose type is not known.
type ofUnknown struct {
	tie Tie
	// lost is the place of the name among those that were not found, and noneLost where the name was.
	lost int
	// from are what has the value, as far as it is declared, and lacking the types that do not have a member which the value is of.
	from    []types.Object
	lacking []types.Type
}

const noneLost = -1

// keepOfUnknown keeps the place when it converts such a value. Why the type is not known is told once every package was read.
func (u *user) keepOfUnknown(at place, of ofUnknown) {
	for {
		switch parent := at.parent().(type) {
		case *ast.CallExpr:
			if parent.Fun != at.node || len(parent.Args) != 1 || isNoUnsafePointer(u.info.TypeOf(parent.Args[0])) {
				return
			}
			if u.addSourcesOf(parent.Args[0], &of) {
				u.addSourcesOf(at.around[1], &of)
			}
			u.ofUnknown = append(u.ofUnknown, of)
			return
		case ast.Stmt, ast.Decl:
			return
		}
		at = at.outward()
	}
}

// addSourcesOf adds the values, the functions and the types that a node names, and the types that do not have a member which is named there. It says
// whether one of the values is declared in a function, where only the whole of the function tells what it is.
func (u *user) addSourcesOf(node ast.Node, of *ofUnknown) (isLocal bool) {
	ast.Inspect(node, func(node ast.Node) bool {
		switch node := node.(type) {
		case *ast.SelectorExpr:
			if holder := u.info.TypeOf(node.X); holder != nil && u.info.Uses[node.Sel] == nil {
				of.lacking = append(of.lacking, holder)
			}
		case *ast.Ident:
			object := u.info.Uses[node]
			switch object.(type) {
			case *types.Var, *types.Func, *types.TypeName:
				of.from = append(of.from, object)
				isLocal = isLocal || object.Parent() != nil && object.Pkg() == u.pkg.types && object.Parent() != u.pkg.types.Scope()
			}
		}
		return true
	})
	return isLocal
}

// keepUnknown keeps what is declared with a name of the project whose type is not known, or with one that may be of what was not read of
// this package.
func (u *user) keepUnknown(name *ast.Ident, around []ast.Node) {
	object := u.info.Uses[name]
	_, isDeclaration := u.info.Defs[name]
	switch {
	case isDeclaration:
	case object == nil && u.isOfThisPackage(name, around) && !isMember(name, around) && u.meaningOf(name, around) == nil:
		u.keepWithLost(u.pkg.identity(), name, around)
	case object != nil && u.byPath[pathOf(object)] != nil && typeGivenBy(object) != nil && typeGivenBy(object).Underlying() == types.Typ[types.Invalid]:
		for _, at := range declaredWithName(name, around).at {
			u.withUnknown[at] = append(u.withUnknown[at], origin(object))
		}
	}
}

// isMember says whether a name is after a dot or the key of a literal, where it is not one that the package declares.
func isMember(name *ast.Ident, around []ast.Node) bool {
	switch parent := around[len(around)-1].(type) {
	case *ast.SelectorExpr:
		return parent.Sel == name
	case *ast.KeyValueExpr:
		return parent.Key == name
	default:
		return false
	}
}

// settleOfUnknown makes a conversion of each that was kept and whose value has a type that rests on a name of the project that was not
// found: it may be an unsafe pointer, or be made one, as may be anything that is not found. One from outside the project tells nothing.
func (r *reader) settleOfUnknown() {
	r.settleKeys()
	r.settleMembers()
	for _, each := range r.ofUnknown {
		if !r.isOfLost(each.from, each.lacking, map[types.Object]bool{}) {
			continue
		}
		if each.lost == noneLost {
			r.converted[each.tie] = true
		} else {
			r.lost[each.lost].OnlyReads = false
		}
	}
}

// mayHaveLostMember says whether a member that this type of the project does not have may be one that is gone: of a type that is not
// known and that it embeds, or of the type itself, when it embeds none from outside, which may have the member.
func (r *reader) mayHaveLostMember(of types.Type, seen map[types.Object]bool) bool {
	isLost, isOutside, visited := false, false, map[types.Object]bool{}
	var visit func(of types.Type)
	visit = func(of types.Type) {
		holder := declaredBehind(of)
		if holder == nil || r.byPath[pathOf(holder)] == nil {
			isOutside = true
			return
		}
		if visited[holder] {
			return
		}
		visited[holder] = true
		isLost = r.restsOnLost(holder, seen) || isLost
		switch of := holder.Type().Underlying().(type) {
		case *types.Struct:
			for field := range of.Fields() {
				if !field.Embedded() {
					continue
				}
				if r.restsOnLost(field, seen) {
					isLost = true
				} else {
					visit(field.Type())
				}
			}
		case *types.Interface:
			for each := range of.EmbeddedTypes() {
				visit(each)
			}
		case *types.Basic: // of one that is not known
			isOutside = isOutside || of.Kind() == types.Invalid
		}
	}
	visit(of)
	return isLost || !isOutside
}

// restsOnLost says whether the type of what is declared is not known for a name of the project that was not found.
func (r *reader) restsOnLost(object types.Object, seen map[types.Object]bool) bool {
	return len(r.lostBehind(object, seen)) > 0
}

// lostBehind are the types for which the one of what is declared is not known: those of the project that were not found, by the name in
// the text of the declaration or of one that it rests on. One of which nothing tells the package is there with none.
func (r *reader) lostBehind(object types.Object, seen map[types.Object]bool) []coupling.WrittenType {
	object = origin(object)
	pkg := r.byPath[pathOf(object)]
	if pkg == nil || seen[object] {
		return nil
	}
	seen[object] = true
	why := pkg.reasons[object.Pos()]
	lost := slices.Concat(r.withLost[object.Pos()], why.lost)
	if why.isUntold {
		lost = append(lost, coupling.WrittenType{})
	}
	if why.isUnfound || r.isOfLost(nil, why.lacking, seen) {
		lost = append(lost, coupling.WrittenType{Package: pkg.identity()})
	}
	for _, each := range slices.Concat(why.beside, r.withUnknown[object.Pos()]) {
		lost = append(lost, r.lostBehind(each, seen)...)
	}
	return lost
}

// isOfLost says whether any of these declarations rests on a name that was not found, or any of these types may have lost a member.
func (r *reader) isOfLost(from []types.Object, lacking []types.Type, seen map[types.Object]bool) bool {
	return slices.ContainsFunc(from, func(each types.Object) bool { return r.restsOnLost(each, seen) }) ||
		slices.ContainsFunc(lacking, func(each types.Type) bool { return r.mayHaveLostMember(each, seen) })
}
