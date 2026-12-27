package source

import (
	"fmt"
	"go/ast"
	"go/types"
	"slices"
	"strconv"
	"strings"
)

// behind writes what the type of a variable or of a function rests on when it is not known: the types that are written there, the lengths in
// them and, for each name, its own type. A type that has a name is only named, as it is told by itself, and a value counts only in a length.
type behind struct {
	*formulas
	// typed are the types that the functions, the fields and the methods of the package are written with, and types what was written.
	typed map[types.Object]ast.Expr
	types map[types.Object]string
}

// keepBehind keeps it for the variables and the functions at the top of a package, also for the packages that use them. What is not
// exported is there with the type that it has too, as no other list has it.
func (f *formulas) keepBehind() {
	b := &behind{formulas: f, typed: map[types.Object]ast.Expr{}, types: map[types.Object]string{}}
	for _, file := range f.files {
		ast.Inspect(file.tree, func(node ast.Node) bool {
			switch node := node.(type) {
			case *ast.FuncDecl:
				b.typed[f.info.Defs[node.Name]] = node.Type
			case *ast.Field:
				for _, name := range node.Names {
					b.typed[f.info.Defs[name]] = node.Type
				}
			case *ast.BlockStmt:
				return false
			}
			return true
		})
	}
	scope := f.pkg.types.Scope()
	for _, name := range scope.Names() {
		switch object := scope.Lookup(name).(type) {
		case *types.Var, *types.Func:
			if !object.Exported() || !b.isKnown(object) {
				f.formulas[TypeName{f.pkg.Identity(), name}] = b.object(object)
			}
		}
	}
}

// object writes the type of what a name stands for or, when it is not known, what that rests on.
func (b *behind) object(object types.Object) string {
	if _, isType := object.(*types.TypeName); isType || object.Pkg() == nil {
		return b.whole(object)
	}
	if b.isKnown(object) {
		return b.textOf(object.Type())
	}
	object = origin(object)
	text, isTold := b.types[object]
	if !isTold {
		b.types[object] = b.whole(object) // for one that is wrong and rests on itself
		text = b.unknown(object)
		b.types[object] = text
	}
	return text
}

// isKnown says whether the type of the check tells all. That of a function with type parameters may have no end, as one is of what it is bound by.
func (b *behind) isKnown(object types.Object) bool {
	function, isFunction := object.(*types.Func)
	return (!isFunction || function.Signature().TypeParams().Len() == 0) && b.tellsWhole(object.Type())
}

func (b *behind) unknown(object types.Object) string {
	if typed := b.typed[object]; typed != nil {
		return b.text(typed)
	}
	if written, isWritten := b.written[object]; isWritten {
		var text strings.Builder
		for _, each := range written.parts {
			text.WriteString(b.text(each) + ";")
		}
		return short(text.String())
	}
	text := b.whole(object)
	if pkg := b.byPath[object.Pkg().Path()]; pkg != nil && object.Parent() == object.Pkg().Scope() {
		text += "=" + b.reader.formulas[TypeName{pkg.Identity(), object.Name()}]
	}
	return text
}

func (b *behind) text(node ast.Node) string {
	of := node
	var detail string
	switch node := node.(type) {
	case *ast.ParenExpr:
		return b.text(node.X)
	case *ast.BasicLit:
		return node.Kind.String()
	case *ast.Ident:
		if object := b.objectOf(node); object != nil {
			return b.object(object)
		}
		return b.formulas.text(node, 0)
	case *ast.SelectorExpr:
		return b.selected(node)
	case *ast.FuncLit:
		return b.text(node.Type)
	case *ast.FuncType:
		of = &ast.FuncType{TypeParams: node.TypeParams, Params: unnamed(node.Params), Results: unnamed(node.Results)}
	case *ast.CallExpr:
		if b.isTold(node.Fun) {
			is := b.info.Types[node]
			if _, areMore := is.Type.(*types.Tuple); is.Type != nil && is.Value == nil && !areMore && b.tellsWhole(is.Type) {
				return b.textOf(is.Type)
			}
			of = &ast.CallExpr{Fun: b.withResults(node.Fun)}
		}
	case *ast.UnaryExpr:
		detail = node.Op.String()
	case *ast.ArrayType:
		if node.Len != nil && !isCounted(node) {
			detail, of = b.length(node, node.Len), &ast.ArrayType{Elt: node.Elt}
		}
	case *ast.CompositeLit:
		if array, isArray := node.Type.(*ast.ArrayType); isArray && isCounted(array) {
			detail = b.length(node, keysOf(node)...)
		}
		of = &ast.CompositeLit{Type: node.Type}
	}
	var text strings.Builder
	_, _ = fmt.Fprintf(&text, "%T%s(", of, detail)
	ast.Inspect(of, func(part ast.Node) bool {
		if part != nil && part != of {
			text.WriteString(b.text(part) + ",")
		}
		return part == of
	})
	return text.String() + ")"
}

// selected writes what a package, a value or a type has with a name.
func (b *behind) selected(node *ast.SelectorExpr) string {
	used := b.info.Uses[node.Sel]
	if name, isName := node.X.(*ast.Ident); isName {
		object := b.objectOf(name)
		if _, isPackage := object.(*types.PkgName); isPackage && used != nil {
			return b.object(used)
		} else if isPackage || object == nil {
			return b.formulas.text(node, 0)
		}
	}
	switch {
	case used == nil:
		return b.text(node.X) + "." + node.Sel.Name
	case b.isKnown(used):
		return b.textOf(used.Type())
	default:
		return b.text(node.X) + "." + b.object(used)
	}
}

// isTold says whether what is called tells by itself the type of what it gives, as a conversion does and a function that takes no type from
// its arguments.
func (b *behind) isTold(called ast.Expr) bool {
	is := b.info.Types[called]
	if is.IsType() || is.IsBuiltin() {
		return is.IsType()
	}
	_, isFunction := underlying(is.Type).(*types.Signature)
	return isFunction && !isInferred(called, b.info)
}

// withResults is what is called with only its results when it is a function of the package, as what it takes tells nothing of what it gives.
func (b *behind) withResults(called ast.Expr) ast.Expr {
	if name, isName := ast.Unparen(called).(*ast.Ident); isName {
		if function, isFunction := b.info.Uses[name].(*types.Func); isFunction {
			if written, isWritten := b.typed[function].(*ast.FuncType); isWritten {
				return &ast.FuncType{Params: &ast.FieldList{}, Results: written.Results}
			}
		}
	}
	return called
}

// length writes the one of an array, or of a literal of one that is counted, by what gives it.
func (b *behind) length(node ast.Expr, from ...ast.Expr) string {
	isKnown := !slices.ContainsFunc(from, func(each ast.Expr) bool { return !b.knowsAll(each) })
	switch node := node.(type) {
	case *ast.ArrayType:
		if value := b.info.Types[node.Len].Value; isKnown && value != nil {
			return value.ExactString()
		}
	case *ast.CompositeLit:
		if array, isArray := b.info.TypeOf(node).(*types.Array); isKnown && isArray {
			return strconv.FormatInt(array.Len(), 10)
		}
	}
	var text strings.Builder
	for _, each := range from {
		text.WriteString(b.formulas.text(each, 0) + ";")
	}
	return text.String()
}
