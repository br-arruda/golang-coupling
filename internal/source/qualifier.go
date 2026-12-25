package source

import (
	"go/ast"
	"slices"
	"strings"
)

// sources are the imports that a name before a dot may be of, by their paths, when nothing declares it.
type sources struct {
	// packages are the imports whose own name is not known, so it may be this one.
	packages []string
	// values are the imports with a dot, which may give a value with this name.
	values []string
}

// sourcesOf finds them, and finds none in a file that has no import with a dot nor for a name with no capital, which is of no such import.
//
// It counts, and takes no name for the one of a package because their letters are alike: Go refuses an import of which nothing is used,
// so each import whose name is not known has one of the names that nothing declares. When there are as many of these as of such
// imports, all are names of packages. When there are as many of those with no capital, these are the packages and the others are values,
// unless a file that was not read may declare some of them.
func (f *formulas) sourcesOf(qualifier *ast.Ident) sources {
	if !qualifier.IsExported() {
		return sources{}
	}
	file := f.fileOf(qualifier)
	names := f.undeclaredBefore(file)
	var found sources
	for _, each := range f.importsOf(file.tree, f.pkg) {
		switch {
		case each.name == dot:
			found.values = append(found.values, each.written)
		case each.name == "" && names[nameByPath(each.written)] && f.isOfGo(each.written):
			delete(names, nameByPath(each.written))
		case each.name == "":
			found.packages = append(found.packages, each.written)
		}
	}
	if len(found.values) == 0 {
		return sources{}
	}
	hidden := 0
	for name := range names {
		if !ast.IsExported(name) {
			hidden++
		}
	}
	switch len(found.packages) {
	case len(names):
		found.values = nil
	case hidden:
		if f.pkg.isWhole() {
			found.packages = nil
		}
	}
	return found
}

func (j *judge) fileOf(name *ast.Ident) syntax {
	return j.files[slices.IndexFunc(j.files, func(each syntax) bool {
		return each.tree.FileStart <= name.Pos() && name.Pos() < each.tree.FileEnd
	})]
}

// undeclaredBefore are the names that stand before a dot in a file and that nothing in what was read declares.
func (j *judge) undeclaredBefore(file syntax) map[string]bool {
	m := meaning{Info: j.info, pkg: j.pkg.types}
	names := map[string]bool{}
	ast.Inspect(file.tree, func(node ast.Node) bool {
		if selector, ok := node.(*ast.SelectorExpr); ok {
			if name, ok := selector.X.(*ast.Ident); ok && m.meaningOf(name) == nil {
				names[name.Name] = true
			}
		}
		return true
	})
	return names
}

// isOfGo says whether an import path is of the standard library: its first element has no dot, and no go.mod asks for a module with it.
func (j *judge) isOfGo(importPath string) bool {
	first, _, _ := strings.Cut(importPath, "/")
	if strings.Contains(first, ".") {
		return false
	}
	required, _ := j.requiredFor(j.pkg, importPath)
	return required.Path == ""
}
