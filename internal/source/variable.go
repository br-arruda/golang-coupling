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

// textOf writes a type in one way for all that is the same to Go. A part that is long is written after the rest, once, and is a
// number where it is.
func (r *reader) textOf(of types.Type) string {
	u := &unnamer{reader: r, made: map[types.Type]types.Type{}, places: map[string]int{}}
	text := u.textOfType(u.unnamedIn(of))
	for _, long := range u.long {
		text += "; " + long
	}
	return text
}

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

// unnamer writes one type again. What an alias stands for may be in it as many times as two to the number of the aliases on the way,
// so it is looked at once.
type unnamer struct {
	*reader
	// made is what each type became.
	made map[types.Type]types.Type
	// long are the texts of the long parts, and places where each of them is.
	long   []string
	places map[string]int
}

// mostOfPart is the most that a part has in the text of what it is a part of.
const mostOfPart = 4096

// unnamedIn is a type with no name of a parameter or of a result anywhere in what is written with no name, as two types are the
// same whatever these are.
func (u *unnamer) unnamedIn(of types.Type) types.Type {
	if made, isMade := u.made[of]; isMade {
		return made
	}
	made := u.unnamed(of)
	if text := u.textOfType(made); len(text) > mostOfPart {
		if _, isThere := u.places[text]; !isThere {
			u.places[text] = len(u.long)
			u.long = append(u.long, text)
		}
		name := types.NewTypeName(token.NoPos, nil, "#"+strconv.Itoa(u.places[text]), nil)
		made = types.NewNamed(name, types.Typ[types.Invalid], nil)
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

func (u *unnamer) unnamedInFields(of *types.Struct) *types.Struct {
	var fields []*types.Var
	var tags []string
	for i := range of.NumFields() {
		field := of.Field(i)
		fields = append(fields, types.NewField(field.Pos(), field.Pkg(), field.Name(), u.unnamedIn(field.Type()), field.Embedded()))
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
