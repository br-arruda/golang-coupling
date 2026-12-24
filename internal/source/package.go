package source

import (
	"go/ast"
	"path"
	"path/filepath"
	"strings"
)

// Package is a directory with at least one Go file to read.
type Package struct {
	ImportPath string
	// Name is the one of its package clause.
	Name string
	// Dir is the absolute path of its directory.
	Dir    string
	Module Module
	// Files are the ones to read, by name.
	Files []File
}

// addPackage puts in the project the package of a directory of this module, when it has one, and the files that are
// left out.
func (p *Project) addPackage(d directory, module Module, excludes func(file string) bool) {
	pkg := Package{ImportPath: module.importPathOf(d.path), Dir: d.path, Module: module}
	for _, name := range d.files {
		file := filepath.Join(d.path, name)
		clause, reason := readFile(d.path, name, excludes)
		if reason != "" {
			p.LeftOut = append(p.LeftOut, LeftOut{Path: file, Reason: reason})
			continue
		}
		pkg.Name = clause.Name.Name
		pkg.Files = append(pkg.Files, File{Path: file, Generated: ast.IsGenerated(clause)})
	}
	if len(pkg.Files) > 0 {
		p.Packages = append(p.Packages, pkg)
	}
}

// importPathOf is the import path of the package in a directory of the module.
func (m Module) importPathOf(directory string) string {
	inside := strings.TrimPrefix(directory, m.Dir)
	return path.Join(m.Path, filepath.ToSlash(inside))
}
