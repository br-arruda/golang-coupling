package source

import (
	"go/ast"
	"go/types"
	"slices"

	"github.com/br-arruda/golang-coupling/internal/coupling"
)

// through gathers the types of the project that a write of a variable goes through: the one of the variable, that of each
// field, element and key on the way to what is written, and those that make up what is written there. A type that has a name is
// a declaration of its own, whose text the one of the variable does not have. One from outside the project is not kept, as no
// commit of the project changes it.
//
// The type arguments of a type count only where the write goes through what the type has of them, whose type is then the
// argument, and where the whole value is written, as who writes it makes it of them.
type through struct {
	*user
	target *unit
	found  []coupling.WrittenType
	// way are the declarations whose types were followed, from the variable on.
	way       []declared
	following map[typeOnTheWay]bool
	// isUnfound says that a type was not found in what was read of the package of the variable, and isUntold that nothing tells
	// what a type is nor where it is declared.
	isUnfound, isUntold bool
}

type typeOnTheWay struct {
	types.Type
	isWhole bool
}

// declared is a variable, a field, a function or a type, with its package.
type declared struct {
	pkg    *unit
	object types.Object
}

// addWrite tells the project what a write of a variable of another package goes through, from the place where the variable is
// named.
func (u *user) addWrite(variable *types.Var, at place) {
	target := u.otherPackageOf(variable)
	walk := &through{user: u, target: target, following: map[typeOnTheWay]bool{}}
	of := walk.enter(variable)
	walk.setFrom(variable, map[types.Object]bool{variable: true})
	for !isAssigned(at) && !u.isWrittenByGo(at) {
		at, _ = at.holder()
		of = walk.into(ast.Unparen(at.node.(ast.Expr)), of)
	}
	walk.keep(of, walk.way[len(walk.way)-1], true)

	u.project.AddWrittenTypes(u.pkg.identity(), target.identity(), walk.found...)
	if walk.isUnfound {
		target.untyped[u.nameOf(variable)] = true
		u.project.AddRestingWrite(u.pkg.identity(), target.identity(), target.identity(), u.nameOf(variable))
	}
	if walk.isUntold {
		u.project.AddUntoldWrite(u.pkg.identity(), target.identity())
	}
	for _, each := range walk.found {
		if unread := u.unreadAt(each.Package.ImportPath); unread != nil {
			unread.types[each.Name] = true
		}
	}
}

// into takes the type of a value to that of the part of it that an expression reaches, nil when it is not known.
func (t *through) into(expression ast.Expr, of types.Type) types.Type {
	switch expression := expression.(type) {
	case *ast.SelectorExpr:
		return t.field(expression.Sel.Name, of)
	case *ast.StarExpr:
		return t.reach(pointedBy(of))
	case *ast.IndexExpr:
		holder := underlying(t.reach(pointedBy(of)))
		if keyed, ok := holder.(*types.Map); ok {
			t.reach(keyed.Key())
		}
		if holder, ok := holder.(interface{ Elem() types.Type }); ok {
			return t.reach(holder.Elem())
		}
		return nil
	default: // a slice of it, or its address, whose parts are the same
		return of
	}
}

// reach keeps the types of a part that has no declaration of its own, and gives its type.
func (t *through) reach(of types.Type) types.Type {
	if of != nil {
		t.keep(of, t.way[len(t.way)-1], false)
	}
	return of
}

// field takes the type of a value to that of a field of it, through each type that is embedded between the two.
func (t *through) field(name string, of types.Type) types.Type {
	if of = t.reach(pointedBy(of)); of == nil {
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

// lacks looks for why a type does not have a name: one that it embeds was not found, or one of its declared types may have it in
// what was not read.
func (t *through) lacks(of types.Type) {
	for _, embedded := range unknownEmbeddedIn(of) {
		if pkg := t.otherPackageOf(embedded); pkg != nil {
			t.explain(declared{pkg, embedded})
		}
	}
	holders, areAllKnown := t.holdersOf(of)
	for _, holder := range holders {
		if pkg := t.otherPackageOf(holder); pkg != nil && t.mayLackField(holder, pkg, areAllKnown) {
			t.restsOn(declared{pkg, holder})
		}
	}
}

// mayLackField says whether a type may have a field that was not found in it. A type that was read has all of its own fields in its
// declaration, whatever else of its package was not read, unless a part of the declaration could not be parsed or another version
// of the module is the one that is used.
func (t *through) mayLackField(holder types.Object, pkg *unit, areAllKnown bool) bool {
	return t.isInBrokenFile(holder, pkg) || areAllKnown && pkg.Module != t.pkg.Module
}

// isInBrokenFile says whether a file with an error of syntax has a declaration, which may then lack a part.
func (r *reader) isInBrokenFile(object types.Object, pkg *unit) bool {
	file := r.fromRoot(r.positions.PositionFor(object.Pos(), false).Filename)
	return slices.ContainsFunc(pkg.unparsed, func(each Unparsed) bool { return each.File == file })
}

// unknownEmbeddedIn are the embedded fields with a type that is not known, of a type and of those that it embeds.
func unknownEmbeddedIn(of types.Type) []*types.Var {
	var unknown []*types.Var
	seen := map[types.Type]bool{}
	for left := []types.Type{of}; len(left) > 0; left = left[1:] {
		structure := structOf(left[0])
		if structure == nil || seen[left[0]] {
			continue
		}
		seen[left[0]] = true
		for field := range structure.Fields() {
			switch {
			case !field.Embedded():
			case types.Unalias(pointedBy(field.Type())) == types.Typ[types.Invalid]:
				unknown = append(unknown, field)
			default:
				left = append(left, field.Type())
			}
		}
	}
	return unknown
}

// enter keeps the types that a variable or a field is made of, and gives its type.
func (t *through) enter(object *types.Var) types.Type {
	if pkg := t.otherPackageOf(object); pkg != nil {
		t.way = append(t.way, declared{pkg, object})
		t.keep(object.Type(), t.way[len(t.way)-1], false)
	}
	return object.Type()
}

// keep keeps the types with a name that make up a type, and what each of them is defined as. The declaration that has it tells
// why one is not known.
func (t *through) keep(of types.Type, by declared, isWhole bool) {
	if at := (typeOnTheWay{of, isWhole}); of == nil || t.following[at] {
		return
	} else if of != types.Typ[types.Invalid] { // which is the same for all that are not known
		t.following[at] = true
	}
	switch of := of.(type) {
	case *types.Basic:
		if of.Kind() == types.Invalid {
			t.explain(by)
		}
	case *types.Alias:
		t.keepNamed(of.Obj(), of.TypeArgs(), by, isWhole)
	case *types.Named:
		t.keepNamed(of.Obj(), of.TypeArgs(), by, isWhole)
	case *types.Map:
		t.keep(of.Key(), by, isWhole)
		t.keep(of.Elem(), by, isWhole)
	case interface{ Elem() types.Type }: // a pointer, a slice, an array or a channel
		t.keep(of.Elem(), by, isWhole)
	}
}

func (t *through) keepNamed(name *types.TypeName, arguments *types.TypeList, by declared, isWhole bool) {
	if isWhole {
		for argument := range arguments.Types() {
			t.keep(argument, by, isWhole)
		}
	}
	owner := t.otherPackageOf(name)
	if owner == nil {
		return
	}
	t.found = append(t.found, coupling.WrittenType{Package: owner.identity(), Name: name.Name()})
	if definition := t.definitions[name]; definition != nil {
		t.keep(definition, declared{owner, name}, isWhole)
	}
}

// explain says why the type of a declaration is not known: by its own text or, for a type argument, by those of the way to it,
// the nearest one first. When nothing does, it is told so, unless all of the project was read.
func (t *through) explain(by declared) {
	if t.isExplainedBy(by, map[types.Object]bool{}) {
		return
	}
	for _, each := range slices.Backward(t.way) {
		if t.isExplainedBy(each, map[types.Object]bool{}) {
			return
		}
	}
	t.isUntold = t.isUntold || t.lacksSome
}

// isExplainedBy keeps what the text of a declaration names that was not found, or that of what a variable is set from, and says
// whether there was any.
func (t *through) isExplainedBy(by declared, seen map[types.Object]bool) bool {
	object := origin(by.object)
	if by.pkg == nil || seen[object] {
		return false
	}
	seen[object] = true
	why := by.pkg.reasons[object.Pos()]
	t.found = append(t.found, why.lost...)
	t.isUntold = t.isUntold || why.isUntold || len(why.lost)+len(why.beside) > 0
	for _, each := range why.beside {
		t.keepBeside(each)
	}
	isExplained := !why.isEmpty()
	if by.pkg.resting != nil && by.pkg.resting.rests(t.nameOf(object)) {
		t.restsOn(by)
		isExplained = true
	}
	if variable, ok := object.(*types.Var); ok {
		for _, giver := range t.givers[variable] {
			isExplained = t.isExplainedBy(declared{t.otherPackageOf(giver), giver}, seen) || isExplained
		}
	}
	return isExplained
}

// keepBeside keeps what a type that is not known is worked out from, whether or not the write goes through it.
func (t *through) keepBeside(object types.Object) {
	pkg := t.otherPackageOf(object)
	if pkg == nil {
		return
	}
	if written, isDeclaration := t.declarationOf(object, pkg); isDeclaration && object != t.way[0].object {
		t.found = append(t.found, written)
	}
	switch given := typeGivenBy(object).(type) {
	case *types.Tuple:
		for each := range given.Variables() {
			t.keep(each.Type(), declared{pkg, object}, false)
		}
	default:
		t.keep(given, declared{pkg, object}, false)
	}
}

// restsOn keeps that a declaration rests on a type that was not found in what was read of its package.
func (t *through) restsOn(by declared) {
	if by.pkg == t.target {
		t.isUnfound = true
		return
	}
	written, isDeclaration := t.declarationOf(origin(by.object), by.pkg)
	by.pkg.untyped[written.Name] = true
	t.project.AddRestingWrite(t.pkg.identity(), t.target.identity(), written.Package, written.Name)
	if isDeclaration {
		t.found = append(t.found, written)
	}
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
