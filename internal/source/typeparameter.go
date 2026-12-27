package source

import (
	"fmt"
	"go/ast"
	"strings"
)

// nameByPlace gives the type parameters of a declaration the names of their places, which no name in Go is like, wherever
// these parts of it have them: how they are called is nothing to those who use it. One that has the name of its place keeps it.
func nameByPlace(parameters []*ast.Ident, parts ...ast.Node) {
	if len(parameters) == 0 {
		return
	}
	places := map[string]string{}
	for i, parameter := range parameters {
		if strings.HasPrefix(parameter.Name, "$") {
			continue
		}
		places[parameter.Name] = fmt.Sprintf("$%d", i+1)
		parameter.Name = places[parameter.Name]
	}
	var visit func(node ast.Node) bool
	visit = func(node ast.Node) bool {
		switch node := node.(type) {
		case *ast.Field: // whose own name may be the one of a type parameter
			ast.Inspect(node.Type, visit)
			return false
		case *ast.SelectorExpr: // what it selects is of something else
			ast.Inspect(node.X, visit)
			return false
		case *ast.Ident:
			if place, isParameter := places[node.Name]; isParameter {
				node.Name = place
			}
		}
		return true
	}
	for _, part := range parts {
		ast.Inspect(part, visit)
	}
}

// nameAllByPlace does it in the whole of a function or of a method, whose receiver names the type parameters of its type.
func nameAllByPlace(function *ast.FuncDecl) {
	parts := []ast.Node{function.Type}
	var parameters []*ast.Ident
	if function.Recv != nil && len(function.Recv.List) > 0 {
		_, parameters = receiverOf(function.Recv.List[0].Type)
		parts = append(parts, function.Recv)
	}
	if function.Body != nil {
		parts = append(parts, function.Body)
	}
	_, own := eachAlone(function.Type.TypeParams)
	nameByPlace(append(parameters, own...), parts...)
}

// eachAlone gives each type parameter its own constraint, and all their names.
func eachAlone(parameters *ast.FieldList) (alone *ast.FieldList, names []*ast.Ident) {
	if parameters == nil {
		return nil, nil
	}
	alone = &ast.FieldList{}
	for _, each := range parameters.List {
		for _, name := range each.Names {
			alone.List = append(alone.List, &ast.Field{Names: []*ast.Ident{name}, Type: each.Type})
			names = append(names, name)
		}
	}
	return alone, names
}

// receiverOf gives the type of a receiver, nil when it is none that has a name, and the names that the method gives to the
// type parameters of it.
func receiverOf(receiver ast.Expr) (owner *ast.Ident, parameters []*ast.Ident) {
	for {
		switch of := receiver.(type) {
		case *ast.StarExpr:
			receiver = of.X
		case *ast.ParenExpr:
			receiver = of.X
		case *ast.IndexExpr:
			receiver, parameters = of.X, identifiers(of.Index)
		case *ast.IndexListExpr:
			receiver, parameters = of.X, identifiers(of.Indices...)
		case *ast.Ident:
			return of, parameters
		default:
			return nil, nil
		}
	}
}

// ownerOf is the name of the type of a receiver, empty when it has none.
func ownerOf(receiver ast.Expr) string {
	owner, _ := receiverOf(receiver)
	if owner == nil {
		return ""
	}
	return owner.Name
}

func identifiers(expressions ...ast.Expr) []*ast.Ident {
	var names []*ast.Ident
	for _, each := range expressions {
		if name, ok := each.(*ast.Ident); ok {
			names = append(names, name)
		}
	}
	return names
}
