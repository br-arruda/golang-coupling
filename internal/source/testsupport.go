package source

import (
	"cmp"
	"go/ast"
	"go/parser"
	"go/token"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
)

// testingPackage is the one of the standard library that only tests, and what helps them, have a use for.
const testingPackage = "testing"

// typesOfTests are its types that only what runs in a test is given.
var typesOfTests = []string{"T", "B", "F", "M", "TB", "PB"}

// setTestSupportApart takes from the packages those that are test support: each file of one that is no test has a declaration that
// takes a type of a test, and no code of the product imports it. They are then read as test files are, which is not at all but for
// the tests of a review. What is not known makes a package one of the product: a file of it that was left out or whose imports do
// not parse, and code of the project that was not read, as it may import any package. So does what the build says: a command, and
// what the product imports, is built with it whatever it imports. A package whose import path another one of the project has, as in two
// modules with one path, is none either, as an import of a third module may be of any of them. When there would be no package left, all
// are the product, as they are of a library for tests.
//
// It starts again from all the packages each time, as one that was taken since then may import one that was set apart.
func (d *Discovery) setTestSupportApart() {
	d.Packages, d.TestSupport, d.MayBeTestSupport, d.SharingPath = d.inOrder(slices.Concat(d.Packages, d.TestSupport)), nil, nil, nil
	lacksFiles := map[string]bool{}
	for _, each := range d.LeftOut {
		if each.Reason != TestFile {
			lacksFiles[filepath.Dir(each.Path)] = true
		}
	}
	support := map[string]bool{} // by directory
	for _, each := range d.Packages {
		if !lacksFiles[each.Dir] && each.helpsTests() {
			support[each.Dir] = true
		}
	}
	if len(support) == 0 {
		return
	}
	areKnown := d.keepWhatTheProductImports(support)
	if len(support) == len(d.Packages) {
		return
	}
	if d.SharingPath = d.sharingPath(support); len(d.SharingPath) > 0 {
		for _, each := range d.SharingPath {
			delete(support, each.Dir)
		}
		d.keepWhatTheProductImports(support)
	}
	var found []Package
	isSupport := func(each Package) bool { return support[each.Dir] }
	for _, each := range d.Packages {
		if isSupport(each) {
			found = append(found, each)
		}
	}
	if !areKnown || d.lacksCode() {
		d.MayBeTestSupport = found
		return
	}
	d.TestSupport, d.Packages = found, slices.DeleteFunc(d.Packages, isSupport)
}

// sharingPath are those of these packages, given by directory, whose import path another package of the project has.
func (d *Discovery) sharingPath(support map[string]bool) []Package {
	with := map[string]int{}
	for _, each := range d.Packages {
		with[each.Written()]++
	}
	return slices.DeleteFunc(slices.Clone(d.Packages), func(each Package) bool { return !support[each.Dir] || with[each.Written()] == 1 })
}

// lacksCode says whether the project has code that was not found or that is outside the analyzed directory, whose imports nobody knows.
func (d *Discovery) lacksCode() bool {
	return d.Partial || d.IndexNotRead || d.lacksPackages || len(d.Closed) > 0 || len(d.ModulesOutside()) > 0 ||
		slices.ContainsFunc(d.Submodules, func(each Submodule) bool { return each.IsUsed })
}

// KeepAsProduct says whether a reading that set test support apart has to be made again without any, as it lacks this code of the
// project, which may import what is test support. What the build takes from outside does not.
func (d *Discovery) KeepAsProduct(lacking []Unread) bool {
	if len(d.TestSupport) == 0 || !slices.ContainsFunc(lacking, func(each Unread) bool { return each.Why != Published }) {
		return false
	}
	d.lacksPackages = true
	return true
}

// inOrder sorts the packages as their directories are.
func (d *Discovery) inOrder(packages []Package) []Package {
	places := map[string]int{}
	for at, each := range d.directories {
		places[each.path] = at
	}
	slices.SortStableFunc(packages, func(a, b Package) int { return cmp.Compare(places[a.Dir], places[b.Dir]) })
	return packages
}

// helpsTests says whether each file of the package does.
func (p Package) helpsTests() bool {
	return p.Name != "main" && !slices.ContainsFunc(p.Files, func(file File) bool { return !helpsTests(file.Path) })
}

// helpsTests says whether a declaration of a file takes a type of a test: a function by a parameter or a result, and a type by a
// field or by the functions that it names. Code of the product may import "testing" to ask whether a test runs, and a variable
// of such a type is there for nothing. By a dot nobody tells here of which package a name is.
func helpsTests(file string) bool {
	imports, err := importsIn(file)
	if err != nil {
		return false
	}
	var names []string // by which the file has the package
	for _, each := range imports {
		switch {
		case pathIn(each) != testingPackage:
		case each.Name == nil:
			names = append(names, testingPackage)
		default:
			names = append(names, each.Name.Name)
		}
	}
	if len(names) == 0 {
		return false
	}
	tree, _ := parser.ParseFile(token.NewFileSet(), file, nil, parser.SkipObjectResolution) // up to an error there may be enough
	return tree != nil && slices.ContainsFunc(tree.Decls, func(each ast.Decl) bool { return takesATest(each, names) })
}

// takesATest says so of a declaration in a file that has the package testing by these names.
func takesATest(declaration ast.Decl, names []string) bool {
	hasOne := func(typed ast.Node) bool {
		found := false
		ast.Inspect(typed, func(node ast.Node) bool {
			if selector, ok := node.(*ast.SelectorExpr); ok {
				qualifier, isName := selector.X.(*ast.Ident)
				found = found || isName && slices.Contains(names, qualifier.Name) && slices.Contains(typesOfTests, selector.Sel.Name)
			}
			return !found
		})
		return found
	}
	switch declaration := declaration.(type) {
	case *ast.FuncDecl:
		return hasOne(declaration.Type)
	case *ast.GenDecl:
		return slices.ContainsFunc(declaration.Specs, func(each ast.Spec) bool {
			spec, isType := each.(*ast.TypeSpec)
			found := false
			if isType {
				ast.Inspect(spec.Type, func(node ast.Node) bool {
					if field, isField := node.(*ast.Field); isField {
						found = found || hasOne(field.Type)
					}
					return !found
				})
			}
			return found
		})
	}
	return false
}

// keepWhatTheProductImports takes out of these packages, given by directory, the ones that a file of the project outside of them
// imports, also one that was left out, and then those that these import. Of several with one import path all are taken out, as nothing
// tells which one is imported. It says whether the imports of each such file are known.
func (d *Discovery) keepWhatTheProductImports(support map[string]bool) (areKnown bool) {
	with := map[string][]string{} // the directories of these packages, by import path
	for _, each := range d.Packages {
		if support[each.Dir] {
			with[each.Written()] = append(with[each.Written()], each.Dir)
		}
	}
	files := []string{}
	for _, each := range d.directories {
		for _, name := range each.files {
			files = append(files, filepath.Join(each.path, name))
		}
	}
	for _, each := range d.LeftOut {
		files = append(files, each.Path) // of one that the checkout lacks, the search tells nothing
	}
	slices.Sort(files)
	areKnown = true
	imports := map[string][]string{} // of each of these packages
	var product []string
	for _, file := range slices.Compact(files) {
		name := filepath.Base(file)
		if strings.HasSuffix(name, testSuffix) || isIgnoredByGo(name) {
			continue
		}
		paths, err := pathsIn(file)
		if directory := filepath.Dir(file); support[directory] {
			imports[directory] = append(imports[directory], paths...)
			continue
		}
		areKnown = areKnown && err == nil
		product = append(product, paths...)
	}
	for len(product) > 0 {
		last := len(product) - 1
		each := product[last]
		product = product[:last]
		for _, directory := range with[each] {
			delete(support, directory)
			product = append(product, imports[directory]...)
		}
		delete(with, each)
	}
	return areKnown
}

// isIgnoredByGo tells the name of a file that no build has, whatever is in it.
func isIgnoredByGo(name string) bool {
	return strings.HasPrefix(name, "_") || strings.HasPrefix(name, ".")
}

// importsIn are the imports that a file writes, up to the first error, which is given with them.
func importsIn(file string) ([]*ast.ImportSpec, error) {
	tree, err := parser.ParseFile(token.NewFileSet(), file, nil, parser.ImportsOnly|parser.SkipObjectResolution)
	if tree == nil {
		return nil, err
	}
	return tree.Imports, err
}

// pathIn is the import path that an import writes, empty when it writes none.
func pathIn(spec *ast.ImportSpec) string {
	path, _ := strconv.Unquote(spec.Path.Value)
	return path
}

// pathsIn are the import paths that a file writes, up to the first error, which is given with them.
func pathsIn(file string) ([]string, error) {
	imports, err := importsIn(file)
	var paths []string
	for _, each := range imports {
		paths = append(paths, pathIn(each))
	}
	return paths, err
}
