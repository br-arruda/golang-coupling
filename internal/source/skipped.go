package source

import (
	"go/ast"
	"go/token"
	"go/types"
	"slices"
)

// skipped is what a name of an imported package stands for where the check did not look, as in an assertion on a value whose
// type is not known; nil when it is no such name.
func (u *user) skipped(name *ast.Ident, around []ast.Node) types.Object {
	selector, ok := around[len(around)-1].(*ast.SelectorExpr)
	if !ok || selector.Sel != name {
		return u.aloneInAnother(name, around)
	}
	qualifier, ok := selector.X.(*ast.Ident)
	if !ok {
		return nil
	}
	imported, ok := u.meaningOf(qualifier, around).(*types.PkgName)
	if !ok {
		return nil
	}
	return imported.Imported().Scope().Lookup(name.Name)
}

// meaningOf is what a name stands for in its place, nil when nothing declares it.
func (u *user) meaningOf(name *ast.Ident, around []ast.Node) types.Object {
	if object := u.info.Uses[name]; object != nil {
		return object
	}
	if u.isOfSkippedFunction(name.Name, around) {
		return types.NewVar(name.Pos(), u.pkg.types, name.Name, types.Typ[types.Invalid])
	}
	_, object := u.pkg.types.Scope().Innermost(name.Pos()).LookupParent(name.Name, name.Pos())
	return object
}

// isOfSkippedFunction says whether one of the functions around a name declares it, when the check did not look inside that
// function and so does not tell.
func (u *user) isOfSkippedFunction(name string, around []ast.Node) bool {
	return slices.ContainsFunc(around, func(node ast.Node) bool {
		function, ok := node.(*ast.FuncLit)
		return (ok && u.info.Scopes[function.Type] == nil || u.pkg.shortened[node]) && declares(node, name)
	})
}

// declares says whether a function gives this name to something, wherever it is inside it.
func declares(function ast.Node, name string) bool {
	found := false
	ast.Inspect(function, func(node ast.Node) bool {
		found = found || slices.ContainsFunc(declaredBy(node), func(declared ast.Expr) bool {
			identifier, ok := declared.(*ast.Ident)
			return ok && identifier.Name == name
		})
		return !found
	})
	return found
}

// declaredBy are the names that a node declares.
func declaredBy(node ast.Node) []ast.Expr {
	switch node := node.(type) {
	case *ast.AssignStmt:
		if node.Tok == token.DEFINE {
			return node.Lhs
		}
	case *ast.RangeStmt:
		if node.Tok == token.DEFINE {
			return []ast.Expr{node.Key, node.Value}
		}
	case *ast.Field:
		return expressions(node.Names)
	case *ast.ValueSpec:
		return expressions(node.Names)
	case *ast.TypeSpec:
		return []ast.Expr{node.Name}
	}
	return nil
}

func expressions(names []*ast.Ident) []ast.Expr {
	expressions := make([]ast.Expr, len(names))
	for i, name := range names {
		expressions[i] = name
	}
	return expressions
}
