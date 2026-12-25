package source

import (
	"go/ast"
	"go/token"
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

// typesOfC are those that cgo gives to every file. What declares any other name of C is a comment, or a file that is not read, and
// may be of the project.
var typesOfC = []string{
	"char", "schar", "uchar", "short", "ushort", "int", "uint", "long", "ulong", "longlong", "ulonglong", "float", "double", "complexfloat",
	"complexdouble", "size_t", "int8_t", "uint8_t", "int16_t", "uint16_t", "int32_t", "uint32_t", "int64_t", "uint64_t", "intptr_t", "uintptr_t",
	"CString", "CBytes", "GoString", "GoStringN", "GoBytes", "malloc",
}

// blank is the name of an import that is only for its effect.
const blank = "_"

// imported is an import of a file.
type imported struct {
	// path is what stands for the package, and written what the file has for it.
	path, written string
	at            *ast.ImportSpec
	// name is the one by which the file uses the package, empty when only the package tells it and it was not read.
	name string
}

// importsOf are the packages that a file of this one imports.
func (r *reader) importsOf(tree *ast.File, by *unit) []*imported {
	var imports []*imported
	for _, spec := range tree.Imports {
		if written, err := strconv.Unquote(spec.Path.Value); err == nil && written != cgo {
			importPath := r.resolve(by.Module, written)
			imports = append(imports, &imported{path: importPath, written: written, at: spec, name: r.nameOfImport(spec, importPath)})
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

// nameUse is a use of a name of a package that is not known yet: the reference that it makes, and what is declared with it.
type nameUse struct {
	reference coupling.Reference
	of        declaredWith
	// embedding are the types that are an interface with this name in it.
	embedding []token.Pos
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
	of := declaredWithName(selector.Sel, around)
	meaning := u.meaningOf(qualifier, around)
	if meaning == nil || meaning.Parent() == types.Universe {
		u.undeclared[qualifier.Name] = append(u.undeclared[qualifier.Name], nameUse{reference, of, interfacesAround(around)})
		return
	}
	pkg, ok := meaning.(*types.PkgName)
	if !ok {
		return
	}
	if pkg.Imported().Path() == cgo {
		isOfC := slices.Contains(typesOfC, selector.Sel.Name)
		u.explainBy(of, reason{isOutside: isOfC, isUntold: !isOfC})
		return
	}
	switch importPath := pkg.Imported().Path(); {
	case u.byPath[importPath] == nil:
		u.used[qualifier.Name] = true
		u.add(u.target(importPath), reference)
		u.explainByImport(of, importPath, reference.Name)
		if u.unreadFor(u.pkg, importPath) != nil {
			u.keepWithLost(u.target(importPath), selector.Sel, around)
		}
	case pkg.Imported().Scope().Lookup(selector.Sel.Name) != nil:
		u.used[qualifier.Name] = true // addUse adds the reference
	default:
		u.lacking[importPath] = true
		u.explainByImport(of, importPath, reference.Name)
		u.keepWithLost(u.target(importPath), selector.Sel, around)
		if !u.isTrusted(importPath, u.pkg) && !u.isGenerated { // of any other package it is a mistake of the code
			u.missing[importPath+"."+selector.Sel.Name] = true
			u.byPath[importPath].unfound[selector.Sel.Name] = true
			u.addWriteOf(qualifier.Name, importPath, reference)
		}
	}
}

// keepWithLost keeps where something is declared with a name that was not found in this package of the project. An interface that another
// one embeds has no declaration there, so it is of the type that has it.
func (u *user) keepWithLost(of coupling.Package, name *ast.Ident, around []ast.Node) {
	for _, at := range slices.Concat(declaredWithName(name, around).at, interfacesAround(around)) {
		u.withLost[at] = append(u.withLost[at], coupling.WrittenType{Package: of, Name: name.Name})
	}
}

// interfacesAround are where the types are declared that are an interface and that hold this place.
func interfacesAround(around []ast.Node) []token.Pos {
	var at []token.Pos
	for i, node := range around[:len(around)-1] {
		if spec, isType := node.(*ast.TypeSpec); isType {
			if _, isInterface := around[i+1].(*ast.InterfaceType); isInterface {
				at = append(at, spec.Name.Pos())
			}
		}
	}
	return at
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
		if giving := u.unexplained(func(each *imported) bool { return name == nameByPath(each.written) }); len(giving) == 1 {
			u.attribute(name, giving[0])
		}
	}
	for tied := true; tied; {
		tied = u.explainByParts()
	}
	left := u.unexplained(anyImport)
	if len(u.undeclared) == 1 && len(left) == 1 {
		for name := range u.undeclared {
			u.attribute(name, left[0])
		}
	}
	for _, uses := range u.undeclared {
		u.explainByAny(uses, left)
	}
	if len(left) > 0 && len(u.undeclared) > 0 && !u.isGenerated {
		u.pkg.untied = append(u.pkg.untied, Untied{File: u.file, Names: len(u.undeclared)})
	}
}

// explainByParts ties the names that are a part of the path of only one import, and says whether there was any. Two names
// that are of the same import are both left, as it has only one. A name that is tied leaves fewer imports for the others.
func (u *user) explainByParts() bool {
	names := map[*imported][]string{}
	for name := range u.undeclared {
		if having := u.unexplained(func(each *imported) bool { return slices.Contains(partsOfPath(each.written), name) }); len(having) == 1 {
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

func anyImport(*imported) bool { return true }

// unexplained are the imports whose name is not known, among those that fit.
func (u *user) unexplained(fits func(*imported) bool) []*imported {
	var found []*imported
	for _, each := range u.imports {
		if each.name == "" && fits(each) {
			found = append(found, each)
		}
	}
	return found
}

func (u *user) attribute(name string, to *imported) {
	for _, each := range u.undeclared[name] {
		u.add(u.target(to.path), each.reference)
		u.explainByImport(each.of, to.path, each.reference.Name)
		if u.unreadFor(u.pkg, to.path) != nil {
			for _, at := range each.embedding {
				u.withLost[at] = append(u.withLost[at], coupling.WrittenType{Package: u.target(to.path), Name: each.reference.Name})
			}
		}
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
