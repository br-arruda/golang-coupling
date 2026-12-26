package source

import (
	"cmp"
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
	// isInC says that a name is one of C, whose code is never read: what it is nobody knows, and it was not lost.
	isInC bool
	// beside are the types, the functions and the variables of the project from which the type is worked out together with such
	// a name, as Box is for "Box[outside.T]": the check of Go then tells nothing of the whole.
	beside []types.Object
	// made are the types of the parts of a value, or of a type, that are known and from which the whole, which is not, is worked out.
	made []types.Type
	// lacking are the types in which a field or a method that the text names was not found.
	lacking []types.Type
	// isUnfound says that a name that is a part of the text is of this package and was not found in what was read of it.
	isUnfound bool
	// nowhere are the names that nothing declares though the package that they are of was read whole. They are no reason by themselves,
	// as such a name may be a mistake: what is told of the type is the same without them.
	nowhere []coupling.WrittenType
}

func (r reason) isEmpty() bool {
	return len(r.lost)+len(r.beside)+len(r.made)+len(r.lacking) == 0 && !r.isOutside && !r.isUntold && !r.isInC && !r.isUnfound
}

func (r reason) and(other reason) reason {
	return reason{
		slices.Concat(r.lost, other.lost), r.isOutside || other.isOutside, r.isUntold || other.isUntold, r.isInC || other.isInC,
		slices.Concat(r.beside, other.beside), slices.Concat(r.made, other.made), slices.Concat(r.lacking, other.lacking), r.isUnfound || other.isUnfound,
		slices.Concat(r.nowhere, other.nowhere),
	}
}

// declaredWith is what is declared with a name in its text, by where that is.
type declaredWith struct {
	at []token.Pos
	// isType says that the name can only be one of a type there.
	isType bool
}

// declaredWithName are the variables, the fields and the type whose text has this name: a field, and what its struct is written in
// with no name of its own. A name in the results of a function is of what the function is declared as too, as another declaration
// may have the type of what it gives. What a function takes, and what it does, is of no other declaration.
func declaredWithName(name *ast.Ident, around []ast.Node) declaredWith {
	found := declaredWith{at: []token.Pos{name.Pos()}} // of a field that is embedded, whose name it is
	isFirst := true
	for _, node := range slices.Backward(around) {
		switch node := node.(type) {
		case *ast.BlockStmt:
			return found
		case *ast.FuncType:
			if node.Results == nil || !isWrittenIn(name, node.Results) {
				return found
			}
		case *ast.FuncDecl:
			found.at = append(found.at, node.Name.Pos())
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
	}
	return found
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
		return positionsOf(namesOfField(node)), true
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
	if unread := u.unreadFor(u.pkg, importPath); unread != nil {
		pkg, isOfProject = unread.pkg, true
	}
	lost := coupling.WrittenType{Package: pkg, Name: name}
	switch {
	case !isOfProject:
		u.explainBy(of, reason{isOutside: true})
		return
	case u.isTrusted(importPath, u.pkg):
		u.explainBy(of, reason{isOutside: true, nowhere: []coupling.WrittenType{lost}})
		return
	}
	if !of.isType {
		lost.Gives = coupling.GivingUnfound
	}
	u.lacksSome = true
	u.explainBy(of, reason{lost: []coupling.WrittenType{lost}})
}

// explainBeside keeps a type, a function or a variable of the project that is named in a type, or in a value, that is not known,
// and the type that has not the field or the method that is named there.
func (u *user) explainBeside(name *ast.Ident, around []ast.Node) {
	object := cmp.Or(u.info.Uses[name], u.skipped(name, around)) // the check of Go passes over what is made with a type that it does not know
	part, isMadeWith := u.isMadeWith(name, around)
	if !isMadeWith {
		return
	}
	if object == nil && u.standsAlone(name, around) {
		object = u.meaningOf(name, around)
		if object == nil && !isBesideDot(around) {
			u.explainBy(declaredWithName(name, around), u.whyUndeclared(name.Name))
		}
	}
	if on := u.typeWith(name, around); object == nil && on != nil {
		u.explainBy(declaredWithName(name, around), reason{lacking: []types.Type{on}, nowhere: u.memberOf(on, name.Name)})
	}
	if _, isPackage := object.(*types.PkgName); isPackage || object == nil || u.byPath[pathOf(object)] == nil {
		return
	}
	var why reason
	if u.leadsToProject(typeGivenBy(object)) {
		why.beside = []types.Object{origin(object)}
	}
	if u.leadsToProject(part) {
		why.made = []types.Type{part}
	}
	u.explainBy(declaredWithName(name, around), why)
}

// isOfThisPackage says whether a name that nothing declares can only be of what was not read of this package.
func (u *user) isOfThisPackage(name *ast.Ident, around []ast.Node) bool {
	return !u.pkg.isWhole() && !isBesideDot(around)
}

// isBesideDot says whether a name is before a dot, where it may be the one of an import, or after it, as that of a type of another
// package that is embedded.
func isBesideDot(around []ast.Node) bool {
	_, isOne := around[len(around)-1].(*ast.SelectorExpr)
	return isOne
}

// whyUndeclared is the reason that a name of this package gives, which nothing that was read of it declares. An import with a dot may
// give the name too, and tells it by itself.
func (u *user) whyUndeclared(name string) reason {
	switch {
	case !u.pkg.isWhole():
		return reason{isUnfound: true}
	case len(u.unsure) == 0:
		return reason{nowhere: []coupling.WrittenType{{Package: u.pkg.identity(), Name: name}}}
	default:
		return reason{}
	}
}

// memberOf is a field or a method that a type does not have, by the outermost of the declared types of the project that may have it. There is
// none where not all of them are known: one from outside the project may give it, which is never read, and one of the project that was not
// found is missed by its own name.
func (u *user) memberOf(on types.Type, name string) []coupling.WrittenType {
	holders, areAllKnown := u.holdersOf(on)
	if !areAllKnown {
		return nil
	}
	for _, holder := range holders {
		if pkg := u.byPath[pathOf(holder)]; pkg != nil {
			return []coupling.WrittenType{{Package: pkg.identity(), Name: u.nameOf(holder) + "." + name}}
		}
	}
	return nil
}

// isMadeWith says whether a name is a type or a value that is not known, or a part of one that may have its type from it, and
// gives the type of the largest part of that one that is known and has the name.
func (u *user) isMadeWith(name *ast.Ident, around []ast.Node) (part types.Type, is bool) {
	if !u.isKnown(name) {
		return nil, true
	}
	part = u.info.TypeOf(name)
	for _, node := range slices.Backward(around) {
		switch node := node.(type) {
		case *ast.KeyValueExpr, *ast.Field, *ast.FieldList:
			continue
		case *ast.FuncType:
			if node.Results == nil || !isWrittenIn(name, node.Results) {
				return nil, false // what a function takes is of who calls it
			}
		case *ast.CompositeLit:
			if node.Type == nil || !isWrittenIn(name, node.Type) {
				return nil, false // its type is written, there or in the literal around it
			}
		case *ast.CallExpr:
			if (u.isOfOneType(node.Fun) || u.info.Types[node.Fun].IsType()) && !isWrittenIn(name, node.Fun) {
				return nil, false // the function tells the type, or why it is not known, and so does the type of a conversion
			}
		case *ast.TypeAssertExpr:
			if isWrittenIn(name, node.X) {
				return nil, false
			}
		}
		expression, ok := node.(ast.Expr)
		if !ok {
			return nil, false
		}
		if !u.isKnown(expression) {
			return part, true
		}
		part = u.info.TypeOf(expression)
	}
	return nil, false
}

func (u *user) isKnown(expression ast.Expr) bool {
	of := u.info.TypeOf(expression)
	return of != nil && types.Unalias(of) != types.Typ[types.Invalid]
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

// leadsToProject says whether a type of the project makes up a type, or one that is not known, which may be of it.
func (u *user) leadsToProject(of types.Type) bool {
	switch of := of.(type) {
	case *types.Basic:
		return of.Kind() == types.Invalid
	case *types.Alias:
		return u.byPath[pathOf(of.Obj())] != nil || slices.ContainsFunc(slices.Collect(of.TypeArgs().Types()), u.leadsToProject)
	case *types.Named:
		return u.byPath[pathOf(of.Obj())] != nil || slices.ContainsFunc(slices.Collect(of.TypeArgs().Types()), u.leadsToProject)
	case *types.Tuple:
		return slices.ContainsFunc(slices.Collect(of.Variables()), func(each *types.Var) bool { return u.leadsToProject(each.Type()) })
	case *types.Signature:
		return u.leadsToProject(of.Results())
	case *types.Struct:
		return slices.ContainsFunc(slices.Collect(of.Fields()), func(each *types.Var) bool { return u.leadsToProject(each.Type()) })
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

// explainByAny keeps the reason that names of no certain package give, each of which is of one of these imports. Go refuses an
// import that is not used, so with more names than imports some are of what was not read of this package.
func (u *user) explainByAny(uses []nameUse, imports []*imported) {
	isUnfound := !u.pkg.isWhole() && len(u.undeclared) > len(imports)
	mayBeOfProject := slices.ContainsFunc(imports, func(each *imported) bool { return u.unreadFor(u.pkg, each.path) != nil })
	for _, each := range uses {
		u.explainBy(each.of, reason{isOutside: !mayBeOfProject, isUntold: mayBeOfProject, isUnfound: isUnfound})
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
