package source

import (
	"go/ast"
	"go/token"
	"go/types"
	"path/filepath"

	"github.com/br-arruda/golang-coupling/internal/coupling"
)

// addReferences puts in the model what the source files of a package refer to in the others.
func (r *reader) addReferences(pkg *unit, files []syntax, info *types.Info) {
	for _, file := range files {
		if file.Generated {
			continue
		}
		in := &user{
			reader: r, pkg: pkg, file: r.fromRoot(file.Path), info: info,
			imports: r.importsOf(file.tree), used: map[string]bool{}, undeclared: map[string][]coupling.Reference{},
		}
		ast.PreorderStack(file.tree, nil, func(node ast.Node, around []ast.Node) bool {
			switch node := node.(type) {
			case *ast.Ident:
				in.addUse(node, around)
			case *ast.CompositeLit:
				in.addPositions(node)
			case *ast.SelectorExpr:
				in.addOutside(node, around)
			}
			return true
		})
		in.explain()
		in.addBareImports()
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
	pkg  *unit
	file string
	info *types.Info
	// imports are the packages that the file imports, and used the names of those of which it uses one.
	imports []*imported
	used    map[string]bool
	// undeclared are the references by each name, in front of another, that nothing declares.
	undeclared map[string][]coupling.Reference
}

// addUse adds the reference that a name makes.
func (u *user) addUse(name *ast.Ident, around []ast.Node) {
	object := u.info.Uses[name]
	if object == nil {
		object = u.skipped(name, around)
	}
	if target := u.otherPackageOf(object); target != nil {
		u.add(target.identity(), u.referenceAt(u.kindOf(object, placeOf(name, around)), u.nameOf(object), name.Pos()))
	}
}

// skipped is what a name of an imported package stands for where the check did not look, as in an assertion on a value whose
// type is not known; nil when it is no such name.
func (u *user) skipped(name *ast.Ident, around []ast.Node) types.Object {
	selector, ok := around[len(around)-1].(*ast.SelectorExpr)
	if !ok || selector.Sel != name {
		return nil
	}
	qualifier, ok := selector.X.(*ast.Ident)
	if !ok {
		return nil
	}
	imported, ok := u.meaningOf(qualifier).(*types.PkgName)
	if !ok {
		return nil
	}
	return imported.Imported().Scope().Lookup(name.Name)
}

// meaningOf is what a name stands for in its place, nil when nothing declares it.
func (u *user) meaningOf(name *ast.Ident) types.Object {
	if object := u.info.Uses[name]; object != nil {
		return object
	}
	scope := u.pkg.types.Scope().Innermost(name.Pos())
	if scope == nil {
		return nil // the check left the file out, as it is no longer of the package that was found
	}
	_, object := scope.LookupParent(name.Name, name.Pos())
	return object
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
			u.add(target.identity(), u.referenceAt(coupling.LiteralField, u.nameOf(field), value.Pos()))
		}
	}
}

// otherPackageOf is the package of the project that declares an object, nil when none does or when it is this one.
func (u *user) otherPackageOf(object types.Object) *unit {
	if object == nil || object.Pkg() == nil || object.Pkg() == u.pkg.types {
		return nil
	}
	return u.byPath[object.Pkg().Path()]
}

func (u *user) add(target coupling.Package, reference coupling.Reference) {
	u.project.AddReference(u.pkg.identity(), target, reference)
}

func (u *user) referenceAt(kind coupling.Kind, name string, at token.Pos) coupling.Reference {
	// The line is the one of this file, whatever a "//line" says.
	return coupling.Reference{Kind: kind, File: u.file, Line: u.positions.PositionFor(at, false).Line, Name: name}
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
