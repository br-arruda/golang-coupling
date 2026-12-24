package source

import (
	"go/ast"
	"go/token"
	"go/types"
	"path/filepath"

	"github.com/br-arruda/golang-coupling/internal/coupling"
)

// addReferences puts in the model what the source files of a package refer to in the others.
func (r *reader) addReferences(pkg *reading, files []syntax, info *types.Info) {
	for _, file := range files {
		if file.Generated {
			continue
		}
		in := &user{reader: r, pkg: pkg, file: r.fromRoot(file.Path), info: info}
		ast.PreorderStack(file.tree, nil, func(node ast.Node, around []ast.Node) bool {
			switch node := node.(type) {
			case *ast.Ident:
				in.addUse(node, around)
			case *ast.CompositeLit:
				in.addPositions(node)
			}
			return true
		})
	}
}

// fromRoot is the path of a file from the analyzed directory, with "/".
func (r *reader) fromRoot(file string) string {
	if relative, err := filepath.Rel(r.root, file); err == nil {
		file = relative
	}
	return filepath.ToSlash(file)
}

// user is a source file that refers to other packages.
type user struct {
	*reader
	pkg  *reading
	file string
	info *types.Info
}

// addUse adds the reference that a name makes.
func (u *user) addUse(name *ast.Ident, around []ast.Node) {
	object := u.info.Uses[name]
	if target := u.otherPackageOf(object); target != nil {
		u.add(target, u.kindOf(object, placeOf(name, around)), object, name.Pos())
	}
}

// addPositions adds the references of a struct literal that gives its fields by their position.
func (u *user) addPositions(literal *ast.CompositeLit) {
	structure := structOf(u.info.TypeOf(literal))
	if structure == nil {
		return
	}
	for i, value := range literal.Elts {
		if _, keyed := value.(*ast.KeyValueExpr); keyed || i >= structure.NumFields() {
			return
		}
		field := structure.Field(i)
		if target := u.otherPackageOf(field); target != nil {
			u.add(target, coupling.LiteralField, field, value.Pos())
		}
	}
}

// otherPackageOf is the package of the project that declares an object, nil when none does or when it is this one.
func (u *user) otherPackageOf(object types.Object) *reading {
	if object == nil || object.Pkg() == nil || object.Pkg() == u.pkg.types {
		return nil
	}
	return u.byPath[object.Pkg().Path()]
}

func (u *user) add(target *reading, kind coupling.Kind, object types.Object, at token.Pos) {
	u.project.AddReference(u.pkg.identity(), target.identity(), coupling.Reference{
		Kind: kind,
		File: u.file,
		Line: u.positions.PositionFor(at, false).Line, // the line of this file, whatever a "//line" says
		Name: u.nameOf(object),
	})
}

// nameOf is the name of an object in its package, with the name of its type when it is a field or a method of one.
func (r *reader) nameOf(object types.Object) string {
	owner := ""
	switch object := object.(type) {
	case *types.Var:
		owner = r.owners[object.Origin()]
	case *types.Func:
		if receiver := object.Signature().Recv(); receiver != nil {
			owner = typeName(receiver.Type())
		}
	}
	if owner == "" {
		return object.Name()
	}
	return owner + "." + object.Name()
}

// structOf is the struct that a type is, or points to, nil when it is another.
func structOf(of types.Type) *types.Struct {
	if of == nil {
		return nil
	}
	if pointer, ok := of.Underlying().(*types.Pointer); ok {
		of = pointer.Elem()
	}
	structure, _ := of.Underlying().(*types.Struct)
	return structure
}

// typeName is the name of a type, or of what it points to, empty when it has none.
func typeName(of types.Type) string {
	if pointer, ok := of.(*types.Pointer); ok {
		of = pointer.Elem()
	}
	if named, ok := of.(*types.Named); ok {
		return named.Obj().Name()
	}
	return ""
}
