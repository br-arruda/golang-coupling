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
			case of != nil && of.Underlying() != types.Typ[types.Invalid] && !isUnsafePointer(of):
				return false
			}
			return u.lacksAnyBeside(at.around[1], lost)
		case ast.Stmt, ast.Decl:
			return false
		}
		at = at.outward()
	}
}

// lacksAnyBeside says whether a declaration names anything of the project, but for this name, that was not found or whose type is not known:
// it may be a type that is an unsafe pointer.
func (u *user) lacksAnyBeside(declaration ast.Node, name *ast.Ident) bool {
	lacks := false
	ast.PreorderStack(declaration, nil, func(node ast.Node, around []ast.Node) bool {
		switch node := node.(type) {
		case *ast.SelectorExpr:
			if qualifier, ok := node.X.(*ast.Ident); ok && node.Sel != name && u.info.Uses[node.Sel] == nil {
				lacks = lacks || u.mayBeOfProject(u.meaningOf(qualifier, around))
			}
		case *ast.Ident:
			if object, isType := u.info.Uses[node].(*types.TypeName); isType {
				lacks = lacks || object.Type().Underlying() == types.Typ[types.Invalid]
			}
			isSelected := len(around) > 0 && isSelectorOf(around[len(around)-1], node)
			lacks = lacks || node != name && !isSelected && u.importsWithADot() && u.info.ObjectOf(node) == nil
		}
		return !lacks
	})
	return lacks
}

func isSelectorOf(node ast.Node, name *ast.Ident) bool {
	selector, ok := node.(*ast.SelectorExpr)
	return ok && selector.Sel == name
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
