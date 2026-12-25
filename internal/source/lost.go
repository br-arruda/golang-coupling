package source

import (
	"cmp"
	"go/ast"
	"go/types"
	"slices"

	"github.com/br-arruda/golang-coupling/internal/coupling"
)

// Lost is a use of a name that another package of the project does not declare. The reference has the name that it would be
// declared by. A name may be missing in more than one place, as a method is in a type and in the one that it embeds, and
// each of them is one of these. The kind is what the place alone tells, as nothing tells what the name was of.
type Lost struct {
	Source    coupling.Package
	Target    coupling.Package
	Reference coupling.Reference
	// OnlyReads says that the file shows the use to be no more than a read, whatever the name was of.
	OnlyReads bool
}

// addLostSelection keeps a name after a dot that what is in front of it does not have. One that it may have from a package
// that was not read is left out.
func (u *user) addLostSelection(selector *ast.SelectorExpr, around []ast.Node) {
	if u.found.NotCompared || u.info.Uses[selector.Sel] != nil {
		return
	}
	at := place{selector, around}.withoutParentheses()
	if qualifier, ok := selector.X.(*ast.Ident); ok {
		if imported, ok := u.meaningOf(qualifier, around).(*types.PkgName); ok {
			if imported.Imported().Scope().Lookup(selector.Sel.Name) == nil {
				u.addLostOfPackage(imported.Imported(), at, selector.Sel)
			}
			return
		}
	}
	holders, isKnown := u.holdersOf(u.info.TypeOf(selector.X))
	if !isKnown {
		u.keepMember(u.info.TypeOf(selector.X), selector.X, around)
		return
	}
	if value := u.valueOf(selector.X); value != nil && len(holders) == 0 {
		holders = append(holders, value) // the parts of a type with no name are of the variable or of the field that has it
	}
	for _, each := range holders {
		u.addLost(each.Pkg(), u.nameOf(each)+"."+selector.Sel.Name, memberKind(at), selector.Sel, true)
	}
}

// addLostName keeps a name that stands alone: a field in a struct literal, or a name of a package imported with a dot.
func (u *user) addLostName(name *ast.Ident, around []ast.Node) {
	if u.found.NotCompared {
		return
	}
	declared, isDeclaration := u.info.Defs[name]
	field, isVariable := declared.(*types.Var)
	isEmbedded := isVariable && field.Embedded() // whose name is that of the type that it uses
	if isDeclaration && !isEmbedded || u.info.Uses[name] != nil {
		return
	}
	at := place{name, around}
	if pair, ok := at.parent().(*ast.KeyValueExpr); ok && pair.Key == name {
		if literal, ok := around[len(around)-2].(*ast.CompositeLit); ok && u.addLostKey(name, literal, around) {
			return
		}
	}
	selector, isInFront := at.parent().(*ast.SelectorExpr)
	if isInFront && selector.Sel == name {
		return
	}
	for _, pkg := range u.withADot() {
		before := len(u.lost)
		u.addLostOfPackage(pkg.types, at.withoutParentheses(), name)
		if isInFront {
			u.inFront = append(u.inFront, lostInFront{slices.Clone(u.lost[before:]), pkg.identity(), name, slices.Clone(around)})
			u.lost = u.lost[:before]
		} else {
			u.keepWithLost(pkg.identity(), name, around)
		}
	}
}

// isOfProjectByDot says whether a name that stands alone, and that nothing declares, is of a package of the project that the file
// imports with a dot. When it imports one from outside so too, nothing tells of which of them the name is, and it is of none.
func (u *user) isOfProjectByDot() bool {
	return u.importsWithADot() && !slices.ContainsFunc(u.imports, func(each *imported) bool {
		return each.name == dot && u.byPath[each.path] == nil && u.unreadFor(u.pkg, each.path) == nil
	})
}

// withADot are the packages of the project that such a name may be of and that were read.
func (u *user) withADot() []*unit {
	if !u.isOfProjectByDot() {
		return nil
	}
	var found []*unit
	for _, each := range u.imports {
		if pkg := u.byPath[each.path]; pkg != nil && pkg.types != nil && each.name == dot {
			found = append(found, pkg)
		}
	}
	return found
}

// lostInFront are the uses of a name in front of a dot that nothing declares, which may be the one of an import, and where it is.
type lostInFront struct {
	uses   []Lost
	of     coupling.Package
	name   *ast.Ident
	around []ast.Node
}

// addLostInFront keeps those that are no name of an import, once the imports were explained: with as many imports left as names, or
// more, each name is taken as the one of an import.
func (u *user) addLostInFront() {
	if len(u.undeclared) <= len(u.unexplained(anyImport)) {
		return
	}
	for _, each := range u.inFront {
		for _, use := range each.uses {
			if _, isLeft := u.undeclared[use.Reference.Name]; isLeft {
				u.lost = append(u.lost, use)
				u.keepWithLost(each.of, each.name, each.around)
			}
		}
	}
}

// addLostOfPackage keeps the use of a name that the package itself does not declare.
func (u *user) addLostOfPackage(target *types.Package, at place, name *ast.Ident) {
	before := len(u.lost)
	u.addLost(target, name.Name, u.outsideKind(at), name, u.onlyReads(at))
	if len(u.lost) > before && u.lost[before].OnlyReads {
		u.keepOfUnknown(at, ofUnknown{lost: before})
	}
}

// addLost keeps the use. A field or a method, which is no variable of the package and no type, is only read by its name: a variable
// that has it is a name of its own.
func (u *user) addLost(target *types.Package, name string, kind coupling.Kind, where *ast.Ident, onlyReads bool) {
	if target == nil || target == u.pkg.types || u.byPath[target.Path()] == nil {
		return
	}
	u.lost = append(u.lost, Lost{
		Source: u.pkg.identity(), Target: u.target(target.Path()), Reference: u.referenceAt(kind, name, where.Pos()), OnlyReads: onlyReads,
	})
}

// memberKind is how a member of a type that does not have it is used: called, or else as a field is.
func memberKind(at place) coupling.Kind {
	if isCalled(at) {
		return coupling.Call
	}
	return fieldKind(at)
}

// valueOf is the variable, the field or the function that an expression names, nil when it is another one.
func (u *user) valueOf(expression ast.Expr) types.Object {
	switch expression := ast.Unparen(expression).(type) {
	case *ast.Ident:
		return u.info.Uses[expression]
	case *ast.SelectorExpr:
		return u.info.Uses[expression.Sel]
	case *ast.CallExpr:
		return u.valueOf(expression.Fun)
	case *ast.IndexExpr:
		return u.valueOf(expression.X)
	default:
		return nil
	}
}

// declaredBehind is the name of a type, or of the one that it points to, nil when it has none.
func declaredBehind(of types.Type) types.Object {
	if pointer, ok := types.Unalias(of).(*types.Pointer); ok {
		of = pointer.Elem()
	}
	if named, ok := types.Unalias(of).(*types.Named); ok {
		return named.Obj()
	}
	return nil
}

func compareLost(a, b Lost) int {
	return cmp.Or(
		cmp.Compare(a.Source.ImportPath, b.Source.ImportPath),
		cmp.Compare(a.Reference.File, b.Reference.File),
		cmp.Compare(a.Reference.Line, b.Reference.Line),
		cmp.Compare(a.Target.ImportPath, b.Target.ImportPath),
		cmp.Compare(a.Reference.Name, b.Reference.Name),
		cmp.Compare(a.Reference.Kind, b.Reference.Kind),
		cmp.Compare(rankOf(a), rankOf(b)),
	)
}

func rankOf(of Lost) int {
	if of.OnlyReads {
		return 1
	}
	return 0
}

// lostOnce puts them in order, each once: a pointer and what it points to lead to the same type.
func lostOnce(all []Lost) []Lost {
	slices.SortFunc(all, compareLost)
	return slices.Compact(all)
}
