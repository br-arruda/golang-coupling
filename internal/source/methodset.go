package source

import (
	"go/ast"
	"go/types"
	"slices"
	"strings"
)

// An interface is used in two ways. Who calls a method of it uses that method. Who asserts it, or switches on it, uses the set of its methods,
// which is what Reading.Inside and Reading.Beside have under this name of it. The set of one that embeds it, or that is written as it, is
// used by the same name of that one, which changes with it.

const ofSet = ".(type)"

// SetOf is the name of the set of the methods of an interface.
func SetOf(name string) string { return name + ofSet }

// InterfaceOf is the interface of which a name is the set of the methods, and whether it is one.
func InterfaceOf(name string) (is string, isSet bool) { return strings.CutSuffix(name, ofSet) }

// restingOn are the interfaces at the top of a package on whose set of methods a type that is asserted rests, the nearest ones alone.
func restingOn(of types.Type) []*types.TypeName {
	if of == nil || !types.IsInterface(of) {
		return nil
	}
	switch of := of.(type) {
	case *types.Alias:
		if isOfPackage(of.Obj()) {
			return []*types.TypeName{of.Obj()}
		}
		return restingOn(of.Rhs())
	case *types.Named:
		if isOfPackage(of.Obj()) {
			return []*types.TypeName{of.Obj()}
		}
		return restingOn(of.Underlying())
	case *types.Interface:
		var all []*types.TypeName
		for each := range of.EmbeddedTypes() {
			all = append(all, restingOn(each)...)
		}
		return all
	default: // a type parameter, whose type only who gives it knows
		return nil
	}
}

// addResting keeps what rests on the set of the methods of an interface: who asserts it or switches on it, and the interface that a type at
// the top of the file is written as.
func (u *user) addResting(node ast.Node, around []ast.Node) {
	if !u.options.FollowsInside {
		return
	}
	switch node := node.(type) {
	case *ast.TypeAssertExpr:
		if node.Type != nil {
			around = append(slices.Clone(around), node)
			for _, each := range u.assertedIn(node.Type, around) {
				u.keepUse(each.Pkg(), SetOf(each.Name()), u.user())
			}
		}
	case *ast.TypeSwitchStmt:
		for _, clause := range node.Body.List {
			for _, each := range clause.(*ast.CaseClause).List {
				u.keepResting(each, u.user())
			}
		}
	case *ast.TypeSpec:
		if len(around) != 2 {
			return
		}
		written, isInterface := ast.Unparen(node.Type).(*ast.InterfaceType)
		if !isInterface {
			u.keepResting(node.Type, SetOf(node.Name.Name))
			return
		}
		for _, each := range written.Methods.List {
			if len(each.Names) == 0 {
				u.keepResting(each.Type, SetOf(node.Name.Name))
			}
		}
	}
}

func (u *user) keepResting(on ast.Expr, user string) {
	for _, each := range restingOn(u.info.TypeOf(on)) {
		u.keepUse(each.Pkg(), SetOf(each.Name()), user)
	}
}

// assertedIn are the interfaces on whose set of methods a type rests as it is written in an assertion. The check of Go leaves that type as
// soon as it does not know the value, as one that comes from outside the project, and it is then read by its names.
func (u *user) assertedIn(written ast.Expr, around []ast.Node) []*types.TypeName {
	if of := u.info.TypeOf(written); of != nil {
		return restingOn(of)
	}
	var object types.Object
	switch written := written.(type) {
	case *ast.ParenExpr:
		return u.assertedIn(written.X, around)
	case *ast.IndexExpr:
		return u.assertedIn(written.X, around)
	case *ast.IndexListExpr:
		return u.assertedIn(written.X, around)
	case *ast.InterfaceType:
		var all []*types.TypeName
		for _, each := range written.Methods.List {
			if len(each.Names) == 0 {
				all = append(all, u.assertedIn(each.Type, around)...)
			}
		}
		return all
	case *ast.Ident:
		object = u.meaningOf(written, around)
	case *ast.SelectorExpr:
		object = u.skipped(written.Sel, append(slices.Clone(around), written))
	}
	if name, isType := object.(*types.TypeName); isType {
		return restingOn(name.Type())
	}
	return nil
}

// addToSet keeps that the set of the methods of an interface rests on a name in the type of one of them. Only what the type is written with
// makes it another type: an alias or a length, and not a type of its own, whatever that one is.
func (u *user) addToSet(object types.Object) {
	if u.set == "" || !isOfPackage(object) {
		return
	}
	name, isType := object.(*types.TypeName)
	if _, isConstant := object.(*types.Const); isConstant || isType && name.IsAlias() {
		u.keepUse(object.Pkg(), object.Name(), u.set)
	}
}

// keepConstraints keeps the interfaces of a package that only constrain types, by what is known of them: those that are no set of methods, and those
// that may be none and that a constraint names.
func (r *reader) keepConstraints(pkg *unit) {
	if !r.options.FollowsInside || pkg.types == nil {
		return
	}
	for _, name := range pkg.types.Scope().Names() {
		object, isType := pkg.types.Scope().Lookup(name).(*types.TypeName)
		if !isType || !types.IsInterface(object.Type()) {
			continue
		}
		is, _ := object.Type().Underlying().(*types.Interface)
		if is != nil && (!is.IsMethodSet() || r.constraining[object] && !isKnownWhole(is)) {
			r.constraints[TypeName{pkg.identity(), name}] = true
		}
	}
}

// isKnownWhole says whether all that an interface embeds is known.
func isKnownWhole(of *types.Interface) bool {
	for each := range of.EmbeddedTypes() {
		embedded, isInterface := each.Underlying().(*types.Interface)
		if each.Underlying() == types.Typ[types.Invalid] || isInterface && !isKnownWhole(embedded) {
			return false
		}
	}
	return true
}

// addConstraints keeps the interfaces that constrain the types which a function or a type takes, and those that they embed.
func (u *user) addConstraints(parameters *ast.FieldList) {
	if !u.options.FollowsInside || parameters == nil {
		return
	}
	var left []*types.TypeName
	for _, each := range parameters.List {
		left = append(left, restingOn(u.info.TypeOf(each.Type))...)
	}
	for len(left) > 0 {
		next := left[len(left)-1]
		left = left[:len(left)-1]
		if u.constraining[next] {
			continue
		}
		u.constraining[next] = true
		if is, ok := next.Type().Underlying().(*types.Interface); ok {
			for each := range is.EmbeddedTypes() {
				left = append(left, restingOn(each)...)
			}
		}
	}
}

// methodsWritten are the types of the methods that an interface is written with, without the names of their parameters, and what it embeds.
// It is asked for once what others see of the type is written, and then the names are out.
func methodsWritten(fields []*ast.Field) (methods map[string]string, embeds []string) {
	methods = map[string]string{}
	for _, each := range fields {
		if len(each.Names) == 0 {
			embeds = append(embeds, printed(each.Type))
		}
		for _, name := range each.Names {
			methods[name.Name] = printed(each.Type)
		}
	}
	slices.Sort(embeds)
	return methods, embeds
}

// frameOf is what a type is written with before what it is: its parameters, and whether it is an alias.
func frameOf(spec *ast.TypeSpec) string {
	of := &ast.TypeSpec{Name: spec.Name, TypeParams: spec.TypeParams, Assign: spec.Assign, Type: &ast.InterfaceType{Methods: &ast.FieldList{}}}
	return printed(of)
}
