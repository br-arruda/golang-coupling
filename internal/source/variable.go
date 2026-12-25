package source

import (
	"cmp"
	"go/constant"
	"go/types"
	"slices"
	"strconv"
)

// addVariables keeps the types of the variables that a package exports. The text of a type names those of the packages by their
// import paths in quotes, and has all that is written with no name, but for what the parameters and the results are called.
func (r *reader) addVariables(all map[TypeName]string, pkg *unit) {
	scope := pkg.types.Scope()
	for _, name := range scope.Names() {
		if variable, ok := scope.Lookup(name).(*types.Var); ok && variable.Exported() && r.tellsWhole(variable.Type()) {
			all[TypeName{pkg.identity(), name}] = r.textOf(variable.Type())
		}
	}
}

// Constant is what a package that uses a constant has of it.
type Constant struct {
	Type  string
	Value constant.Value
}

// addConstants keeps the constants of a package whose values depend on nothing that is not known.
func (r *reader) addConstants(all map[TypeName]Constant, pkg *unit) {
	scope := pkg.types.Scope()
	for _, name := range scope.Names() {
		if of, ok := scope.Lookup(name).(*types.Const); ok && !r.unsureConstants[of] && of.Val().Kind() != constant.Unknown && r.tellsWhole(of.Type()) {
			all[TypeName{pkg.identity(), name}] = Constant{r.textOf(of.Type()), of.Val()}
		}
	}
}

// textOf writes a type in one way for all that is the same to Go.
func (r *reader) textOf(of types.Type) string { return r.textOfType(r.unnamedIn(of)) }

// textOfType names each package by the import path that files write, in quotes, as the texts of the declarations do.
func (r *reader) textOfType(of types.Type) string {
	return types.TypeString(of, func(pkg *types.Package) string { return strconv.Quote(r.found.written(pkg.Path())) })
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
func (r *reader) unnamedIn(of types.Type) types.Type {
	switch of := of.(type) {
	case *types.Pointer:
		return types.NewPointer(r.unnamedIn(of.Elem()))
	case *types.Slice:
		return types.NewSlice(r.unnamedIn(of.Elem()))
	case *types.Array:
		return types.NewArray(r.unnamedIn(of.Elem()), of.Len())
	case *types.Chan:
		return types.NewChan(of.Dir(), r.unnamedIn(of.Elem()))
	case *types.Map:
		return types.NewMap(r.unnamedIn(of.Key()), r.unnamedIn(of.Elem()))
	case *types.Signature:
		return r.unnamedSignature(of)
	case *types.Struct:
		return r.unnamedInFields(of)
	case *types.Interface:
		return r.unnamedInMethods(of)
	case *types.Named:
		return r.withArguments(of, of.Origin(), of.TypeArgs())
	case *types.Basic:
		return types.Typ[of.Kind()] // which has one name where Go has two
	case *types.Alias:
		if behind := types.Unalias(of); r.tellsWhole(behind) {
			return r.unnamedIn(behind)
		}
		return r.withArguments(of, of.Origin(), of.TypeArgs())
	default:
		return of
	}
}

func (r *reader) unnamedSignature(of *types.Signature) *types.Signature {
	return types.NewSignatureType(nil, nil, nil, r.unnamedValues(of.Params()), r.unnamedValues(of.Results()), of.Variadic())
}

func (r *reader) unnamedValues(of *types.Tuple) *types.Tuple {
	var values []*types.Var
	for each := range of.Variables() {
		values = append(values, types.NewParam(each.Pos(), each.Pkg(), "", r.unnamedIn(each.Type())))
	}
	return types.NewTuple(values...)
}

func (r *reader) unnamedInFields(of *types.Struct) *types.Struct {
	var fields []*types.Var
	var tags []string
	for i := range of.NumFields() {
		field := of.Field(i)
		fields = append(fields, types.NewField(field.Pos(), field.Pkg(), field.Name(), r.unnamedIn(field.Type()), field.Embedded()))
		tags = append(tags, of.Tag(i))
	}
	return types.NewStruct(fields, tags)
}

func (r *reader) unnamedInMethods(of *types.Interface) *types.Interface {
	var methods []*types.Func
	for each := range of.ExplicitMethods() {
		methods = append(methods, types.NewFunc(each.Pos(), each.Pkg(), each.Name(), r.unnamedSignature(each.Signature())))
	}
	var embedded []types.Type
	for each := range of.EmbeddedTypes() {
		if of := r.unnamedIn(each); r.textOfType(of) != "interface{}" { // which asks for nothing
			embedded = append(embedded, of)
		}
	}
	slices.SortFunc(embedded, func(a, b types.Type) int { return cmp.Compare(r.textOfType(a), r.textOfType(b)) })
	return types.NewInterfaceType(methods, embedded)
}

// withArguments is a type that has a name, with what its type parameters stand for told in the same way.
func (r *reader) withArguments(of, generic types.Type, arguments *types.TypeList) types.Type {
	if arguments.Len() == 0 {
		return of
	}
	var unnamed []types.Type
	for each := range arguments.Types() {
		unnamed = append(unnamed, r.unnamedIn(each))
	}
	made, err := types.Instantiate(nil, generic, unnamed, false)
	if err != nil { // only a wrong number of arguments is one, and these are those that it had
		return of
	}
	return made
}
