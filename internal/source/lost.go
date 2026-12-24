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
// each of them is one of these. The one of a value for a struct that has no field is the name of the struct, which is declared.
type Lost struct {
	Source    coupling.Package
	Target    coupling.Package
	Reference coupling.Reference
}

// addLostSelection keeps a name after a dot that what is in front of it does not have. One that it may have from a package
// that was not read is left out.
func (u *user) addLostSelection(selector *ast.SelectorExpr, around []ast.Node) {
	if u.info.Uses[selector.Sel] != nil {
		return
	}
	at := place{selector, around}.withoutParentheses()
	if qualifier, ok := selector.X.(*ast.Ident); ok {
		if imported, ok := u.meaningOf(qualifier, around).(*types.PkgName); ok {
			if imported.Imported().Scope().Lookup(selector.Sel.Name) == nil {
				u.addLost(imported.Imported(), selector.Sel.Name, at, selector.Sel)
			}
			return
		}
	}
	holders, isKnown := u.holdersOf(u.info.TypeOf(selector.X))
	if !isKnown {
		return
	}
	if value := u.valueOf(selector.X); value != nil && len(holders) == 0 {
		holders = append(holders, value) // the parts of a type with no name are of the variable or of the field that has it
	}
	for _, each := range holders {
		u.addLost(each.Pkg(), u.nameOf(each)+"."+selector.Sel.Name, at, selector.Sel)
	}
}

// addLostName keeps a name that stands alone: a field in a struct literal, or a name of a package imported with a dot.
func (u *user) addLostName(name *ast.Ident, around []ast.Node) {
	if _, isDeclaration := u.info.Defs[name]; isDeclaration || u.info.Uses[name] != nil {
		return
	}
	at := place{name, around}
	if pair, ok := at.parent().(*ast.KeyValueExpr); ok && pair.Key == name {
		literal, ok := around[len(around)-2].(*ast.CompositeLit)
		if ok && structOf(u.info.TypeOf(literal)) != nil {
			if holder := declaredBehind(u.info.TypeOf(literal)); holder != nil {
				u.addLost(holder.Pkg(), u.nameOf(holder)+"."+name.Name, at, name)
			}
			return
		}
	}
	if selector, ok := at.parent().(*ast.SelectorExpr); ok && selector.Sel == name {
		return
	}
	for _, each := range u.imports {
		if pkg := u.byPath[each.path]; pkg != nil && pkg.types != nil && each.name == dot {
			u.addLost(pkg.types, name.Name, at, name)
		}
	}
}

// addExcess keeps a literal with no keys that has values for a struct with no field. Nothing but the name of the type is left
// to tie them to.
func (u *user) addExcess(literal *ast.CompositeLit) {
	holder := declaredBehind(u.info.TypeOf(literal))
	if holder == nil || u.otherPackageOf(holder) == nil || len(literal.Elts) == 0 {
		return
	}
	if _, keyed := literal.Elts[0].(*ast.KeyValueExpr); keyed {
		return
	}
	reference := u.referenceAt(coupling.LiteralField, u.nameOf(holder), literal.Elts[0].Pos())
	u.lost = append(u.lost, Lost{Source: u.pkg.identity(), Target: u.otherPackageOf(holder).identity(), Reference: reference})
	u.unkeyed[coupling.Use{Package: u.pkg.identity(), Reference: reference}] = true
}

func (u *user) addLost(target *types.Package, name string, at place, where *ast.Ident) {
	if target == nil || target == u.pkg.types || u.byPath[target.Path()] == nil {
		return
	}
	u.lost = append(u.lost, Lost{
		Source: u.pkg.identity(), Target: u.target(target.Path()), Reference: u.referenceAt(u.outsideKind(at), name, where.Pos()),
	})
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

// holdersOf are the declared types that may give a field or a method to a type: itself and those that it embeds. It is not
// known when one of them is of a package that was not read.
func (u *user) holdersOf(of types.Type) (holders []types.Object, isKnown bool) {
	seen := map[types.Type]bool{}
	left := []types.Type{of}
	for len(left) > 0 {
		next := types.Unalias(left[0])
		left = left[1:]
		if next == nil || next == types.Typ[types.Invalid] {
			return nil, false
		}
		if seen[next] {
			continue
		}
		seen[next] = true
		if holder := declaredBehind(next); holder != nil {
			if holder.Pkg() != nil && holder.Pkg() != u.pkg.types && u.byPath[holder.Pkg().Path()] == nil {
				return nil, false
			}
			holders = append(holders, holder)
		}
		left = append(left, membersFrom(next)...)
	}
	return holders, true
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
	)
}

// lostOnce puts them in order, each once: a pointer and what it points to lead to the same type.
func lostOnce(all []Lost) []Lost {
	slices.SortFunc(all, compareLost)
	return slices.Compact(all)
}
