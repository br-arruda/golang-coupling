package source

import (
	"go/ast"
	"go/types"

	"github.com/br-arruda/golang-coupling/internal/coupling"
)

// kindOf says how a name that stands for an object is used in its place.
func (u *user) kindOf(object types.Object, at place) coupling.Kind {
	switch object.(type) {
	case *types.Const:
		return coupling.ConstantUse
	case *types.Func:
		return functionKind(at)
	case *types.Var:
		return coupling.VariableRead
	default:
		return coupling.TypeUse
	}
}

func functionKind(at place) coupling.Kind {
	at = at.withoutArguments()
	if call, ok := at.parent().(*ast.CallExpr); ok && call.Fun == at.node {
		return coupling.Call
	}
	return coupling.FunctionValue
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
