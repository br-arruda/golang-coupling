package source

import (
	"go/ast"
	"go/token"
	"go/types"
	"slices"

	"github.com/br-arruda/golang-coupling/internal/coupling"
)

// reason is why the type of a declaration may not be known: what its text names that no package that was read declares. It is
// empty when the text names no such thing.
type reason struct {
	// lost are the names of the packages of the project, read in part or not at all.
	lost []coupling.WrittenType
	// isOutside says that a name is of a package from outside the project, whose types nobody needs to know, or a mistake.
	isOutside bool
	// isUntold says that a name may be of a package of the project, and that nothing tells which.
	isUntold bool
	// beside are the types, the functions and the variables of the project from which the type is worked out together with such
	// a name, as Box is for "Box[outside.T]": the check of Go then tells nothing of the whole.
	beside []types.Object
}

func (r reason) isEmpty() bool {
	return len(r.lost)+len(r.beside) == 0 && !r.isOutside && !r.isUntold
}

func (r reason) and(other reason) reason {
	return reason{slices.Concat(r.lost, other.lost), r.isOutside || other.isOutside, r.isUntold || other.isUntold, slices.Concat(r.beside, other.beside)}
}

// declaredWith is what is declared with a name in its text, by where that is.
type declaredWith struct {
	at []token.Pos
	// isType says that the name can only be one of a type there.
	isType bool
}

// declaredWithName are the variables, the field or the type whose text has this name. A name in the results of a function is of
// what the function is declared as too, as another declaration may have the type of what it gives.
func declaredWithName(name *ast.Ident, around []ast.Node) declaredWith {
	found := declaredWith{at: []token.Pos{name.Pos()}} // of a field that is embedded, whose name it is
	isFirst := true
	for i, node := range slices.Backward(around) {
		if function, ok := node.(*ast.FuncDecl); ok {
			if function.Type.Results != nil && isWrittenIn(name, function.Type.Results) {
				found.at = append(found.at, function.Name.Pos())
			}
			return found
		}
		names, declares := namesDeclaredBy(node, name)
		if !declares {
			continue
		}
		if isFirst {
			found.isType, isFirst = isWrittenAsType(name, around, node), false
		}
		found.at = append(found.at, names...)
		if !isOfResults(name, around[:i]) {
			return found
		}
	}
	return found
}

// isOfResults says whether what directly holds a field is the results of a function.
func isOfResults(name *ast.Ident, around []ast.Node) bool {
	if len(around) < 2 {
		return false
	}
	function, ok := around[len(around)-2].(*ast.FuncType)
	return ok && function.Results != nil && isWrittenIn(name, function.Results)
}

// isWrittenAsType says whether a name can only be one of a type where it is, in what a node declares: anywhere but in a value,
// and there only as the type of what is written out.
func isWrittenAsType(name *ast.Ident, around []ast.Node, declaring ast.Node) bool {
	spec, ok := declaring.(*ast.ValueSpec)
	if !ok || spec.Type != nil && isWrittenIn(name, spec.Type) {
		return true
	}
	return slices.ContainsFunc(around, func(node ast.Node) bool {
		literal, ok := node.(*ast.CompositeLit)
		return ok && literal.Type != nil && isWrittenIn(name, literal.Type)
	})
}

func isWrittenIn(name *ast.Ident, node ast.Node) bool {
	return node.Pos() <= name.Pos() && name.Pos() < node.End()
}

// namesDeclaredBy are where the names are that a node declares with the type or the value that has this one, false when it
// declares none.
func namesDeclaredBy(node ast.Node, name *ast.Ident) (at []token.Pos, declares bool) {
	switch node := node.(type) {
	case *ast.Field:
		return positionsOf(node.Names), true
	case *ast.ValueSpec:
		for i, value := range node.Values {
			if len(node.Values) == len(node.Names) && isWrittenIn(name, value) {
				return positionsOf(node.Names[i : i+1]), true
			}
		}
		return positionsOf(node.Names), true
	case *ast.TypeSpec:
		return []token.Pos{node.Name.Pos()}, true
	default:
		return nil, false
	}
}

func positionsOf(names []*ast.Ident) []token.Pos {
	at := make([]token.Pos, len(names))
	for i, each := range names {
		at[i] = each.Pos()
	}
	return at
}

// explainBy keeps a reason for what is declared with a name.
func (u *user) explainBy(of declaredWith, why reason) {
	for _, at := range of.at {
		u.pkg.reasons[at] = u.pkg.reasons[at].and(why)
	}
}

// explainByImport keeps the reason that a name of this package gives, which was not found in what was read of it.
func (u *user) explainByImport(of declaredWith, importPath, name string) {
	pkg, isOfProject := u.target(importPath), u.byPath[importPath] != nil
	if unread := u.unreadAt(importPath); unread != nil {
		pkg, isOfProject = unread.pkg, true
	}
	if !isOfProject || u.isTrusted(importPath, u.pkg) {
		u.explainBy(of, reason{isOutside: true})
		return
	}
	lost := coupling.WrittenType{Package: pkg, Name: name}
	if !of.isType {
		lost.Gives = coupling.GivingUnfound
	}
	u.lacksSome = true
	u.explainBy(of, reason{lost: []coupling.WrittenType{lost}})
}

// explainBeside keeps a type, a function or a variable of the project that is named in a type, or in a value, that is not known.
func (u *user) explainBeside(name *ast.Ident, around []ast.Node) {
	object := u.info.Uses[name]
	if object == nil || object.Pkg() == nil || u.byPath[object.Pkg().Path()] == nil || !u.isMadeWith(name, around) || !u.leadsToProject(typeGivenBy(object)) {
		return
	}
	u.explainBy(declaredWithName(name, around), reason{beside: []types.Object{origin(object)}})
}

// isMadeWith says whether a name is a part of a type or of a value that is not known, and that may have its type from it.
func (u *user) isMadeWith(name *ast.Ident, around []ast.Node) bool {
	for _, node := range slices.Backward(around) {
		switch node := node.(type) {
		case *ast.KeyValueExpr:
			continue
		case *ast.CompositeLit:
			if node.Type == nil || !isWrittenIn(name, node.Type) {
				return false // its type is written, there or in the literal around it
			}
		case *ast.CallExpr:
			if u.isOfOneType(node.Fun) && (!isWrittenIn(name, node.Fun) || !u.isKnown(node)) {
				return false // the function tells the type, or why it is not known
			}
		}
		expression, ok := node.(ast.Expr)
		if !ok {
			return false
		}
		if !u.isKnown(expression) {
			return true
		}
	}
	return false
}

func (u *user) isKnown(expression ast.Expr) bool {
	of := u.info.TypeOf(expression)
	return of != nil && of != types.Typ[types.Invalid]
}

// isOfOneType says whether what is called gives the same type whatever it gets.
func (u *user) isOfOneType(called ast.Expr) bool {
	_, isFunction := u.info.TypeOf(called).(*types.Signature)
	return isFunction && !isInferred(called, u.info)
}

// typeGivenBy is the type of an object, or of what it gives when it is a function.
func typeGivenBy(object types.Object) types.Type {
	if function, ok := object.(*types.Func); ok {
		return function.Signature().Results()
	}
	return object.Type()
}

// leadsToProject says whether a type of the project makes up a type.
func (u *user) leadsToProject(of types.Type) bool {
	switch of := of.(type) {
	case *types.Alias:
		return u.byPath[pathOf(of.Obj())] != nil || slices.ContainsFunc(slices.Collect(of.TypeArgs().Types()), u.leadsToProject)
	case *types.Named:
		return u.byPath[pathOf(of.Obj())] != nil || slices.ContainsFunc(slices.Collect(of.TypeArgs().Types()), u.leadsToProject)
	case *types.Tuple:
		return slices.ContainsFunc(slices.Collect(of.Variables()), func(each *types.Var) bool { return u.leadsToProject(each.Type()) })
	case *types.Signature:
		return u.leadsToProject(of.Results())
	case *types.Map:
		return u.leadsToProject(of.Key()) || u.leadsToProject(of.Elem())
	case interface{ Elem() types.Type }:
		return u.leadsToProject(of.Elem())
	default:
		return false
	}
}

// pathOf is the import path of the package of an object, empty for one of Go.
func pathOf(object types.Object) string {
	if object.Pkg() == nil {
		return ""
	}
	return object.Pkg().Path()
}

// explainByAny keeps the reason that names of no certain package give, each of which is of one of these imports.
func (u *user) explainByAny(uses []nameUse, imports []*imported) {
	mayBeOfProject := slices.ContainsFunc(imports, func(each *imported) bool { return u.unreadAt(each.path) != nil })
	for _, each := range uses {
		u.explainBy(each.of, reason{isOutside: !mayBeOfProject, isUntold: mayBeOfProject})
	}
}

// explainGenerated keeps the reasons for what a generated file declares, which refers to nothing for the model.
func (u *user) explainGenerated(tree *ast.File) {
	ast.PreorderStack(tree, nil, func(node ast.Node, around []ast.Node) bool {
		switch node := node.(type) {
		case *ast.Ident:
			u.addAlone(node, around)
			u.explainBeside(node, around)
		case *ast.SelectorExpr:
			u.addOutside(node, around)
		}
		return true
	})
	u.explain()
	u.explainAlone()
}
