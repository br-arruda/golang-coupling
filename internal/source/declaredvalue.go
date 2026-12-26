package source

import (
	"fmt"
	"go/ast"
	"go/token"
	"slices"
	"strconv"

	"github.com/br-arruda/golang-coupling/internal/coupling"
)

// valueSpec is a constant or a variable with what it is given, which may be shared by several.
type valueSpec struct {
	name   *ast.Ident
	typed  ast.Expr
	values []ast.Expr
	// count is how many names are declared together, and at the place of this one among them.
	count, at int
	// place is the one of the line that declares it, in its group.
	place int
}

// valuesOf are the constants or the variables of a group, none when it is of something else.
func valuesOf(group *ast.GenDecl) []valueSpec {
	var all []valueSpec
	var given ast.ValueSpec
	for place, each := range group.Specs {
		spec, ok := each.(*ast.ValueSpec)
		if !ok {
			continue
		}
		// A constant with neither a type nor a value has those of the one before it.
		if spec.Type != nil || spec.Values != nil {
			given = *spec
		}
		for i, name := range spec.Names {
			all = append(all, valueSpec{name: name, typed: given.Type, values: given.Values, count: len(spec.Names), at: i, place: place})
		}
	}
	return all
}

// text writes the constant or the variable alone, with these values.
func (v valueSpec) text(values []ast.Expr) string {
	return printed(&ast.ValueSpec{Names: []*ast.Ident{v.name}, Type: v.typed, Values: values})
}

// own are the values that are for this name: one, or all when a call gives several.
func (v valueSpec) own() []ast.Expr {
	if len(v.values) == v.count {
		return v.values[v.at : v.at+1]
	}
	return v.values
}

// addConstants adds constants, whose values go into the packages that use them.
func (d *declaration) addConstants(all []valueSpec) {
	for _, each := range all {
		text := each.text(each.own())
		if usesIota(each.own()) {
			text += fmt.Sprintf(" with iota = %d", each.place)
		}
		d.add(each.name.Pos(), Declared{
			Name: each.name.Name, Kind: coupling.ConstantDeclaration, Visible: each.name.IsExported(), Seen: text, Whole: text,
		})
	}
}

// addVariables adds variables. Another package sees the type of one, and not what it starts with.
func (d *declaration) addVariables(all []valueSpec) {
	wholes, tags := make([]string, len(all)), make([]map[string]string, len(all))
	for i, each := range all {
		tags[i] = tagsOf(each.typed)
		wholes[i] = each.text(each.own()) + each.among()
	}
	for i, each := range all {
		declared := Declared{Name: each.name.Name, Kind: coupling.VariableDeclaration, Visible: each.name.IsExported(), Whole: wholes[i], Tags: tags[i]}
		if named := each.namedType(d.around); named != nil {
			declared.Seen = d.seen(&ast.ValueSpec{Names: []*ast.Ident{each.name}, Type: named})
			declared.RestsOn = d.way.formulasIn(named)
		} else {
			declared.Seen, declared.IsUntold = wholes[i], true
			if array := countedIn(each.own()); array != nil {
				declared.RestsOn = d.way.formulasIn(array)
			}
		}
		d.add(each.name.Pos(), declared)
	}
}

// among is the place of the name among those that share one value, empty when it has its own or none.
func (v valueSpec) among() string {
	if len(v.values) == 0 || len(v.values) == v.count {
		return ""
	}
	return fmt.Sprintf(" at %d", v.at)
}

// namedType is the type that the text of a variable names, nil when it takes more than the text to know it.
func (v valueSpec) namedType(around Around) ast.Expr {
	if v.typed != nil {
		return v.typed
	}
	if len(v.values) != v.count {
		return nil // a call that gives several, or a value with whether there is one
	}
	return around.typeNamedIn(v.values[v.at])
}

// typeNamedIn is the type of a value when the value alone names it, and nil for any other. Each kind of expression is here:
//
//   - a literal has the type that it is written with or, for a number or a text, the one that Go gives it;
//   - a function that is written out has the type of its signature, and what it gives when it is called there is its result;
//   - x.(T), []T(x) and make(T) name their type, but T(x) does not, as T may be a function;
//   - what is in parentheses, and the address or the sign of a value, follow the value;
//   - a comparison is a bool;
//   - for a name, a field, a part of a list, what a pointer is to or a channel gives, any other call and any other operation, the
//     type is in another declaration, or is worked out from the operands.
func (a Around) typeNamedIn(value ast.Expr) ast.Expr {
	switch value := value.(type) {
	case *ast.BasicLit:
		return a.ofGo(typesOfLiterals[value.Kind])
	case *ast.CompositeLit:
		if array, ok := value.Type.(*ast.ArrayType); ok && isCounted(array) {
			return countedArray(array, value.Elts)
		}
		return value.Type
	case *ast.FuncLit:
		return value.Type
	case *ast.TypeAssertExpr:
		return value.Type
	case *ast.CallExpr:
		return a.typeOfCall(value)
	case *ast.ParenExpr:
		return a.typeNamedIn(value.X)
	case *ast.UnaryExpr:
		of := a.typeNamedIn(value.X)
		switch {
		case of == nil || value.Op == token.ARROW:
			return nil
		case value.Op == token.AND:
			return &ast.StarExpr{X: of}
		default:
			return of
		}
	case *ast.BinaryExpr:
		switch value.Op {
		case token.EQL, token.NEQ, token.LSS, token.LEQ, token.GTR, token.GEQ:
			return a.ofGo("bool")
		default:
			return nil
		}
	default:
		return nil
	}
}

// typesOfLiterals are the types that Go gives to the numbers and to the texts.
var typesOfLiterals = map[token.Token]string{token.INT: "int", token.FLOAT: "float64", token.IMAG: "complex128", token.CHAR: "rune", token.STRING: "string"}

// ofGo is a type that Go declares, nil when the package gives its name to something else.
func (a Around) ofGo(name string) ast.Expr {
	if a.hides(name) {
		return nil
	}
	return ast.NewIdent(name)
}

// typeOfCall is what a call gives when the call names it.
func (a Around) typeOfCall(call *ast.CallExpr) ast.Expr {
	switch function := ast.Unparen(call.Fun).(type) {
	case *ast.ArrayType, *ast.MapType, *ast.ChanType, *ast.FuncType, *ast.InterfaceType, *ast.StructType:
		return function
	case *ast.FuncLit:
		if results := function.Type.Results; results.NumFields() == 1 {
			return results.List[0].Type
		}
	case *ast.Ident:
		if function.Name == "make" && len(call.Args) > 0 && !a.hides(function.Name) {
			return call.Args[0]
		}
	}
	return nil
}

// isCounted tells an array whose length is the number of what it has.
func isCounted(array *ast.ArrayType) bool {
	_, ok := array.Len.(*ast.Ellipsis)
	return ok
}

// countedIn is the type of the only value when it is written as such an array, or as the address of one, and nil for any other.
func countedIn(values []ast.Expr) *ast.ArrayType {
	if len(values) != 1 {
		return nil
	}
	value := ast.Unparen(values[0])
	if address, ok := value.(*ast.UnaryExpr); ok { // no other operator takes one
		value = ast.Unparen(address.X)
	}
	if literal, ok := value.(*ast.CompositeLit); ok {
		if array, ok := literal.Type.(*ast.ArrayType); ok && isCounted(array) {
			return array
		}
	}
	return nil
}

// countedArray is the type of such an array with these elements, nil when one of them says at which place it is.
func countedArray(array *ast.ArrayType, elements []ast.Expr) ast.Expr {
	if slices.ContainsFunc(elements, func(each ast.Expr) bool { _, hasPlace := each.(*ast.KeyValueExpr); return hasPlace }) {
		return nil
	}
	return &ast.ArrayType{Len: &ast.BasicLit{Kind: token.INT, Value: strconv.Itoa(len(elements))}, Elt: array.Elt}
}
