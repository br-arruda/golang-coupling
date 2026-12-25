package source

import (
	"go/ast"
	"go/types"

	"github.com/br-arruda/golang-coupling/internal/coupling"
)

// memberOfUnknown is a use, by this package, of what a type or a value has from one of these, whose type is not known.
type memberOfUnknown struct {
	source coupling.Package
	from   []types.Object
}

// keepMember keeps the use of a field or of a method that a type does not have, as it embeds one that is not known or is not known
// itself. The value is what has the type, nil when nothing with a name does. Which package it is of is told once every package was
// read.
func (u *user) keepMember(of types.Type, value types.Object, around []ast.Node) {
	use := memberOfUnknown{source: u.pkg.identity()}
	if of == nil || isUnknown(of) {
		if holder := declaredBehind(of); holder != nil {
			value = holder
		}
		if value != nil {
			use.from = append(use.from, u.givenTo(value, around, map[types.Object]bool{})...)
		}
	}
	for embedded := range unknownEmbeddedIn(of) {
		use.from = append(use.from, embedded)
	}
	holders, _ := u.holdersOf(of)
	for _, each := range holders {
		if types.IsInterface(each.Type()) {
			use.from = append(use.from, each)
		}
	}
	if len(use.from) > 0 {
		u.ofMembers = append(u.ofMembers, use)
	}
}

// givenTo is a value and, when a function declares it, what gives it its type there: only for what a package declares is that told
// with the declaration.
func (u *user) givenTo(value types.Object, around []ast.Node, seen map[types.Object]bool) []types.Object {
	if seen[value] || len(around) < 2 || value.Parent() == nil || value.Parent() == u.pkg.types.Scope() || value.Pkg() != u.pkg.types {
		return []types.Object{value}
	}
	seen[value] = true
	given := []types.Object{value}
	ast.PreorderStack(around[1], nil, func(node ast.Node, inside []ast.Node) bool {
		name, ok := node.(*ast.Ident)
		if !ok || u.info.Defs[name] != value {
			return true
		}
		sources := ofUnknown{}
		switch parent := inside[len(inside)-1].(type) {
		case *ast.AssignStmt:
			for i, each := range parent.Rhs {
				if len(parent.Rhs) != len(parent.Lhs) || parent.Lhs[i] == name {
					u.addSourcesOf(each, &sources)
				}
			}
		case *ast.RangeStmt:
			u.addSourcesOf(parent.X, &sources)
		}
		for _, each := range sources.from {
			given = append(given, u.givenTo(each, around, seen)...)
		}
		return true
	})
	return given
}

// settleMembers tells of which packages the members may be, by what was not found.
func (r *reader) settleMembers() {
	for _, each := range r.ofMembers {
		for _, from := range each.from {
			for _, lost := range r.lostBehind(from, map[types.Object]bool{}) {
				if lost.Package != (coupling.Package{}) && lost.Package != each.source {
					r.mayUse[Tie{each.source, lost.Package}] = true
				}
			}
		}
	}
}
