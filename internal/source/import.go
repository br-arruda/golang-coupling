package source

import (
	"go/ast"
	"go/types"
	"path"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/br-arruda/golang-coupling/internal/coupling"
)

// cgo is what a file imports to use C, and is no package.
const cgo = "C"

// blank is the name of an import that is only for its effect.
const blank = "_"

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
// nothing declares what is in front, the name waits until the whole file is read. A name that a package of the project
// lacks may be declared in what was not read of it, and is counted.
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
	pkg, ok := meaning.(*types.PkgName)
	if !ok || pkg.Imported().Path() == cgo {
		return
	}
	switch importPath := pkg.Imported().Path(); {
	case u.byPath[importPath] == nil:
		u.used[qualifier.Name] = true
		u.add(u.target(importPath), reference)
	case pkg.Imported().Scope().Lookup(selector.Sel.Name) != nil:
		u.used[qualifier.Name] = true // addUse adds the reference
	default:
		u.lacking[importPath] = true
		if !u.isTrusted(importPath, u.pkg) { // of any other package it is a mistake of the code
			u.missing[importPath+"."+selector.Sel.Name] = true
			u.byPath[importPath].unfound[selector.Sel.Name] = true
			u.lose(selector.Sel, importPath, around)
			u.addWriteOf(qualifier.Name, importPath, reference)
		}
	}
}

// lose keeps a name of another package that was not found for each variable, field or type that is declared with it.
func (u *user) lose(name *ast.Ident, importPath string, around []ast.Node) {
	declared := []*ast.Ident{name} // of a field that is embedded, whose name it is
	lost := coupling.WrittenType{Package: u.target(importPath), Name: name.Name}
	for _, node := range slices.Backward(around) {
		if names, ok := declaredWith(node); ok {
			declared = append(declared, names...)
			if !isWrittenAsType(name, around, node) {
				lost.Gives = coupling.GivingUnfound
			}
			break
		}
	}
	for _, each := range declared {
		u.pkg.lost[each.Pos()] = append(u.pkg.lost[each.Pos()], lost)
	}
}

// isWrittenAsType says whether a name can only be one of a type where it is, in what a node declares: anywhere but in a value,
// and there only as the type of what is written out.
func isWrittenAsType(name *ast.Ident, around []ast.Node, declaring ast.Node) bool {
	spec, ok := declaring.(*ast.ValueSpec)
	if !ok || spec.Type != nil && isWrittenIn(name, spec.Type) {
		return true
	}
	return slices.ContainsFunc(around, func(node ast.Node) bool {
		literal, ok := node.(*ast.CompositeLit)
		return ok && literal.Type != nil && isWrittenIn(name, literal.Type)
	})
}

func isWrittenIn(name *ast.Ident, node ast.Node) bool {
	return node.Pos() <= name.Pos() && name.Pos() < node.End()
}

// declaredWith are the names that a node declares with the type or the value that it has, false when it declares none.
func declaredWith(node ast.Node) (names []*ast.Ident, ok bool) {
	switch node := node.(type) {
	case *ast.Field:
		return node.Names, true
	case *ast.ValueSpec:
		return node.Names, true
	case *ast.TypeSpec:
		return []*ast.Ident{node.Name}, true
	default:
		return nil, false
	}
}

// addWriteOf adds the reference to a name that was not found when it is a write: Go lets a file write nothing of another
// package but a variable, so where it is written tells what it is.
func (u *user) addWriteOf(qualifier, importPath string, reference coupling.Reference) {
	if reference.Kind == coupling.VariableWrite {
		u.used[qualifier] = true
		u.add(u.target(importPath), reference)
	}
}

// explain ties each name that nothing declares to the import that it comes from: the one whose path gives that name or, for
// those left, the only one with the name as a part of its path or, for the last name, the only import that is left. A name
// that is of no certain import stays untied.
func (u *user) explain() {
	for name := range u.undeclared {
		if giving := u.unexplained(func(path string) bool { return name == nameByPath(path) }); len(giving) == 1 {
			u.attribute(name, giving[0])
		}
	}
	for tied := true; tied; {
		tied = u.explainByParts()
	}
	left := u.unexplained(func(string) bool { return true })
	if len(u.undeclared) == 1 && len(left) == 1 {
		for name := range u.undeclared {
			u.attribute(name, left[0])
		}
	}
	if len(left) > 0 && len(u.undeclared) > 0 {
		u.pkg.untied = append(u.pkg.untied, Untied{File: u.file, Names: len(u.undeclared)})
	}
}

// explainByParts ties the names that are a part of the path of only one import, and says whether there was any. Two names
// that are of the same import are both left, as it has only one. A name that is tied leaves fewer imports for the others.
func (u *user) explainByParts() bool {
	names := map[*imported][]string{}
	for name := range u.undeclared {
		if having := u.unexplained(func(path string) bool { return slices.Contains(partsOfPath(path), name) }); len(having) == 1 {
			names[having[0]] = append(names[having[0]], name)
		}
	}
	tied := false
	for each, candidates := range names {
		if len(candidates) == 1 {
			u.attribute(candidates[0], each)
			tied = true
		}
	}
	return tied
}

// unexplained are the imports whose name is not known, among those whose path fits.
func (u *user) unexplained(fits func(path string) bool) []*imported {
	var found []*imported
	for _, each := range u.imports {
		if each.name == "" && fits(each.path) {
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

// addBareImports adds the imports to which no reference of the file could be tied. Go refuses an import of which nothing is
// used, so the package is used, and nothing says how but for one that is only for its effect or whose names were not found.
func (u *user) addBareImports() {
	for _, each := range u.imports {
		if u.isBare(each) {
			reference := u.referenceAt(coupling.BareImport, "", each.at.Pos())
			reference.ForEffect = each.name == blank
			u.add(u.target(each.path), reference)
			if pkg := u.byPath[each.path]; pkg != nil && each.name != blank && !u.lacking[each.path] {
				pkg.unknown++
			}
		}
	}
}

func (u *user) countMissing() {
	if len(u.missing) > 0 {
		u.pkg.missing = append(u.pkg.missing, Untied{File: u.file, Names: len(u.missing)})
	}
}

func (u *user) isBare(each *imported) bool {
	switch each.name {
	case dot:
		return !u.dotted[each.path]
	case "":
		return true // whether or not one of the names that are tied to no import is of this one
	default:
		return !u.used[each.name]
	}
}

var version = regexp.MustCompile(`(/|\.)v[0-9]+$`)

// nameByPath is the name that a package most likely declares: the end of its import path, without its major version.
func nameByPath(importPath string) string {
	return path.Base(version.ReplaceAllString(importPath, ""))
}

// partsOfPath are the elements of an import path, without its major version, and the parts of each between "-", "." and "_".
func partsOfPath(importPath string) []string {
	elements := strings.Split(version.ReplaceAllString(importPath, ""), "/")
	parts := slices.Clone(elements)
	for _, element := range elements {
		parts = append(parts, strings.FieldsFunc(element, func(r rune) bool { return strings.ContainsRune("-._", r) })...)
	}
	return parts
}
