package source

import (
	"go/ast"
	"go/types"
	"slices"

	"github.com/br-arruda/golang-coupling/internal/coupling"
)

// Literal is a literal with no keys of a type of another package of the project, whatever the type is: what a struct was may be
// something else now, and the literal still there. The reference has the name of the type.
type Literal struct {
	Source    coupling.Package
	Target    coupling.Package
	Reference coupling.Reference
}

// addUnkeyed keeps a literal with no keys for each type that it is of.
func (u *user) addUnkeyed(literal *ast.CompositeLit, around []ast.Node) {
	if len(literal.Elts) == 0 {
		return
	}
	if _, keyed := literal.Elts[0].(*ast.KeyValueExpr); keyed {
		return
	}
	for _, name := range u.namesBehind(u.typeOfLiteral(literal, around)) {
		if target := u.otherPackageOf(name); target != nil {
			reference := u.referenceAt(coupling.LiteralField, u.nameOf(name), literal.Elts[0].Pos())
			u.literals = append(u.literals, Literal{Source: u.pkg.identity(), Target: target.identity(), Reference: reference})
			u.unkeyed[coupling.Use{Package: u.pkg.identity(), Reference: reference}] = true
		}
	}
}

// typeOfLiteral is the type that a literal is written for. The check gives none to one that is wrong for it, so it is taken
// from what is written and, for one in a list that leaves its type out, from the list.
func (u *user) typeOfLiteral(literal *ast.CompositeLit, around []ast.Node) types.Type {
	if literal.Type != nil {
		return u.info.TypeOf(literal.Type)
	}
	if of := u.info.TypeOf(literal); of != nil && of != types.Typ[types.Invalid] || len(around) == 0 {
		return of
	}
	at := place{literal, around}.outward()
	pair, isPair := at.node.(*ast.KeyValueExpr)
	if isPair {
		at = at.outward()
	}
	list, ok := at.node.(*ast.CompositeLit)
	if !ok {
		return nil
	}
	of := u.typeOfLiteral(list, at.around)
	if of == nil {
		return nil
	}
	if pointer, ok := of.Underlying().(*types.Pointer); ok {
		of = pointer.Elem()
	}
	switch of := of.Underlying().(type) {
	case *types.Map:
		if isPair && pair.Key == literal {
			return of.Key()
		}
		return of.Elem()
	case interface{ Elem() types.Type }: // a slice or an array
		return of.Elem()
	default:
		return nil
	}
}

// namesBehind are the names of a type and of those that it rests on: what it points to, what an alias stands for, what the
// declaration of a type is written with, and what a type parameter may be.
func (r *reader) namesBehind(of types.Type) []*types.TypeName {
	var found []*types.TypeName
	isNew := func(name *types.TypeName) bool {
		if slices.Contains(found, name) {
			return false
		}
		found = append(found, name)
		return true
	}
	var follow func(types.Type)
	follow = func(of types.Type) {
		switch of := of.(type) {
		case *types.Pointer:
			follow(of.Elem())
		case *types.Alias:
			if isNew(of.Obj()) {
				follow(of.Rhs())
			}
		case *types.Named:
			if isNew(of.Obj()) {
				follow(r.definitions[of.Obj()])
			}
		case *types.TypeParam:
			if isNew(of.Obj()) { // a constraint may be written with the parameter itself
				follow(of.Constraint().Underlying())
			}
		case *types.Interface:
			for embedded := range of.EmbeddedTypes() {
				follow(embedded)
			}
		case *types.Union:
			for term := range of.Terms() {
				follow(term.Type())
			}
		}
	}
	follow(of)
	return found
}

// literalsInOrder puts them by package and by place, whatever the order in which the packages were read.
func literalsInOrder(all []Literal) []Literal {
	slices.SortFunc(all, func(a, b Literal) int {
		return compareLost(Lost{Source: a.Source, Target: a.Target, Reference: a.Reference}, Lost{Source: b.Source, Target: b.Target, Reference: b.Reference})
	})
	return slices.Compact(all)
}
