package source

import (
	"cmp"
	"go/ast"
	"go/parser"
	"go/token"
	"path/filepath"
	"slices"
	"strconv"
)

// testingPackage is the one of the standard library that only tests, and what helps them, have a use for.
const testingPackage = "testing"

// setTestSupportApart takes from the packages those that are test support: each file of one that is no test imports "testing", and
// no code of the product imports it. They are then read as test files are, which is not at all but for the tests of a review. What
// is not known makes a package one of the product: a file that was left out, or whose imports do not parse. So does what the build
// says: a command, and what the product imports, is built with it whatever it imports. When there would be no package left, all
// are the product, as they are of a library for tests.
//
// It starts again from all the packages each time, as one that was taken since then may import one that was set apart.
func (d *Discovery) setTestSupportApart() {
	d.Packages, d.TestSupport = d.inOrder(slices.Concat(d.Packages, d.TestSupport)), nil
	lacksFiles := map[string]bool{}
	for _, each := range d.LeftOut {
		if each.Reason != TestFile {
			lacksFiles[filepath.Dir(each.Path)] = true
		}
	}
	support := map[string]bool{} // by import path
	for _, each := range d.Packages {
		if !lacksFiles[each.Dir] && each.isOfTests() {
			support[each.ImportPath] = true
		}
	}
	if len(support) == 0 {
		return
	}
	d.keepWhatTheProductImports(support)
	if len(support) == len(d.Packages) {
		return
	}
	isSupport := func(each Package) bool { return support[each.ImportPath] }
	for _, each := range d.Packages {
		if isSupport(each) {
			d.TestSupport = append(d.TestSupport, each)
		}
	}
	d.Packages = slices.DeleteFunc(d.Packages, isSupport)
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

// isOfTests says whether each file of the package imports "testing" to use it.
func (p Package) isOfTests() bool {
	return p.Name != "main" && !slices.ContainsFunc(p.Files, func(file File) bool {
		imports, err := importsIn(file.Path)
		return err != nil || !slices.ContainsFunc(imports, func(each *ast.ImportSpec) bool {
			return pathIn(each) == testingPackage && (each.Name == nil || each.Name.Name != "_")
		})
	})
}

// keepWhatTheProductImports takes out of these packages, given by import path, the ones that a file of another package imports,
// also one that was left out, and then those that these import.
func (d *Discovery) keepWhatTheProductImports(support map[string]bool) {
	imports := map[string][]string{} // of each of these packages
	var product []string
	for _, each := range d.Packages {
		for _, file := range each.Files {
			paths, _ := pathsIn(file.Path)
			if support[each.ImportPath] {
				imports[each.ImportPath] = append(imports[each.ImportPath], paths...)
			} else {
				product = append(product, paths...)
			}
		}
	}
	for _, each := range d.LeftOut {
		if each.Reason == NotBuilt || each.Reason == BehindTag || each.Reason == Excluded {
			paths, _ := pathsIn(each.Path)
			product = append(product, paths...)
		}
	}
	for len(product) > 0 {
		last := len(product) - 1
		each := product[last]
		product = product[:last]
		if support[each] {
			delete(support, each)
			product = append(product, imports[each]...)
		}
	}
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
