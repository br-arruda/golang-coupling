package source

import (
	"path"
	"path/filepath"
	"slices"
	"strings"

	"github.com/br-arruda/golang-coupling/internal/coupling"
)

// Package is a directory with at least one Go file to read.
type Package struct {
	// ImportPath is the one that files import it by, unless something else of the project shares it: it starts with the Path of its module.
	ImportPath string
	// Name is the one of its package clause.
	Name string
	// Dir is the absolute path of its directory.
	Dir    string
	Module Module
	// Files are the ones to read, by name.
	Files []File
}

// identity is the package as the model names it.
func (p Package) identity() coupling.Package {
	return coupling.Package{ImportPath: p.ImportPath, ModulePath: p.Module.Path}
}

// Mixed is a directory whose files to read declare more than one package name, which no Go program can import.
type Mixed struct {
	// Dir is the absolute path of the directory.
	Dir string
	// Names are those that its files declare, in alphabetical order.
	Names []string
}

// addPackage puts in the project what a directory of this module has: a package or a mix of them, when a file of it is
// read, and the files that are left out.
func (d *Discovery) addPackage(from directory, module Module, excludes func(file string) bool) {
	var files []File
	var names []string
	for _, name := range from.files {
		file := filepath.Join(from.path, name)
		clause, reason := readFile(from.path, name, excludes)
		if reason == "" || reason == TestFile {
			d.Inputs = append(d.Inputs, file)
		}
		if reason != "" {
			d.LeftOut = append(d.LeftOut, leftOutFor(reason, file))
			continue
		}
		names = append(names, clause.Name.Name)
		files = append(files, File{Path: file, Generated: isGenerated(name, clause)})
	}
	slices.Sort(names)
	switch names = slices.Compact(names); len(names) {
	case 0:
	case 1:
		d.Packages = append(d.Packages, Package{
			ImportPath: module.importPathOf(from.path), Name: names[0], Dir: from.path, Module: module, Files: files,
		})
	default:
		d.Mixed = append(d.Mixed, Mixed{Dir: from.path, Names: names})
	}
}

// importPathOf is the import path of the package in a directory of the module.
func (m Module) importPathOf(directory string) string {
	inside := strings.TrimPrefix(directory, m.Dir)
	return path.Join(m.Path, filepath.ToSlash(inside))
}
