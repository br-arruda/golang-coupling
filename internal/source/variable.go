package source

import (
	"go/types"
	"slices"
)

// addVariables keeps the types of the variables that a package exports. The text of a type names those of the packages by their
// import paths, and has all that is written with no name.
func (r *reader) addVariables(all map[TypeName]string, pkg *unit) {
	scope := pkg.types.Scope()
	for _, name := range scope.Names() {
		if variable, ok := scope.Lookup(name).(*types.Var); ok && variable.Exported() && r.tellsWhole(variable.Type()) {
			all[TypeName{pkg.identity(), name}] = types.TypeString(variable.Type(), nil)
		}
	}
}

// tellsWhole says whether the text of a type tells all of it, but for what the types that it names are.
func (r *reader) tellsWhole(of types.Type) bool {
	var parts []types.Type
	switch of := of.(type) {
	case *types.Basic:
		return of.Kind() != types.Invalid
	case *types.Alias:
		parts = slices.Collect(of.TypeArgs().Types())
	case *types.Named:
		parts = slices.Collect(of.TypeArgs().Types())
	case *types.Array:
		if r.unsureArrays[of] {
			return false
		}
		parts = partsOf(of)
	default:
		parts = partsOf(of)
	}
	return !slices.ContainsFunc(parts, func(each types.Type) bool { return !r.tellsWhole(each) })
}
