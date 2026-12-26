package source

import (
	"go/ast"
	"go/token"
	"go/types"
	"iter"
)

// owner is what holds a field, or a method of an interface: the top-level declaration, or a part of it that holds a struct
// or an interface with no name.
type owner struct {
	name string
	// depth is how deep in the top-level declaration what it holds is: 1 for the parts of that declaration itself.
	depth uint8
}

// nameOwners keeps the owner of each part that another package may name, which the types of Go do not tell. A package may
// give the same struct with no name in more than one place, so the declaration of a type comes before what has only a
// value of it.
func (r *reader) nameOwners(pkg *unit, checked checked) {
	pkg.parts = nil
	own := &parts{reader: r, pkg: pkg, seen: map[types.Type]bool{}}
	for spec := range typesDeclaredIn(checked.files) {
		name, isName := checked.info.Defs[spec.Name].(*types.TypeName)
		written := checked.info.TypeOf(spec.Type)
		if isName && pkg.shortened[spec] {
			written = name.Type().Underlying() // the check had another expression in the place of this one
		}
		own.ownPartsOf(written, owner{spec.Name.Name, 1})
		if isName && !isWrittenOut(spec.Type) {
			r.definitions[name] = written
		}
	}
	scope := pkg.types.Scope()
	for _, name := range scope.Names() {
		object := scope.Lookup(name)
		own.ownPartsOfValue(object)
		for method := range methodsOf(object) {
			own.ownPartsOfValue(method)
		}
	}
}

// isWrittenOut says whether a type is a struct or an interface with all of its members in the declaration.
func isWrittenOut(written ast.Expr) bool {
	switch ast.Unparen(written).(type) {
	case *ast.StructType, *ast.InterfaceType:
		return true
	default:
		return false
	}
}

// methodsOf are those that the files give to a type that an object declares, none for any other object.
func methodsOf(object types.Object) iter.Seq[*types.Func] {
	if named, ok := object.Type().(*types.Named); ok && named.Obj() == object {
		return named.Methods()
	}
	return func(func(*types.Func) bool) {}
}

func typesDeclaredIn(files []syntax) iter.Seq[*ast.TypeSpec] {
	return func(yield func(*ast.TypeSpec) bool) {
		for _, file := range files {
			for spec := range typeSpecsOf(file.tree) {
				if !yield(spec) {
					return
				}
			}
		}
	}
}

// typeSpecsOf are the types at the top of a file.
func typeSpecsOf(file *ast.File) iter.Seq[*ast.TypeSpec] {
	return func(yield func(*ast.TypeSpec) bool) {
		for _, declaration := range file.Decls {
			group, ok := declaration.(*ast.GenDecl)
			if !ok || group.Tok != token.TYPE {
				continue
			}
			for _, each := range group.Specs {
				if spec, ok := each.(*ast.TypeSpec); ok && !yield(spec) {
					return
				}
			}
		}
	}
}

// parts gives an owner to the parts of a package. A type is looked at once: after that all of its parts have one, and a type that is
// written with aliases may be in another as many times as two to the number of them.
type parts struct {
	*reader
	pkg  *unit
	seen map[types.Type]bool
}

// ownPartsOfValue is for a function, a method or a variable, and leaves the parts of a type as they are. Another package gets
// the type of a value that is not exported only through something else, which is then the owner.
func (p *parts) ownPartsOfValue(object types.Object) {
	if object.Exported() {
		p.ownPartsOf(object.Type(), owner{p.nameOf(object), 1})
	}
}

// ownPartsOf gives this owner to the fields and to the methods of the structs and of the interfaces with no name that make
// up the type, or that are the type. Each of these parts owns those of its own type, at every depth.
func (p *parts) ownPartsOf(of types.Type, by owner) {
	of = types.Unalias(of)
	if p.seen[of] {
		return
	}
	p.seen[of] = true
	switch of := of.(type) {
	case *types.Struct:
		for field := range of.Fields() {
			p.ownPart(field, by)
		}
	case *types.Interface:
		for method := range of.ExplicitMethods() {
			p.ownPart(method, by)
		}
		for embedded := range of.EmbeddedTypes() {
			p.ownPartsOf(embedded, by)
		}
	case *types.Signature:
		p.ownPartsOf(of.Params(), by)
		p.ownPartsOf(of.Results(), by)
	case *types.Tuple:
		for each := range of.Variables() {
			p.ownPartsOf(each.Type(), by)
		}
	case *types.Named: // its own parts are of its declaration, and not those of what it is made for
		for argument := range of.TypeArgs().Types() {
			p.ownPartsOf(argument, by)
		}
	case *types.Map:
		p.ownPartsOf(of.Key(), by)
		p.ownPartsOf(of.Elem(), by)
	case interface{ Elem() types.Type }: // a pointer, a slice, an array or a channel
		p.ownPartsOf(of.Elem(), by)
	}
}

// ownPart gives an owner to a part that has none, and to the parts of its own type.
func (p *parts) ownPart(part types.Object, by owner) {
	if part.Pkg() == p.pkg.types {
		declared := origin(part)
		if _, isOwned := p.owners[declared]; !isOwned {
			p.owners[declared] = by
			p.pkg.parts = append(p.pkg.parts, declared)
		}
		by = owner{p.nameOf(part), p.owners[declared].depth + 1}
	}
	if part.Exported() {
		p.ownPartsOf(part.Type(), by)
	}
}

// origin is the field or the method as it is declared, for one of a generic type that is made for some others.
func origin(object types.Object) types.Object {
	switch object := object.(type) {
	case *types.Var:
		return object.Origin()
	case *types.Func:
		return object.Origin()
	default:
		return object
	}
}

// nameOf is the name of an object in its package, with the one of its owner in front when it is a part, and the one of its
// type when it is a method of one.
func (r *reader) nameOf(object types.Object) string {
	owner := r.owners[origin(object)].name
	if method, ok := object.(*types.Func); ok && owner == "" {
		if receiver := method.Signature().Recv(); receiver != nil {
			owner = typeName(receiver.Type())
		}
	}
	if owner == "" {
		return object.Name()
	}
	key := member{owner, object.Name()}
	if r.members[key] == "" {
		r.members[key] = owner + "." + object.Name()
	}
	return r.members[key]
}

// member is a field or a method of a type, by the names of the two.
type member struct{ owner, name string }

// typeName is the name of a type, or of what it points to, empty when it has none.
func typeName(of types.Type) string {
	if pointer, ok := types.Unalias(of).(*types.Pointer); ok {
		of = pointer.Elem()
	}
	if named, ok := types.Unalias(of).(*types.Named); ok {
		return named.Obj().Name()
	}
	return ""
}
