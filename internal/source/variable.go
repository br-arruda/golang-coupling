package source

import (
	"go/types"
	"slices"
)

// addVariables keeps the types of the variables that a package exports. The text of a type names those of the packages by their
// import paths, and has all that is written with no name, but for what the parameters and the results are called.
func (r *reader) addVariables(all map[TypeName]string, pkg *unit) {
	scope := pkg.types.Scope()
	for _, name := range scope.Names() {
		if variable, ok := scope.Lookup(name).(*types.Var); ok && variable.Exported() && r.tellsWhole(variable.Type()) {
			all[TypeName{pkg.identity(), name}] = types.TypeString(unnamedIn(variable.Type()), nil)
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

// unnamedIn is a type with no name of a parameter or of a result anywhere in what is written with no name, as two types are the
// same whatever these are.
func unnamedIn(of types.Type) types.Type {
	switch of := of.(type) {
	case *types.Pointer:
		return types.NewPointer(unnamedIn(of.Elem()))
	case *types.Slice:
		return types.NewSlice(unnamedIn(of.Elem()))
	case *types.Array:
		return types.NewArray(unnamedIn(of.Elem()), of.Len())
	case *types.Chan:
		return types.NewChan(of.Dir(), unnamedIn(of.Elem()))
	case *types.Map:
		return types.NewMap(unnamedIn(of.Key()), unnamedIn(of.Elem()))
	case *types.Signature:
		return unnamedSignature(of)
	case *types.Struct:
		return unnamedInFields(of)
	case *types.Interface:
		return unnamedInMethods(of)
	case *types.Named:
		return withArguments(of, of.Origin(), of.TypeArgs())
	case *types.Alias:
		return withArguments(of, of.Origin(), of.TypeArgs())
	default:
		return of
	}
}

func unnamedSignature(of *types.Signature) *types.Signature {
	return types.NewSignatureType(nil, nil, nil, unnamedValues(of.Params()), unnamedValues(of.Results()), of.Variadic())
}

func unnamedValues(of *types.Tuple) *types.Tuple {
	var values []*types.Var
	for each := range of.Variables() {
		values = append(values, types.NewParam(each.Pos(), each.Pkg(), "", unnamedIn(each.Type())))
	}
	return types.NewTuple(values...)
}

func unnamedInFields(of *types.Struct) *types.Struct {
	var fields []*types.Var
	var tags []string
	for i := range of.NumFields() {
		field := of.Field(i)
		fields = append(fields, types.NewField(field.Pos(), field.Pkg(), field.Name(), unnamedIn(field.Type()), field.Embedded()))
		tags = append(tags, of.Tag(i))
	}
	return types.NewStruct(fields, tags)
}

func unnamedInMethods(of *types.Interface) *types.Interface {
	var methods []*types.Func
	for each := range of.ExplicitMethods() {
		methods = append(methods, types.NewFunc(each.Pos(), each.Pkg(), each.Name(), unnamedSignature(each.Signature())))
	}
	var embedded []types.Type
	for each := range of.EmbeddedTypes() {
		embedded = append(embedded, unnamedIn(each))
	}
	return types.NewInterfaceType(methods, embedded)
}

// withArguments is a type that has a name, with what its type parameters stand for told in the same way.
func withArguments(of, generic types.Type, arguments *types.TypeList) types.Type {
	if arguments.Len() == 0 {
		return of
	}
	var unnamed []types.Type
	for each := range arguments.Types() {
		unnamed = append(unnamed, unnamedIn(each))
	}
	made, err := types.Instantiate(nil, generic, unnamed, false)
	if err != nil { // only a wrong number of arguments is one, and these are those that it had
		return of
	}
	return made
}
