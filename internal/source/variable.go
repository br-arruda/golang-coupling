package source

import (
	"cmp"
	"go/constant"
	"go/token"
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
	Type string
	// Value is the one with words of 64 bits, and Narrow the one with those of 32, or the same when these have no place for it or the
	// reading is compared with no other.
	Value, Narrow constant.Value
}

// addConstants keeps the constants of a package whose values depend on nothing that is not known.
func (r *reader) addConstants(all map[TypeName]Constant, pkg *unit) {
	scope := pkg.types.Scope()
	for _, name := range scope.Names() {
		if of, ok := scope.Lookup(name).(*types.Const); ok && !r.unsureConstants[of] && of.Val().Kind() != constant.Unknown && r.tellsWhole(of.Type()) {
			all[TypeName{pkg.identity(), name}] = Constant{r.textOf(of.Type()), of.Val(), of.Val()}
		}
	}
}

// textOf writes a type in one way for all that is the same to Go. A part that is long is what short makes of its text, which has the
// import paths of now: it is then the same for both sides of a review.
func (r *reader) textOf(of types.Type) string {
	u := &unnamer{reader: r, made: map[types.Type]types.Type{}}
	return u.textOfType(u.unnamedIn(of))
}

// textOfType names each package by the import path that files write now, in quotes, as the texts of the declarations do.
func (r *reader) textOfType(of types.Type) string {
	return types.TypeString(of, func(pkg *types.Package) string { return strconv.Quote(r.inTexts(pkg.Path())) })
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

// unnamer writes one type again. What an alias stands for may be in it as many times as two to the number of the aliases on the way,
// so it is looked at once.
type unnamer struct {
	*reader
	// made is what each type became.
	made map[types.Type]types.Type
}

// unnamedIn is a type with no name of a parameter or of a result anywhere in what is written with no name, as two types are the
// same whatever these are.
func (u *unnamer) unnamedIn(of types.Type) types.Type {
	if made, isMade := u.made[of]; isMade {
		return made
	}
	made := u.unnamed(of)
	if text := u.textOfType(made); isLong(text) {
		made = types.NewNamed(types.NewTypeName(token.NoPos, nil, short(text), nil), types.Typ[types.Invalid], nil)
	}
	u.made[of] = made
	return made
}

func (u *unnamer) unnamed(of types.Type) types.Type {
	switch of := of.(type) {
	case *types.Pointer:
		return types.NewPointer(u.unnamedIn(of.Elem()))
	case *types.Slice:
		return types.NewSlice(u.unnamedIn(of.Elem()))
	case *types.Array:
		return types.NewArray(u.unnamedIn(of.Elem()), of.Len())
	case *types.Chan:
		return types.NewChan(of.Dir(), u.unnamedIn(of.Elem()))
	case *types.Map:
		return types.NewMap(u.unnamedIn(of.Key()), u.unnamedIn(of.Elem()))
	case *types.Signature:
		return u.unnamedSignature(of)
	case *types.Struct:
		return u.unnamedInFields(of)
	case *types.Interface:
		return u.unnamedInMethods(of)
	case *types.Named:
		return u.withArguments(of, of.Origin(), of.TypeArgs())
	case *types.Basic:
		return types.Typ[of.Kind()] // which has one name where Go has two
	case *types.Alias:
		if behind := types.Unalias(of); u.tellsWhole(behind) {
			return u.unnamedIn(behind)
		}
		return u.withArguments(of, of.Origin(), of.TypeArgs())
	default:
		return of
	}
}

func (u *unnamer) unnamedSignature(of *types.Signature) *types.Signature {
	return types.NewSignatureType(nil, nil, nil, u.unnamedValues(of.Params()), u.unnamedValues(of.Results()), of.Variadic())
}

func (u *unnamer) unnamedValues(of *types.Tuple) *types.Tuple {
	var values []*types.Var
	for each := range of.Variables() {
		values = append(values, types.NewParam(each.Pos(), each.Pkg(), "", u.unnamedIn(each.Type())))
	}
	return types.NewTuple(values...)
}

// unnamedInFields gives the text of an embedded field also its name, which is the one that its type is written by: it may be an alias, of which
// the type has nothing.
func (u *unnamer) unnamedInFields(of *types.Struct) *types.Struct {
	var fields []*types.Var
	var tags []string
	for i := range of.NumFields() {
		field := of.Field(i)
		name := field.Name()
		if field.Embedded() {
			name = "embedded " + name
		}
		fields = append(fields, types.NewField(field.Pos(), field.Pkg(), name, u.unnamedIn(field.Type()), false))
		tags = append(tags, of.Tag(i))
	}
	return types.NewStruct(fields, tags)
}

func (u *unnamer) unnamedInMethods(of *types.Interface) *types.Interface {
	var methods []*types.Func
	for each := range of.ExplicitMethods() {
		methods = append(methods, types.NewFunc(each.Pos(), each.Pkg(), each.Name(), u.unnamedSignature(each.Signature())))
	}
	var embedded []types.Type
	for each := range of.EmbeddedTypes() {
		if of := u.unnamedIn(each); u.textOfType(of) != "interface{}" { // which asks for nothing
			embedded = append(embedded, of)
		}
	}
	slices.SortFunc(embedded, func(a, b types.Type) int { return cmp.Compare(u.textOfType(a), u.textOfType(b)) })
	return types.NewInterfaceType(methods, embedded)
}

// withArguments is a type that has a name, with what its type parameters stand for told in the same way.
func (u *unnamer) withArguments(of, generic types.Type, arguments *types.TypeList) types.Type {
	if arguments.Len() == 0 {
		return of
	}
	var unnamed []types.Type
	for each := range arguments.Types() {
		unnamed = append(unnamed, u.unnamedIn(each))
	}
	made, err := types.Instantiate(nil, generic, unnamed, false)
	if err != nil { // only a wrong number of arguments is one, and these are those that it had
		return of
	}
	return made
}
