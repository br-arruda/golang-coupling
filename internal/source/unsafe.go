package source

import (
	"go/ast"
	"go/token"
	"go/types"
	"slices"
)

// reinterpretation says whether a type is named in a conversion through unsafe.Pointer of the address of a value that is not
// known to have that type, so that the memory of the two has to be laid out in the same way, and whether the type of the value
// was not read. One such value among those that the pointer is set to is enough, whatever else it is set to. A pointer that is only
// given to the function shows no such thing: most get back the type that they had, as a callback that gets its value so does.
func (u *user) reinterpretation(at place) (isRead, isOfUnread bool) {
	for {
		switch parent := at.parent().(type) {
		case *ast.CallExpr:
			if parent.Fun != at.node || len(parent.Args) != 1 || !u.info.Types[parent.Fun].IsType() {
				return false, false
			}
			to, isPointer := u.info.TypeOf(parent.Fun).Underlying().(*types.Pointer)
			if !isPointer {
				return false, false
			}
			from := pointed{user: u, declaration: at.around[1]}
			from.follow(parent.Args[0])
			if !from.isThroughUnsafe || from.isElsewhere {
				return false, false
			}
			for _, each := range from.types {
				if isAnother(each, to.Elem()) {
					isRead, isOfUnread = true, isOfUnread || isUnread(each)
				}
			}
			return isRead, isOfUnread
		case ast.Stmt, ast.Decl:
			return false, false
		}
		at = at.outward()
	}
}

// isAnother says whether a value of one type, read as one of the other, is read as what it is not known to be. A list in place
// shares the type of its elements, and an unsafe pointer does not say what it points to.
func isAnother(from, to types.Type) bool {
	from, to = inPlace(from), inPlace(to)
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

// isUnread says whether a type is one that was not read, or a list of it or a pointer to it.
func isUnread(of types.Type) bool {
	switch of := types.Unalias(of).(type) {
	case *types.Pointer:
		return isUnread(of.Elem())
	case *types.Slice:
		return isUnread(of.Elem())
	case *types.Array:
		return isUnread(of.Elem())
	default:
		return of == types.Typ[types.Invalid]
	}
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
	// isElsewhere says that it is not known to have, where it is used, any of the addresses that it is set to: it is moved from
	// them, a loop sets it, or another function may.
	isElsewhere bool
	// isThroughUnsafe says that it was an unsafe.Pointer on the way.
	isThroughUnsafe bool
	followed        []*types.Var
}

// follow goes from an expression back to the pointers that say what they point to. An address that was moved is not followed:
// nothing says what is there. A pointer that the function is given, by a parameter, a field or a call, adds no type. Where a type
// was not read, only the way the expression is written tells.
func (p *pointed) follow(expression ast.Expr) {
	expression = ast.Unparen(expression)
	value := p.info.Types[expression]
	if value.IsNil() {
		return
	}
	p.isThroughUnsafe = p.isThroughUnsafe || isUnsafePointer(value.Type)
	if value.Type != nil {
		if pointer, ok := value.Type.Underlying().(*types.Pointer); ok {
			p.types = append(p.types, pointer.Elem())
			return
		}
	}
	switch expression := expression.(type) {
	case *ast.CallExpr:
		if name, ok := expression.Fun.(*ast.Ident); ok && p.info.Uses[name] == types.Universe.Lookup("new") {
			p.types = append(p.types, types.Typ[types.Invalid])
			return
		}
		to := p.info.Types[expression.Fun]
		if to.IsType() && len(expression.Args) == 1 && isOneOf(to.Type, types.UnsafePointer, types.Uintptr) {
			p.isThroughUnsafe = p.isThroughUnsafe || isUnsafePointer(to.Type)
			p.follow(expression.Args[0])
			return
		}
	case *ast.UnaryExpr:
		if expression.Op == token.AND {
			p.types = append(p.types, types.Typ[types.Invalid])
			return
		}
	case *ast.Ident:
		variable, _ := p.info.ObjectOf(expression).(*types.Var)
		switch {
		case variable == nil:
		case p.isWrittenAsPointer(variable):
			p.types = append(p.types, types.Typ[types.Invalid])
			return
		case variable.Kind() != types.PackageVar:
			p.followVariable(variable)
		}
	}
	p.isElsewhere = p.isElsewhere || p.isMoved(expression)
}

// isMoved says whether an address is worked out from another.
func (p *pointed) isMoved(address ast.Expr) bool {
	switch address := address.(type) {
	case *ast.BinaryExpr:
		return true
	case *ast.CallExpr:
		function, ok := ast.Unparen(address.Fun).(*ast.SelectorExpr)
		return ok && p.info.Uses[function.Sel] == types.Unsafe.Scope().Lookup("Add")
	}
	return false
}

// followVariable follows all that a variable of a function is set to, wherever that is done in the function: which of them it
// has where it is used is not told.
func (p *pointed) followVariable(variable *types.Var) {
	if slices.Contains(p.followed, variable) {
		return
	}
	p.followed = append(p.followed, variable)
	isIt := func(expression ast.Expr) bool { return p.isOf(expression, variable) }
	ast.Inspect(p.declaration, func(node ast.Node) bool {
		switch node := node.(type) {
		case *ast.AssignStmt:
			at := slices.IndexFunc(node.Lhs, isIt)
			switch {
			case at < 0:
			case node.Tok != token.ASSIGN && node.Tok != token.DEFINE: // the address moves
				p.isElsewhere = true
			case len(node.Rhs) == len(node.Lhs): // and not one of what a function gives
				p.follow(node.Rhs[at])
			}
		case *ast.ValueSpec:
			at := p.indexOf(node.Names, variable)
			if at >= 0 && len(node.Values) == len(node.Names) { // or it is nil, or one of what a function gives
				p.follow(node.Values[at])
			}
		case *ast.IncDecStmt:
			p.isElsewhere = p.isElsewhere || isIt(node.X)
		case *ast.RangeStmt:
			p.isElsewhere = p.isElsewhere || isIt(node.Key) || isIt(node.Value)
		case *ast.UnaryExpr: // who has the address may set it
			p.isElsewhere = p.isElsewhere || node.Op == token.AND && isIt(node.X)
		}
		return true
	})
}

// isWrittenAsPointer says whether the declaration says that a variable is a pointer, for one whose type is not known because what
// it points to was not read.
func (p *pointed) isWrittenAsPointer(variable *types.Var) bool {
	isPointer := false
	ast.Inspect(p.declaration, func(node ast.Node) bool {
		var names []*ast.Ident
		var written ast.Expr
		switch node := node.(type) {
		case *ast.Field:
			names, written = node.Names, node.Type
		case *ast.ValueSpec:
			names, written = node.Names, node.Type
		}
		if _, ok := ast.Unparen(written).(*ast.StarExpr); ok && p.indexOf(names, variable) >= 0 {
			isPointer = true
		}
		return !isPointer
	})
	return isPointer
}

func (p *pointed) isOf(expression ast.Expr, variable *types.Var) bool {
	name, ok := ast.Unparen(expression).(*ast.Ident)
	return ok && p.info.ObjectOf(name) == variable
}

func (p *pointed) indexOf(names []*ast.Ident, variable *types.Var) int {
	return slices.IndexFunc(names, func(name *ast.Ident) bool { return p.isOf(name, variable) })
}
