package source

import (
	"go/ast"
	"go/types"
	"iter"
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
	// explained says, of each declaration that was looked at for why a type is not known, whether it tells.
	explained map[types.Object]bool
	// workedOut are the types that a type which is not known may be, or be made of.
	workedOut []types.Type
	// isUnfound says that a type was not found in what was read of the package of the variable, and isUntold that nothing tells
	// what a type is nor where it is declared. isUnnamed says that something was not found of which no name is known, as where nothing
	// declares a type though all of the code was read.
	isUnfound, isUntold, isUnnamed bool
	// lacking are the names that were not found, whatever the reason.
	lacking []coupling.WrittenType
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
	walk := &through{user: u, target: target, following: map[typeOnTheWay]bool{}, explained: map[types.Object]bool{}}
	reached := walk.possible(walk.enter(variable))
	walk.setFrom(variable, map[types.Object]bool{variable: true})
	for !isAssigned(at) && !u.isWrittenByGo(at) {
		at, _ = at.holder()
		reached = walk.follow(ast.Unparen(at.node.(ast.Expr)), reached)
	}
	for _, each := range reached {
		walk.keep(each, walk.last(), true)
	}

	u.project.AddWrittenTypes(u.pkg.identity(), target.identity(), walk.found...)
	if walk.isUnfound {
		target.untyped[u.nameOf(variable)] = true
		u.project.AddRestingWrite(u.pkg.identity(), target.identity(), target.identity(), u.nameOf(variable))
	}
	if walk.isUntold {
		u.project.AddUntoldWrite(u.pkg.identity(), target.identity())
	}
	if len(walk.lacking) == 0 && walk.isUnnamed {
		walk.lacking = []coupling.WrittenType{{Package: target.identity(), Name: u.nameOf(variable)}}
	}
	u.project.AddLackingWrite(u.pkg.identity(), target.identity(), walk.lacking...)
	for _, each := range walk.found {
		if unread := u.unreadAt(each.Package.ImportPath); unread != nil {
			unread.types[each.Name], unread.written[target.identity()] = true, true
		}
	}
}

// follow takes the types that a value may have to those of the part of it that an expression reaches. Where none of the types that
// another is worked out from has that part, the code from outside that it is worked out with too may have it, and may go on to any
// of them.
func (t *through) follow(expression ast.Expr, from []types.Type) []types.Type {
	var to []types.Type
	before := slices.Clip(t.way)
	all := before
	for _, each := range from {
		t.way = before // the way of one is not that of another
		to = with(to, t.possible(t.step(expression, each))...)
		all = append(all, t.way[len(before):]...)
	}
	t.way = all
	if len(to) > 0 {
		return to
	}
	if _, isField := expression.(*ast.SelectorExpr); isField {
		for _, each := range from {
			t.lacks(each, t.mayLackField)
		}
	}
	return t.workedOut
}

// possible are the types that a value may have by the one that the check of Go tells: that one or, when it is not known, those
// that it is worked out from. The parameter of a generic type may stand for any of these.
func (t *through) possible(of types.Type) []types.Type {
	switch of.(type) {
	case nil:
		return nil
	case *types.TypeParam:
		return t.workedOut
	}
	if !isUnknown(of) {
		return []types.Type{of}
	}
	from := t.behind(of, t.last(), map[types.Object]bool{})
	t.workedOut = with(t.workedOut, from...)
	return from
}

// isUnknown says whether the check of Go does not know a type, or what it points to.
func isUnknown(of types.Type) bool { return underlying(pointedBy(of)) == types.Typ[types.Invalid] }

// with adds to the types those that are not there.
func with(all []types.Type, more ...types.Type) []types.Type {
	for _, each := range more {
		if !slices.Contains(all, each) {
			all = append(all, each)
		}
	}
	return all
}

// behind are the types that one is worked out from when it is not known, by the declaration of its name or, when it has none, by the
// one that has it. Any other is itself.
func (t *through) behind(of types.Type, by declared, seen map[types.Object]bool) []types.Type {
	if !isUnknown(of) {
		return []types.Type{of}
	}
	if named, ok := pointedBy(of).(interface{ Obj() *types.TypeName }); ok {
		by = declared{t.otherPackageOf(named.Obj()), named.Obj()}
	}
	object := origin(by.object)
	if by.pkg == nil || seen[object] {
		return nil
	}
	seen[object] = true
	var found []types.Type
	from := slices.Clone(by.pkg.reasons[object.Pos()].beside)
	switch object := object.(type) {
	case *types.Var:
		from = append(from, t.givers[object]...)
	case *types.TypeName:
		if definition := t.definitions[object]; definition != nil {
			found = t.behind(definition, by, seen)
		}
	}
	for _, each := range by.pkg.reasons[object.Pos()].made {
		found = append(found, t.behind(each, by, seen)...)
	}
	for _, each := range from {
		for _, given := range typesGivenBy(each) {
			found = append(found, t.behind(given, declared{t.otherPackageOf(each), each}, seen)...)
		}
	}
	return found
}

// typesGivenBy are the types of the results of a function, or the only one of another object. Of a value that is a function they
// are those of what it gives too.
func typesGivenBy(object types.Object) []types.Type {
	var given []types.Type
	for left := []types.Type{typeGivenBy(object)}; len(left) > 0; left = left[1:] {
		switch of := left[0].(type) {
		case *types.Tuple:
			left = append(left, typesOf(of.Variables())...)
			continue
		case *types.Signature:
			left = append(left, of.Results())
		}
		given = append(given, left[0])
	}
	return given
}

func (t *through) last() declared { return t.way[len(t.way)-1] }

// step takes the type of a value to that of the part of it that an expression reaches, nil when it has none.
func (t *through) step(expression ast.Expr, of types.Type) types.Type {
	switch expression := expression.(type) {
	case *ast.SelectorExpr:
		return t.field(expression.Sel.Name, of)
	case *ast.StarExpr:
		t.enterNames(of)
		return t.reach(pointedBy(of))
	case *ast.IndexExpr:
		holder := underlying(t.reach(pointedBy(of)))
		t.enterNames(of)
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

// enterNames goes through the declarations that say what a type is: that of its name, or of the one that it points to, and those of
// the names that each is defined as. What is not known in it is written in one of them, or where the type is.
func (t *through) enterNames(of types.Type) {
	for seen := map[types.Object]bool{}; ; {
		if pointer, ok := of.(*types.Pointer); ok {
			of = pointer.Elem()
			continue
		}
		named, ok := of.(interface{ Obj() *types.TypeName })
		if !ok || seen[named.Obj()] {
			return
		}
		seen[named.Obj()] = true
		pkg := t.otherPackageOf(named.Obj())
		if pkg == nil {
			return
		}
		t.way = append(t.way, declared{pkg, named.Obj()})
		of = t.definitions[named.Obj()]
	}
}

// reach keeps the types of a part that has no declaration of its own, and gives its type.
func (t *through) reach(of types.Type) types.Type {
	if of != nil {
		t.keep(of, t.last(), false)
	}
	return of
}

// field takes the type of a value to that of a field of it, through each type that is embedded between the two.
func (t *through) field(name string, of types.Type) types.Type {
	t.enterNames(of)
	if of = t.reach(pointedBy(of)); of == nil {
		return nil
	}
	_, places, _ := types.LookupFieldOrMethod(of, true, t.pkg.types, name)
	if places == nil {
		return nil
	}
	t.explainEmbedded(of, len(places))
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
// what was not read, by this rule.
func (t *through) lacks(of types.Type, mayHave func(holder types.Object, pkg *unit, areAllKnown bool) bool) {
	t.explainEmbedded(of, 0)
	holders, areAllKnown := t.holdersOf(of)
	for _, holder := range holders {
		pkg := t.otherPackageOf(holder)
		if pkg != nil && !areAllKnown && types.IsInterface(holder.Type()) { // the text of an interface has the ones that it embeds
			why := pkg.reasons[holder.Pos()]
			t.lacking = append(append(t.lacking, why.lost...), why.nowhere...)
		}
		if pkg != nil && mayHave(holder, pkg, areAllKnown) {
			t.restsOn(declared{pkg, holder})
		}
	}
}

// explainEmbedded explains the embedded fields of a type with a type that is not known, in which a field may be that was found
// nowhere, or that hides the one that was found so deep: 0 for none.
func (t *through) explainEmbedded(of types.Type, found int) {
	for embedded, depth := range unknownEmbeddedIn(of) {
		if found > 0 && depth+1 >= found {
			continue // of two at one depth Go takes none
		}
		if pkg := t.otherPackageOf(embedded); pkg != nil {
			t.way = append(t.way, declared{pkg, embedded})
			t.enterNames(embedded.Type())
			t.explain(t.last())
			t.workedOut = with(t.workedOut, t.behind(embedded.Type(), declared{pkg, embedded}, map[types.Object]bool{})...)
		}
	}
}

// mayLackField says whether a type may have a field that was not found in it. A type that was read has all of its own fields in its
// declaration, whatever else of its package was not read, unless a part of the declaration could not be parsed or another version
// of the module is the one that is used. Code from outside may have the field in place of all this.
func (t *through) mayLackField(holder types.Object, pkg *unit, areAllKnown bool) bool {
	return t.isInBrokenFile(holder, pkg) || areAllKnown && len(t.workedOut) == 0 && pkg.Module != t.pkg.Module
}

// isInBrokenFile says whether a file with an error of syntax has a declaration, which may then lack a part.
func (r *reader) isInBrokenFile(object types.Object, pkg *unit) bool {
	file := r.fromRoot(r.positions.PositionFor(object.Pos(), false).Filename)
	return slices.ContainsFunc(pkg.unparsed, func(each Unparsed) bool { return each.File == file })
}

// unknownEmbeddedIn are the embedded fields with a type that is not known, of a type and of those that it embeds, each with how
// many structs are around it.
func unknownEmbeddedIn(of types.Type) iter.Seq2[*types.Var, int] {
	return func(yield func(*types.Var, int) bool) {
		seen := map[types.Type]bool{}
		depth := 0
		for level := []types.Type{of}; len(level) > 0; depth++ {
			var next []types.Type
			for _, each := range level {
				structure := structOf(each)
				if structure == nil || seen[each] {
					continue
				}
				seen[each] = true
				for field := range structure.Fields() {
					switch {
					case !field.Embedded():
					case !isUnknown(field.Type()):
						next = append(next, field.Type())
					case !yield(field, depth+1):
						return
					}
				}
			}
			level = next
		}
	}
}

// enter keeps the types that a variable or a field is made of, and gives its type.
func (t *through) enter(object *types.Var) types.Type {
	if pkg := t.otherPackageOf(object); pkg != nil {
		t.way = append(t.way, declared{pkg, object})
		t.keep(object.Type(), t.last(), false)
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
	if t.isExplainedBy(by) {
		return
	}
	for _, each := range slices.Backward(t.way) {
		if t.isExplainedBy(each) {
			return
		}
	}
	t.isUntold, t.isUnnamed = t.isUntold || t.lacksSome, true
}

// isExplainedBy keeps what the text of a declaration names that was not found, or that of what a variable is set from, and says
// whether there was any.
func (t *through) isExplainedBy(by declared) bool {
	object := origin(by.object)
	if isExplained, isKnown := t.explained[object]; isKnown || by.pkg == nil {
		return isExplained
	}
	why := by.pkg.reasons[object.Pos()]
	isExplained := !why.isEmpty()
	t.explained[object] = isExplained // while it is looked at, for one that leads to itself
	t.found = append(t.found, why.lost...)
	t.isUntold = t.isUntold || why.isUntold || why.isInC || len(why.lost) > 0
	t.isUnnamed = t.isUnnamed || why.isUntold
	t.lacking = append(append(t.lacking, why.lost...), why.nowhere...)
	if by.pkg.isShortened(object) {
		t.isUntold, t.isUnnamed, isExplained = true, true, true
	}
	for _, each := range why.beside {
		t.keepBeside(each)
	}
	for _, each := range why.made {
		t.keep(each, by, false)
	}
	for _, each := range why.lacking {
		t.lacks(each, func(holder types.Object, pkg *unit, areAllKnown bool) bool {
			return t.mayGiveMore(holder, pkg, areAllKnown, by.pkg)
		})
	}
	if why.isUnfound || by.pkg.resting != nil && by.pkg.resting.rests(t.nameOf(object)) {
		t.restsOn(by)
		isExplained = true
	}
	if variable, ok := object.(*types.Var); ok {
		for _, giver := range t.givers[variable] {
			isExplained = t.isExplainedBy(declared{t.otherPackageOf(giver), giver}) || isExplained
		}
	}
	t.explained[object] = isExplained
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
	for _, given := range typesGivenBy(object) {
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
