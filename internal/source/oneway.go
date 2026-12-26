package source

import (
	"cmp"
	"go/ast"
	"go/token"
	"slices"
	"strings"
)

// oneWay writes a type in one of the ways that Go takes for the same, whichever of them the file has. The review of a change and the
// history of a package both compare what it writes.
type oneWay struct {
	// lengths are those of the arrays that are known, and formulas those of the others, which only a review has.
	lengths, formulas map[*ast.ArrayType]string
	// isOwn says whether the package declares a name, which then is none of Go. It is nil where the names of the package are written
	// as none of Go is.
	isOwn func(name string) bool
	// imports are what to write in the place of each name by which the file imports a package, so that the order of what an interface
	// has does not rest on that name. It is nil where they are written before.
	imports map[string]string
}

// formulasIn are those of the arrays in what another package sees of a node, which has no more than that.
func (w oneWay) formulasIn(seen ast.Node) string {
	var text strings.Builder
	ast.Inspect(seen, func(node ast.Node) bool {
		if array, ok := node.(*ast.ArrayType); ok {
			text.WriteString(w.formulas[array])
		}
		return true
	})
	return text.String()
}

// goNames are the names that Go has for a type that has another too.
var goNames = map[string]string{"byte": "uint8", "rune": "int32", "any": "interface{}"}

func (w oneWay) declaration(node ast.Node) {
	switch node := node.(type) {
	case *ast.FuncDecl:
		w.constraints(node.Type.TypeParams)
		w.of(node.Type)
	case *ast.TypeSpec:
		w.constraints(node.TypeParams)
		node.Type = w.of(node.Type)
	case *ast.ValueSpec:
		node.Type = w.of(node.Type)
	}
}

// value does the same with the types that are written out in a value.
func (w oneWay) value(value ast.Expr) {
	ast.Inspect(value, func(node ast.Node) bool {
		switch node := node.(type) {
		case *ast.ArrayType, *ast.MapType, *ast.ChanType, *ast.FuncType, *ast.StructType, *ast.InterfaceType:
			w.of(node.(ast.Expr))
		}
		return true
	})
}

// of changes what is in a type, and gives what to write in its place.
func (w oneWay) of(written ast.Expr) ast.Expr {
	switch written := written.(type) {
	case *ast.ParenExpr:
		return w.of(written.X)
	case *ast.Ident:
		if w.isOfOthers(written) {
			written.Name = cmp.Or(goNames[written.Name], w.alone(written))
		}
	case *ast.SelectorExpr:
		if of, ok := written.X.(*ast.Ident); ok {
			of.Name = cmp.Or(w.imports[of.Name], of.Name)
		}
	case *ast.StarExpr:
		written.X = w.of(written.X)
	case *ast.UnaryExpr:
		written.X = w.of(written.X)
	case *ast.Ellipsis:
		written.Elt = w.of(written.Elt)
	case *ast.ArrayType:
		if length, isKnown := w.lengths[written]; isKnown {
			written.Len = &ast.BasicLit{Kind: token.INT, Value: length}
		} else if written.Len != nil {
			written.Len = ast.Unparen(written.Len)
			w.length(written.Len)
		}
		written.Elt = w.of(written.Elt)
	case *ast.MapType:
		written.Key, written.Value = w.of(written.Key), w.of(written.Value)
	case *ast.ChanType:
		written.Value = w.of(written.Value)
	case *ast.IndexExpr:
		written.X, written.Index = w.of(written.X), w.of(written.Index)
	case *ast.IndexListExpr:
		written.X = w.of(written.X)
		for i, each := range written.Indices {
			written.Indices[i] = w.of(each)
		}
	case *ast.FuncType:
		w.fields(written.Params)
		w.fields(written.Results)
	case *ast.StructType:
		for _, each := range written.Fields.List {
			if name, isName := each.Type.(*ast.Ident); !isName || len(each.Names) > 0 {
				each.Type = w.of(each.Type)
			} else if w.isOfOthers(name) { // it is the name of the field too, so one of Go stays as it is
				name.Name = w.alone(name)
			}
		}
	case *ast.InterfaceType:
		w.fields(written.Methods)
		written.Methods.List = slices.DeleteFunc(written.Methods.List, func(each *ast.Field) bool { return textOfElement(each) == " interface{}" })
		slices.SortStableFunc(written.Methods.List, func(a, b *ast.Field) int { return cmp.Compare(textOfElement(a), textOfElement(b)) })
	case *ast.BinaryExpr:
		return w.union(written)
	}
	return written
}

func (w oneWay) isOfOthers(name *ast.Ident) bool { return w.isOwn == nil || !w.isOwn(name.Name) }

// alone is a name that the package does not declare, with the import that gives it: one with a dot gives any that has a capital.
func (w oneWay) alone(name *ast.Ident) string {
	if dotted := w.imports[dot]; dotted != "" && name.IsExported() {
		return dotted + "." + name.Name
	}
	return name.Name
}

// length writes the packages in the length of an array, where what is before a dot may be of this package. The key of a literal may be the
// name of a field, and stays.
func (w oneWay) length(written ast.Expr) {
	ast.Inspect(written, func(node ast.Node) bool {
		switch node := node.(type) {
		case *ast.SelectorExpr:
			if of, isName := node.X.(*ast.Ident); !isName {
				w.length(node.X)
			} else if w.isOfOthers(of) {
				w.of(node)
			}
			return false
		case *ast.KeyValueExpr:
			w.length(node.Value)
			return false
		case *ast.Ident:
			if w.isOfOthers(node) {
				node.Name = w.alone(node)
			}
		}
		return true
	})
}

func (w oneWay) fields(list *ast.FieldList) {
	if list == nil {
		return
	}
	for _, each := range list.List {
		each.Type = w.of(each.Type)
	}
}

// constraints are written without the interface that only holds one, which Go lets out.
func (w oneWay) constraints(parameters *ast.FieldList) {
	w.fields(parameters)
	if parameters == nil {
		return
	}
	for _, each := range parameters.List {
		if of, ok := each.Type.(*ast.InterfaceType); ok && len(of.Methods.List) == 1 && len(of.Methods.List[0].Names) == 0 {
			each.Type = of.Methods.List[0].Type
		}
	}
}

// union puts the terms of a union in order.
func (w oneWay) union(written *ast.BinaryExpr) ast.Expr {
	var terms []ast.Expr
	var gather func(ast.Expr)
	gather = func(each ast.Expr) {
		if of, ok := each.(*ast.BinaryExpr); ok && of.Op == token.OR {
			gather(of.X)
			gather(of.Y)
			return
		}
		terms = append(terms, w.of(each))
	}
	if written.Op != token.OR {
		return written
	}
	gather(written)
	slices.SortStableFunc(terms, func(a, b ast.Expr) int { return cmp.Compare(printed(a), printed(b)) })
	made := terms[0]
	for _, each := range terms[1:] {
		made = &ast.BinaryExpr{X: made, Op: token.OR, Y: each}
	}
	return made
}

// textOfElement is what an interface has in one place: a method with its name, or a type.
func textOfElement(element *ast.Field) string {
	name := ""
	for _, each := range element.Names {
		name = each.Name
	}
	return name + " " + printed(element.Type)
}
