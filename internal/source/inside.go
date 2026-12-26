package source

import (
	"cmp"
	"go/ast"
	"go/types"
	"strings"

	"github.com/br-arruda/golang-coupling/internal/coupling"
)

// enterField keeps which field of a struct, or which method of an interface, is being read, when it is one of what a type at the top of the
// file is written as. What it names is then used by who uses that field or that method, and not by all that name the type.
func (u *user) enterField(node ast.Node, around []ast.Node) {
	if len(around) < 3 {
		u.field, u.set = "", ""
		return
	}
	field, isField := node.(*ast.Field)
	spec, isType := around[2].(*ast.TypeSpec)
	if !isField || !isType || around[len(around)-2] != ast.Unparen(spec.Type) {
		return
	}
	var names []*ast.Ident
	switch around[len(around)-2].(type) {
	case *ast.StructType:
		names = namesOfField(field)
	case *ast.InterfaceType:
		names = field.Names // what it embeds is no method
		if len(names) > 0 {
			u.set = SetOf(spec.Name.Name)
		} else {
			u.set = ""
		}
	default:
		return
	}
	of := make([]string, len(names))
	for i, each := range names {
		of[i] = spec.Name.Name + "." + each.Name
	}
	u.field = strings.Join(of, ", ")
}

// addInside keeps that the declaration which is being read uses a name of its own package. What a function declares for itself is no
// name of the package.
func (u *user) addInside(object types.Object) {
	if u.options.FollowsInside && object != nil && object.Pkg() == u.pkg.types && u.isDeclared(origin(object)) {
		u.keepInside(u.nameOf(object))
	}
}

// keepInside keeps a use of a name of this package.
func (u *user) keepInside(name string) { u.keepInsideBy(name, u.user()) }

func (u *user) keepInsideBy(name, user string) {
	used := TypeName{u.pkg.Identity(), name}
	users := u.inside[used]
	if isKept := len(users) > 0 && users[len(users)-1] == user; !isKept && name != user { // a declaration is read at once
		u.inside[used] = append(users, user)
	}
}

// user is what uses the names that are being read.
func (u *user) user() string { return cmp.Or(u.field, u.within) }

// isDeclared says whether an object is a part of what the package declares, and not of what a function declares for itself.
func (u *user) isDeclared(object types.Object) bool {
	if method, ok := object.(*types.Func); ok && method.Signature().Recv() != nil {
		return true
	}
	return object.Parent() == u.pkg.types.Scope() || u.owners[object].name != ""
}

// addPassed keeps what a selection passes on its way to a name that comes from what is embedded, which its text does not have: each
// embedded field, and the name by each of the types. One of these gets the name for itself, or loses it, with the same text here.
func (u *user) addPassed(selector *ast.SelectorExpr) {
	selection := u.info.Selections[selector] // which are asked for only to follow a change
	if selection == nil {
		return
	}
	of, way := selection.Recv(), selection.Index()
	for _, at := range way[:len(way)-1] {
		structure := structOf(of)
		if structure == nil { // of code with an error, nothing says what the way is of
			return
		}
		if pkg, name := namedAt(of); name != "" {
			u.keepPassed(pkg, name+"."+selector.Sel.Name)
		}
		field := structure.Field(at)
		if u.owners[origin(field)].name != "" {
			u.keepPassed(field.Pkg(), u.nameOf(field))
		}
		of = field.Type()
	}
}

// namedAt is the package and the name of a type at the top of a package, or of what a pointer to one is to.
func namedAt(of types.Type) (pkg *types.Package, name string) {
	if pointer, ok := of.Underlying().(*types.Pointer); ok {
		of = pointer.Elem()
	}
	named, ok := types.Unalias(of).(*types.Named)
	if !ok || !isOfPackage(named.Obj()) {
		return nil, ""
	}
	return named.Obj().Pkg(), named.Obj().Name()
}

// keepPassed keeps a use that no reference tells, of a name of this package or of another one of the project.
func (u *user) keepPassed(pkg *types.Package, name string) { u.keepUse(pkg, name, u.user()) }

func (u *user) keepUse(pkg *types.Package, name, user string) {
	if pkg == u.pkg.types {
		u.keepInsideBy(name, user)
	} else if of := u.byPath[pkg.Path()]; of != nil {
		used := TypeName{of.Identity(), name}
		for each := range strings.SplitSeq(user, ", ") {
			u.beside[used] = append(u.beside[used], TypeName{u.pkg.Identity(), each})
		}
	}
}

// addUnkeyedInside keeps who gives the fields of a struct of its own package by their places: the same text gives them otherwise once
// they are in another order.
func (u *user) addUnkeyedInside(field *types.Var) {
	if owner := u.owners[origin(field)].name; u.options.FollowsInside && field.Pkg() == u.pkg.types && owner != "" {
		u.keepInside(Unkeyed(owner))
	}
}

// Unkeyed is what Reading.Inside has the literals of a struct with no keys under.
func Unkeyed(name string) string { return name + "{}" }

// keepField keeps the field that a reference to another package is in, which the reference does not tell.
func (u *user) keepField(use coupling.Use) {
	if !u.options.FollowsInside || u.field == "" {
		return
	}
	switch had := u.inField[use]; {
	case had == "":
		u.inField[use] = u.field
	case !strings.HasSuffix(had, u.field): // the fields come in their order
		u.inField[use] = had + ", " + u.field
	}
}
