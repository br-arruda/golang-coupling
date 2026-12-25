package source

import (
	"fmt"
	"go/ast"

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
		d.add(each.name.Pos(), Declared{
			Name: each.name.Name, Kind: coupling.VariableDeclaration, Visible: each.name.IsExported(), Seen: seen(each.shape()) + each.among(), Whole: wholes[i], Tags: tags[i],
		})
	}
}

// among is the place of the name among those that share one value, empty when it has its own or none.
func (v valueSpec) among() string {
	if len(v.values) == 0 || len(v.values) == v.count {
		return ""
	}
	return fmt.Sprintf(" at %d", v.at)
}

// shape is the variable with its type or, when it has none, with what of its value tells it.
func (v valueSpec) shape() ast.Node {
	shape := &ast.ValueSpec{Names: []*ast.Ident{v.name}, Type: v.typed}
	if v.typed == nil {
		for _, value := range v.own() {
			shape.Values = append(shape.Values, shapeOf(value))
		}
	}
	return shape
}

// shapeOf leaves of a value what tells its type, as far as the text alone does: the function of a call and not what it gets,
// the type of a composite literal and not what it has, and the kind of a number or of a text. Of any other it is the whole.
func shapeOf(value ast.Expr) ast.Expr {
	switch value := value.(type) {
	case *ast.CallExpr:
		call := &ast.CallExpr{Fun: shapeOf(value.Fun)}
		if name, ok := value.Fun.(*ast.Ident); ok && (name.Name == "make" || name.Name == "new") {
			call.Args = value.Args[:min(1, len(value.Args))]
		}
		return call
	case *ast.SelectorExpr:
		return &ast.SelectorExpr{X: shapeOf(value.X), Sel: value.Sel}
	case *ast.UnaryExpr:
		return &ast.UnaryExpr{Op: value.Op, X: shapeOf(value.X)}
	case *ast.BasicLit:
		return ast.NewIdent(value.Kind.String())
	case *ast.CompositeLit:
		if array, ok := value.Type.(*ast.ArrayType); ok && isCounted(array) {
			return value
		}
		return &ast.CompositeLit{Type: value.Type}
	default:
		return value
	}
}

// isCounted tells an array whose length is the number of what it has.
func isCounted(array *ast.ArrayType) bool {
	_, ok := array.Len.(*ast.Ellipsis)
	return ok
}
