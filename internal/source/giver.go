package source

import (
	"go/ast"
	"go/token"
	"go/types"
	"strings"

	"github.com/br-arruda/golang-coupling/internal/coupling"
)

// keepGivers keeps the declarations that give their types to the variables of a package that are declared without one, as New
// does in "var X = New()": the text of the variable does not change with them.
func (r *reader) keepGivers(checked checked) {
	for _, file := range checked.files {
		for _, declaration := range file.tree.Decls {
			group, ok := declaration.(*ast.GenDecl)
			if !ok || group.Tok != token.VAR {
				continue
			}
			for _, each := range valuesOf(group) {
				if variable, ok := checked.info.Defs[each.name].(*types.Var); ok && each.typed == nil {
					r.givers[variable] = giversOf(each, checked.info)
				}
			}
		}
	}
}

func giversOf(value valueSpec, info *types.Info) []types.Object {
	given := &given{info: info}
	for _, own := range value.own() {
		if _, isCall := ast.Unparen(own).(*ast.CallExpr); isCall || value.at == 0 || len(value.values) == value.count {
			given.by(own)
		} // and the second of two that are no results of a call only says whether the first is there
	}
	return given.found
}

// given gathers the declarations that a value names and that its type comes from. A type that the value is written with, as in
// a conversion, is in the text itself.
type given struct {
	info  *types.Info
	found []types.Object
}

func (g *given) by(value ast.Expr) {
	switch value := value.(type) {
	case *ast.Ident:
		g.add(value)
	case *ast.SelectorExpr:
		g.add(value.Sel)
		g.by(value.X)
	case *ast.ParenExpr:
		g.by(value.X)
	case *ast.StarExpr:
		g.by(value.X)
	case *ast.UnaryExpr:
		g.by(value.X)
	case *ast.IndexExpr:
		g.by(value.X)
	case *ast.IndexListExpr:
		g.by(value.X)
	case *ast.SliceExpr:
		g.by(value.X)
	case *ast.BinaryExpr:
		if isComparison(value.Op) {
			return
		}
		g.by(value.X)
		if value.Op != token.SHL && value.Op != token.SHR {
			g.by(value.Y)
		}
	case *ast.CallExpr:
		g.byCall(value)
	}
}

func (g *given) add(name *ast.Ident) {
	switch object := g.info.Uses[name].(type) {
	case *types.Func, *types.Var, *types.Const:
		g.found = append(g.found, origin(object))
	}
}

// byCall follows what is called and, when the type of what it gives may be that of what it gets, the arguments too.
func (g *given) byCall(call *ast.CallExpr) {
	called := g.info.Types[ast.Unparen(call.Fun)]
	switch {
	case called.IsType(): // which is in the text
	case called.IsBuiltin():
		if name, ok := ast.Unparen(call.Fun).(*ast.Ident); ok {
			g.byEach(typing(name.Name, call.Args))
		}
	default:
		g.by(call.Fun)
		if isInferred(call.Fun, g.info) {
			g.byEach(call.Args)
		}
	}
}

func (g *given) byEach(values []ast.Expr) {
	for _, each := range values {
		g.by(each)
	}
}

// typing are the arguments that give its type to what a function of Go gives.
func typing(builtin string, arguments []ast.Expr) []ast.Expr {
	switch builtin {
	case "append":
		return arguments[:min(1, len(arguments))]
	case "min", "max":
		return arguments
	default:
		return nil
	}
}

// isInferred says whether a function takes its type arguments from what it is called with.
func isInferred(called ast.Expr, info *types.Info) bool {
	var name *ast.Ident
	switch called := ast.Unparen(called).(type) {
	case *ast.Ident:
		name = called
	case *ast.SelectorExpr:
		name = called.Sel
	default:
		return false
	}
	function, ok := info.Uses[name].(*types.Func)
	return ok && function.Signature().TypeParams().Len() > 0
}

// setFrom keeps the declarations that give its type to a variable that is declared without one. Each says its own type, but
// for another variable of the same kind, which is followed.
func (t *through) setFrom(variable *types.Var, followed map[types.Object]bool) {
	for _, giver := range t.givers[variable] {
		pkg := t.otherPackageOf(giver)
		if pkg == nil || followed[giver] {
			continue
		}
		followed[giver] = true
		if written, ok := t.declarationOf(giver, pkg); ok {
			t.found = append(t.found, written)
		}
		if another, ok := giver.(*types.Var); ok {
			t.setFrom(another, followed)
		}
	}
}

// declarationOf is the one at the top of its package that has an object: a field and a method of an interface are in the one of
// their type. There is none for those of a value whose type has no name, as that value is a giver too.
func (t *through) declarationOf(object types.Object, pkg *unit) (coupling.WrittenType, bool) {
	written := coupling.WrittenType{Package: pkg.identity(), Name: t.nameOf(object)}
	if owner := t.owners[object].name; owner != "" {
		written.Name, _, _ = strings.Cut(owner, ".")
		_, isType := pkg.types.Scope().Lookup(written.Name).(*types.TypeName)
		return written, isType
	}
	switch object := object.(type) {
	case *types.Const:
		written.Gives = coupling.GivingConstant
	case *types.Var:
		written.Gives = coupling.GivingVariable
		return written, !object.IsField()
	case *types.Func:
		if object.Signature().Recv() != nil {
			written.Gives = coupling.GivingMethod
			return written, strings.Contains(written.Name, ".")
		}
		written.Gives = coupling.GivingFunction
	}
	return written, true
}
