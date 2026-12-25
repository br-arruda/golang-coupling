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
// itself. The value is what has the type, nil for a literal. Which package it is of is told once every package was read.
func (u *user) keepMember(of types.Type, value ast.Expr, around []ast.Node) {
	use := memberOfUnknown{source: u.pkg.identity()}
	if of == nil || isUnknown(of) {
		if holder := declaredBehind(of); holder != nil {
			use.from = append(use.from, holder)
		} else if value != nil {
			told := typeOrigin{}
			u.addTypeOrigin(&told, value, around[1], map[types.Object]bool{})
			use.from = append(use.from, told.from...)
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
