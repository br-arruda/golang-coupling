package source

import (
	"go/ast"
	"go/token"
	"go/types"
	"slices"

	"github.com/br-arruda/golang-coupling/internal/coupling"
)

// kindOf says how a name that stands for an object is used in its place.
func (u *user) kindOf(object types.Object, at place) coupling.Kind {
	switch object := object.(type) {
	case *types.Const:
		return coupling.ConstantUse
	case *types.Func:
		return functionKind(at)
	case *types.Var:
		if object.IsField() {
			return fieldKind(at)
		}
		return u.variableKind(at)
	default:
		return u.typeKind(object, at)
	}
}

func (u *user) typeKind(object types.Object, at place) coupling.Kind {
	if u.isConvertedFromUnsafe(at) {
		return coupling.UnsafeConversion
	}
	at = at.withoutArguments()
	switch object.Type().Underlying().(type) {
	case *types.Struct:
		return structKind(at)
	case *types.Interface:
		return interfaceKind(at)
	default:
		return coupling.TypeUse
	}
}

func structKind(at place) coupling.Kind {
	if spec, ok := at.parent().(*ast.TypeSpec); ok && spec.Type == at.node && !spec.Assign.IsValid() {
		return coupling.StructDefinition
	}
	if _, ok := at.embedder().(*ast.StructType); ok {
		return coupling.StructEmbedding
	}
	return coupling.TypeUse
}

func interfaceKind(at place) coupling.Kind {
	switch at.embedder().(type) {
	case *ast.StructType, *ast.InterfaceType:
		return coupling.InterfaceEmbedding
	default:
		return coupling.TypeUse
	}
}

// isConvertedFromUnsafe says whether a type is named in a conversion of an unsafe.Pointer.
func (u *user) isConvertedFromUnsafe(at place) bool {
	for {
		switch parent := at.parent().(type) {
		case *ast.CallExpr:
			return parent.Fun == at.node && len(parent.Args) == 1 &&
				u.info.Types[parent.Fun].IsType() && isUnsafePointer(u.info.TypeOf(parent.Args[0]))
		case ast.Stmt, ast.Decl:
			return false
		}
		at = at.outward()
	}
}

func isUnsafePointer(of types.Type) bool {
	if of == nil {
		return false
	}
	basic, ok := of.Underlying().(*types.Basic)
	return ok && basic.Kind() == types.UnsafePointer
}

func functionKind(at place) coupling.Kind {
	if isCalled(at) {
		return coupling.Call
	}
	return coupling.FunctionValue
}

func isCalled(at place) bool {
	at = at.withoutArguments()
	call, ok := at.parent().(*ast.CallExpr)
	return ok && call.Fun == at.node
}

// outsideKind is how a name of a package that was not read is used. What it stands for is not known, so all that is not a
// call nor a write is the use of what the package offers.
func (u *user) outsideKind(at place) coupling.Kind {
	if isCalled(at) {
		return coupling.Call
	}
	if u.isWritten(at) {
		return coupling.VariableWrite
	}
	return coupling.TypeUse
}

func (u *user) variableKind(at place) coupling.Kind {
	if u.isWritten(at) {
		return coupling.VariableWrite
	}
	return coupling.VariableRead
}

// isWritten says whether a variable is written, itself or through what it holds. Its address given away and a method that is
// called on it are no writes: most of them write nothing (ADR-007).
func (u *user) isWritten(at place) bool {
	for held := true; held; at, held = at.holder() {
		if isAssigned(at) || u.isWrittenByGo(at) {
			return true
		}
	}
	return false
}

func fieldKind(at place) coupling.Kind {
	if _, alone := at.node.(*ast.Ident); alone {
		return coupling.LiteralField // the only place where a field stands without the value that has it
	}
	if isAssigned(at) {
		return coupling.FieldWrite
	}
	if operation, ok := at.parent().(*ast.UnaryExpr); ok && operation.Op == token.AND {
		return coupling.FieldAddress
	}
	return coupling.FieldRead
}

// isAssigned says whether an expression gets a value: by an assignment, by "++" or "--", or by a loop.
func isAssigned(at place) bool {
	switch parent := at.parent().(type) {
	case *ast.AssignStmt:
		return slices.ContainsFunc(parent.Lhs, func(left ast.Expr) bool { return left == at.node })
	case *ast.IncDecStmt:
		return true
	case *ast.RangeStmt:
		return parent.Key == at.node || parent.Value == at.node
	default:
		return false
	}
}

// isWrittenByGo says whether a function of Go puts elements in an expression or takes them out of it.
func (u *user) isWrittenByGo(at place) bool {
	call, ok := at.parent().(*ast.CallExpr)
	if !ok || len(call.Args) == 0 || call.Args[0] != at.node {
		return false
	}
	name, ok := call.Fun.(*ast.Ident)
	if !ok {
		return false
	}
	_, ofGo := u.info.Uses[name].(*types.Builtin)
	return ofGo && slices.Contains([]string{"clear", "copy", "delete"}, name.Name)
}

// place is an expression in the tree of its file.
type place struct {
	node ast.Node
	// around are the nodes that hold it, from the file inward.
	around []ast.Node
}

// placeOf is the place of the whole expression that a name ends: the selector, for a name that is selected.
func placeOf(name *ast.Ident, around []ast.Node) place {
	at := place{name, around}
	if selector, ok := at.parent().(*ast.SelectorExpr); ok && selector.Sel == name {
		at = at.outward()
	}
	return at.withoutParentheses()
}

func (p place) parent() ast.Node { return p.around[len(p.around)-1] }

// outward is the place of what directly holds this one.
func (p place) outward() place {
	last := len(p.around) - 1
	return place{p.around[last], p.around[:last]}
}

func (p place) withoutParentheses() place {
	for {
		if _, ok := p.parent().(*ast.ParenExpr); !ok {
			return p
		}
		p = p.outward()
	}
}

// holder is the place of the field, of the elements, of the value pointed to or of the address that is reached through this
// one, false when it is used in another way.
func (p place) holder() (place, bool) {
	switch parent := p.parent().(type) {
	case *ast.SelectorExpr, *ast.StarExpr:
		return p.outward().withoutParentheses(), true
	case *ast.IndexExpr:
		return p.outward().withoutParentheses(), parent.X == p.node
	case *ast.SliceExpr:
		return p.outward().withoutParentheses(), parent.X == p.node
	case *ast.UnaryExpr:
		return p.outward().withoutParentheses(), parent.Op == token.AND
	default:
		return p, false
	}
}

// embedder is the type that embeds the one in this place, or a pointer to it, nil when none does.
func (p place) embedder() ast.Node {
	if _, ok := p.parent().(*ast.StarExpr); ok {
		p = p.outward()
	}
	if field, ok := p.parent().(*ast.Field); !ok || len(field.Names) > 0 {
		return nil
	}
	return p.around[len(p.around)-3] // the type holds a list of fields, which holds the field
}

// withoutArguments is the place of a generic function or type together with its type arguments.
func (p place) withoutArguments() place {
	switch parent := p.parent().(type) {
	case *ast.IndexExpr:
		if parent.X == p.node {
			return p.outward().withoutParentheses()
		}
	case *ast.IndexListExpr:
		if parent.X == p.node {
			return p.outward().withoutParentheses()
		}
	}
	return p
}
