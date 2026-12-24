package source

import (
	"go/ast"
	"go/types"
	"path"
	"regexp"
	"strconv"

	"github.com/br-arruda/golang-coupling/internal/coupling"
)

// cgo is what a file imports to use C, and is no package.
const cgo = "C"

// imported is an import of a file.
type imported struct {
	path string
	at   *ast.ImportSpec
	// name is the one by which the file uses the package, empty when only the package tells it and it was not read.
	name string
}

// importsOf are the packages that a file imports.
func (r *reader) importsOf(tree *ast.File) []*imported {
	var imports []*imported
	for _, spec := range tree.Imports {
		if importPath, err := strconv.Unquote(spec.Path.Value); err == nil && importPath != cgo {
			imports = append(imports, &imported{path: importPath, at: spec, name: r.nameOfImport(spec, importPath)})
		}
	}
	return imports
}

func (r *reader) nameOfImport(spec *ast.ImportSpec, importPath string) string {
	if spec.Name != nil {
		return spec.Name.Name
	}
	if pkg, ok := r.byPath[importPath]; ok {
		return pkg.Name
	}
	if importPath == types.Unsafe.Path() {
		return types.Unsafe.Name()
	}
	return ""
}

// target is the imported package as the model names it: one that was not read is of no module of the project.
func (r *reader) target(importPath string) coupling.Package {
	if pkg, ok := r.byPath[importPath]; ok {
		return pkg.identity()
	}
	return coupling.Package{ImportPath: importPath}
}

// addOutside adds the reference of a name of a package that was not read, which the package in front of it tells. When
// nothing declares what is in front, the name waits until the whole file is read.
func (u *user) addOutside(selector *ast.SelectorExpr, around []ast.Node) {
	qualifier, ok := selector.X.(*ast.Ident)
	if !ok {
		return
	}
	reference := u.referenceAt(u.outsideKind(place{selector, around}.withoutParentheses()), selector.Sel.Name, selector.Sel.Pos())
	meaning := u.meaningOf(qualifier, around)
	if meaning == nil || meaning.Parent() == types.Universe {
		u.undeclared[qualifier.Name] = append(u.undeclared[qualifier.Name], reference)
		return
	}
	if pkg, ok := meaning.(*types.PkgName); ok {
		u.used[qualifier.Name] = true
		if importPath := pkg.Imported().Path(); u.byPath[importPath] == nil && importPath != cgo {
			u.add(u.target(importPath), reference)
		}
	}
}

// explain gives each name that nothing declares to the import that it comes from: the one whose path gives that name or,
// for the last name, the only import that is left. A name that is of no certain import is left out.
func (u *user) explain() {
	for name := range u.undeclared {
		if candidates := u.unnamed(name); len(candidates) == 1 {
			u.attribute(name, candidates[0])
		}
	}
	left := u.unnamed("")
	if len(u.undeclared) != 1 || len(left) != 1 {
		return
	}
	for name := range u.undeclared {
		u.attribute(name, left[0])
	}
}

// unnamed are the imports whose name is not known: those whose path gives this one or, when it is empty, all.
func (u *user) unnamed(name string) []*imported {
	var found []*imported
	for _, each := range u.imports {
		if each.name == "" && (name == "" || name == nameByPath(each.path)) {
			found = append(found, each)
		}
	}
	return found
}

func (u *user) attribute(name string, to *imported) {
	for _, reference := range u.undeclared[name] {
		u.add(u.target(to.path), reference)
	}
	to.name = name
	u.used[name] = true
	delete(u.undeclared, name)
}

// addBareImports adds the imports of which the file uses no name.
func (u *user) addBareImports() {
	for _, each := range u.imports {
		if u.isBare(each) {
			u.add(u.target(each.path), u.referenceAt(coupling.BareImport, "", each.at.Pos()))
		}
	}
}

func (u *user) isBare(each *imported) bool {
	switch each.name {
	case ".":
		return false // its names stand alone, and Go refuses such an import when none is used
	case "":
		return len(u.undeclared) == 0 // otherwise one of them may be of this import
	default:
		return !u.used[each.name]
	}
}

var version = regexp.MustCompile(`(/|\.)v[0-9]+$`)

// nameByPath is the name that a package most likely declares: the end of its import path, without its major version.
func nameByPath(importPath string) string {
	return path.Base(version.ReplaceAllString(importPath, ""))
}
