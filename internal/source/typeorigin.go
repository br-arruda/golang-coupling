package source

import (
	"go/ast"
	"go/token"
	"go/types"
	"slices"

	"github.com/br-arruda/golang-coupling/internal/coupling"
)

// typeOrigin is what tells the type of a value whose type is not known, as far as one file shows it.
type typeOrigin struct {
	// isLost says that a name tells it that a package of the project does not have.
	isLost bool
	// from are what is declared and tells it, and lacking the types that do not have a member which does.
	from    []types.Object
	lacking []types.Type
}

// tells says whether the type of a node may be told by a part of it: by what is called and not by what it is given, by the type of a
// literal and not by what is in it, and so on. A function of the project with parameters of type tells it by what it is given too.
func (u *user) tells(part, whole ast.Node) bool {
	switch whole := whole.(type) {
	case *ast.CallExpr:
		return part == whole.Fun || u.givesTheTypeThatItTakes(whole.Fun)
	case *ast.IndexExpr:
		_, isVariable := u.valueOf(whole.X).(*types.Var)
		return part == whole.X || !isVariable && !isIndexed(u.info.TypeOf(whole.X))
	case *ast.CompositeLit:
		return part == whole.Type
	case *ast.TypeAssertExpr:
		return part == whole.Type
	case *ast.FuncLit:
		return part == whole.Type
	case *ast.BinaryExpr:
		isComparison := slices.Contains([]token.Token{token.EQL, token.NEQ, token.LSS, token.LEQ, token.GTR, token.GEQ, token.LAND, token.LOR}, whole.Op)
		isShift := whole.Op == token.SHL || whole.Op == token.SHR
		return !isComparison && (!isShift || part == whole.X)
	default:
		return true
	}
}

// givesTheTypeThatItTakes says so of what is called: a conversion to an unsafe pointer, or to a type that is not known, some
// functions of Go, and a function with parameters of type.
func (u *user) givesTheTypeThatItTakes(called ast.Expr) bool {
	of := u.info.Types[called]
	switch {
	case of.IsType():
		return isUnsafePointer(of.Type) || isUnknown(of.Type)
	case of.IsBuiltin():
		name, ok := ast.Unparen(called).(*ast.Ident)
		return ok && slices.Contains([]string{"append", "min", "max", "new"}, name.Name)
	default:
		return isInferred(called, u.info)
	}
}

// isIndexed says whether a type is known, and has elements at a place that is no type.
func isIndexed(of types.Type) bool {
	if of == nil {
		return false
	}
	switch pointedBy(of).Underlying().(type) {
	case *types.Map, *types.Slice, *types.Array:
		return true
	default:
		return false
	}
}

// addTypeOrigin adds what tells the type of an expression, or of a type that is written, in this declaration. What a function
// declares with no type is followed to the value that it is given.
func (u *user) addTypeOrigin(of *typeOrigin, expression ast.Node, declaration ast.Node, seen map[types.Object]bool) {
	ast.PreorderStack(expression, nil, func(node ast.Node, around []ast.Node) bool {
		var outer ast.Node
		if len(around) > 0 {
			outer = around[len(around)-1]
		}
		if !u.tells(node, outer) {
			return false
		}
		switch node := node.(type) {
		case *ast.SelectorExpr:
			return u.addOriginOfMember(of, node, declaration)
		case *ast.Ident:
			if selector, ok := outer.(*ast.SelectorExpr); !ok || selector.Sel != node { // which is told with what is in front of it
				u.addOriginOfName(of, node, declaration, seen)
			}
		}
		return true
	})
}

// addOriginOfMember adds what a name after a dot tells, and says whether what is in front of it tells more.
func (u *user) addOriginOfMember(of *typeOrigin, selector *ast.SelectorExpr, declaration ast.Node) bool {
	object := u.info.Uses[selector.Sel]
	if object != nil {
		of.from = append(of.from, object)
		return object != origin(object) // the type of what is in front of it has the one that the member has
	}
	if qualifier, ok := selector.X.(*ast.Ident); ok {
		meaning := u.meaningOf(qualifier, []ast.Node{declaration})
		if _, isPackage := meaning.(*types.PkgName); isPackage || meaning == nil || meaning.Parent() == types.Universe {
			isThere := u.skipped(selector.Sel, []ast.Node{declaration, selector}) != nil
			isOfDot := meaning == nil && u.isOfProjectByDot() && len(u.unexplained(func(string) bool { return true })) == 0
			of.isLost = of.isLost || !isThere && (u.mayBeOfProject(meaning) || isOfDot)
			return false
		}
	}
	if holder := u.info.TypeOf(selector.X); holder != nil {
		of.lacking = append(of.lacking, holder)
	}
	return true
}

// addOriginOfName adds what a name that stands alone tells.
func (u *user) addOriginOfName(of *typeOrigin, name *ast.Ident, declaration ast.Node, seen map[types.Object]bool) {
	object := u.info.Uses[name]
	switch object.(type) {
	case nil:
		of.isLost = of.isLost || u.info.Defs[name] == nil && u.isOfProjectByDot()
	case *types.Var, *types.Func, *types.TypeName:
		of.from = append(of.from, object)
		isLocal := object.Parent() != nil && object.Pkg() == u.pkg.types && object.Parent() != u.pkg.types.Scope()
		if isLocal && !seen[object] {
			seen[object] = true
			u.addTypeOfLocal(of, object, declaration, seen)
		}
	}
}

// addTypeOfLocal adds what tells the type of a variable that a function declares with none: the value that it is given, or the types
// that a switch asks for. For any other the declaration keeps what is in its text.
func (u *user) addTypeOfLocal(of *typeOrigin, object types.Object, declaration ast.Node, seen map[types.Object]bool) {
	ast.PreorderStack(declaration, nil, func(node ast.Node, around []ast.Node) bool {
		if clause, ok := node.(*ast.CaseClause); ok && u.info.Implicits[clause] == object {
			for _, each := range clause.List {
				u.addTypeOrigin(of, each, declaration, seen)
			}
		}
		name, ok := node.(*ast.Ident)
		if !ok || u.info.Defs[name] != object {
			return true
		}
		switch parent := around[len(around)-1].(type) {
		case *ast.AssignStmt:
			for i, each := range parent.Rhs {
				if len(parent.Rhs) != len(parent.Lhs) || parent.Lhs[i] == name {
					u.addTypeOrigin(of, each, declaration, seen)
				}
			}
		case *ast.RangeStmt:
			u.addTypeOrigin(of, parent.X, declaration, seen)
		}
		return true
	})
}

// keepWhatTells keeps, of a name in the values of a declaration, whether it tells the type of what is declared there, and says so.
func (u *user) keepWhatTells(name *ast.Ident, around []ast.Node) bool {
	tells, isOfValue := true, false
	part := ast.Node(name)
	for _, whole := range slices.Backward(around) {
		if _, isStatement := whole.(ast.Stmt); isStatement {
			break
		}
		if _, isOfValue = whole.(*ast.ValueSpec); isOfValue {
			break
		}
		tells, part = tells && u.tells(part, whole), whole
	}
	if !isOfValue {
		return tells
	}
	keys := []any{name.Name}
	if object := u.info.Uses[name]; object != nil {
		keys = append(keys, origin(object))
	}
	if on := u.typeWith(name, around); on != nil {
		keys = append(keys, on)
	}
	for _, at := range declaredWithName(name, around).at {
		if u.telling[at] == nil {
			u.telling[at] = map[any]bool{}
		}
		for _, key := range keys {
			u.telling[at][key] = u.telling[at][key] || tells
		}
	}
	return tells
}

// ofType is the reason with what tells the type of a declaration alone: a name in the values of a variable may only be given to what does.
func (r *reader) ofType(at token.Pos, why reason) reason {
	isBeside := func(key any) bool {
		tells, isKept := r.telling[at][key]
		return isKept && !tells
	}
	why.lost = slices.DeleteFunc(slices.Clone(why.lost), func(each coupling.WrittenType) bool { return isBeside(each.Name) })
	why.beside = slices.DeleteFunc(slices.Clone(why.beside), func(each types.Object) bool { return isBeside(each) })
	why.lacking = slices.DeleteFunc(slices.Clone(why.lacking), func(each types.Type) bool { return isBeside(each) })
	return why
}
