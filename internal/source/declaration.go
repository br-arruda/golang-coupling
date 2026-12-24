package source

import (
	"go/ast"
	"go/types"
	"slices"
	"strings"

	"github.com/br-arruda/golang-coupling/internal/coupling"
)

// enter keeps the top-level declaration that holds what comes next in the walk of a file: a function, a type, or a variable
// or a constant with its value.
func (u *user) enter(node ast.Node, around []ast.Node) {
	switch len(around) {
	case 1:
		if function, ok := node.(*ast.FuncDecl); ok {
			u.within = u.nameOfFunction(function)
		}
	case 2:
		if spec, ok := node.(*ast.TypeSpec); ok {
			u.within = spec.Name.Name
		}
	case 3:
		if spec, ok := around[2].(*ast.ValueSpec); ok {
			u.within = namesFor(node, spec)
		}
	}
}

func (u *user) nameOfFunction(function *ast.FuncDecl) string {
	if declared, ok := u.info.Defs[function.Name].(*types.Func); ok {
		return u.nameOf(declared)
	}
	return function.Name.Name
}

// namesFor are the variables or the constants that a part of their declaration is for: one for its own value, and all of
// them for their type or for a value that they share.
func namesFor(part ast.Node, spec *ast.ValueSpec) string {
	at := slices.IndexFunc(spec.Values, func(value ast.Expr) bool { return value == part })
	if at >= 0 && len(spec.Values) == len(spec.Names) {
		return spec.Names[at].Name
	}
	names := make([]string, len(spec.Names))
	for i, each := range spec.Names {
		names[i] = each.Name
	}
	return strings.Join(names, ", ")
}

// reach keeps a name that a linkname of this package ties, unless the package that declares it is this one.
func (u *user) reach(importPath, name string) {
	if importPath != u.pkg.ImportPath {
		u.linked[importPath] = append(u.linked[importPath], name)
	}
}

// declare puts in the model what a package declares and another can name: what is exported, whatever its type is, because a
// value of a type that is not may be in the hands of another package, and what a linkname reaches.
func (r *reader) declare(pkg *unit) {
	of := &declarer{reader: r, pkg: pkg, files: map[string]fileOfDeclarations{}}
	for _, file := range pkg.Files {
		of.files[file.Path] = fileOfDeclarations{r.fromRoot(file.Path), file.Generated}
	}
	scope := pkg.types.Scope()
	for _, name := range scope.Names() {
		object := scope.Lookup(name)
		of.add(object, false)
		if _, ok := object.(*types.TypeName); ok {
			of.addMembers(object)
		}
	}
	r.project.Declare(pkg.identity(), of.found)
}

// declarer gathers what a package declares.
type declarer struct {
	*reader
	pkg   *unit
	files map[string]fileOfDeclarations
	found []coupling.Declaration
}

// fileOfDeclarations is a file as the model names it.
type fileOfDeclarations struct {
	path      string
	generated bool
}

// addMembers adds the methods and the fields that the declaration of a type gives it.
func (d *declarer) addMembers(of types.Object) {
	if named, ok := of.Type().(*types.Named); ok {
		for method := range named.Methods() {
			d.addMember(of, method, false)
		}
	}
	switch shape := of.Type().Underlying().(type) {
	case *types.Struct:
		for field := range shape.Fields() {
			d.addMember(of, field, true)
		}
	case *types.Interface:
		for method := range shape.ExplicitMethods() {
			d.addMember(of, method, true)
		}
	}
}

// addMember adds a member of a type, unless the type has it from the declaration of another.
func (d *declarer) addMember(of, member types.Object, isPart bool) {
	if member.Pkg() == of.Pkg() && d.nameOf(member) == of.Name()+"."+member.Name() {
		d.add(member, isPart)
	}
}

func (d *declarer) add(object types.Object, isPart bool) {
	name := d.nameOf(object)
	if !object.Exported() && !slices.Contains(d.linked[d.pkg.ImportPath], name) {
		return
	}
	at := d.positions.PositionFor(object.Pos(), false)
	file := d.files[at.Filename]
	d.found = append(d.found, coupling.Declaration{
		Name: name, Kind: declarationKind(object), File: file.path, Line: at.Line, IsPart: isPart, Generated: file.generated,
	})
}

func declarationKind(object types.Object) coupling.DeclarationKind {
	switch object := object.(type) {
	case *types.Const:
		return coupling.ConstantDeclaration
	case *types.Var:
		if object.IsField() {
			return coupling.FieldDeclaration
		}
		return coupling.VariableDeclaration
	case *types.Func:
		if object.Signature().Recv() != nil {
			return coupling.MethodDeclaration
		}
		return coupling.FunctionDeclaration
	default:
		return coupling.TypeDeclaration
	}
}
