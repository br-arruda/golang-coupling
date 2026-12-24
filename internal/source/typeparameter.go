package source

import (
	"fmt"
	"go/ast"
)

// nameByPlace gives the type parameters of a declaration the names of their places, which no name in Go is like, wherever
// these parts of it have them: how they are called is nothing to those who use it.
func nameByPlace(parameters []*ast.Ident, parts ...ast.Node) {
	if len(parameters) == 0 {
		return
	}
	places := map[string]string{}
	for i, parameter := range parameters {
		places[parameter.Name] = fmt.Sprintf("$%d", i+1)
		parameter.Name = places[parameter.Name]
	}
	var visit func(node ast.Node) bool
	visit = func(node ast.Node) bool {
		switch node := node.(type) {
		case *ast.Field: // whose own name may be the one of a type parameter
			ast.Inspect(node.Type, visit)
			return false
		case *ast.SelectorExpr: // names something of another package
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
