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
		in := &user{reader: r, pkg: pkg, file: r.nameOf(file.Path), info: info}
		ast.PreorderStack(file.tree, nil, func(node ast.Node, around []ast.Node) bool {
			if name, ok := node.(*ast.Ident); ok {
				in.addUse(name, around)
			}
			return true
		})
	}
}

// nameOf is the path of a file from the analyzed directory, with "/".
func (r *reader) nameOf(file string) string {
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

// addUse adds the reference that a name makes, when another package of the project declares what it names.
func (u *user) addUse(name *ast.Ident, around []ast.Node) {
	if object := u.info.Uses[name]; object != nil {
		u.add(object, u.kindOf(object, placeOf(name, around)), name.Pos())
	}
}

func (u *user) add(object types.Object, kind coupling.Kind, at token.Pos) {
	if object.Pkg() == nil {
		return // what Go itself declares
	}
	if target, ok := u.byPath[object.Pkg().Path()]; ok {
		u.project.AddReference(u.pkg.identity(), target.identity(), coupling.Reference{
			Kind: kind,
			File: u.file,
			Line: u.positions.PositionFor(at, false).Line, // the line of this file, whatever a "//line" says
			Name: declaredName(object),
		})
	}
}

// declaredName is the name of an object in its package, with the name of its type when it is a method of one.
func declaredName(object types.Object) string {
	if function, ok := object.(*types.Func); ok {
		if receiver := function.Signature().Recv(); receiver != nil {
			return qualified(typeName(receiver.Type()), function.Name())
		}
	}
	return object.Name()
}

func qualified(typeName, name string) string {
	if typeName == "" {
		return name
	}
	return typeName + "." + name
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
