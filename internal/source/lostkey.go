package source

import (
	"go/ast"
	"go/types"
	"slices"

	"github.com/br-arruda/golang-coupling/internal/coupling"
)

// lostKey are the uses that the key of a literal is when it is a name of a package imported with a dot, and what the type of the
// literal rests on.
type lostKey struct {
	uses []Lost
	from []types.Object
}

// addLostKey keeps the key of a literal that names a field, and says whether it does. Where the type is not known it names one when
// that is for code from outside the project. When it is for a name of the project that was not found, the type may be a map as well,
// and the key a name of a package that is imported with a dot.
func (u *user) addLostKey(name *ast.Ident, literal *ast.CompositeLit, around []ast.Node) bool {
	of, written := u.info.TypeOf(literal), typeWritten(literal, around)
	switch {
	case structOf(of) != nil:
		if holders, isKnown := u.holdersOf(of); !isKnown {
			u.keepMember(of, nil, around)
		} else if len(holders) > 0 {
			u.addLost(holders[0].Pkg(), u.nameOf(holders[0])+"."+name.Name, coupling.LiteralField, name, true)
		}
		return true
	case of != nil && !isUnknown(of), u.lacksAnyBeside(written, nil):
		return false
	}
	key := lostKey{}
	for _, pkg := range u.withADot() {
		key.uses = append(key.uses, Lost{
			Source: u.pkg.identity(), Target: pkg.identity(), Reference: u.referenceAt(coupling.TypeUse, name.Name, name.Pos()), OnlyReads: true,
		})
	}
	sources := ofUnknown{}
	u.addSourcesOf(written, &sources)
	if len(key.uses) > 0 && len(sources.from) > 0 {
		key.from = sources.from
		u.keys = append(u.keys, key)
	}
	return true
}

// typeWritten is the type that the text gives to a literal: its own or, when it has none, that of the nearest literal around it
// with one.
func typeWritten(literal *ast.CompositeLit, around []ast.Node) ast.Expr {
	for _, each := range slices.Backward(around) {
		if outer, ok := each.(*ast.CompositeLit); ok && outer.Type != nil {
			return outer.Type
		}
	}
	return literal.Type
}

// settleKeys tells which keys are names of the project, by what was not found.
func (r *reader) settleKeys() {
	for _, each := range r.keys {
		if r.isOfLost(each.from, nil, map[types.Object]bool{}) {
			r.lost = append(r.lost, each.uses...)
		}
	}
}
