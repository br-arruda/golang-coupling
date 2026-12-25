package source

import (
	"go/ast"
	"go/token"
	"go/types"
	"slices"
)

// isReadAsAnother says whether a type is named in a conversion through unsafe.Pointer of the address of a value of another
// type, so that the memory of the two has to be laid out in the same way. A pointer of which the function does not say what it
// points to shows no such thing: most are given back the type that they had, as a callback that gets its value so does.
func (u *user) isReadAsAnother(at place) bool {
	for {
		switch parent := at.parent().(type) {
		case *ast.CallExpr:
			if parent.Fun != at.node || len(parent.Args) != 1 || !u.info.Types[parent.Fun].IsType() ||
				!isUnsafePointer(u.info.TypeOf(parent.Args[0])) {
				return false
			}
			to, isPointer := u.info.TypeOf(parent.Fun).Underlying().(*types.Pointer)
			if !isPointer {
				return false
			}
			from := pointed{user: u, declaration: at.around[1]}
			from.follow(parent.Args[0])
			return !from.isUnknown && len(from.types) > 0 &&
				!slices.ContainsFunc(from.types, func(each types.Type) bool { return !isAnother(each, to.Elem()) })
		case ast.Stmt, ast.Decl:
			return false
		}
		at = at.outward()
	}
}

// isAnother says whether memory that has one type is laid out by a type that is known to be another than the one it is read as.
// A list in place shares the type of its elements, and an unsafe pointer does not say what it points to.
func isAnother(from, to types.Type) bool {
	from, to = inPlace(from), inPlace(to)
	if from == types.Typ[types.Invalid] {
		return false
	}
	if _, isAny := from.(*types.TypeParam); isAny {
		return false
	}
	if pointer, ok := to.(*types.Pointer); ok {
		if isUnsafePointer(from) {
			return false
		}
		if of, ok := from.(*types.Pointer); ok {
			return isAnother(of.Elem(), pointer.Elem())
		}
	}
	return !types.Identical(from, to)
}

func inPlace(list types.Type) types.Type {
	for {
		array, ok := types.Unalias(list).(*types.Array)
		if !ok {
			return types.Unalias(list)
		}
		list = array.Elem()
	}
}

func isUnsafePointer(of types.Type) bool { return isOneOf(of, types.UnsafePointer) }

func isOneOf(of types.Type, kinds ...types.BasicKind) bool {
	if of == nil {
		return false
	}
	basic, ok := of.Underlying().(*types.Basic)
	return ok && slices.Contains(kinds, basic.Kind())
}

// pointed gathers what an unsafe pointer points to, by what the declaration that holds it shows.
type pointed struct {
	*user
	declaration ast.Node
	types       []types.Type
	// isUnknown says that it may point to something that the declaration does not show.
	isUnknown bool
	followed  []*types.Var
}

// follow goes from an expression back to the pointers that have a type. An address that was moved is not followed: nothing says
// what is there.
func (p *pointed) follow(expression ast.Expr) {
	expression = ast.Unparen(expression)
	value := p.info.Types[expression]
	if value.IsNil() {
		return
	}
	if value.Type != nil {
		if pointer, ok := value.Type.Underlying().(*types.Pointer); ok {
			p.types = append(p.types, pointer.Elem())
			return
		}
	}
	switch expression := expression.(type) {
	case *ast.CallExpr:
		if p.info.Types[expression.Fun].IsType() && len(expression.Args) == 1 && isOneOf(value.Type, types.UnsafePointer, types.Uintptr) {
			p.follow(expression.Args[0])
			return
		}
	case *ast.Ident:
		if variable, ok := p.info.ObjectOf(expression).(*types.Var); ok && variable.Kind() == types.LocalVar {
			p.followVariable(variable)
			return
		}
	}
	p.isUnknown = true
}

// followVariable follows all that a variable of a function is set to, wherever that is done in the function: which of them it
// has where it is used is not told.
func (p *pointed) followVariable(variable *types.Var) {
	if slices.Contains(p.followed, variable) {
		return
	}
	p.followed = append(p.followed, variable)
	isIt := func(expression ast.Expr) bool {
		name, ok := ast.Unparen(expression).(*ast.Ident)
		return ok && p.info.ObjectOf(name) == variable
	}
	ast.Inspect(p.declaration, func(node ast.Node) bool {
		switch node := node.(type) {
		case *ast.AssignStmt:
			at := slices.IndexFunc(node.Lhs, isIt)
			switch {
			case at < 0:
			case len(node.Rhs) == len(node.Lhs) && (node.Tok == token.ASSIGN || node.Tok == token.DEFINE):
				p.follow(node.Rhs[at])
			default: // one of what a function gives, or an address that moves
				p.isUnknown = true
			}
		case *ast.ValueSpec:
			at := slices.IndexFunc(node.Names, func(name *ast.Ident) bool { return isIt(name) })
			switch {
			case at < 0 || len(node.Values) == 0: // nil, until it is set
			case len(node.Values) == len(node.Names):
				p.follow(node.Values[at])
			default:
				p.isUnknown = true
			}
		case *ast.IncDecStmt:
			p.isUnknown = p.isUnknown || isIt(node.X)
		case *ast.RangeStmt:
			p.isUnknown = p.isUnknown || isIt(node.Key) || isIt(node.Value)
		case *ast.UnaryExpr: // who has the address may set it
			p.isUnknown = p.isUnknown || node.Op == token.AND && isIt(node.X)
		}
		return true
	})
}
