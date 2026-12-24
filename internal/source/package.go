package source

import (
	"go/ast"
	"go/parser"
	"go/token"
	"path"
	"path/filepath"
	"strings"
)

// Package is a directory with Go files that build.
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

// File is a Go file of a package.
type File struct {
	// Path is the absolute path of the file.
	Path string
}

// readPackage gives the package of a directory of a module, false when it has none.
func readPackage(d directory, module Module) (Package, bool) {
	pkg := Package{ImportPath: module.importPathOf(d.path), Dir: d.path, Module: module}
	for _, name := range d.files {
		file := filepath.Join(d.path, name)
		if clause, err := readClause(file); err == nil {
			pkg.Name = clause.Name.Name
			pkg.Files = append(pkg.Files, File{Path: file})
		}
	}
	return pkg, len(pkg.Files) > 0
}

// importPathOf is the import path of the package in a directory of the module.
func (m Module) importPathOf(directory string) string {
	inside := strings.TrimPrefix(directory, m.Dir)
	return path.Join(m.Path, filepath.ToSlash(inside))
}

// readClause reads a file up to its package clause.
func readClause(file string) (*ast.File, error) {
	return parser.ParseFile(token.NewFileSet(), file, nil, parser.PackageClauseOnly|parser.ParseComments)
}
