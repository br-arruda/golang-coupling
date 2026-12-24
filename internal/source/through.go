package source

import (
	"go/ast"
	"go/token"
	"go/types"

	"github.com/br-arruda/golang-coupling/internal/coupling"
)

// through gathers the types of the project that a write of a variable goes through: the one of the variable, that of each
// field and of each element on the way to what is written, and those that make up what is written there. A type that has a
// name is a declaration of its own, whose text the one of the variable does not have. A type from outside the project is
// not kept, as no commit of the project changes it.
type through struct {
	*user
	found     []coupling.WrittenType
	following map[types.Type]bool
	// isUnfound says that one of them was not found in what was read of the package of the variable.
	isUnfound bool
}

// typesOfWrite are those of a write of a variable of another package, from the place where the variable is named.
func (u *user) typesOfWrite(variable *types.Var, at place) []coupling.WrittenType {
	walk := &through{user: u, following: map[types.Type]bool{}}
	of := walk.enter(variable)
	walk.setFrom(variable, map[types.Object]bool{variable: true})
	for !isAssigned(at) && !u.isWrittenByGo(at) {
		at, _ = at.holder()
		of = walk.into(ast.Unparen(at.node.(ast.Expr)), of)
	}
	if walk.isUnfound {
		u.otherPackageOf(variable).untyped[u.nameOf(variable)] = true
	}
	return walk.found
}

// into takes the type of a value to that of the part of it that an expression reaches, nil when it is not known.
func (t *through) into(expression ast.Expr, of types.Type) types.Type {
	switch expression := expression.(type) {
	case *ast.SelectorExpr:
		return t.field(expression.Sel.Name, of)
	case *ast.StarExpr:
		return pointedBy(of)
	case *ast.IndexExpr:
		if holder, ok := underlying(pointedBy(of)).(interface{ Elem() types.Type }); ok {
			return holder.Elem()
		}
		return nil
	default: // a slice of it, or its address, whose parts are the same
		return of
	}
}

// field takes the type of a value to that of a field of it, through each type that is embedded between the two.
func (t *through) field(name string, of types.Type) types.Type {
	if of == nil {
		return nil
	}
	_, places, _ := types.LookupFieldOrMethod(of, true, t.pkg.types, name)
	if places == nil {
		t.lacks(of)
		return nil
	}
	for _, at := range places {
		holder, ok := underlying(pointedBy(of)).(*types.Struct)
		if !ok || at >= holder.NumFields() {
			return nil
		}
		of = t.enter(holder.Field(at))
	}
	return of
}

// lacks looks for why a type has no such field: one that it embeds was not found, or is from outside the project.
func (t *through) lacks(of types.Type) {
	holders, areAllKnown := t.holdersOf(of)
	for _, holder := range holders {
		if pkg := t.otherPackageOf(holder); pkg != nil && t.mayGiveMore(holder, pkg, areAllKnown) {
			t.isUnfound = true
		}
	}
}

// enter keeps the types that a variable or a field is made of, and gives its type.
func (t *through) enter(object *types.Var) types.Type {
	if pkg := t.otherPackageOf(object); pkg != nil {
		t.keep(object.Type(), declared{pkg, t.nameOf(object), object.Pos()})
	}
	return object.Type()
}

// keep keeps the types with a name that make up a type, and what each of them is defined as. The declaration of the package
// that has it tells why one is not known.
func (t *through) keep(of types.Type, by declared) {
	if t.following[of] {
		return
	}
	t.following[of] = true
	switch of := of.(type) {
	case *types.Basic:
		if of.Kind() == types.Invalid {
			delete(t.following, of) // it is the same for all that are not known
			t.explain(by)
		}
	case *types.Alias:
		t.keepNamed(of.Obj(), of.TypeArgs(), by)
	case *types.Named:
		t.keepNamed(of.Obj(), of.TypeArgs(), by)
	case *types.Map:
		t.keep(of.Key(), by)
		t.keep(of.Elem(), by)
	case interface{ Elem() types.Type }: // a pointer, a slice, an array or a channel
		t.keep(of.Elem(), by)
	}
}

func (t *through) keepNamed(name *types.TypeName, arguments *types.TypeList, by declared) {
	for argument := range arguments.Types() {
		t.keep(argument, by)
	}
	owner := t.otherPackageOf(name)
	if owner == nil {
		return
	}
	t.found = append(t.found, coupling.WrittenType{Package: owner.identity(), Name: name.Name()})
	if definition := t.definitions[name]; definition != nil {
		t.keep(definition, declared{owner, name.Name(), name.Pos()})
	}
}

// explain says why a type is not known: the declaration names one that was not found in another package of the project, which
// is then kept by its name, or one that was not found in its own. Any other is from outside the project.
func (t *through) explain(by declared) {
	t.found = append(t.found, by.pkg.lost[by.at]...)
	t.isUnfound = t.isUnfound || by.pkg.resting != nil && by.pkg.resting.rests(by.name)
}

// declared is a variable, a field or a type, by its name in its package and by where it is declared.
type declared struct {
	pkg  *unit
	name string
	at   token.Pos
}

// pointedBy is what a pointer points to, and any other type itself.
func pointedBy(of types.Type) types.Type {
	if pointer, ok := underlying(of).(*types.Pointer); ok {
		return pointer.Elem()
	}
	return of
}

func underlying(of types.Type) types.Type {
	if of == nil {
		return nil
	}
	return of.Underlying()
}
