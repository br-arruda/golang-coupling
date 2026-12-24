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
	for spec := range typesDeclaredIn(checked.files) {
		written := checked.info.TypeOf(spec.Type)
		r.ownPartsOf(written, owner{spec.Name.Name, 1}, pkg)
		if name, ok := checked.info.Defs[spec.Name].(*types.TypeName); ok && !isWrittenOut(spec.Type) {
			r.definitions[name] = written
		}
	}
	scope := pkg.types.Scope()
	for _, name := range scope.Names() {
		object := scope.Lookup(name)
		r.ownPartsOfValue(object, pkg)
		for method := range methodsOf(object) {
			r.ownPartsOfValue(method, pkg)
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

// ownPartsOfValue is for a function, a method or a variable, and leaves the parts of a type as they are. Another package gets
// the type of a value that is not exported only through something else, which is then the owner.
func (r *reader) ownPartsOfValue(object types.Object, pkg *unit) {
	if object.Exported() {
		r.ownPartsOf(object.Type(), owner{r.nameOf(object), 1}, pkg)
	}
}

// ownPartsOf gives this owner to the fields and to the methods of the structs and of the interfaces with no name that make
// up the type, or that are the type. Each of these parts owns those of its own type, at every depth.
func (r *reader) ownPartsOf(of types.Type, by owner, pkg *unit) {
	switch of := types.Unalias(of).(type) {
	case *types.Struct:
		for field := range of.Fields() {
			r.ownPart(field, by, pkg)
		}
	case *types.Interface:
		for method := range of.ExplicitMethods() {
			r.ownPart(method, by, pkg)
		}
		for embedded := range of.EmbeddedTypes() {
			r.ownPartsOf(embedded, by, pkg)
		}
	case *types.Signature:
		r.ownPartsOf(of.Params(), by, pkg)
		r.ownPartsOf(of.Results(), by, pkg)
	case *types.Tuple:
		for each := range of.Variables() {
			r.ownPartsOf(each.Type(), by, pkg)
		}
	case *types.Named: // its own parts are of its declaration, and not those of what it is made for
		for argument := range of.TypeArgs().Types() {
			r.ownPartsOf(argument, by, pkg)
		}
	case *types.Map:
		r.ownPartsOf(of.Key(), by, pkg)
		r.ownPartsOf(of.Elem(), by, pkg)
	case interface{ Elem() types.Type }: // a pointer, a slice, an array or a channel
		r.ownPartsOf(of.Elem(), by, pkg)
	}
}

// ownPart gives an owner to a part that has none, and to the parts of its own type.
func (r *reader) ownPart(part types.Object, by owner, pkg *unit) {
	if part.Pkg() == pkg.types {
		declared := origin(part)
		if _, isOwned := r.owners[declared]; !isOwned {
			r.owners[declared] = by
			pkg.parts = append(pkg.parts, declared)
		}
		by = owner{r.nameOf(part), r.owners[declared].depth + 1}
	}
	if part.Exported() {
		r.ownPartsOf(part.Type(), by, pkg)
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
